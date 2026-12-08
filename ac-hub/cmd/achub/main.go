package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/acudp"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/admin"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/api"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/config"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/cruise"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/live"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/notify"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/store"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/strackerimport"
)

const defaultConfigPath = "/opt/ac-hub/config.yml"

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "achub: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	fs := flag.NewFlagSet("achub", flag.ContinueOnError)
	var configPath string
	fs.StringVar(&configPath, "config", defaultConfigPath, "path to config.yml")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return err
	}

	configExplicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "config" {
			configExplicit = true
		}
	})

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load(configPath)
	if err != nil {
		if !configExplicit && errors.Is(err, os.ErrNotExist) {
			logger.Warn("config file not found, using defaults", "path", configPath)
			cfg = config.Default()
		} else {
			return fmt.Errorf("load config %s: %w", configPath, err)
		}
	}

	args := fs.Args()
	if len(args) > 0 {
		switch args[0] {
		case "passwd":
			// Ensure schema exists so admins table is initialized.
			st, err := store.Open(cfg.DB)
			if err != nil {
				return err
			}
			_ = st.Close()
			return admin.RunPasswd(cfg, args[1:])
		case "import-stracker":
			if len(args) < 2 {
				return fmt.Errorf("usage: achub import-stracker <stracker-db-path>")
			}
			st, err := store.Open(cfg.DB)
			if err != nil {
				return err
			}
			_ = st.Close()
			stats, err := strackerimport.Run(cfg.DB, args[1])
			if err != nil {
				return err
			}
			logger.Info("stracker import completed", "stats", stats)
			return nil
		default:
			return fmt.Errorf("unknown subcommand %q", args[0])
		}
	}

	st, err := store.Open(cfg.DB)
	if err != nil {
		return err
	}
	defer st.Close()

	notifier := notify.New(st, logger)
	defer notifier.Close()

	udpClient := acudp.NewClient(cfg.Plugin.Listen, cfg.Plugin.Send, cfg.RealtimeIntervalMs, logger)
	hub := live.NewHub(cfg, st, notifier, udpClient, logger)

	cruiseSvc := cruise.NewService(cfg, hub.ConnectedDrivers, logger)
	hub.SetCruiseProvider(cruiseSvc.Status)
	hub.SetCruisesProvider(cruiseSvc.Statuses)

	adminMgr, err := admin.New(cfg, st.DB(), udpClient, notifier, logger)
	if err != nil {
		return fmt.Errorf("init admin manager: %w", err)
	}

	apiSrv := api.NewServer(cfg, st, hub, logger)
	handler := apiSrv.NewRouter(func(r chi.Router) {
		adminMgr.Routes(r)
	})

	httpSrv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go hub.RunBroadcaster(ctx)
	go cruiseSvc.Start(ctx)
	go func() {
		logger.Info("starting Kunos UDP plugin listener", "listen", cfg.Plugin.Listen, "send", cfg.Plugin.Send)
		if err := udpClient.Start(ctx, hub.HandlePacket); err != nil {
			logger.Error("udp client stopped with error", "err", err)
		}
	}()

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.Listen, err)
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting HTTP server", "listen", cfg.Listen)
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	if cfg.Server.Managed && cfg.Server.AutoStart {
		logger.Info("auto-starting managed AssettoServer", "binary", cfg.Server.Binary)
		if err := adminMgr.StartServer(); err != nil {
			logger.Error("failed to auto-start AssettoServer", "err", err)
		}
	}

	select {
	case err := <-errCh:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		logger.Info("shutting down gracefully")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		logger.Warn("http shutdown error", "err", err)
	}
	if err := adminMgr.Close(); err != nil {
		logger.Warn("admin manager close error", "err", err)
	}
	_ = udpClient.Close()
	return nil
}
