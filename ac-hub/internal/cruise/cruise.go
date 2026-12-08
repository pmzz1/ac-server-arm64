package cruise

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gopkg.in/ini.v1"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/config"
)

const (
	defaultPollInterval = 5 * time.Second
	maxInfoBodyBytes    = 64 * 1024
)

type acServerInfoPayload struct {
	Clients    *int            `json:"clients"`
	MaxClients *int            `json:"maxclients"`
	Track      string          `json:"track"`
	Name       string          `json:"name"`
	Cars       json.RawMessage `json:"cars"`
}

type uiCarMeta struct {
	Name  string `json:"name"`
	Brand string `json:"brand"`
}

type entryRuntime struct {
	cfg              config.CruiseEntryConfig
	online           bool
	connectedDrivers int
	maxClients       int
	resolvedCars     []config.CruiseCar
	lastOK           time.Time
}

// Service monitors one or more parallel 24/7 cruise/touge AssettoServer instances (e.g. Shutoko, Akina)
// via their /INFO endpoints and silently runs the idle JDM physics autopilot only when authoritative
// /INFO polls from BOTH every enabled parallel server AND the main race server are fresh and report 0 connected drivers.
type Service struct {
	cfg           config.CruiseConfig
	acServerDir   string
	mainDriversFn func() int // fast-path immediate brake from live UDP hub if a player connects between polls
	logger        *slog.Logger
	httpClient    *http.Client
	pollInterval  time.Duration
	autopilot     *Autopilot

	mu                        sync.RWMutex
	entries                   []entryRuntime
	invalidAutopilotEndpoints bool

	mainInfoOK  bool
	mainClients int
	lastMainOK  time.Time

	autopilotActive bool
	autopilotAvgKmh float64
}

func (s *Service) resolveMainInfoURL() string {
	if u := strings.TrimSpace(s.cfg.MainInfoURL); u != "" {
		return u
	}
	if s.acServerDir == "" {
		return ""
	}
	iniPath := filepath.Join(s.acServerDir, "cfg", "server_cfg.ini")
	f, err := ini.LoadSources(ini.LoadOptions{IgnoreInlineComment: true}, iniPath)
	if err != nil {
		return ""
	}
	p, err := f.Section("SERVER").Key("HTTP_PORT").Int()
	if err != nil || p <= 0 || p > 65535 {
		return ""
	}
	return fmt.Sprintf("http://127.0.0.1:%d/INFO", p)
}

func NewService(cfg *config.Config, mainDriversFn func() int, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	var cruiseCfg config.CruiseConfig
	var acServerDir string
	var effective []config.CruiseEntryConfig
	if cfg != nil {
		cruiseCfg = cfg.Cruise
		acServerDir = cfg.ACServerDir
		effective = cfg.EffectiveCruises()
	}
	s := &Service{
		cfg:           cruiseCfg,
		acServerDir:   acServerDir,
		mainDriversFn: mainDriversFn,
		logger:        logger,
		httpClient: &http.Client{
			Timeout: 2 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		pollInterval: defaultPollInterval,
		entries:      make([]entryRuntime, 0, len(effective)),
	}
	for _, item := range effective {
		rt := entryRuntime{
			cfg:        item,
			maxClients: item.MaxPlayers,
		}
		if len(item.Cars) > 0 {
			rt.resolvedCars = s.buildResolvedCars(item.Cars)
		}
		s.entries = append(s.entries, rt)
	}

	if len(s.entries) > 0 && cruiseCfg.Autopilot.Enabled {
		sched, ok := NormalizeSchedule(cruiseCfg.Autopilot.Schedule)
		if !ok {
			logger.Warn("unknown cruise autopilot schedule; defaulting to tidal", "schedule", cruiseCfg.Autopilot.Schedule)
		}
		var spline []SplinePoint
		var totalLen float64
		if strings.TrimSpace(cruiseCfg.Autopilot.SplinePath) != "" {
			pts, length, err := LoadFastLaneSpline(cruiseCfg.Autopilot.SplinePath, defaultMaxSplinePts)
			if err != nil {
				logger.Warn("cruise autopilot failed to load fast_lane spline; using synthetic fallback", "path", cruiseCfg.Autopilot.SplinePath, "err", err)
			} else {
				spline = pts
				totalLen = length
				logger.Info("cruise autopilot loaded spline", "path", cruiseCfg.Autopilot.SplinePath, "points", len(pts), "lengthM", int(length), "schedule", sched)
			}
		}
		s.autopilot = NewAutopilot(spline, totalLen, cruiseCfg.Autopilot.CarCount, cruiseCfg.Autopilot.TargetCPUPercent)
		s.autopilot.SetSchedule(sched)
		logger.Info("cruise autopilot configured", "schedule", sched, "targetCPU", cruiseCfg.Autopilot.TargetCPUPercent)
	}
	return s
}

// Start runs the background /INFO poller and optional idle autopilot until ctx is cancelled.
func (s *Service) Start(ctx context.Context) {
	if len(s.entries) == 0 {
		return
	}

	// Perform an immediate poll before starting the ticker & autopilot.
	s.pollOnce(ctx)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(s.pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.pollOnce(ctx)
			}
		}
	}()

	if s.autopilot != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.autopilot.Run(ctx, s.shouldRunAutopilot, func(active bool, avgKmh float64) {
				s.mu.Lock()
				s.autopilotActive = active
				s.autopilotAvgKmh = avgKmh
				s.mu.Unlock()
			})
		}()
	}

	<-ctx.Done()
	wg.Wait()
}

