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

func TestCarPreviewAndBadgeEndpoints(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	acDir := t.TempDir()
	// Car 1: ui/preview.jpg + ui/badge.png
	car1UI := filepath.Join(acDir, "content", "cars", "tatuusfa1", "ui")
	if err := os.MkdirAll(car1UI, 0o755); err != nil {
		t.Fatal(err)
	}
	jpgBytes := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0xff, 0xd9}
	pngBytes := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
	if err := os.WriteFile(filepath.Join(car1UI, "preview.jpg"), jpgBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(car1UI, "badge.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// Car 2: fallback to skins/00_default/preview.jpg
	car2Skin := filepath.Join(acDir, "content", "cars", "abarth500", "skins", "00_default")
	if err := os.MkdirAll(car2Skin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(car2Skin, "preview.jpg"), jpgBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.ACServerDir = acDir
	hub := live.NewHub(cfg, st, nil, nil, nil)
	srv := NewServer(cfg, st, hub, nil)
	router := srv.NewRouter(nil)

	// 1. Direct ui/preview.jpg
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/cars/tatuusfa1/preview", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("expected 200 image/jpeg for ui/preview.jpg, got %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}

	// 2. ui/badge.png
	recBadge := httptest.NewRecorder()
	router.ServeHTTP(recBadge, httptest.NewRequest(http.MethodGet, "/api/cars/tatuusfa1/badge", nil))
	if recBadge.Code != http.StatusOK || recBadge.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected 200 image/png for badge, got %d %s", recBadge.Code, recBadge.Header().Get("Content-Type"))
	}

	// 3. Skin preview fallback
	recSkin := httptest.NewRecorder()
	router.ServeHTTP(recSkin, httptest.NewRequest(http.MethodGet, "/api/cars/abarth500/preview", nil))
	if recSkin.Code != http.StatusOK || recSkin.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("expected 200 image/jpeg for skin preview fallback, got %d %s", recSkin.Code, recSkin.Header().Get("Content-Type"))
	}

	// 4. Missing car returns 404
	recMissing := httptest.NewRecorder()
	router.ServeHTTP(recMissing, httptest.NewRequest(http.MethodGet, "/api/cars/nonexistent_car/preview", nil))
	if recMissing.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing car preview, got %d", recMissing.Code)
	}

	// 5. Path traversal rejected (400 or 404)
	for _, bad := range []string{"/api/cars/..%2F..%2Fetc/preview", "/api/cars/..%5Csecret/badge", "/api/cars/./preview"} {
		recBad := httptest.NewRecorder()
		router.ServeHTTP(recBad, httptest.NewRequest(http.MethodGet, bad, nil))
		if recBad.Code != http.StatusBadRequest && recBad.Code != http.StatusNotFound {
			t.Fatalf("expected 400/404 for traversal %s, got %d", bad, recBad.Code)
		}
	}

	// 6. Symlinked file and symlinked parent directory outside carsRoot must be rejected
	outsideDir := t.TempDir()
	secretFile := filepath.Join(outsideDir, "secret.jpg")
	if err := os.WriteFile(secretFile, jpgBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	symCarUI := filepath.Join(acDir, "content", "cars", "sym_file_car", "ui")
	if err := os.MkdirAll(symCarUI, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secretFile, filepath.Join(symCarUI, "preview.jpg")); err == nil {
		recSymFile := httptest.NewRecorder()
		router.ServeHTTP(recSymFile, httptest.NewRequest(http.MethodGet, "/api/cars/sym_file_car/preview", nil))
		if recSymFile.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for symlinked preview file, got %d", recSymFile.Code)
		}
	}
	if err := os.MkdirAll(filepath.Join(outsideDir, "ui"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideDir, "ui", "preview.jpg"), jpgBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(acDir, "content", "cars", "sym_dir_car")); err == nil {
		recSymDir := httptest.NewRecorder()
		router.ServeHTTP(recSymDir, httptest.NewRequest(http.MethodGet, "/api/cars/sym_dir_car/preview", nil))
		if recSymDir.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for symlinked car directory, got %d", recSymDir.Code)
		}
	}
	// Symlinked intermediate ui directory staying inside carsRoot must also be rejected (matches admin scanner)
	symIntermCar := filepath.Join(acDir, "content", "cars", "sym_interm_car")
	if err := os.MkdirAll(symIntermCar, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(car1UI, filepath.Join(symIntermCar, "ui")); err == nil {
		recSymInterm := httptest.NewRecorder()
		router.ServeHTTP(recSymInterm, httptest.NewRequest(http.MethodGet, "/api/cars/sym_interm_car/preview", nil))
		if recSymInterm.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for symlinked intermediate ui dir, got %d", recSymInterm.Code)
		}
	}

	// 7. ETag-only revalidation detects fallback from newer ui/preview.jpg to older skin preview
	etagCar := filepath.Join(acDir, "content", "cars", "etag_car")
	if err := os.MkdirAll(filepath.Join(etagCar, "ui"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(etagCar, "skins", "00_default"), 0o755); err != nil {
		t.Fatal(err)
	}
	skinBytes := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'S', 'K', 'I', 'N', 0x00, 0xff, 0xd9}
	skinFile := filepath.Join(etagCar, "skins", "00_default", "preview.jpg")
	uiFile := filepath.Join(etagCar, "ui", "preview.jpg")
	if err := os.WriteFile(skinFile, skinBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(uiFile, jpgBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	newTime := time.Now().Add(-1 * time.Minute).Truncate(time.Second)
	_ = os.Chtimes(skinFile, oldTime, oldTime)
	_ = os.Chtimes(uiFile, newTime, newTime)

	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/api/cars/etag_car/preview", nil))
	if rec1.Code != http.StatusOK || rec1.Header().Get("ETag") == "" || rec1.Header().Get("Last-Modified") != "" {
		t.Fatalf("expected 200 with ETag and no Last-Modified, got %d etag=%q lm=%q", rec1.Code, rec1.Header().Get("ETag"), rec1.Header().Get("Last-Modified"))
	}
	etag1 := rec1.Header().Get("ETag")

	// Matching ETag returns 304
	req304 := httptest.NewRequest(http.MethodGet, "/api/cars/etag_car/preview", nil)
	req304.Header.Set("If-None-Match", etag1)
	rec304 := httptest.NewRecorder()
	router.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 for matching ETag, got %d", rec304.Code)
	}

	// Remove newer ui/preview.jpg so older skin preview takes over; both ETag and date-only revalidation must return 200
	if err := os.Remove(uiFile); err != nil {
		t.Fatal(err)
	}
	reqFallback := httptest.NewRequest(http.MethodGet, "/api/cars/etag_car/preview", nil)
	reqFallback.Header.Set("If-None-Match", etag1)
	recFallback := httptest.NewRecorder()
	router.ServeHTTP(recFallback, reqFallback)
	if recFallback.Code != http.StatusOK || recFallback.Header().Get("ETag") == etag1 || string(recFallback.Body.Bytes()) != string(skinBytes) {
		t.Fatalf("expected 200 with new ETag and skin bytes on fallback, got code=%d etag=%q", recFallback.Code, recFallback.Header().Get("ETag"))
	}
	reqDateOnly := httptest.NewRequest(http.MethodGet, "/api/cars/etag_car/preview", nil)
	reqDateOnly.Header.Set("If-Modified-Since", newTime.UTC().Format(http.TimeFormat))
	recDateOnly := httptest.NewRecorder()
	router.ServeHTTP(recDateOnly, reqDateOnly)
	if recDateOnly.Code != http.StatusOK || string(recDateOnly.Body.Bytes()) != string(skinBytes) {
		t.Fatalf("expected 200 for If-Modified-Since-only fallback request, got code=%d", recDateOnly.Code)
	}
}

