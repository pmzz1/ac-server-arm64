package cruise

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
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
	Clients    *int   `json:"clients"`
	MaxClients *int   `json:"maxclients"`
	Track      string `json:"track"`
	Name       string `json:"name"`
}

// Service monitors a parallel 24/7 cruise AssettoServer (e.g. Shutoko AI Traffic) via its /INFO endpoint
// and runs the idle virtual JDM cruise autopilot only when authoritative /INFO polls from BOTH the cruise
// server and the main race server are fresh and report 0 connected drivers.
type Service struct {
	cfg           config.CruiseConfig
	acServerDir   string
	mainDriversFn func() int // fast-path immediate brake from live UDP hub if a player connects between polls
	logger        *slog.Logger
	httpClient    *http.Client
	pollInterval  time.Duration
	autopilot     *Autopilot

	mu               sync.RWMutex
	online           bool
	connectedDrivers int
	maxClients       int
	lastCruiseOK     time.Time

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
	if cfg != nil {
		cruiseCfg = cfg.Cruise
		acServerDir = cfg.ACServerDir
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
		maxClients:   cruiseCfg.MaxPlayers,
	}

	if cruiseCfg.Enabled && cruiseCfg.Autopilot.Enabled {
		var spline []SplinePoint
		var totalLen float64
		if strings.TrimSpace(cruiseCfg.Autopilot.SplinePath) != "" {
			pts, length, err := LoadFastLaneSpline(cruiseCfg.Autopilot.SplinePath, defaultMaxSplinePts)
			if err != nil {
				logger.Warn("cruise autopilot failed to load fast_lane spline; using synthetic fallback", "path", cruiseCfg.Autopilot.SplinePath, "err", err)
			} else {
				spline = pts
				totalLen = length
				logger.Info("cruise autopilot loaded spline", "path", cruiseCfg.Autopilot.SplinePath, "points", len(pts), "lengthM", int(length))
			}
		}
		s.autopilot = NewAutopilot(spline, totalLen, cruiseCfg.Autopilot.CarCount, cruiseCfg.Autopilot.TargetCPUPercent)
	}
	return s
}

// Start runs the background /INFO poller and optional idle autopilot until ctx is cancelled.
func (s *Service) Start(ctx context.Context) {
	if !s.cfg.Enabled {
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

func (s *Service) maxStaleAge() time.Duration {
	stale := s.pollInterval * 3
	if stale < 150*time.Millisecond {
		stale = 150 * time.Millisecond
	}
	return stale
}

func (s *Service) shouldRunAutopilot() bool {
	if !s.cfg.Enabled || !s.cfg.Autopilot.Enabled {
		return false
	}
	now := time.Now()
	maxAge := s.maxStaleAge()

	s.mu.RLock()
	online := s.online
	srpDrivers := s.connectedDrivers
	lastCruiseOK := s.lastCruiseOK
	mainOK := s.mainInfoOK
	mainDrivers := s.mainClients
	lastMainOK := s.lastMainOK
	s.mu.RUnlock()

	if !online || srpDrivers > 0 || lastCruiseOK.IsZero() || now.Sub(lastCruiseOK) > maxAge {
		return false
	}
	if !mainOK || mainDrivers > 0 || lastMainOK.IsZero() || now.Sub(lastMainOK) > maxAge {
		return false
	}
	// Fast-path immediate yield if the live UDP hub already sees a player connecting before the next HTTP poll.
	if s.mainDriversFn != nil && s.mainDriversFn() > 0 {
		return false
	}
	return true
}

func (s *Service) fetchInfo(ctx context.Context, rawURL string) (clients int, maxClients int, ok bool) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return 0, 0, false
	}
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, 0, false
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, 0, false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, 0, false
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxInfoBodyBytes+1))
	if err != nil || len(body) > maxInfoBodyBytes {
		return 0, 0, false
	}

	var info acServerInfoPayload
	if err := json.Unmarshal(body, &info); err != nil {
		return 0, 0, false
	}
	if info.Clients == nil || *info.Clients < 0 || info.MaxClients == nil || *info.MaxClients <= 0 {
		return 0, 0, false
	}
	return *info.Clients, *info.MaxClients, true
}

func (s *Service) pollOnce(ctx context.Context) {
	now := time.Now()
	cruiseURL := strings.TrimSpace(s.cfg.InfoURL)
	mainURL := ""
	if s.cfg.Autopilot.Enabled {
		mainURL = strings.TrimSpace(s.resolveMainInfoURL())
		// Reject misconfigured duplicate endpoints so main & cruise never validate against the same server.
		if mainURL != "" && strings.EqualFold(mainURL, cruiseURL) {
			mainURL = ""
		}
	}

	var (
		wg             sync.WaitGroup
		cClients, cMax int
		cOK            bool
		mClients       int
		mOK            bool
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		cClients, cMax, cOK = s.fetchInfo(ctx, cruiseURL)
	}()

	if s.cfg.Autopilot.Enabled && mainURL != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mClients, _, mOK = s.fetchInfo(ctx, mainURL)
		}()
	}

	wg.Wait()

	// Commit both results atomically under a single lock so the idle gate never mixes cycles.
	s.mu.Lock()
	if cOK {
		if s.cfg.MaxPlayers > 0 {
			cMax = s.cfg.MaxPlayers
		}
		s.online = true
		s.connectedDrivers = cClients
		s.maxClients = cMax
		s.lastCruiseOK = now
	} else {
		s.online = false
		s.connectedDrivers = 0
	}

	if s.cfg.Autopilot.Enabled {
		if mOK {
			s.mainInfoOK = true
			s.mainClients = mClients
			s.lastMainOK = now
		} else {
			s.mainInfoOK = false
		}
	}
	s.mu.Unlock()
}

// Status returns a snapshot for GET /api/server/info, or nil when cruise integration is disabled.
func (s *Service) Status() *config.CruiseStatus {
	if !s.cfg.Enabled {
		return nil
	}

	s.mu.RLock()
	online := s.online
	connected := s.connectedDrivers
	maxClients := s.maxClients
	apActive := s.autopilotActive
	apAvgKmh := s.autopilotAvgKmh
	s.mu.RUnlock()

	var downloads []config.CruiseDownload
	if len(s.cfg.Downloads) > 0 {
		downloads = make([]config.CruiseDownload, len(s.cfg.Downloads))
		copy(downloads, s.cfg.Downloads)
	}

	apCars := 0
	if s.autopilot != nil {
		apCars = s.autopilot.CarCount()
	}

	return &config.CruiseStatus{
		Enabled:          true,
		Online:           online,
		Name:             s.cfg.Name,
		TrackLabel:       s.cfg.TrackLabel,
		JoinURL:          s.cfg.JoinURL,
		ConnectedDrivers: connected,
		MaxClients:       maxClients,
		AutopilotActive:  apActive,
		AutopilotCars:    apCars,
		AutopilotAvgKmh:  apAvgKmh,
		Downloads:        downloads,
	}
}
