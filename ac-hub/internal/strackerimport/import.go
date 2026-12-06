package strackerimport

import (
	"database/sql"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/trackid"
)

const missingSectorSentinelMs = 86400000

// Stats summarizes entities processed and laps imported during a Stracker import run.
type Stats struct {
	Drivers      int
	Tracks       int
	Cars         int
	Sessions     int
	LapsImported int
	LapsSkipped  int
}

const schemaSQL = `
PRAGMA journal_mode=WAL;
PRAGMA synchronous=NORMAL;
PRAGMA busy_timeout=5000;
PRAGMA foreign_keys=ON;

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
CREATE INDEX IF NOT EXISTS idx_laps_board ON laps(track_id, car_model, valid, invalidated_by_admin, lap_ms);
CREATE INDEX IF NOT EXISTS idx_laps_driver ON laps(driver_guid, recorded_at DESC);
CREATE INDEX IF NOT EXISTS idx_laps_session ON laps(session_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_laps_ext ON laps(external_key) WHERE external_key IS NOT NULL;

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

// Run imports drivers, tracks, cars, sessions, and laps from a Stracker SQLite database
// into the AC Hub SQLite database idempotently.
func Run(hubDBPath string, strackerDBPath string) (Stats, error) {
	var stats Stats

	if strings.TrimSpace(hubDBPath) == "" {
		return stats, fmt.Errorf("hub db path is required")
	}
	if strings.TrimSpace(strackerDBPath) == "" {
		return stats, fmt.Errorf("stracker db path is required")
	}
	if _, err := os.Stat(strackerDBPath); err != nil {
		return stats, fmt.Errorf("stat stracker db %q: %w", strackerDBPath, err)
	}

	if hubDBPath != ":memory:" && !strings.HasPrefix(hubDBPath, "file:") {
		if dir := filepath.Dir(hubDBPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return stats, fmt.Errorf("create hub db directory: %w", err)
			}
		}
	}

	hubDB, err := sql.Open("sqlite", hubDBPath)
	if err != nil {
		return stats, fmt.Errorf("open hub db: %w", err)
	}
	defer hubDB.Close()
	hubDB.SetMaxOpenConns(1)

	if _, err := hubDB.Exec(schemaSQL); err != nil {
		return stats, fmt.Errorf("initialize hub schema: %w", err)
	}

	srcDSN, err := readOnlyFileURI(strackerDBPath)
	if err != nil {
		return stats, fmt.Errorf("build stracker read-only uri: %w", err)
	}
	srcDB, err := sql.Open("sqlite", srcDSN)
	if err != nil {
		return stats, fmt.Errorf("open stracker db: %w", err)
	}
	defer srcDB.Close()
	srcDB.SetMaxOpenConns(1)

	if _, err := srcDB.Exec(`PRAGMA query_only = ON; PRAGMA busy_timeout = 5000;`); err != nil {
		return stats, fmt.Errorf("configure stracker read-only pragma: %w", err)
	}

	tx, err := hubDB.Begin()
	if err != nil {
		return stats, fmt.Errorf("begin hub transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	driversCount, err := importDrivers(tx, srcDB)
	if err != nil {
		return stats, fmt.Errorf("import drivers: %w", err)
	}
	stats.Drivers = driversCount

	tracksCount, err := importTracks(tx, srcDB)
	if err != nil {
		return stats, fmt.Errorf("import tracks: %w", err)
	}
	stats.Tracks = tracksCount

	carsCount, err := importCars(tx, srcDB)
	if err != nil {
		return stats, fmt.Errorf("import cars: %w", err)
	}
	stats.Cars = carsCount

	sessionsCount, err := importSessions(tx, srcDB)
	if err != nil {
		return stats, fmt.Errorf("import sessions: %w", err)
	}
	stats.Sessions = sessionsCount

	imported, skipped, err := importLaps(tx, srcDB)
	if err != nil {
		return stats, fmt.Errorf("import laps: %w", err)
	}
	stats.LapsImported = imported
	stats.LapsSkipped = skipped

	if err := tx.Commit(); err != nil {
		return stats, fmt.Errorf("commit import transaction: %w", err)
	}

	return stats, nil
}

func readOnlyFileURI(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	slash := filepath.ToSlash(abs)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	u := url.URL{
		Scheme:   "file",
		Path:     slash,
		RawQuery: "mode=ro",
	}
	return u.String(), nil
}

// NormalizeTrackID converts Stracker's Tracks.Track value (which may include a
// "csp/<ver>/../" prefix or "-" / "/" layout separator) into AC Hub's "track"
// or "track|layout" format.
func NormalizeTrackID(raw string) string {
	s := trackid.StripCSP(raw)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "|") {
		parts := strings.SplitN(s, "|", 2)
		if parts[1] == "" {
			return parts[0]
		}
		return parts[0] + "|" + parts[1]
	}
	if strings.Contains(s, "/") {
		parts := strings.SplitN(s, "/", 2)
		if parts[1] == "" {
			return parts[0]
		}
		return parts[0] + "|" + parts[1]
	}
	if s != "trento-bondone" && strings.Contains(s, "-") {
		parts := strings.SplitN(s, "-", 2)
		if parts[0] != "" && parts[1] != "" {
			return parts[0] + "|" + parts[1]
		}
	}
	return s
}

func driverGUID(playerID int64, rawGUID sql.NullString) string {
	if rawGUID.Valid {
		if g := strings.TrimSpace(rawGUID.String); g != "" {
			return g
		}
	}
	return fmt.Sprintf("stracker-player-%d", playerID)
}

func mapSessionType(raw string) int {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "practice":
		return 1
	case "qualify", "qualifying":
		return 2
	case "race":
		return 3
	case "drag":
		return 4
	case "drift":
		return 5
	default:
		return 1
	}
}

func normalizeSectorMs(v sql.NullInt64) sql.NullInt64 {
	if !v.Valid || v.Int64 <= 0 || v.Int64 >= missingSectorSentinelMs {
		return sql.NullInt64{}
	}
	return v
}

func importDrivers(tx *sql.Tx, srcDB *sql.DB) (int, error) {
	rows, err := srcDB.Query(`
		SELECT
			p.PlayerId,
			p.SteamGuid,
			p.Name,
			COALESCE(MIN(NULLIF(l.Timestamp, 0)), MIN(NULLIF(s.StartTimeDate, 0)), 0) AS first_seen,
			COALESCE(MAX(NULLIF(l.Timestamp, 0)), MAX(NULLIF(s.StartTimeDate, 0)), 0) AS last_seen
		FROM Players p
		LEFT JOIN PlayerInSession pis ON pis.PlayerId = p.PlayerId
		LEFT JOIN Session s ON s.SessionId = pis.SessionId
		LEFT JOIN Lap l ON l.PlayerInSessionId = pis.PlayerInSessionId
		GROUP BY p.PlayerId, p.SteamGuid, p.Name
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	stmt, err := tx.Prepare(`
		INSERT INTO drivers(guid, name, first_seen, last_seen)
		VALUES(?, ?, ?, ?)
		ON CONFLICT(guid) DO UPDATE SET
			name = CASE WHEN excluded.name != '' THEN excluded.name ELSE drivers.name END,
			first_seen = CASE
				WHEN drivers.first_seen = 0 THEN excluded.first_seen
				WHEN excluded.first_seen > 0 AND excluded.first_seen < drivers.first_seen THEN excluded.first_seen
				ELSE drivers.first_seen
			END,
			last_seen = MAX(drivers.last_seen, excluded.last_seen)
	`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	count := 0
	for rows.Next() {
		var playerID int64
		var rawGUID, rawName sql.NullString
		var firstSeen, lastSeen int64
		if err := rows.Scan(&playerID, &rawGUID, &rawName, &firstSeen, &lastSeen); err != nil {
			return 0, err
		}
		guid := driverGUID(playerID, rawGUID)
		name := strings.TrimSpace(rawName.String)
		if name == "" {
			name = guid
		}
		if _, err := stmt.Exec(guid, name, firstSeen, lastSeen); err != nil {
			return 0, err
		}
		count++
	}
	return count, rows.Err()
}

