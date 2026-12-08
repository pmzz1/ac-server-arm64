package cruise

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/config"
)

func TestLoadFastLaneSpline_ValidDownsampleAndInvalid(t *testing.T) {
	dir := t.TempDir()
	validPath := filepath.Join(dir, "fast_lane.ai")

	// Non-divisible point count (250 points downsampled to exact cap of 100, preserving both endpoints).
	f, err := os.Create(validPath)
	if err != nil {
		t.Fatal(err)
	}
	count := int32(250)
	hdr := [4]int32{7, count, 0, 0}
	if err := binary.Write(f, binary.LittleEndian, hdr); err != nil {
		t.Fatal(err)
	}
	for i := int32(0); i < count; i++ {
		pt := struct {
			X, Y, Z, Dist float32
			ID            int32
		}{
			X:    float32(i) * 10.0,
			Y:    1.5,
			Z:    float32(i%5) * 2.0,
			Dist: float32(i) * 10.0,
			ID:   i,
		}
		if err := binary.Write(f, binary.LittleEndian, pt); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	pts, totalLen, err := LoadFastLaneSpline(validPath, 100)
	if err != nil {
		t.Fatalf("LoadFastLaneSpline failed: %v", err)
	}
	if len(pts) != 100 {
		t.Fatalf("expected exact downsampled point count 100, got %d", len(pts))
	}
	if pts[0].X != 0 || pts[len(pts)-1].X != float64(count-1)*10.0 {
		t.Fatalf("endpoints not preserved: first=%v last=%v", pts[0], pts[len(pts)-1])
	}
	if totalLen < 2400 {
		t.Fatalf("unexpected totalLen: %f", totalLen)
	}

	// Oversized count must be rejected safely without OOM.
	badPath := filepath.Join(dir, "corrupt.ai")
	bf, err := os.Create(badPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = binary.Write(bf, binary.LittleEndian, [4]int32{7, 99_999_999, 0, 0})
	_ = bf.Close()

	if _, _, err := LoadFastLaneSpline(badPath, 100); err == nil {
		t.Fatal("expected error for oversized spline count")
	}
}

func TestAutopilot_UnevenSplineArcLengthInterpolation(t *testing.T) {
	// Build an open straight route with highly uneven point spacing (2m near start, 100m near end).
	var pts []SplinePoint
	dist := 0.0
	for i := 0; i < 20; i++ {
		pts = append(pts, SplinePoint{X: dist, Y: 0, Z: 0, Dist: dist})
		if i < 10 {
			dist += 2.0
		} else {
			dist += 100.0
		}
	}
	totalLen := pts[len(pts)-1].Dist
	ap := NewAutopilot(pts, totalLen, 4, 10)
	if ap.closedLoop {
		t.Fatal("expected open route to have closedLoop=false")
	}

	// Sample at 500m: must land precisely at X=500m (not distorted by index density).
	x, _, _, _ := ap.sampleAtDistance(500.0)
	if x < 499.5 || x > 500.5 {
		t.Fatalf("expected X≈500.0 at dist=500m, got %f", x)
	}
}

func TestService_StrictInfoValidationOversizeAndNoRedirects(t *testing.T) {
	var redirectTargetHits atomic.Int32
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectTargetHits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"clients":0,"maxclients":16}`))
	}))
	defer targetSrv.Close()

	// Oversized valid JSON (> 64 KiB)
	oversized := `{"clients":0,"maxclients":16,"pad":"` + strings.Repeat("a", maxInfoBodyBytes+128) + `"}`

	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"empty_object", http.StatusOK, `{}`},
		{"null_body", http.StatusOK, `null`},
		{"null_clients", http.StatusOK, `{"clients":null,"maxclients":16}`},
		{"negative_clients", http.StatusOK, `{"clients":-1,"maxclients":16}`},
		{"zero_maxclients", http.StatusOK, `{"clients":0,"maxclients":0}`},
		{"oversized_body", http.StatusOK, oversized},
		{"redirect_rejected", http.StatusFound, ``},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status == http.StatusFound {
					w.Header().Set("Location", targetSrv.URL)
					w.WriteHeader(http.StatusFound)
					return
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer ts.Close()

			cfg := config.Default()
			cfg.Cruise = config.CruiseConfig{
				Enabled:     true,
				InfoURL:     ts.URL,
				MainInfoURL: targetSrv.URL,
				Autopilot: config.CruiseAutopilotConfig{
					Enabled: true,
				},
			}
			svc := NewService(cfg, func() int { return 0 }, nil)
			// Only fetch InfoURL directly for the redirect check first
			if tc.name == "redirect_rejected" {
				redirectTargetHits.Store(0)
				if _, _, _, ok := svc.fetchInfo(context.Background(), ts.URL); ok {
					t.Fatal("expected redirect to fail fetchInfo")
				}
				if got := redirectTargetHits.Load(); got != 0 {
					t.Fatalf("expected redirect target to receive 0 hits, got %d", got)
				}
				return
			}

			svc.pollOnce(context.Background())
			st := svc.Status()
			if st == nil {
				t.Fatal("expected non-nil status")
			}
			if st.Online {
				t.Fatalf("expected offline for invalid response %s, got online", tc.name)
			}
			if svc.shouldRunAutopilot() {
				t.Fatalf("expected autopilot blocked for invalid response %s", tc.name)
			}
		})
	}
}

func TestService_AuthoritativeDualPollAndAutoYield(t *testing.T) {
	var srpClients atomic.Int32
	var mainClients atomic.Int32
	var mainOnline atomic.Bool
	var hubDrivers atomic.Int32

	srpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"clients":    int(srpClients.Load()),
			"maxclients": 32,
		})
	}))
	defer srpSrv.Close()

	mainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !mainOnline.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"clients":    int(mainClients.Load()),
			"maxclients": 18,
		})
	}))
	defer mainSrv.Close()

	cfg := config.Default()
	cfg.Cruise = config.CruiseConfig{
		Enabled:     true,
		Name:        "Test Cruise",
		TrackLabel:  "Shutoko",
		JoinURL:     "https://example.com/join/srp",
		InfoURL:     srpSrv.URL,
		MainInfoURL: mainSrv.URL,
		MaxPlayers:  16,
		Autopilot: config.CruiseAutopilotConfig{
			Enabled:          true,
			Schedule:         ScheduleConstant,
			CarCount:         12,
			TargetCPUPercent: 10,
		},
	}

	svc := NewService(cfg, func() int { return int(hubDrivers.Load()) }, nil)
	svc.pollInterval = 40 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		svc.Start(ctx)
		close(done)
	}()

	// 0. Main server /INFO is unavailable -> autopilot must stay paused even though SRP is online & empty.
	time.Sleep(150 * time.Millisecond)
	if st := svc.Status(); st == nil || !st.Online || svc.AutopilotActive() {
		t.Fatalf("expected online with autopilot paused while main /INFO unavailable, got %+v active=%v", st, svc.AutopilotActive())
	}

	// 1. Main server /INFO comes online with 0 clients -> autopilot starts.
	mainOnline.Store(true)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st := svc.Status()
		if st != nil && st.Online && svc.AutopilotActive() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	st := svc.Status()
	if st == nil || !st.Online || !svc.AutopilotActive() {
		t.Fatalf("expected online + autopilot active, got %+v active=%v", st, svc.AutopilotActive())
	}
	if st.MaxClients != 16 {
		t.Fatalf("unexpected cruise caps: %+v", st)
	}

	// 2. Main server /INFO reports 1 player -> autopilot yields promptly.
	mainClients.Store(1)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !svc.AutopilotActive() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if svc.AutopilotActive() {
		t.Fatal("expected autopilot to pause when main /INFO clients > 0")
	}

	// 3. Main server empties, but SRP has 2 players -> autopilot stays paused.
	srpClients.Store(2)
	mainClients.Store(0)
	time.Sleep(150 * time.Millisecond)
	if svc.AutopilotActive() {
		t.Fatal("expected autopilot to stay paused when srpClients > 0")
	}
	if svc.Status().ConnectedDrivers != 2 {
		t.Fatalf("expected connectedDrivers=2, got %d", svc.Status().ConnectedDrivers)
	}

	// 4. Both servers empty -> autopilot resumes.
	srpClients.Store(0)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if svc.AutopilotActive() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !svc.AutopilotActive() {
		t.Fatal("expected autopilot to resume when both servers have 0 drivers")
	}

	// 5. Fast-path UDP hub driver count > 0 pauses autopilot immediately even before next HTTP poll.
	hubDrivers.Store(1)
	deadline = time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		if !svc.AutopilotActive() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if svc.AutopilotActive() {
		t.Fatal("expected fast-path hubDrivers > 0 to pause autopilot")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("cruise service did not shut down in time")
	}
}

func TestService_RejectsDuplicateMainAndCruiseEndpoint(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"clients":0,"maxclients":16}`))
	}))
	defer ts.Close()

	cfg := config.Default()
	cfg.Cruise = config.CruiseConfig{
		Enabled:     true,
		InfoURL:     ts.URL,
		MainInfoURL: ts.URL, // duplicate endpoint must block autopilot
		Autopilot: config.CruiseAutopilotConfig{
			Enabled: true,
		},
	}
	svc := NewService(cfg, func() int { return 0 }, nil)
	svc.pollOnce(context.Background())
	if svc.shouldRunAutopilot() {
		t.Fatal("expected autopilot blocked when InfoURL and MainInfoURL are identical")
	}
}

