package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/config"
)

// Manager coordinates authentication, AC server configuration, process supervision,
// live plugin controls, content management, and admin settings.
type Manager struct {
	cfg          *config.Config
	db           *sql.DB
	sender       config.PluginSender
	testNotifier config.TestNotifier
	logger       *slog.Logger

	auth    *authStore
	proc    *processManager
	uploads *uploadManager
	cfgMu   sync.Mutex
}

// New initializes the admin Manager, ensuring an initial admin user and default preset exist.
func New(cfg *config.Config, db *sql.DB, sender config.PluginSender, testNotifier config.TestNotifier, logger *slog.Logger) (*Manager, error) {
	if cfg == nil {
		return nil, errors.New("admin: config is nil")
	}
	if db == nil {
		return nil, errors.New("admin: db is nil")
	}
	if logger == nil {
		logger = slog.Default()
	}

	uploadsDir := filepath.Join(os.TempDir(), "achub_uploads")
	if cfg.DB != "" && cfg.DB != ":memory:" && !strings.HasPrefix(cfg.DB, "file::memory:") {
		uploadsDir = filepath.Join(filepath.Dir(cfg.DB), "_uploads")
	}

	m := &Manager{
		cfg:          cfg,
		db:           db,
		sender:       sender,
		testNotifier: testNotifier,
		logger:       logger,
		auth:         newAuthStore(),
		proc:         newProcessManager(cfg, logger),
		uploads:      newUploadManager(uploadsDir),
	}

	if err := m.ensureInitialAdmin(); err != nil {
		return nil, fmt.Errorf("admin: init admin user: %w", err)
	}
	if err := m.ensureInitialPreset(); err != nil {
		return nil, fmt.Errorf("admin: init default preset: %w", err)
	}

	return m, nil
}

// StartServer starts the supervised AssettoServer subprocess when managed=true.
func (m *Manager) StartServer() error {
	return m.proc.Start()
}

// Close stops any supervised AssettoServer subprocess started by this Manager.
func (m *Manager) Close() error {
	if m.proc != nil {
		return m.proc.Stop()
	}
	return nil
}

// Routes registers all authentication and administrative REST/WebSocket endpoints on r.
func (m *Manager) Routes(r chi.Router) {
	r.Post("/api/auth/login", m.handleLogin)

	r.Group(func(pr chi.Router) {
		pr.Use(m.authMiddleware)
		pr.Post("/api/auth/logout", m.handleLogout)
		pr.Get("/api/auth/me", m.handleMe)

		pr.Route("/api/admin", func(ar chi.Router) {
			ar.Get("/config", m.handleGetConfig)
			ar.Put("/config", m.handlePutConfig)

			ar.Get("/presets", m.handleListPresets)
			ar.Post("/presets", m.handleCreatePreset)
			ar.Get("/presets/{id}", m.handleGetPreset)
			ar.Put("/presets/{id}", m.handleUpdatePreset)
			ar.Delete("/presets/{id}", m.handleDeletePreset)
			ar.Post("/presets/{id}/apply", m.handleApplyPreset)

			ar.Get("/server/status", m.handleServerStatus)
			ar.Post("/server/start", m.handleServerStart)
			ar.Post("/server/stop", m.handleServerStop)
			ar.Post("/server/restart", m.handleServerRestart)
			ar.Get("/logs", m.handleLogsWS)

			ar.Post("/session/next", m.handleSessionNext)
			ar.Post("/session/restart", m.handleSessionRestart)
			ar.Post("/chat", m.handleChat)
			ar.Post("/kick", m.handleKick)

			ar.Get("/content", m.handleGetContent)
			ar.Post("/content/upload/init", m.handleUploadInit)
			ar.Post("/content/upload/chunk", m.handleUploadChunk)
			ar.Post("/content/upload/complete", m.handleUploadComplete)
			ar.Delete("/content/{kind}/{id}", m.handleDeleteContent)

			ar.Get("/notifiers", m.handleListNotifiers)
			ar.Post("/notifiers", m.handleCreateNotifier)
			ar.Put("/notifiers/{id}", m.handleUpdateNotifier)
			ar.Delete("/notifiers/{id}", m.handleDeleteNotifier)
			ar.Post("/notifiers/{id}/test", m.handleTestNotifier)

			ar.Get("/laps", m.handleListAdminLaps)
			ar.Post("/laps/{id}/invalidate", m.handleInvalidateLap)
			ar.Get("/settings", m.handleGetSettings)
			ar.Put("/settings", m.handlePutSettings)
		})
	})
}

// RunPasswd implements `achub passwd <username> <password>` by creating or updating
// an administrator record in the configured SQLite database.
func RunPasswd(cfg *config.Config, args []string) error {
	if cfg == nil {
		return errors.New("passwd: config is nil")
	}
	if len(args) != 2 {
		return errors.New("usage: achub passwd <username> <password>")
	}
	username := strings.TrimSpace(args[0])
	password := args[1]
	if username == "" {
		return errors.New("passwd: username cannot be empty")
	}
	if password == "" {
		return errors.New("passwd: password cannot be empty")
	}

	if cfg.DB != "" && cfg.DB != ":memory:" && !strings.HasPrefix(cfg.DB, "file::memory:") {
		if err := os.MkdirAll(filepath.Dir(cfg.DB), 0o755); err != nil {
			return fmt.Errorf("passwd: create db directory: %w", err)
		}
	}

	db, err := sql.Open("sqlite", cfg.DB)
	if err != nil {
		return fmt.Errorf("passwd: open sqlite: %w", err)
	}
	defer db.Close()

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA synchronous=NORMAL;",
		"PRAGMA busy_timeout=5000;",
		"CREATE TABLE IF NOT EXISTS admins (username TEXT PRIMARY KEY, pass_hash TEXT NOT NULL);",
	}
	for _, stmt := range pragmas {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("passwd: init sqlite (%s): %w", stmt, err)
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("passwd: hash password: %w", err)
	}

	_, err = db.Exec(
		`INSERT INTO admins (username, pass_hash) VALUES (?, ?)
		 ON CONFLICT(username) DO UPDATE SET pass_hash = excluded.pass_hash`,
		username, string(hash),
	)
	if err != nil {
		return fmt.Errorf("passwd: upsert admin: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20))
	return dec.Decode(dst)
}