func importTracks(tx *sql.Tx, srcDB *sql.DB) (int, error) {
	rows, err := srcDB.Query(`
		SELECT Track, UiTrackName, Length
		FROM Tracks
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	stmt, err := tx.Prepare(`
		INSERT INTO tracks(id, name, length_m)
		VALUES(?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = CASE
				WHEN tracks.name = '' OR tracks.name = tracks.id THEN excluded.name
				ELSE tracks.name
			END,
			length_m = CASE
				WHEN tracks.length_m = 0 THEN excluded.length_m
				ELSE tracks.length_m
			END
	`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	seen := make(map[string]struct{})
	for rows.Next() {
		var rawTrack sql.NullString
		var uiName sql.NullString
		var length sql.NullFloat64
		if err := rows.Scan(&rawTrack, &uiName, &length); err != nil {
			return 0, err
		}
		trackID := NormalizeTrackID(rawTrack.String)
		if trackID == "" {
			continue
		}
		name := strings.TrimSpace(uiName.String)
		if name == "" {
			name = trackID
		}
		lengthM := 0
		if length.Valid && length.Float64 > 0 {
			lengthM = int(math.Round(length.Float64))
		}
		if _, err := stmt.Exec(trackID, name, lengthM); err != nil {
			return 0, err
		}
		seen[trackID] = struct{}{}
	}
	return len(seen), rows.Err()
}

func importCars(tx *sql.Tx, srcDB *sql.DB) (int, error) {
	rows, err := srcDB.Query(`
		SELECT Car, UiCarName, Brand
		FROM Cars
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	stmt, err := tx.Prepare(`
		INSERT INTO cars(model, name, brand, skins_json)
		VALUES(?, ?, ?, '[]')
		ON CONFLICT(model) DO UPDATE SET
			name = CASE
				WHEN cars.name = '' OR cars.name = cars.model THEN excluded.name
				ELSE cars.name
			END,
			brand = CASE
				WHEN cars.brand = '' THEN excluded.brand
				ELSE cars.brand
			END
	`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	count := 0
	for rows.Next() {
		var rawModel, uiName, brand sql.NullString
		if err := rows.Scan(&rawModel, &uiName, &brand); err != nil {
			return 0, err
		}
		model := strings.TrimSpace(rawModel.String)
		if model == "" {
			continue
		}
		name := strings.TrimSpace(uiName.String)
		if name == "" {
			name = model
		}
		if _, err := stmt.Exec(model, name, strings.TrimSpace(brand.String)); err != nil {
			return 0, err
		}
		count++
	}
	return count, rows.Err()
}

func importSessions(tx *sql.Tx, srcDB *sql.DB) (int, error) {
	rows, err := srcDB.Query(`
		SELECT
			s.SessionId,
			t.Track,
			s.SessionType,
			s.NumberOfLaps,
			s.Duration,
			s.StartTimeDate,
			s.EndTimeDate
		FROM Session s
		JOIN Tracks t ON t.TrackId = s.TrackId
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	stmt, err := tx.Prepare(`
		INSERT INTO sessions(id, track_id, type, name, started_at, ended_at, duration_min, laps, weather, results_file)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, '', '')
		ON CONFLICT(id) DO UPDATE SET
			track_id = excluded.track_id,
			type = excluded.type,
			name = excluded.name,
			started_at = excluded.started_at,
			ended_at = COALESCE(excluded.ended_at, sessions.ended_at),
			duration_min = excluded.duration_min,
			laps = excluded.laps
	`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	count := 0
	for rows.Next() {
		var sessionID int64
		var rawTrack, rawType sql.NullString
		var numLaps, duration, startTS, endTS sql.NullInt64
		if err := rows.Scan(&sessionID, &rawTrack, &rawType, &numLaps, &duration, &startTS, &endTS); err != nil {
			return 0, err
		}
		id := fmt.Sprintf("stracker-sess-%d", sessionID)
		trackID := NormalizeTrackID(rawTrack.String)
		sessTypeStr := strings.TrimSpace(rawType.String)
		if sessTypeStr == "" {
			sessTypeStr = "Session"
		}
		var endedAt sql.NullInt64
		if endTS.Valid && endTS.Int64 > 0 {
			endedAt = sql.NullInt64{Int64: endTS.Int64, Valid: true}
		}
		if _, err := stmt.Exec(
			id,
			trackID,
			mapSessionType(sessTypeStr),
			sessTypeStr,
			startTS.Int64,
			endedAt,
			duration.Int64,
			numLaps.Int64,
		); err != nil {
			return 0, err
		}
		count++
	}
	return count, rows.Err()
}

func importLaps(tx *sql.Tx, srcDB *sql.DB) (imported int, skipped int, err error) {
	rows, err := srcDB.Query(`
		SELECT
			l.LapId,
			s.SessionId,
			p.PlayerId,
			p.SteamGuid,
			c.Car,
			t.Track,
			l.LapTime,
			l.SectorTime0,
			l.SectorTime1,
			l.SectorTime2,
			l.Cuts,
			l.Valid,
			l.GripLevel,
			l.MaxSpeed_KMH,
			l.Timestamp,
			s.StartTimeDate
		FROM Lap l
		JOIN PlayerInSession pis ON pis.PlayerInSessionId = l.PlayerInSessionId
		JOIN Players p ON p.PlayerId = pis.PlayerId
		JOIN Cars c ON c.CarId = pis.CarId
		JOIN Session s ON s.SessionId = pis.SessionId
		JOIN Tracks t ON t.TrackId = s.TrackId
		ORDER BY l.LapId ASC
	`)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	stmt, err := tx.Prepare(`
		INSERT INTO laps(
			session_id, driver_guid, car_model, track_id, lap_ms,
			s1_ms, s2_ms, s3_ms, sectors_estimated,
			cuts, valid, grip, max_speed_kmh, recorded_at,
			source, invalidated_by_admin, external_key
		)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, ?, 'stracker', 0, ?)
		ON CONFLICT(external_key) WHERE external_key IS NOT NULL DO NOTHING
	`)
	if err != nil {
		return 0, 0, err
	}
	defer stmt.Close()

	for rows.Next() {
		var lapID, sessionID, playerID int64
		var rawGUID, rawCar, rawTrack sql.NullString
		var lapTime sql.NullInt64
		var s0, s1, s2 sql.NullInt64
		var cuts, validFlag, ts, sessStart sql.NullInt64
		var grip, maxSpeed sql.NullFloat64

		if err := rows.Scan(
			&lapID, &sessionID, &playerID, &rawGUID, &rawCar, &rawTrack,
			&lapTime, &s0, &s1, &s2,
			&cuts, &validFlag, &grip, &maxSpeed, &ts, &sessStart,
		); err != nil {
			return 0, 0, err
		}

		if !lapTime.Valid || lapTime.Int64 <= 0 {
			skipped++
			continue
		}

		sessionKey := fmt.Sprintf("stracker-sess-%d", sessionID)
		guid := driverGUID(playerID, rawGUID)
		carModel := strings.TrimSpace(rawCar.String)
		trackID := NormalizeTrackID(rawTrack.String)
		extKey := fmt.Sprintf("stracker:%d", lapID)

		valid := 0
		if validFlag.Valid && (validFlag.Int64 == 1 || validFlag.Int64 == 2) {
			valid = 1
		}

		gripVal := 1.0
		if grip.Valid && grip.Float64 > 0 {
			gripVal = grip.Float64
		}

		maxSpeedVal := 0.0
		if maxSpeed.Valid && maxSpeed.Float64 > 0 {
			maxSpeedVal = maxSpeed.Float64
		}

		recordedAt := ts.Int64
		if recordedAt <= 0 {
			recordedAt = sessStart.Int64
		}

		res, err := stmt.Exec(
			sessionKey,
			guid,
			carModel,
			trackID,
			lapTime.Int64,
			normalizeSectorMs(s0),
			normalizeSectorMs(s1),
			normalizeSectorMs(s2),
			cuts.Int64,
			valid,
			gripVal,
			maxSpeedVal,
			recordedAt,
			extKey,
		)
		if err != nil {
			return 0, 0, err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return 0, 0, err
		}
		if affected > 0 {
			imported++
		} else {
			skipped++
		}
	}
	return imported, skipped, rows.Err()
}
