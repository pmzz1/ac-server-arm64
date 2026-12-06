package live

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/acudp"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/config"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/store"
)

func TestSectorEstimationInterpolationAndOfficialLapTime(t *testing.T) {
	var tr SectorTracker
	splits := [2]float64{1.0 / 3.0, 2.0 / 3.0}
	base := time.Unix(1700000000, 0).UnixNano()
	ms := int64(1_000_000)

	// Crossing finish line: sPrev=0.95 at t=0ms -> sCurr=0.05 at t=1000ms => lapStart = 500ms
	tr.OnUpdate(0.95, 0, 0, 100, base+0*ms, splits, true)
	tr.OnUpdate(0.05, 10, 0, 120, base+1000*ms, splits, true)

	// Crossing split1 (1/3 = 0.333333...): sPrev=0.25 at t=30000ms -> sCurr=0.50 at t=32000ms
	// frac = (1/3 - 0.25) / 0.25 = 1/3 => tS1 = 30000 + 667 = 30667ms => S1 = 30167ms
	tr.OnUpdate(0.25, 20, 0, 200, base+30000*ms, splits, true)
	tr.OnUpdate(0.50, 30, 0, 220, base+32000*ms, splits, true)

	// Crossing split2 (2/3 = 0.666666...): sPrev=0.60 at t=70000ms -> sCurr=0.80 at t=72000ms
	// frac = (2/3 - 0.60) / 0.20 = 1/3 => tS2 = 70000 + 667 = 70667ms => S2 = 40000ms
	tr.OnUpdate(0.60, 40, 0, 240, base+70000*ms, splits, true)
	tr.OnUpdate(0.80, 50, 0, 260, base+72000*ms, splits, true)

	// Next finish line crossing BEFORE LAP_COMPLETED arrives (Ordering A):
	// sPrev=0.95 at t=110000ms -> sCurr=0.05 at t=111000ms
	tr.OnUpdate(0.95, 60, 0, 270, base+110000*ms, splits, true)
	tr.OnUpdate(0.05, 70, 0, 275, base+111000*ms, splits, true)

	// Official lapTime = 110500ms => S3 = 110500 - 30167 - 40000 = 40333ms
	res := tr.OnLapCompleted(110500)
	if !res.SectorsEstimated || res.S1Ms == nil || res.S2Ms == nil || res.S3Ms == nil {
		t.Fatalf("expected valid estimated sectors, got %+v", res)
	}
	if *res.S1Ms != 30167 || *res.S2Ms != 40000 || *res.S3Ms != 40333 {
		t.Fatalf("unexpected sectors: S1=%d S2=%d S3=%d", *res.S1Ms, *res.S2Ms, *res.S3Ms)
	}
	if *res.S1Ms+*res.S2Ms+*res.S3Ms != 110500 {
		t.Fatalf("sector sum must equal official lapTime")
	}
	if res.MaxSpeedKmh != 270 {
		t.Fatalf("expected max speed 270 from completed lap, got %v", res.MaxSpeedKmh)
	}
}