func TestService_MalformedCarsFieldPreservesOccupancyAndModJSONCompat(t *testing.T) {
	acDir := t.TempDir()
	carUI := filepath.Join(acDir, "content", "cars", "mod_ae86", "ui")
	if err := os.MkdirAll(carUI, 0o755); err != nil {
		t.Fatal(err)
	}
	// UTF-8 BOM + literal newline inside description (common in AC mod ui_car.json)
	rawUI := append([]byte{0xEF, 0xBB, 0xBF}, []byte("{\"name\":\"Toyota AE86 Initial D\",\"brand\":\"Toyota\",\"description\":\"line1\nline2\"}")...)
	if err := os.WriteFile(filepath.Join(carUI, "ui_car.json"), rawUI, 0o644); err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Malformed cars type (object instead of array) must not invalidate valid occupancy.
		_, _ = w.Write([]byte(`{"clients":3,"maxclients":16,"cars":{"bad":true}}`))
	}))
	defer ts.Close()

	cfg := config.Default()
	cfg.ACServerDir = acDir
	cfg.Cruise = config.CruiseConfig{
		Enabled: true,
		InfoURL: ts.URL,
		Cars:    []string{"mod_ae86"},
	}
	svc := NewService(cfg, func() int { return 0 }, nil)
	svc.pollOnce(context.Background())

	st := svc.Status()
	if st == nil || !st.Online || st.ConnectedDrivers != 3 {
		t.Fatalf("expected online with 3 drivers despite malformed cars field, got %+v", st)
	}
	if len(st.Cars) != 1 || st.Cars[0].Name != "Toyota AE86 Initial D" || st.Cars[0].Brand != "Toyota" {
		t.Fatalf("expected mod_ae86 metadata parsed cleanly, got %+v", st.Cars)
	}
}

