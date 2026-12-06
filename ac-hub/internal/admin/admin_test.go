package admin

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/go-chi/chi/v5"
	"gopkg.in/ini.v1"
	"gopkg.in/yaml.v3"
	_ "modernc.org/sqlite"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/config"
)

const contractDDL = `
PRAGMA journal_mode=WAL;
PRAGMA synchronous=NORMAL;
PRAGMA busy_timeout=5000;

CREATE TABLE IF NOT EXISTS drivers (
  guid TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  first_seen INTEGER NOT NULL,
  last_seen INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS cars (
  model TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  brand TEXT NOT NULL DEFAULT '',
  skins_json TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE IF NOT EXISTS tracks (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  length_m INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS sessions (
  id TEXT PRIMARY KEY,
  track_id TEXT NOT NULL,
  type INTEGER NOT NULL,
  name TEXT NOT NULL,
  started_at INTEGER NOT NULL,
  ended_at INTEGER,
  duration_min INTEGER NOT NULL DEFAULT 0,
  laps INTEGER NOT NULL DEFAULT 0,
  weather TEXT NOT NULL DEFAULT '',
  results_file TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS laps (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id TEXT NOT NULL,
  driver_guid TEXT NOT NULL,
  car_model TEXT NOT NULL,
  track_id TEXT NOT NULL,
  lap_ms INTEGER NOT NULL,
  s1_ms INTEGER,
  s2_ms INTEGER,
  s3_ms INTEGER,
  sectors_estimated INTEGER NOT NULL DEFAULT 0,
  cuts INTEGER NOT NULL DEFAULT 0,
  valid INTEGER NOT NULL DEFAULT 1,
  grip REAL NOT NULL DEFAULT 1.0,
  max_speed_kmh REAL NOT NULL DEFAULT 0,
  recorded_at INTEGER NOT NULL,
  source TEXT NOT NULL DEFAULT 'live',
  invalidated_by_admin INTEGER NOT NULL DEFAULT 0,
  external_key TEXT
);

CREATE TABLE IF NOT EXISTS track_outline (
  track_id TEXT PRIMARY KEY,
  points_json TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS presets (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  json TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS admins (
  username TEXT PRIMARY KEY,
  pass_hash TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS notifiers (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL,
  url TEXT NOT NULL,
  token TEXT NOT NULL DEFAULT '',
  target TEXT NOT NULL DEFAULT '',
  events_json TEXT NOT NULL DEFAULT '["pb","record","session_end"]',
  enabled INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value_json TEXT NOT NULL
);
`

type mockPluginSender struct {
	mu       sync.Mutex
	events   []string
	chatCar  uint8
	chatMsg  string
	kickedID uint8
}

func (m *mockPluginSender) SendChat(carID uint8, msg string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, "send_chat")
	m.chatCar = carID
	m.chatMsg = msg
	return nil
}

func (m *mockPluginSender) BroadcastChat(msg string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, "broadcast_chat")
	m.chatMsg = msg
	return nil
}

func (m *mockPluginSender) KickUser(carID uint8) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, "kick")
	m.kickedID = carID
	return nil
}

func (m *mockPluginSender) NextSession() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, "next_session")
	return nil
}

func (m *mockPluginSender) RestartSession() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, "restart_session")
	return nil
}

func (m *mockPluginSender) AdminCommand(cmd string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, "admin:"+cmd)
	return nil
}

type mockTestNotifier struct {
	lastKind   string
	lastURL    string
	lastToken  string
	lastTarget string
}

func (m *mockTestNotifier) SendTest(kind, url, token, target string) error {
	m.lastKind = kind
	m.lastURL = url
	m.lastToken = token
	m.lastTarget = target
	return nil
}

type captureLogHandler struct {
	mu      sync.Mutex
	records []slog.Record
	attrs   map[string]string
}

func newCaptureLogHandler() *captureLogHandler {
	return &captureLogHandler{attrs: make(map[string]string)}
}

func (h *captureLogHandler) Enabled(_ context.Context, _ slog.Level) bool { return true }
func (h *captureLogHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, r)
	r.Attrs(func(a slog.Attr) bool {
		h.attrs[a.Key] = a.Value.String()
		return true
	})
	return nil
}
func (h *captureLogHandler) WithAttrs(_ []slog.Attr) slog.Handler { return h }
func (h *captureLogHandler) WithGroup(_ string) slog.Handler      { return h }

type testEnv struct {
	tmpDir   string
	cfg      *config.Config
	db       *sql.DB
	mgr      *Manager
	router   chi.Router
	sender   *mockPluginSender
	notifier *mockTestNotifier
	logCap   *captureLogHandler
}

func setupTestEnv(t *testing.T, managed bool) *testEnv {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "data", "achub.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(contractDDL); err != nil {
		t.Fatal(err)
	}

	acDir := filepath.Join(tmpDir, "ac-server")
	if err := os.MkdirAll(filepath.Join(acDir, "cfg"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		Listen:      "127.0.0.1:8780",
		DB:          dbPath,
		ACServerDir: acDir,
		Plugin: config.PluginConfig{
			Listen: "127.0.0.1:12000",
			Send:   "127.0.0.1:11000",
		},
		Server: config.ServerConfig{
			Managed:        managed,
			Binary:         filepath.Join(acDir, "AssettoServer"),
			RestartBackoff: true,
		},
		RealtimeIntervalMs: 100,
	}

	sender := &mockPluginSender{}
	notifier := &mockTestNotifier{}
	logCap := newCaptureLogHandler()
	logger := slog.New(logCap)

	mgr, err := New(cfg, db, sender, notifier, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mgr.Close() })

	r := chi.NewRouter()
	mgr.Routes(r)

	return &testEnv{
		tmpDir:   tmpDir,
		cfg:      cfg,
		db:       db,
		mgr:      mgr,
		router:   r,
		sender:   sender,
		notifier: notifier,
		logCap:   logCap,
	}
}