func TestSectorEstimationLapCompletedBeforeLineCrossAndInvalidFallback(t *testing.T) {
	var tr SectorTracker
	splits := [2]float64{0.3, 0.7}
	base := time.Unix(1700000000, 0).UnixNano()
	ms := int64(1_000_000)

	// Clean line cross at t=500ms
	tr.OnUpdate(0.95, 0, 0, 100, base+0*ms, splits, false)
	tr.OnUpdate(0.05, 1, 0, 110, base+1000*ms, splits, false)
	tr.OnUpdate(0.20, 2, 0, 150, base+20000*ms, splits, false)
	tr.OnUpdate(0.40, 3, 0, 180, base+40000*ms, splits, false) // tS1 = 30000ms => S1=29500
	tr.OnUpdate(0.60, 4, 0, 200, base+60000*ms, splits, false)
	tr.OnUpdate(0.80, 5, 0, 210, base+80000*ms, splits, false) // tS2 = 70000ms => S2=40000
	tr.OnUpdate(0.98, 6, 0, 220, base+100000*ms, splits, false)

	// Ordering B: LAP_COMPLETED arrives slightly BEFORE the wrap CAR_UPDATE
	res := tr.OnLapCompleted(101000)
	if !res.SectorsEstimated || *res.S1Ms != 29500 || *res.S2Ms != 40000 || *res.S3Ms != 31500 {
		t.Fatalf("ordering B failed: %+v", res)
	}

	// Subsequent wrap CAR_UPDATE starts lap 2 cleanly without triggering a stale pending lap
	tr.OnUpdate(0.02, 7, 0, 225, base+101200*ms, splits, false)
	if tr.pending != nil {
		t.Fatalf("expected no stale pending lap after consumedCurrLap")
	}

	// Abnormal fallback: official lapTime <= S1+S2 => S3 <= 0 => all nil & SectorsEstimated=false
	tr.OnUpdate(0.20, 8, 0, 150, base+120000*ms, splits, false)
	tr.OnUpdate(0.40, 9, 0, 150, base+140000*ms, splits, false)
	tr.OnUpdate(0.60, 10, 0, 150, base+160000*ms, splits, false)
	tr.OnUpdate(0.80, 11, 0, 150, base+180000*ms, splits, false)
	badRes := tr.OnLapCompleted(50000) // shorter than S1+S2
	if badRes.SectorsEstimated || badRes.S1Ms != nil || badRes.S2Ms != nil || badRes.S3Ms != nil {
		t.Fatalf("expected nil sectors on negative S3, got %+v", badRes)
	}

	// Missing line cross (out-lap directly from pitlane)
	var outLap SectorTracker
	outLap.OnUpdate(0.15, 0, 0, 80, base+0*ms, splits, false)
	outLap.OnUpdate(0.50, 1, 0, 120, base+20000*ms, splits, false)
	outLap.OnUpdate(0.85, 2, 0, 140, base+40000*ms, splits, false)
	outRes := outLap.OnLapCompleted(90000)
	if outRes.SectorsEstimated || outRes.S1Ms != nil {
		t.Fatalf("expected nil sectors when start crossing missing, got %+v", outRes)
	}
}

