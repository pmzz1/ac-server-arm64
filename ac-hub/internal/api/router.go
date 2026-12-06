package api

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/config"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/live"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/store"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/trackid"
	"github.com/pmzz1/ac-server-arm64/ac-hub/web"
)

type Server struct {
	cfg    *config.Config
	store  *store.Store
	hub    *live.Hub
	logger *slog.Logger
}

func NewServer(cfg *config.Config, st *store.Store, hub *live.Hub, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{
		cfg:    cfg,
		store:  st,
		hub:    hub,
		logger: logger,
	}
}

// NewRouter builds the root chi router, mounts public API routes, optional admin routes, and SPA fallback.
func (s *Server) NewRouter(mountAdmin func(r chi.Router)) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)

	s.MountPublicRoutes(r)
	if mountAdmin != nil {
		mountAdmin(r)
	}
	s.MountSPA(r)
	return r
}

// MountPublicRoutes registers all public REST and WebSocket endpoints from CONTRACT.md §7.1.
func (s *Server) MountPublicRoutes(r chi.Router) {
	r.Get("/api/server/info", s.handleServerInfo)
	r.Get("/api/live/state", s.handleLiveState)
	r.Get("/api/live/ws", s.handleLiveWS)
	r.Get("/api/tracks", s.handleTracks)
	r.Get("/api/cars", s.handleCars)
	r.Get("/api/cars/{model}/preview", s.handleCarPreview)
	r.Get("/api/cars/{model}/badge", s.handleCarBadge)
	r.Get("/api/tracks/map", s.handleTrackMap)
	r.Get("/api/tracks/map.png", s.handleTrackMapPNG)
	r.Get("/api/tracks/preview", s.handleTrackPreview)
	r.Get("/api/tracks/outline", s.handleTrackOutline)
	r.Get("/api/tracks/{id}/map", s.handleTrackMap)
	r.Get("/api/tracks/{id}/map.png", s.handleTrackMapPNG)
	r.Get("/api/tracks/{id}/preview", s.handleTrackPreview)
	r.Get("/api/tracks/{id}/outline", s.handleTrackOutline)
	r.Get("/api/leaderboard", s.handleLeaderboard)
	r.Get("/api/records", s.handleRecords)
	r.Get("/api/drivers", s.handleDrivers)
	r.Get("/api/drivers/{guid}", s.handleDriverDetail)
	r.Get("/api/sessions", s.handleSessions)
	r.Get("/api/sessions/{id}", s.handleSessionDetail)
}

// MountSPA serves embedded web/dist files and falls back to index.html for client-side routes.
func (s *Server) MountSPA(r chi.Router) {
	distFS, err := fs.Sub(web.DistFS, "dist")
	if err != nil {
		s.logger.Error("failed to sub web.DistFS", "err", err)
		return
	}
	fileServer := http.FileServer(http.FS(distFS))

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api/") || req.URL.Path == "/api" {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		clean := strings.TrimPrefix(path.Clean("/"+req.URL.Path), "/")
		if clean != "" && clean != "." {
			if info, err := fs.Stat(distFS, clean); err == nil && !info.IsDir() {
				if strings.HasPrefix(clean, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				fileServer.ServeHTTP(w, req)
				return
			}
		}

		f, err := distFS.Open("index.html")
		if err != nil {
			writeError(w, http.StatusNotFound, "index.html missing")
			return
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to read index.html")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		if req.Method != http.MethodHead {
			_, _ = w.Write(data)
		}
	})
}

func (s *Server) handleServerInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.hub.ServerInfo())
}

func (s *Server) handleLiveState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.hub.Snapshot())
}

func (s *Server) handleLiveWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
	})
	if err != nil {
		s.logger.Debug("ws accept failed", "err", err)
		return
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	readDone := conn.CloseRead(ctx)

	ch := s.hub.Subscribe()
	defer s.hub.Unsubscribe(ch)

	// Send initial full snapshot immediately upon connect.
	if err := writeWSJSON(ctx, conn, live.WSMessage{
		Type: "snapshot",
		Data: s.hub.Snapshot(),
	}); err != nil {
		return
	}

	for {
		select {
		case <-readDone.Done():
			return
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			if err := writeWSJSON(ctx, conn, msg); err != nil {
				return
			}
		}
	}
}

func writeWSJSON(ctx context.Context, conn *websocket.Conn, v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return conn.Write(wctx, websocket.MessageText, payload)
}

func (s *Server) handleTracks(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListTracks(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleCars(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListCars(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleLeaderboard(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	validOnly := true
	if v := q.Get("validOnly"); v == "0" || strings.EqualFold(v, "false") {
		validOnly = false
	}
	limit := 100
	if lStr := q.Get("limit"); lStr != "" {
		if n, err := strconv.Atoi(lStr); err == nil && n > 0 {
			limit = n
		}
	}
	resp, err := s.store.GetLeaderboard(r.Context(), store.LeaderboardQuery{
		TrackID:   trackid.NormalizeID(q.Get("track")),
		CarModel:  q.Get("car"),
		Period:    q.Get("period"),
		ValidOnly: validOnly,
		Limit:     limit,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleRecords(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.GetRecords(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleDrivers(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListDrivers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleDriverDetail(w http.ResponseWriter, r *http.Request) {
	guid, _ := url.PathUnescape(chi.URLParam(r, "guid"))
	detail, err := s.store.GetDriverDetail(r.Context(), guid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if detail == nil {
		writeError(w, http.StatusNotFound, "driver not found")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if n, err := strconv.Atoi(lStr); err == nil && n > 0 {
			limit = n
		}
	}
	items, err := s.store.ListSessions(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleSessionDetail(w http.ResponseWriter, r *http.Request) {
	id, _ := url.PathUnescape(chi.URLParam(r, "id"))
	detail, err := s.store.GetSessionDetail(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if detail == nil {
		writeError(w, http.StatusNotFound, "session not found")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
