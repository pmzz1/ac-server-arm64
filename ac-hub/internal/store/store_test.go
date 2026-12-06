package store

import (
	"context"
	"path/filepath"
	"testing"
)

func intPtr(v int) *int { return &v }

func TestStoreSchemaAndIdempotentLapInsert(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	var mode string
	if err := st.DB().QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("pragma journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("expected WAL mode, got %q", mode)
	}

	ctx := context.Background()
	if err := st.UpsertDriver(ctx, "90000008000000001", "Alice", 1000); err != nil {
		t.Fatalf("upsert driver: %v", err)
	}
	if err := st.UpsertCar(ctx, "ks_ferrari_f2004", "Ferrari F2004", "Ferrari", `["00_default"]`); err != nil {
		t.Fatalf("upsert car: %v", err)
	}
	if err := st.UpsertTrack(ctx, "spa", "Spa-Francorchamps", 7004); err != nil {
		t.Fatalf("upsert track: %v", err)
	}
	if err := st.CreateSession(ctx, SessionInput{
		ID:        "sess-1",
		TrackID:   "spa",
		Type:      1,
		Name:      "Practice",
		StartedAt: 1000,
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}

	lap := LapInput{
		SessionID:        "sess-1",
		DriverGuid:       "90000008000000001",
		CarModel:         "ks_ferrari_f2004",
		TrackID:          "spa",
		LapMs:            119000,
		S1Ms:             intPtr(32000),
		S2Ms:             intPtr(49000),
		S3Ms:             intPtr(38000),
		SectorsEstimated: true,
		Valid:            true,
		Grip:             0.98,
		RecordedAt:       1100,
		Source:           "stracker",
		ExternalKey:      "stracker:42",
	}
	id1, inserted1, err := st.InsertLap(ctx, lap)
	if err != nil || !inserted1 || id1 == 0 {
		t.Fatalf("first insert failed: id=%d inserted=%v err=%v", id1, inserted1, err)
	}
	id2, inserted2, err := st.InsertLap(ctx, lap)
	if err != nil || inserted2 || id2 != 0 {
		t.Fatalf("duplicate external_key should be ignored: id=%d inserted=%v err=%v", id2, inserted2, err)
	}
}

func TestLeaderboardTheoreticalBestRecordsDriversAndSessions(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open memory store: %v", err)
	}
	defer st.Close()

	ctx := context.Background()
	_ = st.UpsertDriver(ctx, "90000008000000001", "Alice", 1000)
	_ = st.UpsertDriver(ctx, "90000008000000002", "Bob", 1005)
	_ = st.UpsertCar(ctx, "ks_ferrari_f2004", "Ferrari F2004", "Ferrari", "[]")
	_ = st.UpsertTrack(ctx, "spa", "Spa-Francorchamps", 7004)
	_ = st.CreateSession(ctx, SessionInput{
		ID:        "sess-1",
		TrackID:   "spa",
		Type:      1,
		Name:      "Practice",
		StartedAt: 1000,
	})

	// Alice: 118900 (32000 + 48900 + 38000)
	_, _, _ = st.InsertLap(ctx, LapInput{
		SessionID: "sess-1", DriverGuid: "90000008000000001", CarModel: "ks_ferrari_f2004", TrackID: "spa",
		LapMs: 118900, S1Ms: intPtr(32000), S2Ms: intPtr(48900), S3Ms: intPtr(38000),
		Valid: true, Grip: 0.99, RecordedAt: 1010,
	})
	// Alice slower lap with faster S3 (37500) -> 119500 (33000 + 49000 + 37500)
	_, _, _ = st.InsertLap(ctx, LapInput{
		SessionID: "sess-1", DriverGuid: "90000008000000001", CarModel: "ks_ferrari_f2004", TrackID: "spa",
		LapMs: 119500, S1Ms: intPtr(33000), S2Ms: intPtr(49000), S3Ms: intPtr(37500),
		Valid: true, Grip: 0.99, RecordedAt: 1020,
	})
	// Bob: 119100 with faster S1 (31500) -> (31500 + 49100 + 38500)
	_, _, _ = st.InsertLap(ctx, LapInput{
		SessionID: "sess-1", DriverGuid: "90000008000000002", CarModel: "ks_ferrari_f2004", TrackID: "spa",
		LapMs: 119100, S1Ms: intPtr(31500), S2Ms: intPtr(49100), S3Ms: intPtr(38500),
		Valid: true, Grip: 0.99, RecordedAt: 1030,
	})
	// Bob invalid super-fast lap (should be excluded from validOnly=true and theoretical best)
	_, _, _ = st.InsertLap(ctx, LapInput{
		SessionID: "sess-1", DriverGuid: "90000008000000002", CarModel: "ks_ferrari_f2004", TrackID: "spa",
		LapMs: 110000, S1Ms: intPtr(28000), S2Ms: intPtr(45000), S3Ms: intPtr(37000),
		Cuts: 2, Valid: false, Grip: 0.99, RecordedAt: 1040,
	})

	lb, err := st.GetLeaderboard(ctx, LeaderboardQuery{
		TrackID: "spa", CarModel: "ks_ferrari_f2004", ValidOnly: true, Limit: 50,
	})
	if err != nil {
		t.Fatalf("get leaderboard: %v", err)
	}
	if len(lb.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(lb.Entries))
	}
	if lb.Entries[0].DriverGuid != "90000008000000001" || lb.Entries[0].GapMs != 0 {
		t.Fatalf("unexpected P1: %+v", lb.Entries[0])
	}
	if lb.Entries[1].DriverGuid != "90000008000000002" || lb.Entries[1].GapMs != 200 {
		t.Fatalf("unexpected P2: %+v", lb.Entries[1])
	}
	// Theoretical best = 31500 + 48900 + 37500 = 117900
	if lb.TheoreticalBest == nil || lb.TheoreticalBest.LapMs != 117900 {
		t.Fatalf("unexpected theoretical best: %+v", lb.TheoreticalBest)
	}

	recs, err := st.GetRecords(ctx)
	if err != nil || len(recs) != 1 || recs[0].LapMs != 118900 || recs[0].TotalLaps != 3 {
		t.Fatalf("unexpected records: %+v err=%v", recs, err)
	}

	tracks, err := st.ListTracks(ctx)
	if err != nil || len(tracks) != 1 || tracks[0].LapCount != 4 {
		t.Fatalf("unexpected tracks: %+v err=%v", tracks, err)
	}
	cars, err := st.ListCars(ctx)
	if err != nil || len(cars) != 1 || cars[0].LapCount != 4 {
		t.Fatalf("unexpected cars: %+v err=%v", cars, err)
	}

	drivers, err := st.ListDrivers(ctx)
	if err != nil || len(drivers) != 2 {
		t.Fatalf("unexpected drivers: %+v err=%v", drivers, err)
	}
	detail, err := st.GetDriverDetail(ctx, "90000008000000001")
	if err != nil || detail == nil || detail.Driver.ValidLaps != 2 || len(detail.PBs) != 1 || len(detail.Progression) != 2 {
		t.Fatalf("unexpected driver detail: %+v err=%v", detail, err)
	}

	_ = st.EndSession(ctx, "sess-1", 2000, "results/1.json")
	sessions, err := st.ListSessions(ctx, 10)
	if err != nil || len(sessions) != 1 || sessions[0].EndedAt == nil || *sessions[0].EndedAt != 2000 {
		t.Fatalf("unexpected sessions: %+v err=%v", sessions, err)
	}
	sessDetail, err := st.GetSessionDetail(ctx, "sess-1")
	if err != nil || sessDetail == nil || len(sessDetail.Classification) != 2 || len(sessDetail.Laps) != 4 {
		t.Fatalf("unexpected session detail: %+v err=%v", sessDetail, err)
	}

	// Track outline & settings roundtrip
	pts := []OutlinePoint{{X: 1, Z: 2, S: 0.1}, {X: 3, Z: 4, S: 0.5}}
	if err := st.SaveTrackOutline(ctx, "spa", pts, 3000); err != nil {
		t.Fatalf("save outline: %v", err)
	}
	gotPts, err := st.GetTrackOutline(ctx, "spa")
	if err != nil || len(gotPts) != 2 {
		t.Fatalf("get outline: %+v err=%v", gotPts, err)
	}
	if err := st.SetSetting(ctx, "sectors:spa", `[0.3, 0.7]`); err != nil {
		t.Fatalf("set setting: %v", err)
	}
	splits, err := st.GetTrackSectorSplits(ctx, "spa")
	if err != nil || splits[0] != 0.3 || splits[1] != 0.7 {
		t.Fatalf("unexpected splits: %v err=%v", splits, err)
	}
}