func TestBuildTrackOutlineAndCutValidityInHub(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open memory store: %v", err)
	}
	defer st.Close()

	cfg := config.Default()
	cfg.ACServerDir = t.TempDir() // no map.png
	hub := NewHub(cfg, st, nil, nil, nil)

	now := time.Unix(1700000000, 0)
	hub.HandlePacket(&acudp.SessionPacket{
		PacketID:    acudp.PacketNewSession,
		ServerName:  "Test Server",
		Track:       "monza",
		Name:        "Practice",
		Type:        1,
		Time:        60,
		AmbientTemp: 22,
		RoadTemp:    28,
	}, now)
	hub.HandlePacket(&acudp.ConnectionPacket{
		PacketID:   acudp.PacketNewConnection,
		DriverName: "Tester",
		DriverGuid: "90000008000000001",
		CarID:      0,
		CarModel:   "ks_ferrari_f2004",
		CarSkin:    "00_default",
	}, now)

	// Simulate lap with 60 points so outline gets captured
	hub.HandlePacket(&acudp.CarUpdatePacket{CarID: 0, SplinePos: 0.96, Pos: [3]float32{0, 0, 0}, Vel: [3]float32{50, 0, 0}, Gear: 5, RPM: 15000}, now.Add(100*time.Millisecond))
	hub.HandlePacket(&acudp.CarUpdatePacket{CarID: 0, SplinePos: 0.02, Pos: [3]float32{10, 0, 5}, Vel: [3]float32{50, 0, 0}, Gear: 5, RPM: 15000}, now.Add(500*time.Millisecond))
	for i := 1; i <= 50; i++ {
		s := float32(i) * 0.019
		hub.HandlePacket(&acudp.CarUpdatePacket{
			CarID:     0,
			SplinePos: s,
			Pos:       [3]float32{float32(i) * 10, 0, float32(math.Sin(float64(s)*6.28)) * 50},
			Vel:       [3]float32{60, 0, 0},
			Gear:      6,
			RPM:       16000,
		}, now.Add(time.Duration(1000+i*1500)*time.Millisecond))
	}

	// Cut lap should be marked valid=false and NOT save outline
	hub.HandlePacket(&acudp.LapCompletedPacket{
		CarID:   0,
		LapTime: 90000,
		Cuts:    1,
		Grip:    0.98,
	}, now.Add(80*time.Second))

	outline, err := st.GetTrackOutline(context.Background(), "monza")
	if err != nil || len(outline) != 0 {
		t.Fatalf("cut lap must not save outline, got len=%d err=%v", len(outline), err)
	}

	// Valid lap (cuts=0) should save outline and update BestLapMs
	hub.HandlePacket(&acudp.CarUpdatePacket{CarID: 0, SplinePos: 0.96, Pos: [3]float32{0, 0, 0}, Vel: [3]float32{50, 0, 0}, Gear: 5, RPM: 15000}, now.Add(81*time.Second))
	hub.HandlePacket(&acudp.CarUpdatePacket{CarID: 0, SplinePos: 0.02, Pos: [3]float32{10, 0, 5}, Vel: [3]float32{50, 0, 0}, Gear: 5, RPM: 15000}, now.Add(81500*time.Millisecond))
	for i := 1; i <= 50; i++ {
		s := float32(i) * 0.019
		hub.HandlePacket(&acudp.CarUpdatePacket{
			CarID:     0,
			SplinePos: s,
			Pos:       [3]float32{float32(i) * 10, 0, float32(math.Sin(float64(s)*6.28)) * 50},
			Vel:       [3]float32{60, 0, 0},
			Gear:      6,
			RPM:       16000,
		}, now.Add(time.Duration(82000+i*1500)*time.Millisecond))
	}
	hub.HandlePacket(&acudp.LapCompletedPacket{
		CarID:   0,
		LapTime: 85000,
		Cuts:    0,
		Grip:    0.99,
	}, now.Add(165*time.Second))

	outline, err = st.GetTrackOutline(context.Background(), "monza")
	if err != nil || len(outline) < 20 {
		t.Fatalf("valid lap should save outline, got len=%d err=%v", len(outline), err)
	}
	snap := hub.Snapshot()
	if len(snap.Cars) != 1 || snap.Cars[0].BestLapMs != 85000 || snap.Cars[0].LastLapMs != 85000 {
		t.Fatalf("unexpected live car snapshot: %+v", snap.Cars)
	}
}

func driveSegmentStep(hub *Hub, carID uint8, spline float32, t time.Time) {
	hub.HandlePacket(&acudp.CarUpdatePacket{
		CarID:     carID,
		SplinePos: spline,
		Pos:       [3]float32{spline * 1000, 0, 0},
		Vel:       [3]float32{50, 0, 0},
		Gear:      4,
		RPM:       12000,
	}, t)
}

func findCar(cars []LiveCar, carID uint8) (LiveCar, bool) {
	for _, c := range cars {
		if c.CarID == carID {
			return c, true
		}
	}
	return LiveCar{}, false
}