func TestTrackPreviewAndOutlineEndpoints(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	acDir := t.TempDir()
	jpgBytes := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'T', 'R', 'K', 'P', 0x00, 0xff, 0xd9}
	pngBytes := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}

	// Single-layout track: spa/ui/preview.jpg + outline.png
	spaUI := filepath.Join(acDir, "content", "tracks", "spa", "ui")
	if err := os.MkdirAll(spaUI, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spaUI, "preview.jpg"), jpgBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spaUI, "outline.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// Multi-layout track: ks_silverstone/ui/national/preview.jpg + outline.png, root preview only
	silvNat := filepath.Join(acDir, "content", "tracks", "ks_silverstone", "ui", "national")
	if err := os.MkdirAll(silvNat, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(silvNat, "preview.jpg"), jpgBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(silvNat, "outline.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(acDir, "content", "tracks", "ks_silverstone", "ui", "preview.jpg"), jpgBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(acDir, "content", "tracks", "ks_silverstone", "ui", "outline.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.ACServerDir = acDir
	hub := live.NewHub(cfg, st, nil, nil, nil)
	srv := NewServer(cfg, st, hub, nil)
	router := srv.NewRouter(nil)

	// 1. Single-layout preview + outline
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tracks/spa/preview", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" || rec.Header().Get("ETag") == "" {
		t.Fatalf("expected 200 image/jpeg with ETag for spa preview, got %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	recOut := httptest.NewRecorder()
	router.ServeHTTP(recOut, httptest.NewRequest(http.MethodGet, "/api/tracks/spa/outline", nil))
	if recOut.Code != http.StatusOK || recOut.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected 200 image/png for spa outline, got %d %s", recOut.Code, recOut.Header().Get("Content-Type"))
	}

	// 2. Multi-layout preview & outline (encoded pipe)
	recNat := httptest.NewRecorder()
	router.ServeHTTP(recNat, httptest.NewRequest(http.MethodGet, "/api/tracks/ks_silverstone%7Cnational/outline", nil))
	if recNat.Code != http.StatusOK || recNat.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected 200 image/png for ks_silverstone|national outline, got %d", recNat.Code)
	}

	// 3. Layout without its own outline must NOT fallback to root outline, while preview MAY fallback to root preview
	recNoOut := httptest.NewRecorder()
	router.ServeHTTP(recNoOut, httptest.NewRequest(http.MethodGet, "/api/tracks/ks_silverstone%7Cgp/outline", nil))
	if recNoOut.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for layout without own outline, got %d", recNoOut.Code)
	}
	recRootPrev := httptest.NewRecorder()
	router.ServeHTTP(recRootPrev, httptest.NewRequest(http.MethodGet, "/api/tracks/ks_silverstone%7Cgp/preview", nil))
	if recRootPrev.Code != http.StatusOK {
		t.Fatalf("expected 200 root preview fallback for ks_silverstone|gp, got %d", recRootPrev.Code)
	}

	// 4. Traversal rejected
	recBad := httptest.NewRecorder()
	router.ServeHTTP(recBad, httptest.NewRequest(http.MethodGet, "/api/tracks/..%2Fetc/preview", nil))
	if recBad.Code != http.StatusBadRequest && recBad.Code != http.StatusNotFound {
		t.Fatalf("expected 400/404 for track traversal, got %d", recBad.Code)
	}
}
