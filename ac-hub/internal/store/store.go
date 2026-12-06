package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/trackid"
)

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

// Store wraps the SQLite database handle and provides typed data access.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) a SQLite database at dbPath, enables WAL mode, and applies schema DDL.
func Open(dbPath string) (*Store, error) {
	if dbPath == "" {
		return nil, fmt.Errorf("store: empty db path")
	}
	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file:") {
		dir := filepath.Dir(dbPath)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("store: mkdir %s: %w", dir, err)
			}
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("store: open sqlite: %w", err)
	}
	// Single open connection guarantees consistent PRAGMAs (including :memory: in tests) and avoids SQLITE_BUSY on writes.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(schemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: init schema: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrateCSPTrackIDs(context.Background()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: migrate csp track ids: %w", err)
	}
	return s, nil
}

// DB returns the underlying *sql.DB handle.
func (s *Store) DB() *sql.DB {
	return s.db
}

// Close closes the database handle.
func (s *Store) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// TrackID builds the canonical track identifier ("track|layout" or "track").
func TrackID(track, layout string) string {
	return trackid.Make(track, layout)
}

// SplitTrackID splits a canonical track identifier into (track, layout).
func SplitTrackID(trackID string) (string, string) {
	return trackid.Split(trackID)
}

// migrateCSPTrackIDs idempotently normalizes legacy "csp/<ver>/../" track_id rows
// across tracks, sessions, laps, and track_outline tables.
func (s *Store) migrateCSPTrackIDs(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT id FROM tracks WHERE id LIKE 'csp/%'
		UNION
		SELECT DISTINCT track_id FROM sessions WHERE track_id LIKE 'csp/%'
		UNION
		SELECT DISTINCT track_id FROM laps WHERE track_id LIKE 'csp/%'
		UNION
		SELECT DISTINCT track_id FROM track_outline WHERE track_id LIKE 'csp/%'
	`)
	if err != nil {
		return err
	}
	var rawIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		rawIDs = append(rawIDs, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	if len(rawIDs) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, rawID := range rawIDs {
		normID := trackid.NormalizeID(rawID)
		if normID == "" || normID == rawID {
			continue
		}

		// Ensure normalized track row exists (preserving any non-raw metadata if normID is new).
		var rawName string
		var rawLen int
		err := tx.QueryRowContext(ctx, `SELECT name, length_m FROM tracks WHERE id = ?`, rawID).Scan(&rawName, &rawLen)
		if err != nil || rawName == "" || rawName == rawID {
			rawName = normID
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tracks (id, name, length_m) VALUES (?, ?, ?)
			ON CONFLICT(id) DO NOTHING
		`, normID, rawName, rawLen); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `UPDATE sessions SET track_id = ? WHERE track_id = ?`, normID, rawID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE laps SET track_id = ? WHERE track_id = ?`, normID, rawID); err != nil {
			return err
		}

		var existsOutline int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM track_outline WHERE track_id = ?`, normID).Scan(&existsOutline); err != nil {
			return err
		}
		if existsOutline > 0 {
			if _, err := tx.ExecContext(ctx, `DELETE FROM track_outline WHERE track_id = ?`, rawID); err != nil {
				return err
			}
		} else {
			if _, err := tx.ExecContext(ctx, `UPDATE track_outline SET track_id = ? WHERE track_id = ?`, normID, rawID); err != nil {
				return err
			}
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE id = ?`, rawID); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *Store) UpsertDriver(ctx context.Context, guid, name string, seenAt int64) error {
	if guid == "" {
		return nil
	}
	if name == "" {
		name = guid
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO drivers (guid, name, first_seen, last_seen)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(guid) DO UPDATE SET
			name = CASE WHEN excluded.name != '' THEN excluded.name ELSE drivers.name END,
			last_seen = MAX(drivers.last_seen, excluded.last_seen)
	`, guid, name, seenAt, seenAt)
	return err
}

func (s *Store) UpsertCar(ctx context.Context, model, name, brand, skinsJSON string) error {
	if model == "" {
		return nil
	}
	if name == "" {
		name = model
	}
	if skinsJSON == "" {
		skinsJSON = "[]"
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO cars (model, name, brand, skins_json)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(model) DO UPDATE SET
			name = CASE WHEN excluded.name != '' AND excluded.name != excluded.model THEN excluded.name ELSE cars.name END,
			brand = CASE WHEN excluded.brand != '' THEN excluded.brand ELSE cars.brand END,
			skins_json = CASE WHEN excluded.skins_json != '[]' AND excluded.skins_json != '' THEN excluded.skins_json ELSE cars.skins_json END
	`, model, name, brand, skinsJSON)
	return err
}

func (s *Store) UpsertTrack(ctx context.Context, id, name string, lengthM int) error {
	if id == "" {
		return nil
	}
	if name == "" {
		name = id
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO tracks (id, name, length_m)
		VALUES (?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = CASE WHEN excluded.name != '' AND excluded.name != excluded.id THEN excluded.name ELSE tracks.name END,
			length_m = CASE WHEN excluded.length_m > 0 THEN excluded.length_m ELSE tracks.length_m END
	`, id, name, lengthM)
	return err
}

type SessionInput struct {
	ID          string
	TrackID     string
	Type        int
	Name        string
	StartedAt   int64
	DurationMin int
	Laps        int
	Weather     string
}