// AutopilotActive reports whether the background idle cruise simulation is currently active.
// Kept off the public JSON status payload by design.
func (s *Service) AutopilotActive() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.autopilotActive
}

func (s *Service) maxStaleAge() time.Duration {
	stale := s.pollInterval * 3
	if stale < 150*time.Millisecond {
		stale = 150 * time.Millisecond
	}
	return stale
}

func (s *Service) shouldRunAutopilot() bool {
	if s.autopilot == nil || !s.cfg.Autopilot.Enabled {
		return false
	}
	now := time.Now()
	maxAge := s.maxStaleAge()

	s.mu.RLock()
	if s.invalidAutopilotEndpoints || len(s.entries) == 0 {
		s.mu.RUnlock()
		return false
	}
	if !s.mainInfoOK || s.mainClients > 0 || s.lastMainOK.IsZero() || now.Sub(s.lastMainOK) > maxAge {
		s.mu.RUnlock()
		return false
	}
	for i := range s.entries {
		e := &s.entries[i]
		if !e.online || e.connectedDrivers > 0 || e.lastOK.IsZero() || now.Sub(e.lastOK) > maxAge {
			s.mu.RUnlock()
			return false
		}
	}
	s.mu.RUnlock()

	// Fast-path immediate yield if the live UDP hub already sees a player connecting before the next HTTP poll.
	if s.mainDriversFn != nil && s.mainDriversFn() > 0 {
		return false
	}
	return true
}

func (s *Service) fetchInfo(ctx context.Context, rawURL string) (clients int, maxClients int, cars []string, ok bool) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return 0, 0, nil, false
	}
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, 0, nil, false
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, 0, nil, false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, 0, nil, false
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxInfoBodyBytes+1))
	if err != nil || len(body) > maxInfoBodyBytes {
		return 0, 0, nil, false
	}

	var info acServerInfoPayload
	if err := json.Unmarshal(body, &info); err != nil {
		return 0, 0, nil, false
	}
	if info.Clients == nil || *info.Clients < 0 || info.MaxClients == nil || *info.MaxClients <= 0 {
		return 0, 0, nil, false
	}
	var parsedCars []string
	if len(info.Cars) > 0 {
		_ = json.Unmarshal(info.Cars, &parsedCars)
	}
	return *info.Clients, *info.MaxClients, parsedCars, true
}

