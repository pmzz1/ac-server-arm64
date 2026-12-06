package strackerimport

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestNormalizeTrackID(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"spa", "spa"},
		{"csp/2651/../spa", "spa"},
		{"csp/2651/../ks_nordschleife-touristenfahrten", "ks_nordschleife|touristenfahrten"},
		{"csp/2651/../ks_nordschleife/touristenfahrten", "ks_nordschleife|touristenfahrten"},
		{"ks_nordschleife-touristenfahrten", "ks_nordschleife|touristenfahrten"},
		{"ks_nordschleife/touristenfahrten", "ks_nordschleife|touristenfahrten"},
		{"ks_nordschleife|touristenfahrten", "ks_nordschleife|touristenfahrten"},
		{"trento-bondone", "trento-bondone"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := NormalizeTrackID(tc.in); got != tc.want {
			t.Errorf("NormalizeTrackID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func createMockStrackerDB(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open mock stracker db: %v", err)
	}
	defer db.Close()

	stmts := `
	CREATE TABLE Players (
		PlayerId INTEGER PRIMARY KEY,
		SteamGuid TEXT,
		Name TEXT,
		ArtInt INTEGER DEFAULT 0
	);
	CREATE TABLE Tracks (
		TrackId INTEGER PRIMARY KEY,
		Track TEXT,
		UiTrackName TEXT,
		Length REAL
	);
	CREATE TABLE Cars (
		CarId INTEGER PRIMARY KEY,
		Car TEXT,
		UiCarName TEXT,
		Brand TEXT
	);
	CREATE TABLE Session (
		SessionId INTEGER PRIMARY KEY,
		TrackId INTEGER,
		SessionType TEXT,
		Multiplayer INTEGER,
		NumberOfLaps INTEGER,
		Duration INTEGER,
		ServerIpPort TEXT,
		StartTimeDate INTEGER,
		EndTimeDate INTEGER
	);
	CREATE TABLE PlayerInSession (
		PlayerInSessionId INTEGER PRIMARY KEY,
		SessionId INTEGER,
		PlayerId INTEGER,
		CarId INTEGER
	);
	CREATE TABLE Lap (
		LapId INTEGER PRIMARY KEY,
		PlayerInSessionId INTEGER,
		LapTime INTEGER,
		SectorTime0 INTEGER,
		SectorTime1 INTEGER,
		SectorTime2 INTEGER,
		Valid INTEGER,
		Timestamp INTEGER,
		MaxSpeed_KMH REAL,
		Cuts INTEGER,
		GripLevel REAL
	);

	INSERT INTO Players(PlayerId, SteamGuid, Name, ArtInt) VALUES
		(1, '90000008000000001', 'DriverOne', 0),
		(2, 'sha256#0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef', 'Player', 0),
		(3, '', 'NoGuidDriver', 0);

	INSERT INTO Tracks(TrackId, Track, UiTrackName, Length) VALUES
		(1, 'csp/2651/../spa', NULL, NULL),
		(2, 'ks_nordschleife-touristenfahrten', 'Nordschleife Touristenfahrten', 19100.4),
		(3, 'imola/gp', 'Imola GP', 4909.0);

	INSERT INTO Cars(CarId, Car, UiCarName, Brand) VALUES
		(1, 'ks_ferrari_f2004', NULL, NULL),
		(2, 'lotus_evora_gtc', 'Lotus Evora GTC', 'Lotus');

	INSERT INTO Session(SessionId, TrackId, SessionType, Multiplayer, NumberOfLaps, Duration, ServerIpPort, StartTimeDate, EndTimeDate) VALUES
		(1, 1, 'Practice', 1, 0, 60, '127.0.0.1:9600', 1733500000, 0),
		(2, 2, 'Qualify', 1, 0, 15, '127.0.0.1:9600', 1733503600, 1733504500),
		(3, 3, 'Race', 1, 10, 0, '127.0.0.1:9600', 1733505000, 1733506200);

	INSERT INTO PlayerInSession(PlayerInSessionId, SessionId, PlayerId, CarId) VALUES
		(1, 1, 2, 1),
		(2, 2, 1, 2),
		(3, 3, 3, 2);

	INSERT INTO Lap(LapId, PlayerInSessionId, LapTime, SectorTime0, SectorTime1, SectorTime2, Valid, Timestamp, MaxSpeed_KMH, Cuts, GripLevel) VALUES
		(1, 2, 118000, 31000, 48000, 39000, 1, 1733503800, 265.5, 0, 0.98),
		(2, 1, 140873, 86400000, 86400000, 86400000, 0, 1733500500, 285.07, 3, 1.0),
		(3, 3, 112500, NULL, -1, 0, 2, 1733505300, 240.0, 0, 0.99),
		(4, 3, 0, NULL, NULL, NULL, 0, 1733505400, 0.0, 0, 0.99);
	`
	if _, err := db.Exec(stmts); err != nil {
		t.Fatalf("seed mock stracker db: %v", err)
	}
}