func TestMiniSectorsTwoLapsTwoCarsAndAnomalyReset(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open memory store: %v", err)
	}
	defer st.Close()

	cfg := config.Default()
	cfg.ACServerDir = t.TempDir()
	hub := NewHub(cfg, st, nil, nil, nil)

	base := time.Unix(1700000000, 0)
	hub.HandlePacket(&acudp.SessionPacket{
		PacketID:   acudp.PacketNewSession,
		ServerName: "Test Server",
		Track:      "spa",
		Name:       "Practice",
		Type:       1,
		Time:       30,
	}, base)
	hub.HandlePacket(&acudp.ConnectionPacket{
		PacketID:   acudp.PacketNewConnection,
		DriverName: "DriverA",
		DriverGuid: "90000008000000011",
		CarID:      0,
		CarModel:   "ks_ferrari_f2004",
	}, base)
	hub.HandlePacket(&acudp.ConnectionPacket{
		PacketID:   acudp.PacketNewConnection,
		DriverName: "DriverB",
		DriverGuid: "90000008000000012",
		CarID:      1,
		CarModel:   "ks_ferrari_f2004",
	}, base)

	// With default splits [1/3, 2/3], each mini-sector is 1/24 (~0.041667).
	// Car 0 Lap 1: 4s per mini-sector (uniform 1/24 per 4s => 96s lap)
	driveSegmentStep(hub, 0, 0.99, base.Add(0*time.Second))
	driveSegmentStep(hub, 0, 0.01, base.Add(800*time.Millisecond)) // cross finish line at +400ms
	lap1Start := base.Add(400 * time.Millisecond)

	for i := 1; i <= 23; i++ {
		// Step just past boundary (i)/24 at +i*4s
		spline := float32(float64(i)/24.0 + 0.005)
		if spline >= 1 {
			spline = 0.995
		}
		driveSegmentStep(hub, 0, spline, lap1Start.Add(time.Duration(i*4)*time.Second))
	}

	snap := hub.Snapshot()
	car0, _ := findCar(snap.Cars, 0)
	if len(car0.MiniSectors) != 24 {
		t.Fatalf("expected 24 miniSectors, got %d", len(car0.MiniSectors))
	}
	for i := 0; i < 23; i++ {
		if car0.MiniSectors[i] != 3 {
			t.Fatalf("car0 lap1 miniSector[%d] expected 3 (purple), got %d", i, car0.MiniSectors[i])
		}
	}
	if car0.MiniSectors[23] != 0 {
		t.Fatalf("car0 lap1 miniSector[23] expected 0 before finish line, got %d", car0.MiniSectors[23])
	}
	if car0.CurS1Ms == 0 || car0.CurS2Ms == 0 {
		t.Fatalf("expected CurS1Ms and CurS2Ms populated before finish line, got s1=%d s2=%d", car0.CurS1Ms, car0.CurS2Ms)
	}

	// Car 0 crosses finish line to start Lap 2: seg 23 personal/session best updated, displayed MiniSectors reset to all 0, CurS1/S2 reset to 0.
	driveSegmentStep(hub, 0, 0.99, lap1Start.Add(95500*time.Millisecond))
	driveSegmentStep(hub, 0, 0.01, lap1Start.Add(96500*time.Millisecond)) // cross at 96000ms
	hub.HandlePacket(&acudp.LapCompletedPacket{
		CarID:   0,
		LapTime: 96000,
		Cuts:    2,
		Grip:    0.98,
	}, lap1Start.Add(96600*time.Millisecond))

	snap = hub.Snapshot()
	car0, _ = findCar(snap.Cars, 0)
	if car0.LastLapCuts != 2 {
		t.Fatalf("expected LastLapCuts=2, got %d", car0.LastLapCuts)
	}
	if car0.CurS1Ms != 0 || car0.CurS2Ms != 0 {
		t.Fatalf("expected CurS1Ms/CurS2Ms reset to 0 on new lap, got %d/%d", car0.CurS1Ms, car0.CurS2Ms)
	}
	for i := 0; i < 24; i++ {
		if car0.MiniSectors[i] != 0 {
			t.Fatalf("expected all miniSectors reset to 0 on new lap, got [%d]=%d", i, car0.MiniSectors[i])
		}
	}
	if hub.sessionMiniBestNs[23] == 0 {
		t.Fatalf("expected seg 23 session best to be recorded before new lap reset")
	}

	// Car 1 sets a super-fast time (2s) on mini-sector 1 so Car 0's Lap 2 improvement on seg 1 will be green (2), not purple (3).
	tB := base.Add(200 * time.Second)
	driveSegmentStep(hub, 1, 0.99, tB)
	driveSegmentStep(hub, 1, 0.01, tB.Add(200*time.Millisecond)) // cross at +100ms
	driveSegmentStep(hub, 1, float32(1.0/24.0), tB.Add(5100*time.Millisecond)) // seg 0 = 5s (slower than Car 0's ~4s)
	driveSegmentStep(hub, 1, float32(2.0/24.0), tB.Add(7100*time.Millisecond)) // seg 1 = 2s (session best!)

	// Car 0 Lap 2:
	// seg 0 slower (6s -> yellow 1)
	// seg 1 faster than Car 0 Lap 1 (~4s) but slower than Car 1 (3s vs 2s -> green 2)
	// seg 2 faster than everyone (2s -> purple 3)
	lap2Start := lap1Start.Add(96000 * time.Millisecond)
	driveSegmentStep(hub, 0, float32(1.0/24.0), lap2Start.Add(6000*time.Millisecond))
	driveSegmentStep(hub, 0, float32(2.0/24.0), lap2Start.Add(9000*time.Millisecond))
	driveSegmentStep(hub, 0, float32(3.0/24.0), lap2Start.Add(11000*time.Millisecond))

	snap = hub.Snapshot()
	car0, _ = findCar(snap.Cars, 0)
	if car0.MiniSectors[0] != 1 {
		t.Fatalf("car0 lap2 seg 0 expected 1 (yellow), got %d", car0.MiniSectors[0])
	}
	if car0.MiniSectors[1] != 2 {
		t.Fatalf("car0 lap2 seg 1 expected 2 (green), got %d", car0.MiniSectors[1])
	}
	if car0.MiniSectors[2] != 3 {
		t.Fatalf("car0 lap2 seg 2 expected 3 (purple), got %d", car0.MiniSectors[2])
	}

	// Anomaly protection: mid-lap backward jump (> 0.02) invalidates remaining mini-sectors.
	driveSegmentStep(hub, 0, 0.25, lap2Start.Add(20000*time.Millisecond)) // completes indices 3, 4, 5
	driveSegmentStep(hub, 0, 0.15, lap2Start.Add(21000*time.Millisecond)) // backward jump of 0.10 -> invalidates lap
	driveSegmentStep(hub, 0, 0.35, lap2Start.Add(25000*time.Millisecond)) // forward across remaining segs 6, 7 must stay 0
	snap = hub.Snapshot()
	car0, _ = findCar(snap.Cars, 0)
	for i := 6; i < 24; i++ {
		if car0.MiniSectors[i] != 0 {
			t.Fatalf("expected miniSector[%d] to remain 0 after mid-lap anomaly, got %d", i, car0.MiniSectors[i])
		}
	}

	// Forward teleport (> 0.5) on Car 1 also invalidates remaining mini-sectors until next finish-line cross.
	driveSegmentStep(hub, 1, 0.70, tB.Add(10000*time.Millisecond)) // 0.083 -> 0.70 jump (> 0.5)
	driveSegmentStep(hub, 1, 0.85, tB.Add(15000*time.Millisecond))
	snap = hub.Snapshot()
	car1, _ := findCar(snap.Cars, 1)
	for i := 2; i < 24; i++ {
		if car1.MiniSectors[i] != 0 {
			t.Fatalf("expected car1 miniSector[%d] to remain 0 after teleport, got %d", i, car1.MiniSectors[i])
		}
	}
}