func doReq(t *testing.T, r http.Handler, method, path string, body any, cookie *http.Cookie, csrf bool) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if csrf {
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func loginWith(t *testing.T, r http.Handler, username, password string) *http.Cookie {
	t.Helper()
	rec := doReq(t, r, http.MethodPost, "/api/auth/login", map[string]string{
		"username": username,
		"password": password,
	}, nil, false)
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed: status=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	t.Fatal("missing achub_session cookie")
	return nil
}

func TestAuthCSRFAndRunPasswd(t *testing.T) {
	env := setupTestEnv(t, false)

	// Verify initial admin password was generated (20 chars alphanumeric) and logged.
	initPass := env.logCap.attrs["password"]
	if len(initPass) != 20 {
		t.Fatalf("expected 20-char initial password, got %q (len=%d)", initPass, len(initPass))
	}

	// Unauthenticated requests must return 401.
	if rec := doReq(t, env.router, http.MethodGet, "/api/auth/me", nil, nil, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /api/auth/me, got %d", rec.Code)
	}
	if rec := doReq(t, env.router, http.MethodGet, "/api/admin/config", nil, nil, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /api/admin/config, got %d", rec.Code)
	}
	if rec := doReq(t, env.router, http.MethodPost, "/api/admin/session/next", nil, nil, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /api/admin/session/next, got %d", rec.Code)
	}

	// Wrong password fails.
	rec := doReq(t, env.router, http.MethodPost, "/api/auth/login", map[string]string{
		"username": "admin",
		"password": "wrong-password",
	}, nil, false)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong password, got %d", rec.Code)
	}

	// Login with generated initial password.
	cookie := loginWith(t, env.router, "admin", initPass)
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" {
		t.Fatalf("unexpected cookie attributes: %+v", cookie)
	}

	// GET /api/auth/me succeeds when authenticated.
	meRec := doReq(t, env.router, http.MethodGet, "/api/auth/me", nil, cookie, false)
	if meRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/auth/me, got %d", meRec.Code)
	}

	// Protected POST/PUT/DELETE without X-Requested-With must return 403.
	if rec := doReq(t, env.router, http.MethodPost, "/api/admin/session/next", nil, cookie, false); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without X-Requested-With on POST, got %d", rec.Code)
	}
	if rec := doReq(t, env.router, http.MethodPut, "/api/admin/settings", map[string]any{"k": 1}, cookie, false); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without X-Requested-With on PUT, got %d", rec.Code)
	}
	if rec := doReq(t, env.router, http.MethodDelete, "/api/admin/presets/nonexistent", nil, cookie, false); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without X-Requested-With on DELETE, got %d", rec.Code)
	}

	// With X-Requested-With, logout works and invalidates session.
	if rec := doReq(t, env.router, http.MethodPost, "/api/auth/logout", nil, cookie, true); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", rec.Code)
	}
	if rec := doReq(t, env.router, http.MethodGet, "/api/auth/me", nil, cookie, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", rec.Code)
	}

	// RunPasswd updates admin password and creates a new operator user.
	if err := RunPasswd(env.cfg, []string{"admin", "NewStrongPass123!"}); err != nil {
		t.Fatalf("RunPasswd failed: %v", err)
	}
	if err := RunPasswd(env.cfg, []string{"ops", "OpsSecret456!"}); err != nil {
		t.Fatalf("RunPasswd new user failed: %v", err)
	}
	_ = loginWith(t, env.router, "admin", "NewStrongPass123!")
	_ = loginWith(t, env.router, "ops", "OpsSecret456!")
}