func TestTidalTargetCPU_SevenDayP95SmoothnessAndQuietHours(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	weeks := []time.Time{
		time.Date(2026, 12, 7, 0, 0, 0, 0, cst),
		time.Date(2026, 12, 29, 0, 0, 0, 0, cst), // crosses New Year's midnight
	}

	const minutesPerWeek = 7 * 24 * 60
	for _, start := range weeks {
		samples := make([]float64, minutesPerWeek)
		quiet := 0
		maxDelta := 0.0
		var sum float64

		for i := 0; i < minutesPerWeek; i++ {
			ts := start.Add(time.Duration(i) * time.Minute)
			pct := TidalTargetCPUPercent(ts, 25)
			if pct < 0 || pct > 60 {
				t.Fatalf("week %s min %d: out-of-range pct %f", start.Format("2006-01-02"), i, pct)
			}
			samples[i] = pct
			sum += pct
			if pct < minActiveCPUPct {
				quiet++
			}
			if i > 0 {
				delta := math.Abs(pct - samples[i-1])
				if delta > maxDelta {
					maxDelta = delta
				}
			}
		}

		quietFrac := float64(quiet) / float64(minutesPerWeek)
		if quietFrac < 0.65 {
			t.Fatalf("week %s: expected quiet fraction >= 0.65, got %.3f", start.Format("2006-01-02"), quietFrac)
		}
		if maxDelta > 4.5 {
			t.Fatalf("week %s: expected max 1-min delta <= 4.5, got %.3f", start.Format("2006-01-02"), maxDelta)
		}

		// Verify day-to-day jitter at identical evening transition time.
		day1 := TidalTargetCPUPercent(start.Add(19*time.Hour+45*time.Minute), 25)
		day2 := TidalTargetCPUPercent(start.Add(24*time.Hour+19*time.Hour+45*time.Minute), 25)
		if math.Abs(day1-day2) < 1e-6 {
			t.Fatalf("week %s: expected day-to-day jitter at 19:45, got identical %.4f", start.Format("2006-01-02"), day1)
		}

		sorted := make([]float64, len(samples))
		copy(sorted, samples)
		sort.Float64s(sorted)
		p95 := sorted[int(0.95*float64(len(sorted)))]
		if p95 < 22.0 || p95 > 36.0 {
			t.Fatalf("week %s: expected 7-day P95 in [22.0, 36.0], got %.2f (avg=%.2f quiet=%.1f%%)", start.Format("2006-01-02"), p95, sum/float64(minutesPerWeek), quietFrac*100)
		}
		t.Logf("week %s: P95=%.2f%% avg=%.2f%% quiet=%.1f%% max1mDelta=%.2f%%", start.Format("2006-01-02"), p95, sum/float64(minutesPerWeek), quietFrac*100, maxDelta)
	}
}