func TestRunAndIdempotency(t *testing.T) {
	dir := t.TempDir()
	srcDB := filepath.Join(dir, "stracker.db3")
	hubDB := filepath.Join(dir, "achub.db")
	createMockStrackerDB(t, srcDB)

	stats1, err := Run(hubDB, srcDB)
	if err != nil {
		t.Fatalf("first Run failed: %v", err)
	}
	if stats1.Drivers != 3 || stats1.Tracks != 3 || stats1.Cars != 2 || stats1.Sessions != 3 {
		t.Fatalf("unexpected entity counts: %+v", stats1)
	}
	if stats1.LapsImported != 3 || stats1.LapsSkipped != 1 {
		t.Fatalf("unexpected first lap stats: %+v", stats1)
	}

	// Second run must be idempotent: 0 imported, all 4 source rows skipped.
	stats2, err := Run(hubDB, srcDB)
	if err != nil {
		t.Fatalf("second Run failed: %v", err)
	}
	if stats2.LapsImported != 0 || stats2.LapsSkipped != 4 {
		t.Fatalf("expected idempotent second run (0 imported, 4 skipped), got %+v", stats2)
	}

	db, err := sql.Open("sqlite", hubDB)
	if err != nil {
		t.Fatalf("open hub db: %v", err)
	}
	defer db.Close()

	var lapCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM laps`).Scan(&lapCount); err != nil {
		t.Fatalf("count laps: %v", err)
	}
	if lapCount != 3 {
		t.Fatalf("expected 3 laps after two runs, got %d", lapCount)
	}

	// Verify normalized track IDs and fallback track name.
	var trackName string
	var lengthM int
	if err := db.QueryRow(`SELECT name, length_m FROM tracks WHERE id = 'spa'`).Scan(&trackName, &lengthM); err != nil {
		t.Fatalf("query spa track: %v", err)
	}
	if trackName != "spa" || lengthM != 0 {
		t.Fatalf("unexpected spa track row: name=%q length_m=%d", trackName, lengthM)
	}
	if err := db.QueryRow(`SELECT length_m FROM tracks WHERE id = 'ks_nordschleife|touristenfahrten'`).Scan(&lengthM); err != nil {
		t.Fatalf("query nordschleife track: %v", err)
	}
	if lengthM != 19100 {
		t.Fatalf("expected length_m=19100, got %d", lengthM)
	}

	// Verify session ended_at NULL when EndTimeDate == 0.
	var endedAt sql.NullInt64
	var sessType int
	if err := db.QueryRow(`SELECT type, ended_at FROM sessions WHERE id = 'stracker-sess-1'`).Scan(&sessType, &endedAt); err != nil {
		t.Fatalf("query session 1: %v", err)
	}
	if sessType != 1 || endedAt.Valid {
		t.Fatalf("unexpected session 1: type=%d endedAt=%+v", sessType, endedAt)
	}

	// Verify Lap 1 has valid sectors.
	var s1, s2, s3 sql.NullInt64
	var valid, cuts, sectorsEst int
	var source, extKey string
	if err := db.QueryRow(`
		SELECT s1_ms, s2_ms, s3_ms, valid, cuts, sectors_estimated, source, external_key
		FROM laps WHERE external_key = 'stracker:1'
	`).Scan(&s1, &s2, &s3, &valid, &cuts, &sectorsEst, &source, &extKey); err != nil {
		t.Fatalf("query lap 1: %v", err)
	}
	if !s1.Valid || s1.Int64 != 31000 || !s2.Valid || s2.Int64 != 48000 || !s3.Valid || s3.Int64 != 39000 {
		t.Fatalf("unexpected lap 1 sectors: s1=%+v s2=%+v s3=%+v", s1, s2, s3)
	}
	if valid != 1 || cuts != 0 || sectorsEst != 0 || source != "stracker" {
		t.Fatalf("unexpected lap 1 flags: valid=%d cuts=%d est=%d source=%q", valid, cuts, sectorsEst, source)
	}

	// Verify Lap 2 sentinel sectors (86400000) become NULL and cuts=3, valid=0.
	var lapMs int
	if err := db.QueryRow(`
		SELECT lap_ms, s1_ms, s2_ms, s3_ms, valid, cuts
		FROM laps WHERE external_key = 'stracker:2'
	`).Scan(&lapMs, &s1, &s2, &s3, &valid, &cuts); err != nil {
		t.Fatalf("query lap 2: %v", err)
	}
	if lapMs != 140873 || s1.Valid || s2.Valid || s3.Valid || valid != 0 || cuts != 3 {
		t.Fatalf("unexpected lap 2: lapMs=%d s1=%+v s2=%+v s3=%+v valid=%d cuts=%d", lapMs, s1, s2, s3, valid, cuts)
	}

	// Verify Lap 3 Stracker Valid=2 maps to valid=1 and empty SteamGuid gets deterministic fallback.
	var driverGUID string
	if err := db.QueryRow(`
		SELECT driver_guid, valid FROM laps WHERE external_key = 'stracker:3'
	`).Scan(&driverGUID, &valid); err != nil {
		t.Fatalf("query lap 3: %v", err)
	}
	if driverGUID != "stracker-player-3" || valid != 1 {
		t.Fatalf("unexpected lap 3: driver_guid=%q valid=%d", driverGUID, valid)
	}
}