func (s *Service) pollOnce(ctx context.Context) {
	now := time.Now()
	n := len(s.entries)
	if n == 0 {
		return
	}

	mainURL := ""
	invalidEndpoints := false
	seenURLs := make(map[string]struct{}, n+1)
	if s.cfg.Autopilot.Enabled {
		mainURL = strings.TrimSpace(s.resolveMainInfoURL())
		if mainURL == "" {
			invalidEndpoints = true
		} else {
			seenURLs[strings.ToLower(mainURL)] = struct{}{}
		}
	}

	entryURLs := make([]string, n)
	for i := range s.entries {
		u := strings.TrimSpace(s.entries[i].cfg.InfoURL)
		entryURLs[i] = u
		if s.cfg.Autopilot.Enabled {
			if u == "" {
				invalidEndpoints = true
			} else {
				norm := strings.ToLower(u)
				if _, dup := seenURLs[norm]; dup {
					invalidEndpoints = true
				}
				seenURLs[norm] = struct{}{}
			}
		}
	}

	type entryPollResult struct {
		clients    int
		maxClients int
		cars       []string
		ok         bool
	}
	results := make([]entryPollResult, n)

	var (
		wg       sync.WaitGroup
		mClients int
		mOK      bool
	)

	for i := 0; i < n; i++ {
		idx := i
		url := entryURLs[idx]
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, mx, cars, ok := s.fetchInfo(ctx, url)
			results[idx] = entryPollResult{clients: c, maxClients: mx, cars: cars, ok: ok}
		}()
	}

	if s.cfg.Autopilot.Enabled && !invalidEndpoints && mainURL != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mClients, _, _, mOK = s.fetchInfo(ctx, mainURL)
		}()
	}

	wg.Wait()

	resolvedPerEntry := make([][]config.CruiseCar, n)
	for i := 0; i < n; i++ {
		if results[i].ok {
			models := s.entries[i].cfg.Cars
			if len(models) == 0 {
				models = results[i].cars
			}
			resolvedPerEntry[i] = s.buildResolvedCars(models)
		}
	}

	// Commit all server states atomically under a single lock so the idle gate never mixes poll cycles.
	s.mu.Lock()
	s.invalidAutopilotEndpoints = invalidEndpoints
	for i := 0; i < n; i++ {
		e := &s.entries[i]
		res := results[i]
		if res.ok {
			cMax := res.maxClients
			if e.cfg.MaxPlayers > 0 {
				cMax = e.cfg.MaxPlayers
			}
			e.online = true
			e.connectedDrivers = res.clients
			e.maxClients = cMax
			e.resolvedCars = resolvedPerEntry[i]
			e.lastOK = now
		} else {
			e.online = false
			e.connectedDrivers = 0
		}
	}

	if s.cfg.Autopilot.Enabled {
		if !invalidEndpoints && mOK {
			s.mainInfoOK = true
			s.mainClients = mClients
			s.lastMainOK = now
		} else {
			s.mainInfoOK = false
		}
	}
	s.mu.Unlock()
}

const maxCarMetaBytes = 256 * 1024