func TestMigrateCSPTrackIDs(t *testing.T) {
	ctx := context.Background()
	dbFile := t.TempDir() + "/migrate.db"
	st, err := Open(dbFile)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	// Seed legacy csp/2651/../spa rows and an existing normalized track row
	_, err = st.DB().ExecContext(ctx, `
		INSERT INTO tracks (id, name, length_m) VALUES ('spa', 'spa', 0), ('csp/2651/../spa', 'csp/2651/../spa', 0);
		INSERT INTO sessions (id, track_id, type, name, started_at) VALUES ('s-csp', 'csp/2651/../spa', 1, 'Practice', 1000);
		INSERT INTO laps (session_id, driver_guid, car_model, track_id, lap_ms, cuts, valid, grip, recorded_at, source)
		VALUES ('s-csp', 'g1', 'car1', 'csp/2651/../spa', 120000, 0, 1, 1.0, 1001, 'live');
		INSERT INTO track_outline (track_id, points_json, updated_at) VALUES ('csp/2651/../spa', '[{"x":1,"z":2,"s":0}]', 1001);
	`)
	if err != nil {
		t.Fatalf("seed legacy csp rows: %v", err)
	}
	_ = st.Close()

	// Re-open runs migrateCSPTrackIDs
	st2, err := Open(dbFile)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer st2.Close()

	tracks, err := st2.ListTracks(ctx)
	if err != nil || len(tracks) != 1 || tracks[0].ID != "spa" || tracks[0].LapCount != 1 {
		t.Fatalf("expected single normalized spa track with 1 lap, got %+v err=%v", tracks, err)
	}
	pts, err := st2.GetTrackOutline(ctx, "spa")
	if err != nil || len(pts) != 1 {
		t.Fatalf("expected migrated outline under spa, got %+v err=%v", pts, err)
	}
}