func (s *Store) CreateSession(ctx context.Context, in SessionInput) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (id, track_id, type, name, started_at, duration_min, laps, weather)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			track_id = excluded.track_id,
			type = excluded.type,
			name = excluded.name,
			duration_min = excluded.duration_min,
			laps = excluded.laps,
			weather = excluded.weather
	`, in.ID, in.TrackID, in.Type, in.Name, in.StartedAt, in.DurationMin, in.Laps, in.Weather)
	return err
}

func (s *Store) EndSession(ctx context.Context, id string, endedAt int64, resultsFile string) error {
	if id == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE sessions
		SET ended_at = ?, results_file = CASE WHEN ? != '' THEN ? ELSE results_file END
		WHERE id = ?
	`, endedAt, resultsFile, resultsFile, id)
	return err
}

type LapInput struct {
	SessionID          string
	DriverGuid         string
	CarModel           string
	TrackID            string
	LapMs              int
	S1Ms               *int
	S2Ms               *int
	S3Ms               *int
	SectorsEstimated   bool
	Cuts               int
	Valid              bool
	Grip               float64
	MaxSpeedKmh        float64
	RecordedAt         int64
	Source             string
	InvalidatedByAdmin bool
	ExternalKey        string
}

// InsertLap inserts a lap row. If ExternalKey is non-empty and already exists, it returns (0, false, nil).
func (s *Store) InsertLap(ctx context.Context, in LapInput) (int64, bool, error) {
	if in.Source == "" {
		in.Source = "live"
	}
	var extKey sql.NullString
	if in.ExternalKey != "" {
		extKey = sql.NullString{String: in.ExternalKey, Valid: true}
	}
	estInt := 0
	if in.SectorsEstimated {
		estInt = 1
	}
	validInt := 0
	if in.Valid {
		validInt = 1
	}
	invInt := 0
	if in.InvalidatedByAdmin {
		invInt = 1
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO laps (
			session_id, driver_guid, car_model, track_id,
			lap_ms, s1_ms, s2_ms, s3_ms, sectors_estimated,
			cuts, valid, grip, max_speed_kmh, recorded_at,
			source, invalidated_by_admin, external_key
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(external_key) WHERE external_key IS NOT NULL DO NOTHING
	`,
		in.SessionID, in.DriverGuid, in.CarModel, in.TrackID,
		in.LapMs, nullableInt(in.S1Ms), nullableInt(in.S2Ms), nullableInt(in.S3Ms), estInt,
		in.Cuts, validInt, in.Grip, in.MaxSpeedKmh, in.RecordedAt,
		in.Source, invInt, extKey,
	)
	if err != nil {
		return 0, false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	if affected == 0 {
		return 0, false, nil
	}
	id, err := res.LastInsertId()
	return id, true, err
}

func nullableInt(v *int) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*v), Valid: true}
}

type OutlinePoint struct {
	X float64 `json:"x"`
	Z float64 `json:"z"`
	S float64 `json:"s"`
}

func (s *Store) SaveTrackOutline(ctx context.Context, trackID string, points []OutlinePoint, updatedAt int64) error {
	raw, err := json.Marshal(points)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO track_outline (track_id, points_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(track_id) DO UPDATE SET
			points_json = excluded.points_json,
			updated_at = excluded.updated_at
	`, trackID, string(raw), updatedAt)
	return err
}

func (s *Store) GetTrackOutline(ctx context.Context, trackID string) ([]OutlinePoint, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT points_json FROM track_outline WHERE track_id = ?`, trackID).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var pts []OutlinePoint
	if err := json.Unmarshal([]byte(raw), &pts); err != nil {
		return nil, err
	}
	return pts, nil
}

func (s *Store) GetSetting(ctx context.Context, key string) (string, bool, error) {
	var val string
	err := s.db.QueryRowContext(ctx, `SELECT value_json FROM settings WHERE key = ?`, key).Scan(&val)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return val, true, nil
}

func (s *Store) SetSetting(ctx context.Context, key, valueJSON string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO settings (key, value_json)
		VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json
	`, key, valueJSON)
	return err
}

// GetTrackSectorSplits reads `sectors:<trackID>` from settings, returning [s1End, s2End].
// Falls back to [1/3, 2/3] when unset or invalid.
func (s *Store) GetTrackSectorSplits(ctx context.Context, trackID string) ([2]float64, error) {
	defaults := [2]float64{1.0 / 3.0, 2.0 / 3.0}
	if trackID == "" {
		return defaults, nil
	}
	raw, ok, err := s.GetSetting(ctx, "sectors:"+trackID)
	if err != nil || !ok {
		return defaults, err
	}
	var arr []float64
	if err := json.Unmarshal([]byte(raw), &arr); err != nil || len(arr) != 2 {
		return defaults, nil
	}
	if arr[0] <= 0 || arr[1] <= arr[0] || arr[1] >= 1 {
		return defaults, nil
	}
	return [2]float64{arr[0], arr[1]}, nil
}

type NotifierConfig struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	URL     string   `json:"url"`
	Token   string   `json:"token"`
	Target  string   `json:"target"`
	Events  []string `json:"events"`
	Enabled bool     `json:"enabled"`
}

func (s *Store) ListEnabledNotifiers(ctx context.Context) ([]NotifierConfig, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, kind, url, token, target, events_json, enabled
		FROM notifiers
		WHERE enabled = 1
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []NotifierConfig
	for rows.Next() {
		var n NotifierConfig
		var eventsJSON string
		var enabledInt int
		if err := rows.Scan(&n.ID, &n.Kind, &n.URL, &n.Token, &n.Target, &eventsJSON, &enabledInt); err != nil {
			return nil, err
		}
		n.Enabled = enabledInt != 0
		_ = json.Unmarshal([]byte(eventsJSON), &n.Events)
		out = append(out, n)
	}
	return out, rows.Err()
}