func TestIntervalAndPositionChangeWithReconnectAndNewSession(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open memory store: %v", err)
	}
	defer st.Close()

	cfg := config.Default()
	cfg.ACServerDir = t.TempDir()
	hub := NewHub(cfg, st, nil, nil, nil)

	now := time.Unix(1700000000, 0)
	hub.HandlePacket(&acudp.SessionPacket{
		PacketID:   acudp.PacketNewSession,
		ServerName: "Test",
		Track:      "spa",
		Name:       "Practice",
		Type:       1,
		Time:       60,
	}, now)

	// Connect Driver A (car 0) -> P1 (startPos=1), then Driver B (car 1) -> P2 (startPos=2), then Driver C (car 2) -> P3 (startPos=3)
	hub.HandlePacket(&acudp.ConnectionPacket{
		PacketID: acudp.PacketNewConnection, DriverName: "Alice", DriverGuid: "90000008000000021", CarID: 0, CarModel: "ks_ferrari_f2004",
	}, now)
	hub.HandlePacket(&acudp.ConnectionPacket{
		PacketID: acudp.PacketNewConnection, DriverName: "Bob", DriverGuid: "90000008000000022", CarID: 1, CarModel: "ks_ferrari_f2004",
	}, now.Add(time.Second))
	hub.HandlePacket(&acudp.ConnectionPacket{
		PacketID: acudp.PacketNewConnection, DriverName: "Charlie", DriverGuid: "90000008000000023", CarID: 2, CarModel: "ks_ferrari_f2004",
	}, now.Add(2*time.Second))

	// Laps: Alice 100000ms, Charlie 98000ms, Bob 99000ms
	hub.HandlePacket(&acudp.LapCompletedPacket{CarID: 0, LapTime: 100000, Cuts: 0, Grip: 1}, now.Add(110*time.Second))
	hub.HandlePacket(&acudp.LapCompletedPacket{CarID: 1, LapTime: 99000, Cuts: 0, Grip: 1}, now.Add(111*time.Second))
	hub.HandlePacket(&acudp.LapCompletedPacket{CarID: 2, LapTime: 98000, Cuts: 0, Grip: 1}, now.Add(112*time.Second))

	snap := hub.Snapshot()
	if len(snap.Cars) != 3 {
		t.Fatalf("expected 3 cars, got %d", len(snap.Cars))
	}
	// Expected order: P1 Charlie (98000), P2 Bob (99000), P3 Alice (100000)
	p1, p2, p3 := snap.Cars[0], snap.Cars[1], snap.Cars[2]
	if p1.CarID != 2 || p1.Position != 1 || p1.GapMs != 0 || p1.IntervalMs != 0 || p1.PositionChange != 2 {
		t.Fatalf("unexpected P1 (Charlie): %+v", p1)
	}
	if p2.CarID != 1 || p2.Position != 2 || p2.GapMs != 1000 || p2.IntervalMs != 1000 || p2.PositionChange != 0 {
		t.Fatalf("unexpected P2 (Bob): %+v", p2)
	}
	if p3.CarID != 0 || p3.Position != 3 || p3.GapMs != 2000 || p3.IntervalMs != 1000 || p3.PositionChange != -2 {
		t.Fatalf("unexpected P3 (Alice): %+v", p3)
	}

	// Charlie disconnects and reconnects in the same session -> retains original startPos=3
	hub.HandlePacket(&acudp.ConnectionPacket{
		PacketID: acudp.PacketConnectionClosed, DriverName: "Charlie", DriverGuid: "90000008000000023", CarID: 2, CarModel: "ks_ferrari_f2004",
	}, now.Add(120*time.Second))
	hub.HandlePacket(&acudp.ConnectionPacket{
		PacketID: acudp.PacketNewConnection, DriverName: "Charlie", DriverGuid: "90000008000000023", CarID: 2, CarModel: "ks_ferrari_f2004",
	}, now.Add(125*time.Second))

	snap = hub.Snapshot()
	charlie, ok := findCar(snap.Cars, 2)
	if !ok || charlie.Position != 1 || charlie.PositionChange != 2 {
		t.Fatalf("expected Charlie to preserve startPos=3 after reconnect (PositionChange=+2), got %+v", charlie)
	}

	// NEW_SESSION resets startPositions, LastLapCuts, and MiniSectors
	hub.HandlePacket(&acudp.SessionPacket{
		PacketID:   acudp.PacketNewSession,
		ServerName: "Test",
		Track:      "spa",
		Name:       "Qualify",
		Type:       2,
		Time:       15,
	}, now.Add(200*time.Second))
	snap = hub.Snapshot()
	for _, c := range snap.Cars {
		if c.PositionChange != 0 || c.LastLapCuts != 0 {
			t.Fatalf("expected reset on NEW_SESSION, got %+v", c)
		}
	}
}