func TestService_TidalScheduleQuietAndPrimeTimeYield(t *testing.T) {
	var srpClients atomic.Int32
	srpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"clients":    int(srpClients.Load()),
			"maxclients": 16,
		})
	}))
	defer srpSrv.Close()

	mainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"clients":    0,
			"maxclients": 18,
		})
	}))
	defer mainSrv.Close()

	cfg := config.Default()
	cfg.Cruise = config.CruiseConfig{
		Enabled:     true,
		InfoURL:     srpSrv.URL,
		MainInfoURL: mainSrv.URL,
		MaxPlayers:  16,
		Autopilot: config.CruiseAutopilotConfig{
			Enabled:          true,
			Schedule:         ScheduleTidal,
			CarCount:         8,
			TargetCPUPercent: 25,
		},
	}

	svc := NewService(cfg, func() int { return 0 }, nil)
	svc.pollInterval = 40 * time.Millisecond

	cst := time.FixedZone("CST", 8*3600)
	quietTime := time.Date(2026, 12, 8, 4, 0, 0, 0, cst)
	primeTime := time.Date(2026, 12, 8, 21, 20, 0, 0, cst)

	var clockUnix atomic.Int64
	clockUnix.Store(quietTime.Unix())
	svc.autopilot.SetClock(func() time.Time {
		return time.Unix(clockUnix.Load(), 0).In(cst)
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		svc.Start(ctx)
		close(done)
	}()

	// 1. Quiet hours (04:00 CST): cruise online, autopilot stays asleep.
	time.Sleep(220 * time.Millisecond)
	if st := svc.Status(); st == nil || !st.Online {
		t.Fatalf("expected cruise online during quiet hours, got %+v", st)
	}
	if svc.AutopilotActive() {
		t.Fatal("expected autopilot asleep during 04:00 CST quiet hours")
	}

	// 2. Evening prime time (21:20 CST): autopilot activates smoothly.
	clockUnix.Store(primeTime.Unix())
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if svc.AutopilotActive() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !svc.AutopilotActive() {
		t.Fatal("expected autopilot active during 21:20 CST prime time")
	}

	// 3. Human driver joins during prime time: autopilot yields immediately.
	srpClients.Store(1)
	deadline = time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if !svc.AutopilotActive() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if svc.AutopilotActive() {
		t.Fatal("expected autopilot to yield when human joins during prime time")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("cruise service did not shut down in time")
	}
}