func isSafeCarSegment(model string) bool {
	if model == "" || model == "." || model == ".." {
		return false
	}
	return !strings.ContainsAny(model, `/\`) && !strings.Contains(model, "..")
}

// sanitizeACJSON escapes literal control characters inside JSON string literals,
// matching Assetto Corsa mod ui_car.json files that contain raw newlines/tabs.
func sanitizeACJSON(in []byte) []byte {
	in = bytes.TrimPrefix(in, []byte{0xEF, 0xBB, 0xBF})
	out := make([]byte, 0, len(in)+16)
	inStr := false
	escaped := false
	for _, b := range in {
		if !inStr {
			if b == '"' {
				inStr = true
			}
			out = append(out, b)
			continue
		}
		if escaped {
			escaped = false
			out = append(out, b)
			continue
		}
		switch b {
		case '\\':
			escaped = true
			out = append(out, b)
		case '"':
			inStr = false
			out = append(out, b)
		case '\n':
			out = append(out, '\\', 'n')
		case '\r':
			out = append(out, '\\', 'r')
		case '\t':
			out = append(out, '\\', 't')
		default:
			if b < 0x20 {
				out = append(out, ' ')
			} else {
				out = append(out, b)
			}
		}
	}
	return out
}

func readCarMetaUnderRoot(root *os.Root, model string) config.CruiseCar {
	meta := config.CruiseCar{Model: model, Name: model}
	if root == nil || !isSafeCarSegment(model) {
		return meta
	}
	for _, rel := range []string{model, filepath.Join(model, "ui"), filepath.Join(model, "ui", "ui_car.json")} {
		st, err := root.Lstat(rel)
		if err != nil || st.Mode()&os.ModeSymlink != 0 {
			return meta
		}
	}
	relPath := filepath.Join(model, "ui", "ui_car.json")
	st, err := root.Lstat(relPath)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxCarMetaBytes {
		return meta
	}
	f, err := root.Open(relPath)
	if err != nil {
		return meta
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxCarMetaBytes+1))
	if err != nil || len(raw) > maxCarMetaBytes {
		return meta
	}
	var parsed uiCarMeta
	if json.Unmarshal(sanitizeACJSON(raw), &parsed) == nil {
		if n := strings.TrimSpace(parsed.Name); n != "" {
			meta.Name = n
		}
		if b := strings.TrimSpace(parsed.Brand); b != "" {
			meta.Brand = b
		}
	}
	return meta
}

func (s *Service) buildResolvedCars(models []string) []config.CruiseCar {
	if len(models) == 0 {
		return nil
	}
	var root *os.Root
	if s.acServerDir != "" {
		if r, err := os.OpenRoot(filepath.Join(s.acServerDir, "content", "cars")); err == nil {
			root = r
			defer root.Close()
		}
	}
	seen := make(map[string]struct{}, len(models))
	out := make([]config.CruiseCar, 0, len(models))
	for _, raw := range models {
		m := strings.TrimSpace(raw)
		if m == "" {
			continue
		}
		if _, dup := seen[m]; dup {
			continue
		}
		seen[m] = struct{}{}
		out = append(out, readCarMetaUnderRoot(root, m))
	}
	return out
}

func copyStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

// Statuses returns snapshots for all enabled parallel cruise/touge servers.
func (s *Service) Statuses() []config.CruiseStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.entries) == 0 {
		return nil
	}
	out := make([]config.CruiseStatus, 0, len(s.entries))
	for i := range s.entries {
		e := &s.entries[i]
		var cars []config.CruiseCar
		if len(e.resolvedCars) > 0 {
			cars = make([]config.CruiseCar, len(e.resolvedCars))
			copy(cars, e.resolvedCars)
		}
		var downloads []config.CruiseDownload
		if len(e.cfg.Downloads) > 0 {
			downloads = make([]config.CruiseDownload, len(e.cfg.Downloads))
			copy(downloads, e.cfg.Downloads)
		}
		out = append(out, config.CruiseStatus{
			ID:               e.cfg.ID,
			Enabled:          true,
			Online:           e.online,
			NavBadge:         e.cfg.NavBadge,
			NavLabel:         e.cfg.NavLabel,
			Accent:           e.cfg.Accent,
			Badges:           copyStrings(e.cfg.Badges),
			Tags:             copyStrings(e.cfg.Tags),
			LengthLabel:      e.cfg.LengthLabel,
			Name:             e.cfg.Name,
			TrackLabel:       e.cfg.TrackLabel,
			TrackID:          e.cfg.TrackID,
			JoinURL:          e.cfg.JoinURL,
			ConnectedDrivers: e.connectedDrivers,
			MaxClients:       e.maxClients,
			Cars:             cars,
			Downloads:        downloads,
		})
	}
	return out
}

// Status returns the first enabled cruise server snapshot for backwards compatibility, or nil if none.
func (s *Service) Status() *config.CruiseStatus {
	list := s.Statuses()
	if len(list) == 0 {
		return nil
	}
	first := list[0]
	return &first
}
