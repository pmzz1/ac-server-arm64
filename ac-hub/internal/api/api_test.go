package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/config"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/live"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/store"
)

func TestPublicRESTAndTrackMapFallback(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	acDir := t.TempDir()
	// Create track map.png + data/map.ini for "spa|gp"
	mapDir := filepath.Join(acDir, "content", "tracks", "spa", "gp")
	if err := os.MkdirAll(filepath.Join(mapDir, "data"), 0o755); err != nil {
		t.Fatalf("mkdir map: %v", err)
	}
	// Minimal valid 1x1 PNG bytes
	pngBytes := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
		0xde,
	}
	if err := os.WriteFile(filepath.Join(mapDir, "map.png"), pngBytes, 0o644); err != nil {
		t.Fatalf("write map.png: %v", err)
	}
	iniContent := "[PARAMETERS]\nWIDTH=1024\nHEIGHT=768\nX_OFFSET=500\nZ_OFFSET=400\nSCALE_FACTOR=1.25\nMARGIN=20\n"
	if err := os.WriteFile(filepath.Join(mapDir, "data", "map.ini"), []byte(iniContent), 0o644); err != nil {
		t.Fatalf("write map.ini: %v", err)
	}

	ctx := context.Background()
	_ = st.SaveTrackOutline(ctx, "monza", []store.OutlinePoint{{X: 1, Z: 2, S: 0.1}}, 1000)

	cfg := config.Default()
	cfg.ACServerDir = acDir
	hub := live.NewHub(cfg, st, nil, nil, nil)
	srv := NewServer(cfg, st, hub, nil)
	router := srv.NewRouter(nil)

	// 1. /api/tracks/spa%7Cgp/map -> mode=image
	req := httptest.NewRequest(http.MethodGet, "/api/tracks/spa%7Cgp/map", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for image map, got %d: %s", rec.Code, rec.Body.String())
	}
	var mapResp TrackMapResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &mapResp); err != nil {
		t.Fatalf("decode map resp: %v", err)
	}
	if mapResp.Mode != "image" || mapResp.MapIni == nil || mapResp.MapIni.Width != 1024 || mapResp.ImageURL != "/api/tracks/spa%7Cgp/map.png" {
		t.Fatalf("unexpected image map response: %+v", mapResp)
	}

	// 2. /api/tracks/map.png?id=spa|gp -> PNG bytes
	reqPNG := httptest.NewRequest(http.MethodGet, "/api/tracks/map.png?id=spa%7Cgp", nil)
	recPNG := httptest.NewRecorder()
	router.ServeHTTP(recPNG, reqPNG)
	if recPNG.Code != http.StatusOK || recPNG.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected 200 image/png, got %d %s", recPNG.Code, recPNG.Header().Get("Content-Type"))
	}

	// 3. /api/tracks/monza/map -> mode=outline fallback
	reqOut := httptest.NewRequest(http.MethodGet, "/api/tracks/monza/map", nil)
	recOut := httptest.NewRecorder()
	router.ServeHTTP(recOut, reqOut)
	if err := json.Unmarshal(recOut.Body.Bytes(), &mapResp); err != nil {
		t.Fatalf("decode outline resp: %v", err)
	}
	if mapResp.Mode != "outline" || len(mapResp.Outline) != 1 {
		t.Fatalf("expected outline mode, got %+v", mapResp)
	}

	// 4. SPA fallback for history route, and JSON 404 for unknown /api/ route
	reqSPA := httptest.NewRequest(http.MethodGet, "/leaderboard", nil)
	recSPA := httptest.NewRecorder()
	router.ServeHTTP(recSPA, reqSPA)
	if recSPA.Code != http.StatusOK || !strings.Contains(recSPA.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("expected SPA HTML fallback, got %d %s", recSPA.Code, recSPA.Header().Get("Content-Type"))
	}

	reqAPI404 := httptest.NewRequest(http.MethodGet, "/api/does-not-exist", nil)
	recAPI404 := httptest.NewRecorder()
	router.ServeHTTP(recAPI404, reqAPI404)
	if recAPI404.Code != http.StatusNotFound || !strings.Contains(recAPI404.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("expected JSON 404 for /api/*, got %d %s", recAPI404.Code, recAPI404.Header().Get("Content-Type"))
	}
}

func TestLiveWebSocketSnapshot(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	cfg := config.Default()
	cfg.ACServerDir = t.TempDir()
	hub := live.NewHub(cfg, st, nil, nil, nil)
	srv := NewServer(cfg, st, hub, nil)
	ts := httptest.NewServer(srv.NewRouter(nil))
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/live/ws"
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial failed: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "bye")

	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("ws read snapshot failed: %v", err)
	}
	var msg struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &msg); err != nil || msg.Type != "snapshot" {
		t.Fatalf("expected initial snapshot message, got %s err=%v", string(data), err)
	}
}
