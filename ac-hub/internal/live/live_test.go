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