func TestConfigRoundTripAndPreservation(t *testing.T) {
	env := setupTestEnv(t, false)
	cfgDir := filepath.Join(env.cfg.ACServerDir, "cfg")

	// Seed pre-existing INI and extra_cfg.yml with unknown keys.
	initialServerCFG := `[SERVER]
NAME=Initial Trackday
CARS=ks_ferrari_f2004;ks_porsche_911_gt3_r
TRACK=spa
CONFIG_TRACK=
MAX_CLIENTS=18
UDP_PORT=9600
TCP_PORT=9600
HTTP_PORT=8081
LEGAL_TYRES=M;S
CUSTOM_UNKNOWN_KEY=keep_me

[PRACTICE]
NAME=Free Practice
TIME=45
LAPS=0
IS_OPEN=1
WAIT_TIME=0

[WEATHER_0]
GRAPHICS=3_clear
BASE_TEMPERATURE_AMBIENT=21
BASE_TEMPERATURE_ROAD=27
VARIATION_AMBIENT=1
VARIATION_ROAD=2
WIND_BASE_SPEED_MIN=0
WIND_BASE_SPEED_MAX=6
WIND_BASE_DIRECTION=10
WIND_VARIATION_DIRECTION=15

[DYNAMIC_TRACK]
SESSION_START=97
RANDOMNESS=1
SESSION_TRANSFER=85
LAP_GAIN=12
`
	if err := os.WriteFile(filepath.Join(cfgDir, "server_cfg.ini"), []byte(initialServerCFG), 0o644); err != nil {
		t.Fatal(err)
	}

	initialEntryList := `[CAR_0]
MODEL=ks_ferrari_f2004
SKIN=00_default
SPECTATOR_MODE=0
DRIVERNAME=Test Driver
TEAM=Scuderia
GUID=90000008000000001
BALLAST=10
RESTRICTOR=5
FIXED_SETUP=
`
	if err := os.WriteFile(filepath.Join(cfgDir, "entry_list.ini"), []byte(initialEntryList), 0o644); err != nil {
		t.Fatal(err)
	}

	initialExtraCfg := `MinimumCspVersion: 2651
UseSteamAuth: true
EnableWeatherFx: true
NetworkBubbleDistance: 500
ValidateDlcOwnership: false
IgnoreConfigurationErrors:
  MissingTrackChecksums: true
  MissingCarChecksums: false
EnableLegacyPluginInterface: false
`
	if err := os.WriteFile(filepath.Join(cfgDir, "extra_cfg.yml"), []byte(initialExtraCfg), 0o644); err != nil {
		t.Fatal(err)
	}

	cookie := loginWith(t, env.router, "admin", env.logCap.attrs["password"])

	// GET /api/admin/config reads INI + YAML accurately.
	getRec := doReq(t, env.router, http.MethodGet, "/api/admin/config", nil, cookie, false)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET config status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	var loaded ServerFullConfig
	if err := json.Unmarshal(getRec.Body.Bytes(), &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.Server.Name != "Initial Trackday" || len(loaded.Server.Cars) != 2 || loaded.Server.Cars[1] != "ks_porsche_911_gt3_r" {
		t.Fatalf("unexpected loaded server config: %+v", loaded.Server)
	}
	if loaded.Server.LegalTyres != "M;S" {
		t.Fatalf("expected LegalTyres M;S (semicolon not truncated), got %q", loaded.Server.LegalTyres)
	}
	if !loaded.Sessions.Practice.Enabled || loaded.Sessions.Qualify.Enabled {
		t.Fatalf("unexpected sessions: %+v", loaded.Sessions)
	}
	if len(loaded.EntryList) != 1 || loaded.EntryList[0].GUID != "90000008000000001" {
		t.Fatalf("unexpected entryList: %+v", loaded.EntryList)
	}
	if loaded.ExtraCfg.MinimumCspVersion != 2651 || !loaded.ExtraCfg.EnableWeatherFx {
		t.Fatalf("unexpected extraCfg: %+v", loaded.ExtraCfg)
	}

	// Modify and PUT /api/admin/config.
	loaded.Server.Name = "Updated Monza Server"
	loaded.Server.Track = "monza"
	loaded.Server.Cars = []string{"ks_ferrari_488_gt3", "ks_lamborghini_huracan_gt3"}
	loaded.Sessions.Qualify = SessionEntryConfig{Enabled: true, Name: "Quali", Time: 15, IsOpen: 1}
	loaded.Sessions.Race = SessionEntryConfig{Enabled: true, Name: "Race", Laps: 12, IsOpen: 1, WaitTime: 60}
	loaded.Weather = append(loaded.Weather, WeatherConfig{Graphics: "4_mid_clear", BaseTemperatureAmbient: 24, BaseTemperatureRoad: 30})
	loaded.EntryList[0].Model = "ks_ferrari_488_gt3"
	loaded.EntryList = append(loaded.EntryList, EntryListItem{CarID: 1, Model: "ks_lamborghini_huracan_gt3", GUID: "90000008000000002"})
	loaded.ExtraCfg.EnableRealTime = true
	loaded.ExtraCfg.ServerDescription = "Clean Racing"

	putRec := doReq(t, env.router, http.MethodPut, "/api/admin/config", loaded, cookie, true)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT config status=%d body=%s", putRec.Code, putRec.Body.String())
	}

	// Verify server_cfg.ini forced UDP plugin settings, semicolon CARS, sections, and unknown key preservation.
	iniFile, err := ini.LoadSources(ini.LoadOptions{IgnoreInlineComment: true}, filepath.Join(cfgDir, "server_cfg.ini"))
	if err != nil {
		t.Fatal(err)
	}
	srvSec := iniFile.Section("SERVER")
	if srvSec.Key("UDP_PLUGIN_ADDRESS").String() != "127.0.0.1:12000" {
		t.Fatalf("expected UDP_PLUGIN_ADDRESS=127.0.0.1:12000, got %q", srvSec.Key("UDP_PLUGIN_ADDRESS").String())
	}
	if srvSec.Key("UDP_PLUGIN_LOCAL_PORT").String() != "11000" {
		t.Fatalf("expected UDP_PLUGIN_LOCAL_PORT=11000, got %q", srvSec.Key("UDP_PLUGIN_LOCAL_PORT").String())
	}
	if srvSec.Key("CARS").String() != "ks_ferrari_488_gt3;ks_lamborghini_huracan_gt3" {
		t.Fatalf("unexpected CARS: %q", srvSec.Key("CARS").String())
	}
	if srvSec.Key("CUSTOM_UNKNOWN_KEY").String() != "keep_me" {
		t.Fatalf("expected CUSTOM_UNKNOWN_KEY preserved, got %q", srvSec.Key("CUSTOM_UNKNOWN_KEY").String())
	}
	if _, err := iniFile.GetSection("QUALIFY"); err != nil {
		t.Fatalf("expected [QUALIFY] section: %v", err)
	}
	if _, err := iniFile.GetSection("WEATHER_1"); err != nil {
		t.Fatalf("expected [WEATHER_1] section: %v", err)
	}

	// Verify entry_list.ini.
	entryINI, err := ini.LoadSources(ini.LoadOptions{IgnoreInlineComment: true}, filepath.Join(cfgDir, "entry_list.ini"))
	if err != nil {
		t.Fatal(err)
	}
	if entryINI.Section("CAR_1").Key("MODEL").String() != "ks_lamborghini_huracan_gt3" {
		t.Fatalf("unexpected CAR_1 model: %q", entryINI.Section("CAR_1").Key("MODEL").String())
	}

	// Verify extra_cfg.yml unknown keys preserved + forced plugin keys.
	rawExtra, err := os.ReadFile(filepath.Join(cfgDir, "extra_cfg.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var parsedMap map[string]any
	if err := yaml.Unmarshal(rawExtra, &parsedMap); err != nil {
		t.Fatal(err)
	}
	if parsedMap["NetworkBubbleDistance"] != 500 {
		t.Fatalf("expected NetworkBubbleDistance=500 preserved, got %v", parsedMap["NetworkBubbleDistance"])
	}
	if parsedMap["ValidateDlcOwnership"] != false {
		t.Fatalf("expected ValidateDlcOwnership=false preserved, got %v", parsedMap["ValidateDlcOwnership"])
	}
	if parsedMap["EnableLegacyPluginInterface"] != true {
		t.Fatalf("expected EnableLegacyPluginInterface=true forced, got %v", parsedMap["EnableLegacyPluginInterface"])
	}
	if parsedMap["EnableRealTime"] != true {
		t.Fatalf("expected EnableRealTime=true, got %v", parsedMap["EnableRealTime"])
	}
	ice, ok := parsedMap["IgnoreConfigurationErrors"].(map[string]any)
	if !ok {
		t.Fatalf("expected IgnoreConfigurationErrors map, got %T", parsedMap["IgnoreConfigurationErrors"])
	}
	if ice["MissingTrackChecksums"] != true || ice["MissingCarChecksums"] != true {
		t.Fatalf("unexpected IgnoreConfigurationErrors: %+v", ice)
	}
}

func TestExtraCfgExactCasingDedupeAndBackup(t *testing.T) {
	env := setupTestEnv(t, false)
	cfgDir := filepath.Join(env.cfg.ACServerDir, "cfg")

	if err := os.WriteFile(filepath.Join(cfgDir, "server_cfg.ini"), []byte("[SERVER]\nNAME=Before\nTRACK=spa\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "entry_list.ini"), []byte("[CAR_0]\nMODEL=tatuusfa1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirtyExtra := `MinimumCSPVersion: 2651
UseSteamAuth: true
EnableUnlimitedP2P: true
NetworkBubbleDistance: 500
MinimumCspVersion: 2651
EnableUnlimitedP2p: true
`
	if err := os.WriteFile(filepath.Join(cfgDir, "extra_cfg.yml"), []byte(dirtyExtra), 0o644); err != nil {
		t.Fatal(err)
	}

	full := defaultServerFullConfig()
	full.Server.Name = "After"
	full.ExtraCfg.MinimumCspVersion = 3044
	full.ExtraCfg.EnableUnlimitedP2p = false

	if err := env.mgr.writeServerFullConfig(full); err != nil {
		t.Fatalf("writeServerFullConfig: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(cfgDir, "extra_cfg.yml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "MinimumCspVersion:") {
		t.Fatalf("unexpected wrong-cased MinimumCspVersion in output:\n%s", text)
	}
	if strings.Contains(text, "EnableUnlimitedP2p:") {
		t.Fatalf("unexpected wrong-cased EnableUnlimitedP2p in output:\n%s", text)
	}
	if strings.Count(text, "MinimumCSPVersion:") != 1 || !strings.Contains(text, "MinimumCSPVersion: 3044") {
		t.Fatalf("expected single exact MinimumCSPVersion: 3044, got:\n%s", text)
	}
	if strings.Count(text, "EnableUnlimitedP2P:") != 1 || !strings.Contains(text, "EnableUnlimitedP2P: false") {
		t.Fatalf("expected single exact EnableUnlimitedP2P: false, got:\n%s", text)
	}
	if !strings.Contains(text, "NetworkBubbleDistance: 500") {
		t.Fatalf("expected unknown key NetworkBubbleDistance preserved, got:\n%s", text)
	}

	prevDir := filepath.Join(env.cfg.ACServerDir, "cfg.achub_prev")
	for _, name := range []string{"server_cfg.ini", "entry_list.ini", "extra_cfg.yml"} {
		if _, err := os.Stat(filepath.Join(prevDir, name)); err != nil {
			t.Fatalf("expected backup file %s in cfg.achub_prev: %v", name, err)
		}
	}
}

func TestPresetsImportCRUDAndApply409(t *testing.T) {
	// Phase A (managed=false): preset auto-imported at startup, apply returns 409.
	env := setupTestEnv(t, false)
	cookie := loginWith(t, env.router, "admin", env.logCap.attrs["password"])

	listRec := doReq(t, env.router, http.MethodGet, "/api/admin/presets", nil, cookie, false)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list presets status=%d", listRec.Code)
	}
	var presets []presetSummary
	if err := json.Unmarshal(listRec.Body.Bytes(), &presets); err != nil {
		t.Fatal(err)
	}
	if len(presets) != 1 || presets[0].Name != "当前配置" {
		t.Fatalf("expected initial preset '当前配置', got %+v", presets)
	}

	// Apply in Phase A -> 409.
	applyRec := doReq(t, env.router, http.MethodPost, "/api/admin/presets/"+presets[0].ID+"/apply", nil, cookie, true)
	if applyRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on preset apply in Phase A, got %d body=%s", applyRec.Code, applyRec.Body.String())
	}

	// Create, Update, Delete preset.
	cfg := defaultServerFullConfig()
	cfg.Server.Track = "mugello"
	cfg.Server.Cars = []string{"ks_ferrari_f2004"}
	cfg.EntryList = []EntryListItem{{CarID: 0, Model: "ks_ferrari_f2004"}}
	createRec := doReq(t, env.router, http.MethodPost, "/api/admin/presets", presetUpsertRequest{
		Name:   "GT3 Mugello",
		Config: cfg,
	}, cookie, true)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create preset status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	var created presetSummary
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)

	cfg.Server.Track = "imola"
	updRec := doReq(t, env.router, http.MethodPut, "/api/admin/presets/"+created.ID, presetUpsertRequest{
		Name:   "GT3 Imola",
		Config: cfg,
	}, cookie, true)
	if updRec.Code != http.StatusOK {
		t.Fatalf("update preset status=%d body=%s", updRec.Code, updRec.Body.String())
	}

	// Phase B (managed=true): apply rewrites cfg/.
	envB := setupTestEnv(t, true)
	cookieB := loginWith(t, envB.router, "admin", envB.logCap.attrs["password"])
	createB := doReq(t, envB.router, http.MethodPost, "/api/admin/presets", presetUpsertRequest{
		Name:   "Managed Imola",
		Config: cfg,
	}, cookieB, true)
	var createdB presetSummary
	_ = json.Unmarshal(createB.Body.Bytes(), &createdB)

	applyB := doReq(t, envB.router, http.MethodPost, "/api/admin/presets/"+createdB.ID+"/apply", nil, cookieB, true)
	if applyB.Code != http.StatusOK {
		t.Fatalf("expected 200 on apply in managed mode, got %d body=%s", applyB.Code, applyB.Body.String())
	}
	iniFile, err := ini.LoadSources(ini.LoadOptions{IgnoreInlineComment: true}, filepath.Join(envB.cfg.ACServerDir, "cfg", "server_cfg.ini"))
	if err != nil {
		t.Fatal(err)
	}
	if iniFile.Section("SERVER").Key("TRACK").String() != "imola" {
		t.Fatalf("expected TRACK=imola after apply, got %q", iniFile.Section("SERVER").Key("TRACK").String())
	}

	delRec := doReq(t, env.router, http.MethodDelete, "/api/admin/presets/"+created.ID, nil, cookie, true)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete preset status=%d", delRec.Code)
	}
}

func TestContentScanChunkUploadZipSlipAndDelete(t *testing.T) {
	env := setupTestEnv(t, false)
	cookie := loginWith(t, env.router, "admin", env.logCap.attrs["password"])

	// Empty content directory returns empty slices.
	emptyRec := doReq(t, env.router, http.MethodGet, "/api/admin/content", nil, cookie, false)
	if emptyRec.Code != http.StatusOK {
		t.Fatalf("GET content on missing dir status=%d", emptyRec.Code)
	}
	var emptyContent contentResponse
	_ = json.Unmarshal(emptyRec.Body.Bytes(), &emptyContent)
	if len(emptyContent.Cars) != 0 || len(emptyContent.Tracks) != 0 {
		t.Fatalf("expected empty content, got %+v", emptyContent)
	}

	// Build a valid car zip archive and upload it in 2 raw chunks.
	carZip := buildTestZip(t, map[string]string{
		"ks_ferrari_f2004/ui/ui_car.json": `{"name":"Ferrari F2004","brand":"Ferrari"}`,
		"ks_ferrari_f2004/data.acd":       "dummy-acd",
		"ks_ferrari_f2004/skins/red/livery.png": "png",
	})
	initRec := doReq(t, env.router, http.MethodPost, "/api/admin/content/upload/init", map[string]any{
		"filename": "ferrari.zip",
		"size":     len(carZip),
		"kind":     "auto",
	}, cookie, true)
	if initRec.Code != http.StatusOK {
		t.Fatalf("upload init status=%d body=%s", initRec.Code, initRec.Body.String())
	}
	var initResp struct {
		UploadID  string `json:"uploadId"`
		ChunkSize int    `json:"chunkSize"`
	}
	_ = json.Unmarshal(initRec.Body.Bytes(), &initResp)
	if initResp.ChunkSize != maxChunkSize {
		t.Fatalf("expected 32MB chunkSize, got %d", initResp.ChunkSize)
	}

	mid := len(carZip) / 2
	for idx, part := range [][]byte{carZip[:mid], carZip[mid:]} {
		req := httptest.NewRequest(http.MethodPost, "/api/admin/content/upload/chunk?uploadId="+initResp.UploadID+"&index="+string(rune('0'+idx)), bytes.NewReader(part))
		req.AddCookie(cookie)
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("chunk %d failed: status=%d body=%s", idx, rec.Code, rec.Body.String())
		}
	}

	compRec := doReq(t, env.router, http.MethodPost, "/api/admin/content/upload/complete", map[string]string{
		"uploadId": initResp.UploadID,
	}, cookie, true)
	if compRec.Code != http.StatusOK {
		t.Fatalf("upload complete status=%d body=%s", compRec.Code, compRec.Body.String())
	}

	// Also upload a multi-layout track zip using multipart chunk.
	trackZip := buildTestZip(t, map[string]string{
		"monza/models_gp.ini":       "[MODEL_0]\nFILE=monza.kn5\n",
		"monza/gp/data/surfaces.ini": "[SURFACE_0]\nKEY=ASPHALT\n",
		"monza/gp/ui/ui_track.json": `{"name":"Monza GP","length":"5793 m"}`,
		"monza/gp/map.png":          "png",
	})
	initTrack := doReq(t, env.router, http.MethodPost, "/api/admin/content/upload/init", map[string]any{
		"filename": "monza.zip",
		"size":     len(trackZip),
		"kind":     "auto",
	}, cookie, true)
	var trackInit struct {
		UploadID string `json:"uploadId"`
	}
	_ = json.Unmarshal(initTrack.Body.Bytes(), &trackInit)

	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	fw, _ := mw.CreateFormFile("chunk", "chunk_0")
	_, _ = fw.Write(trackZip)
	_ = mw.Close()
	mpReq := httptest.NewRequest(http.MethodPost, "/api/admin/content/upload/chunk?uploadId="+trackInit.UploadID+"&index=0", &mpBuf)
	mpReq.Header.Set("Content-Type", mw.FormDataContentType())
	mpReq.Header.Set("X-Requested-With", "XMLHttpRequest")
	mpReq.AddCookie(cookie)
	mpRec := httptest.NewRecorder()
	env.router.ServeHTTP(mpRec, mpReq)
	if mpRec.Code != http.StatusOK {
		t.Fatalf("multipart chunk failed: status=%d body=%s", mpRec.Code, mpRec.Body.String())
	}

	compTrack := doReq(t, env.router, http.MethodPost, "/api/admin/content/upload/complete", map[string]string{
		"uploadId": trackInit.UploadID,
	}, cookie, true)
	if compTrack.Code != http.StatusOK {
		t.Fatalf("track complete failed: status=%d body=%s", compTrack.Code, compTrack.Body.String())
	}

	// Scan content.
	scanRec := doReq(t, env.router, http.MethodGet, "/api/admin/content", nil, cookie, false)
	if scanRec.Code != http.StatusOK {
		t.Fatalf("GET content status=%d", scanRec.Code)
	}
	var scanned contentResponse
	_ = json.Unmarshal(scanRec.Body.Bytes(), &scanned)
	if len(scanned.Cars) != 1 || scanned.Cars[0].Model != "ks_ferrari_f2004" || len(scanned.Cars[0].Skins) != 1 || !scanned.Cars[0].HasDataAcd {
		t.Fatalf("unexpected scanned cars: %+v", scanned.Cars)
	}
	if len(scanned.Tracks) != 1 || scanned.Tracks[0].ID != "monza|gp" || scanned.Tracks[0].LengthM != 5793 || !scanned.Tracks[0].HasMap || !scanned.Tracks[0].Ready {
		t.Fatalf("unexpected scanned tracks: %+v", scanned.Tracks)
	}

	// Zip-slip attack must be rejected!
	evilZip := buildTestZip(t, map[string]string{
		"../../escaped.txt":        "pwned",
		"evil_car/ui/ui_car.json": `{"name":"Evil"}`,
	})
	evilInit := doReq(t, env.router, http.MethodPost, "/api/admin/content/upload/init", map[string]any{
		"filename": "evil.zip",
		"size":     len(evilZip),
		"kind":     "car",
	}, cookie, true)
	var evilInitResp struct {
		UploadID string `json:"uploadId"`
	}
	_ = json.Unmarshal(evilInit.Body.Bytes(), &evilInitResp)
	evilChunkReq := httptest.NewRequest(http.MethodPost, "/api/admin/content/upload/chunk?uploadId="+evilInitResp.UploadID+"&index=0", bytes.NewReader(evilZip))
	evilChunkReq.AddCookie(cookie)
	evilChunkReq.Header.Set("X-Requested-With", "XMLHttpRequest")
	evilChunkRec := httptest.NewRecorder()
	env.router.ServeHTTP(evilChunkRec, evilChunkReq)

	evilComp := doReq(t, env.router, http.MethodPost, "/api/admin/content/upload/complete", map[string]string{
		"uploadId": evilInitResp.UploadID,
	}, cookie, true)
	if evilComp.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on zip-slip archive, got %d body=%s", evilComp.Code, evilComp.Body.String())
	}
	if _, err := os.Stat(filepath.Join(env.tmpDir, "escaped.txt")); !os.IsNotExist(err) {
		t.Fatalf("zip-slip wrote escaped file!")
	}

	// Delete content & reject traversal.
	delBad := doReq(t, env.router, http.MethodDelete, "/api/admin/content/car/..%2F..", nil, cookie, true)
	if delBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on traversal delete, got %d", delBad.Code)
	}
	delCar := doReq(t, env.router, http.MethodDelete, "/api/admin/content/car/ks_ferrari_f2004", nil, cookie, true)
	if delCar.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete car, got %d", delCar.Code)
	}
}