func TestService_MultiCruisePollingAndThreeServerIdleGate(t *testing.T) {
	var mainClients atomic.Int32
	var srpClients atomic.Int32
	var akinaClients atomic.Int32

	mainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"clients": int(mainClients.Load()), "maxclients": 18})
	}))
	defer mainSrv.Close()

	srpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"clients": int(srpClients.Load()), "maxclients": 32})
	}))
	defer srpSrv.Close()

	akinaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"clients": int(akinaClients.Load()), "maxclients": 16})
	}))
	defer akinaSrv.Close()

	cfg := config.Default()
	cfg.Cruise = config.CruiseConfig{
		MainInfoURL: mainSrv.URL,
		Autopilot: config.CruiseAutopilotConfig{
			Enabled:          true,
			Schedule:         ScheduleConstant,
			CarCount:         8,
			TargetCPUPercent: 10,
		},
	}
	cfg.Cruises = []config.CruiseEntryConfig{
		{
			ID:          "shutoko",
			Enabled:     true,
			NavBadge:    "C1",
			NavLabel:    "SHUTOKO",
			Accent:      "#007a4d",
			Badges:      []string{"C1", "B"},
			Tags:        []string{"24/7", "AI Traffic"},
			LengthLabel: "190 km",
			Name:        "Shutoko Revival Project · Shibaura PA",
			TrackID:     "shuto_revival_project_beta|shibaura_pa",
			JoinURL:     "https://example.com/join/srp",
			InfoURL:     srpSrv.URL,
			MaxPlayers:  16,
		},
		{
			ID:          "akina",
			Enabled:     true,
			NavBadge:    "33",
			NavLabel:    "AKINA",
			Accent:      "#c2410c",
			Badges:      []string{"33"},
			Tags:        []string{"24/7", "Day / Night 1h"},
			LengthLabel: "5.0 km",
			Name:        "Mount Akina 2017 · Downhill Touge",
			TrackID:     "mount_akina_2017|layout_downhill",
			JoinURL:     "https://example.com/join/akina",
			InfoURL:     akinaSrv.URL,
			MaxPlayers:  16,
		},
	}

	svc := NewService(cfg, func() int { return 0 }, nil)
	svc.pollInterval = 40 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		svc.Start(ctx)
		close(done)
	}()

	// 1. All 3 servers online and empty -> both statuses returned and autopilot activates.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if svc.AutopilotActive() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !svc.AutopilotActive() {
		t.Fatal("expected autopilot active when all 3 servers report 0 clients")
	}
	list := svc.Statuses()
	if len(list) != 2 || list[0].ID != "shutoko" || list[1].ID != "akina" || list[1].NavBadge != "33" || list[1].LengthLabel != "5.0 km" {
		t.Fatalf("unexpected multi-cruise statuses: %+v", list)
	}

	// 2. Human joins Akina while Main and Shutoko stay empty -> autopilot yields immediately.
	akinaClients.Store(1)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !svc.AutopilotActive() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if svc.AutopilotActive() {
		t.Fatal("expected autopilot to yield when Akina reports 1 driver")
	}
	if got := svc.Statuses()[1].ConnectedDrivers; got != 1 {
		t.Fatalf("expected Akina connectedDrivers=1, got %d", got)
	}

	// 3. Human leaves Akina -> autopilot resumes.
	akinaClients.Store(0)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if svc.AutopilotActive() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !svc.AutopilotActive() {
		t.Fatal("expected autopilot to resume after Akina empties")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("multi-cruise service did not shut down in time")
	}

	// 4. Duplicate InfoURL across two parallel servers must block autopilot.
	cfgDup := config.Default()
	cfgDup.Cruise = config.CruiseConfig{
		MainInfoURL: mainSrv.URL,
		Autopilot:   config.CruiseAutopilotConfig{Enabled: true, Schedule: ScheduleConstant},
	}
	cfgDup.Cruises = []config.CruiseEntryConfig{
		{ID: "shutoko", Enabled: true, InfoURL: srpSrv.URL},
		{ID: "akina", Enabled: true, InfoURL: srpSrv.URL},
	}
	dupSvc := NewService(cfgDup, func() int { return 0 }, nil)
	dupSvc.pollOnce(context.Background())
	if dupSvc.shouldRunAutopilot() {
		t.Fatal("expected duplicate InfoURL across parallel servers to block autopilot")
	}
}