func TestTrackAndCarScanReadiness(t *testing.T) {
	env := setupTestEnv(t, false)
	cookie := loginWith(t, env.router, "admin", env.logCap.attrs["password"])

	tracksDir := filepath.Join(env.cfg.ACServerDir, "content", "tracks")
	carsDir := filepath.Join(env.cfg.ACServerDir, "content", "cars")

	// ks_silverstone: gp & national layouts via models_<layout>.ini + <layout>/data/surfaces.ini
	for _, layout := range []string{"gp", "national"} {
		if err := os.MkdirAll(filepath.Join(tracksDir, "ks_silverstone", layout, "data"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tracksDir, "ks_silverstone", "models_"+layout+".ini"), []byte("[MODEL_0]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tracksDir, "ks_silverstone", layout, "data", "surfaces.ini"), []byte("[SURFACE_0]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Non-layout directory that has a data/ folder inside (should NOT be treated as layout if in exclusion list; also create 'ui' & 'skins')
	for _, excluded := range []string{"ui", "skins", "extension", "textures"} {
		_ = os.MkdirAll(filepath.Join(tracksDir, "ks_silverstone", excluded, "data"), 0o755)
	}

	// spa: single default layout via models.ini + data/surfaces.ini
	if err := os.MkdirAll(filepath.Join(tracksDir, "spa", "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tracksDir, "spa", "models.ini"), []byte("[MODEL_0]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tracksDir, "spa", "data", "surfaces.ini"), []byte("[SURFACE_0]\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// ks_brands_hatch: empty track folder -> ready=false
	if err := os.MkdirAll(filepath.Join(tracksDir, "ks_brands_hatch"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Cars: one with data.acd, one without data.acd
	if err := os.MkdirAll(filepath.Join(carsDir, "car_with_acd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(carsDir, "car_with_acd", "data.acd"), []byte("acd"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(carsDir, "car_without_acd"), 0o755); err != nil {
		t.Fatal(err)
	}

	rec := doReq(t, env.router, http.MethodGet, "/api/admin/content", nil, cookie, false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/admin/content status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp contentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}

	trackByID := make(map[string]contentTrack)
	for _, tr := range resp.Tracks {
		trackByID[tr.ID] = tr
	}
	if len(trackByID) != 4 {
		t.Fatalf("expected 4 track items, got %d: %+v", len(resp.Tracks), resp.Tracks)
	}
	for _, id := range []string{"ks_silverstone|gp", "ks_silverstone|national", "spa"} {
		tr, ok := trackByID[id]
		if !ok || !tr.Ready {
			t.Fatalf("expected track %s with ready=true, got %+v (ok=%v)", id, tr, ok)
		}
	}
	bh, ok := trackByID["ks_brands_hatch"]
	if !ok || bh.Ready || bh.Layout != "" {
		t.Fatalf("expected ks_brands_hatch layout='' ready=false, got %+v (ok=%v)", bh, ok)
	}

	carByModel := make(map[string]contentCar)
	for _, c := range resp.Cars {
		carByModel[c.Model] = c
	}
	if !carByModel["car_with_acd"].HasDataAcd {
		t.Fatalf("expected car_with_acd HasDataAcd=true")
	}
	if carByModel["car_without_acd"].HasDataAcd {
		t.Fatalf("expected car_without_acd HasDataAcd=false")
	}
}

func TestValidateServerFullConfigAndNoWriteOnError(t *testing.T) {
	env := setupTestEnv(t, false)
	cookie := loginWith(t, env.router, "admin", env.logCap.attrs["password"])

	tracksDir := filepath.Join(env.cfg.ACServerDir, "content", "tracks")
	carsDir := filepath.Join(env.cfg.ACServerDir, "content", "cars")
	if err := os.MkdirAll(filepath.Join(tracksDir, "spa", "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tracksDir, "spa", "data", "surfaces.ini"), []byte("[SURFACE_0]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tracksDir, "ks_brands_hatch"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(carsDir, "ks_ferrari_f2004"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Seed an initial server_cfg.ini so we can verify rejected PUTs never touch it.
	cfgPath := filepath.Join(env.cfg.ACServerDir, "cfg", "server_cfg.ini")
	seedContent := []byte("[SERVER]\nNAME=Seeded\nTRACK=spa\n")
	if err := os.WriteFile(cfgPath, seedContent, 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-10 * time.Minute)
	_ = os.Chtimes(cfgPath, oldTime, oldTime)
	statBefore, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	assertUnchanged := func(t *testing.T) {
		t.Helper()
		statAfter, err := os.Stat(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if !statAfter.ModTime().Equal(statBefore.ModTime()) {
			t.Fatalf("expected cfg file modtime unchanged on validation error")
		}
		gotBytes, _ := os.ReadFile(cfgPath)
		if !bytes.Equal(gotBytes, seedContent) {
			t.Fatalf("expected cfg file content unchanged on validation error")
		}
	}

	// 1. EntryList model not in Server.Cars -> 400 and no file write.
	badEntry := defaultServerFullConfig()
	badEntry.Server.Track = "spa"
	badEntry.Server.Cars = []string{"ks_ferrari_f2004"}
	badEntry.EntryList = []EntryListItem{{CarID: 0, Model: "other_car"}}
	rec1 := doReq(t, env.router, http.MethodPut, "/api/admin/config", badEntry, cookie, true)
	if rec1.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when entryList model not in cars, got %d body=%s", rec1.Code, rec1.Body.String())
	}
	assertUnchanged(t)

	// 2. Track with ready=false -> 400 and no file write.
	badTrack := defaultServerFullConfig()
	badTrack.Server.Track = "ks_brands_hatch"
	badTrack.Server.Cars = []string{"ks_ferrari_f2004"}
	badTrack.EntryList = []EntryListItem{{CarID: 0, Model: "ks_ferrari_f2004"}}
	rec2 := doReq(t, env.router, http.MethodPut, "/api/admin/config", badTrack, cookie, true)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when track ready=false, got %d body=%s", rec2.Code, rec2.Body.String())
	}
	assertUnchanged(t)

	// 3. Nonexistent car directory -> 400 and no file write.
	badCar := defaultServerFullConfig()
	badCar.Server.Track = "spa"
	badCar.Server.Cars = []string{"missing_car"}
	badCar.EntryList = []EntryListItem{{CarID: 0, Model: "missing_car"}}
	rec3 := doReq(t, env.router, http.MethodPut, "/api/admin/config", badCar, cookie, true)
	if rec3.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when car missing from content/cars, got %d body=%s", rec3.Code, rec3.Body.String())
	}
	assertUnchanged(t)

	// 4. maxClients=18 with len(entryList)=5 (valid track & cars) -> 200 OK.
	validCfg := defaultServerFullConfig()
	validCfg.Server.Track = "spa"
	validCfg.Server.MaxClients = 18
	validCfg.Server.Cars = []string{"ks_ferrari_f2004"}
	validCfg.EntryList = make([]EntryListItem, 5)
	for i := range validCfg.EntryList {
		validCfg.EntryList[i] = EntryListItem{CarID: i, Model: "ks_ferrari_f2004"}
	}
	rec4 := doReq(t, env.router, http.MethodPut, "/api/admin/config", validCfg, cookie, true)
	if rec4.Code != http.StatusOK {
		t.Fatalf("expected 200 with maxClients=18 and 5 entryList items, got %d body=%s", rec4.Code, rec4.Body.String())
	}
}

func TestControlsNotifiersLapsSettingsAndServer409(t *testing.T) {
	env := setupTestEnv(t, false)
	cookie := loginWith(t, env.router, "admin", env.logCap.attrs["password"])

	// Server controls return 409 when managed=false.
	for _, ep := range []string{"/api/admin/server/start", "/api/admin/server/stop", "/api/admin/server/restart"} {
		rec := doReq(t, env.router, http.MethodPost, ep, nil, cookie, true)
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409 on %s in Phase A, got %d", ep, rec.Code)
		}
	}

	// Real-time plugin controls work in Phase A.
	if rec := doReq(t, env.router, http.MethodPost, "/api/admin/session/next", nil, cookie, true); rec.Code != http.StatusOK {
		t.Fatalf("session/next failed: %d", rec.Code)
	}
	if rec := doReq(t, env.router, http.MethodPost, "/api/admin/session/restart", nil, cookie, true); rec.Code != http.StatusOK {
		t.Fatalf("session/restart failed: %d", rec.Code)
	}
	if rec := doReq(t, env.router, http.MethodPost, "/api/admin/chat", map[string]any{"carId": nil, "message": "hello all"}, cookie, true); rec.Code != http.StatusOK {
		t.Fatalf("broadcast chat failed: %d", rec.Code)
	}
	if rec := doReq(t, env.router, http.MethodPost, "/api/admin/chat", map[string]any{"carId": 2, "message": "box now"}, cookie, true); rec.Code != http.StatusOK {
		t.Fatalf("direct chat failed: %d", rec.Code)
	}
	if rec := doReq(t, env.router, http.MethodPost, "/api/admin/kick", map[string]any{"carId": 3}, cookie, true); rec.Code != http.StatusOK {
		t.Fatalf("kick failed: %d", rec.Code)
	}
	if len(env.sender.events) != 5 || env.sender.kickedID != 3 || env.sender.chatCar != 2 {
		t.Fatalf("unexpected sender state: %+v", env.sender)
	}

	// Notifiers CRUD + test.
	createNotif := doReq(t, env.router, http.MethodPost, "/api/admin/notifiers", notifierItem{
		Kind:    "discord",
		URL:     "https://example.com/webhook",
		Events:  []string{"pb", "record"},
		Enabled: true,
	}, cookie, true)
	if createNotif.Code != http.StatusCreated {
		t.Fatalf("create notifier status=%d body=%s", createNotif.Code, createNotif.Body.String())
	}
	var created notifierItem
	_ = json.Unmarshal(createNotif.Body.Bytes(), &created)

	testRec := doReq(t, env.router, http.MethodPost, "/api/admin/notifiers/"+created.ID+"/test", nil, cookie, true)
	if testRec.Code != http.StatusOK || env.notifier.lastURL != "https://example.com/webhook" {
		t.Fatalf("test notifier failed: status=%d lastURL=%q", testRec.Code, env.notifier.lastURL)
	}

	// Lap invalidation.
	res, err := env.db.Exec(
		`INSERT INTO laps (session_id, driver_guid, car_model, track_id, lap_ms, recorded_at) VALUES (?, ?, ?, ?, ?, ?)`,
		"sess1", "90000008000000001", "ks_ferrari_f2004", "spa", 120000, time.Now().Unix(),
	)
	if err != nil {
		t.Fatal(err)
	}
	lapID, _ := res.LastInsertId()
	invRec := doReq(t, env.router, http.MethodPost, "/api/admin/laps/"+strconvFormat(lapID)+"/invalidate", map[string]bool{"invalidated": true}, cookie, true)
	if invRec.Code != http.StatusOK {
		t.Fatalf("invalidate lap failed: %d body=%s", invRec.Code, invRec.Body.String())
	}
	var invFlag int
	_ = env.db.QueryRow(`SELECT invalidated_by_admin FROM laps WHERE id = ?`, lapID).Scan(&invFlag)
	if invFlag != 1 {
		t.Fatalf("expected invalidated_by_admin=1, got %d", invFlag)
	}

	// Settings GET/PUT.
	putSet := doReq(t, env.router, http.MethodPut, "/api/admin/settings", map[string]any{
		"sectors:spa": []float64{0.33, 0.67},
	}, cookie, true)
	if putSet.Code != http.StatusOK {
		t.Fatalf("put settings failed: %d body=%s", putSet.Code, putSet.Body.String())
	}
	getSet := doReq(t, env.router, http.MethodGet, "/api/admin/settings", nil, cookie, false)
	if !strings.Contains(getSet.Body.String(), "sectors:spa") {
		t.Fatalf("expected sectors:spa in settings, got %s", getSet.Body.String())
	}
}

func TestManagedProcessAndLogsWS(t *testing.T) {
	env := setupTestEnv(t, true)
	env.mgr.proc.appendLog("boot line 1")

	cookie := loginWith(t, env.router, "admin", env.logCap.attrs["password"])

	srv := httptest.NewServer(env.router)
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/admin/logs"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Unauthenticated WS handshake returns 401.
	_, resp, err := websocket.Dial(ctx, wsURL, nil)
	if err == nil || (resp != nil && resp.StatusCode != http.StatusUnauthorized) {
		t.Fatalf("expected 401 on unauthenticated WS, err=%v resp=%v", err, resp)
	}

	// Authenticated WS receives buffered line + live line.
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Cookie": {cookie.Name + "=" + cookie.Value}},
	})
	if err != nil {
		t.Fatalf("ws dial failed: %v", err)
	}
	defer conn.CloseNow()

	var msg map[string]string
	if err := wsjson.Read(ctx, conn, &msg); err != nil {
		t.Fatalf("ws read initial failed: %v", err)
	}
	if msg["line"] != "boot line 1" {
		t.Fatalf("expected 'boot line 1', got %v", msg)
	}

	env.mgr.proc.appendLog("live line 2")
	if err := wsjson.Read(ctx, conn, &msg); err != nil {
		t.Fatalf("ws read live failed: %v", err)
	}
	if msg["line"] != "live line 2" {
		t.Fatalf("expected 'live line 2', got %v", msg)
	}
}

func TestManagedProcessLifecycleAndRingBuffer(t *testing.T) {
	// Test ring buffer capacity cap (500 lines).
	pm := newProcessManager(&config.Config{}, slog.Default())
	for i := 0; i < 550; i++ {
		pm.appendLog("line-" + strconv.Itoa(i))
	}
	snap, _, unsub := pm.subscribeLogs()
	unsub()
	if len(snap) != logRingCapacity {
		t.Fatalf("expected %d buffered lines, got %d", logRingCapacity, len(snap))
	}
	if snap[0] != "line-50" || snap[len(snap)-1] != "line-549" {
		t.Fatalf("unexpected ring buffer bounds: first=%q last=%q", snap[0], snap[len(snap)-1])
	}

	// Build a tiny helper binary in t.TempDir() to test real subprocess supervision.
	env := setupTestEnv(t, true)
	helperSrc := filepath.Join(env.tmpDir, "fake_ac.go")
	helperCode := `package main
import (
	"fmt"
	"os"
	"time"
)
func main() {
	fmt.Println("fake-stdout-ready")
	fmt.Fprintln(os.Stderr, "fake-stderr-ready")
	time.Sleep(10 * time.Second)
}
`
	if err := os.WriteFile(helperSrc, []byte(helperCode), 0o644); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(env.cfg.ACServerDir, "AssettoServer")
	if runtime.GOOS == "windows" {
		binPath += ".exe"
	}
	buildCmd := exec.Command("go", "build", "-o", binPath, helperSrc)
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to build helper binary: %v\n%s", err, string(out))
	}
	env.cfg.Server.Binary = binPath

	cookie := loginWith(t, env.router, "admin", env.logCap.attrs["password"])
	startRec := doReq(t, env.router, http.MethodPost, "/api/admin/server/start", nil, cookie, true)
	if startRec.Code != http.StatusOK {
		t.Fatalf("server start failed: %d body=%s", startRec.Code, startRec.Body.String())
	}

	deadline := time.Now().Add(3 * time.Second)
	var status serverStatusResponse
	var hasStdout, hasStderr bool
	for time.Now().Before(deadline) {
		stRec := doReq(t, env.router, http.MethodGet, "/api/admin/server/status", nil, cookie, false)
		_ = json.Unmarshal(stRec.Body.Bytes(), &status)
		lines, _, u := env.mgr.proc.subscribeLogs()
		u()
		for _, l := range lines {
			if l == "fake-stdout-ready" {
				hasStdout = true
			}
			if l == "fake-stderr-ready" {
				hasStderr = true
			}
		}
		if status.Running && status.PID > 0 && hasStdout && hasStderr {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !status.Running || status.PID <= 0 || !hasStdout || !hasStderr {
		t.Fatalf("expected running process with captured logs, got status=%+v stdout=%v stderr=%v", status, hasStdout, hasStderr)
	}

	stopRec := doReq(t, env.router, http.MethodPost, "/api/admin/server/stop", nil, cookie, true)
	if stopRec.Code != http.StatusOK {
		t.Fatalf("server stop failed: %d body=%s", stopRec.Code, stopRec.Body.String())
	}
	stRec := doReq(t, env.router, http.MethodGet, "/api/admin/server/status", nil, cookie, false)
	_ = json.Unmarshal(stRec.Body.Bytes(), &status)
	if status.Running {
		t.Fatalf("expected Running=false after stop, got %+v", status)
	}
}

func TestScanCarsMetadataAndPreviewFlags(t *testing.T) {
	carsDir := t.TempDir()

	// Car A: ui_car.json + ui/preview.jpg + ui/badge.png + data.acd
	carA := filepath.Join(carsDir, "tatuusfa1")
	if err := os.MkdirAll(filepath.Join(carA, "ui"), 0o755); err != nil {
		t.Fatal(err)
	}
	uiJSON := `{
		"name": "Tatuus FA01",
		"brand": "Tatuus",
		"class": "race",
		"specs": {
			"bhp": "198bhp",
			"torque": "230Nm",
			"weight": "455kg",
			"topspeed": "230+km/h",
			"acceleration": "--s 0-100",
			"pwratio": "2.30kg/hp"
		}
	}`
	if err := os.WriteFile(filepath.Join(carA, "ui", "ui_car.json"), []byte(uiJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(carA, "ui", "preview.jpg"), []byte{0xff, 0xd8}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(carA, "ui", "badge.png"), []byte{0x89, 0x50}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(carA, "data.acd"), []byte("acd"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Car B: skin preview fallback only, no badge, no ui_car.json
	carB := filepath.Join(carsDir, "abarth500")
	if err := os.MkdirAll(filepath.Join(carB, "skins", "00_red"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(carB, "skins", "00_red", "preview.jpg"), []byte{0xff, 0xd8}, 0o644); err != nil {
		t.Fatal(err)
	}

	// Car C: no preview, no badge
	carC := filepath.Join(carsDir, "empty_car")
	if err := os.MkdirAll(carC, 0o755); err != nil {
		t.Fatal(err)
	}

	cars := scanCars(carsDir)
	byModel := make(map[string]contentCar, len(cars))
	for _, c := range cars {
		byModel[c.Model] = c
	}

	a := byModel["tatuusfa1"]
	if a.Name != "Tatuus FA01" || a.Brand != "Tatuus" || a.Class != "race" || !a.HasPreview || !a.HasBadge || !a.HasDataAcd {
		t.Fatalf("unexpected carA: %+v", a)
	}
	if a.Specs == nil || a.Specs.BHP != "198bhp" || a.Specs.TopSpeed != "230+km/h" || a.Specs.Weight != "455kg" {
		t.Fatalf("unexpected carA specs: %+v", a.Specs)
	}

	b := byModel["abarth500"]
	if !b.HasPreview || b.HasBadge || b.Specs != nil {
		t.Fatalf("unexpected carB: %+v", b)
	}

	c := byModel["empty_car"]
	if c.HasPreview || c.HasBadge || c.HasDataAcd {
		t.Fatalf("unexpected carC: %+v", c)
	}

	// Car D: numeric & malformed optional specs must not erase name/brand
	carD := filepath.Join(carsDir, "mod_numeric_car")
	if err := os.MkdirAll(filepath.Join(carD, "ui"), 0o755); err != nil {
		t.Fatal(err)
	}
	modJSON := `{
		"name": "Mod GT",
		"brand": "Custom",
		"class": "race",
		"specs": {
			"bhp": 620,
			"weight": 1150,
			"topspeed": ["bad"],
			"torque": "600Nm"
		}
	}`
	if err := os.WriteFile(filepath.Join(carD, "ui", "ui_car.json"), []byte(modJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	cars2 := scanCars(carsDir)
	var d contentCar
	for _, item := range cars2 {
		if item.Model == "mod_numeric_car" {
			d = item
			break
		}
	}
	if d.Name != "Mod GT" || d.Brand != "Custom" || d.Specs == nil || d.Specs.BHP != "620" || d.Specs.Weight != "1150" || d.Specs.Torque != "600Nm" || d.Specs.TopSpeed != "" {
		t.Fatalf("expected resilient decode for numeric/malformed specs, got %+v", d)
	}
}

func TestHardeningSecureCookieAdminLapsAndTrackAssets(t *testing.T) {
	env := setupTestEnv(t, false)
	initPass := env.logCap.attrs["password"]

	// 1. Login over X-Forwarded-Proto: https sets Secure=true cookie
	body, _ := json.Marshal(map[string]string{"username": "admin", "password": initPass})
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 login over xfp https, got %d", rec.Code)
	}
	var httpsCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName {
			httpsCookie = c
			break
		}
	}
	if httpsCookie == nil || !httpsCookie.Secure || !httpsCookie.HttpOnly {
		t.Fatalf("expected Secure+HttpOnly cookie under X-Forwarded-Proto: https, got %+v", httpsCookie)
	}

	// 2. GET /api/admin/laps returns invalidated lap even when same driver has a valid lap on same track+car
	_, err := env.db.Exec(`INSERT INTO sessions (id, track_id, type, name, started_at) VALUES ('sess-test-1', 'spa', 1, 'Practice', 1000)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = env.db.Exec(`INSERT INTO drivers (guid, name, first_seen, last_seen) VALUES ('90000008000000099', 'Tester', 1000, 2000)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = env.db.Exec(`INSERT INTO laps (session_id, driver_guid, car_model, track_id, lap_ms, cuts, valid, grip, max_speed_kmh, recorded_at, source, invalidated_by_admin) VALUES
		('sess-test-1', '90000008000000099', 'tatuusfa1', 'spa', 120000, 0, 1, 0.99, 240, 1500, 'live', 0),
		('sess-test-1', '90000008000000099', 'tatuusfa1', 'spa', 118000, 0, 1, 0.99, 242, 1600, 'live', 1)`)
	if err != nil {
		t.Fatal(err)
	}

	lapsRec := doReq(t, env.router, http.MethodGet, "/api/admin/laps?onlyInvalidated=1", nil, httpsCookie, false)
	if lapsRec.Code != http.StatusOK {
		t.Fatalf("GET /api/admin/laps status=%d body=%s", lapsRec.Code, lapsRec.Body.String())
	}
	var modLaps []adminModerationLap
	if err := json.Unmarshal(lapsRec.Body.Bytes(), &modLaps); err != nil {
		t.Fatal(err)
	}
	if len(modLaps) != 1 || !modLaps[0].InvalidatedByAdmin || modLaps[0].LapMs != 118000 {
		t.Fatalf("expected invalidated lap to be returned directly, got %+v", modLaps)
	}

	// 3. scanTracks populates country, city, pitboxes, run, hasPreview, hasOutline
	tracksDir := t.TempDir()
	tr := filepath.Join(tracksDir, "ks_silverstone")
	if err := os.MkdirAll(filepath.Join(tr, "national", "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tr, "ui", "national"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tr, "national", "data", "surfaces.ini"), []byte("[SURFACE_0]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	uiTrack := `{"name":"Silverstone - National","country":"Great Britain","city":"Silverstone","length":"2638","pitboxes":"24","run":"clockwise"}`
	if err := os.WriteFile(filepath.Join(tr, "ui", "national", "ui_track.json"), []byte(uiTrack), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tr, "ui", "national", "preview.jpg"), []byte{0xff, 0xd8}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tr, "ui", "national", "outline.png"), []byte{0x89, 0x50}, 0o644); err != nil {
		t.Fatal(err)
	}
	scanned := scanTracks(tracksDir)
	if len(scanned) != 1 {
		t.Fatalf("expected 1 track layout, got %+v", scanned)
	}
	st0 := scanned[0]
	if st0.Name != "Silverstone - National" || st0.Country != "Great Britain" || st0.Pitboxes != 24 || st0.LengthM != 2638 || st0.Run != "clockwise" || !st0.HasPreview || !st0.HasOutline {
		t.Fatalf("unexpected scanned track metadata: %+v", st0)
	}

	// 4. Upload completion rejects with 409 while a chunk writer is active
	initRec := doReq(t, env.router, http.MethodPost, "/api/admin/content/upload/init", map[string]any{
		"filename": "test.zip",
		"size":     10,
		"kind":     "car",
	}, httpsCookie, true)
	if initRec.Code != http.StatusOK {
		t.Fatalf("upload init failed: %d", initRec.Code)
	}
	var initResp struct {
		UploadID string `json:"uploadId"`
	}
	_ = json.Unmarshal(initRec.Body.Bytes(), &initResp)
	env.mgr.uploads.mu.Lock()
	sess := env.mgr.uploads.uploads[initResp.UploadID]
	sess.mu.Lock()
	sess.activeWriters = 1
	sess.mu.Unlock()
	env.mgr.uploads.mu.Unlock()

	compRec := doReq(t, env.router, http.MethodPost, "/api/admin/content/upload/complete", map[string]string{
		"uploadId": initResp.UploadID,
	}, httpsCookie, true)
	if compRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when activeWriters > 0, got %d body=%s", compRec.Code, compRec.Body.String())
	}
	env.mgr.uploads.mu.Lock()
	_, stillPresent := env.mgr.uploads.uploads[initResp.UploadID]
	if stillPresent {
		sess.mu.Lock()
		sess.activeWriters = 0
		sess.mu.Unlock()
	}
	env.mgr.uploads.mu.Unlock()
	if !stillPresent {
		t.Fatalf("expected upload session to remain intact after 409 conflict")
	}
}

func buildTestZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func strconvFormat(v int64) string {
	return string(bytes.TrimSpace([]byte(func() string {
		b, _ := json.Marshal(v)
		return string(b)
	}())))
}
