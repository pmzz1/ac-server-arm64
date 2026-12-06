package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type TrackSummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	LengthM  int    `json:"lengthM"`
	LapCount int    `json:"lapCount"`
}

type CarSummary struct {
	Model    string `json:"model"`
	Name     string `json:"name"`
	Brand    string `json:"brand"`
	LapCount int    `json:"lapCount"`
}

type TheoreticalBest struct {
	LapMs int `json:"lapMs"`
	S1Ms  int `json:"s1Ms"`
	S2Ms  int `json:"s2Ms"`
	S3Ms  int `json:"s3Ms"`
}

type LeaderboardEntry struct {
	Rank               int     `json:"rank"`
	LapID              int64   `json:"lapId"`
	DriverGuid         string  `json:"driverGuid"`
	DriverName         string  `json:"driverName"`
	CarModel           string  `json:"carModel"`
	CarName            string  `json:"carName"`
	TrackID            string  `json:"trackId"`
	LapMs              int     `json:"lapMs"`
	GapMs              int     `json:"gapMs"`
	S1Ms               *int    `json:"s1Ms"`
	S2Ms               *int    `json:"s2Ms"`
	S3Ms               *int    `json:"s3Ms"`
	SectorsEstimated   bool    `json:"sectorsEstimated"`
	Cuts               int     `json:"cuts"`
	Valid              bool    `json:"valid"`
	Grip               float64 `json:"grip"`
	MaxSpeedKmh        float64 `json:"maxSpeedKmh"`
	RecordedAt         int64   `json:"recordedAt"`
	Source             string  `json:"source"`
	InvalidatedByAdmin bool    `json:"invalidatedByAdmin"`
}

type LeaderboardResponse struct {
	TrackID         string             `json:"trackId"`
	CarModel        string             `json:"carModel"`
	TheoreticalBest *TheoreticalBest   `json:"theoreticalBest"`
	Entries         []LeaderboardEntry `json:"entries"`
}

type LeaderboardQuery struct {
	TrackID   string
	CarModel  string
	Period    string
	ValidOnly bool
	Limit     int
}

type RecordEntry struct {
	TrackID    string `json:"trackId"`
	TrackName  string `json:"trackName"`
	CarModel   string `json:"carModel"`
	CarName    string `json:"carName"`
	DriverGuid string `json:"driverGuid"`
	DriverName string `json:"driverName"`
	LapMs      int    `json:"lapMs"`
	RecordedAt int64  `json:"recordedAt"`
	TotalLaps  int    `json:"totalLaps"`
}

type DriverSummary struct {
	Guid      string `json:"guid"`
	Name      string `json:"name"`
	TotalLaps int    `json:"totalLaps"`
	ValidLaps int    `json:"validLaps"`
	BestTrack string `json:"bestTrack"`
	LastSeen  int64  `json:"lastSeen"`
}

type DriverInfo struct {
	Guid      string `json:"guid"`
	Name      string `json:"name"`
	FirstSeen int64  `json:"firstSeen"`
	LastSeen  int64  `json:"lastSeen"`
	TotalLaps int    `json:"totalLaps"`
	ValidLaps int    `json:"validLaps"`
}

type ProgressionPoint struct {
	RecordedAt int64  `json:"recordedAt"`
	LapMs      int    `json:"lapMs"`
	Valid      bool   `json:"valid"`
	TrackID    string `json:"trackId"`
	CarModel   string `json:"carModel"`
}

type DriverDetail struct {
	Driver      DriverInfo         `json:"driver"`
	PBs         []LeaderboardEntry `json:"pbs"`
	RecentLaps  []LeaderboardEntry `json:"recentLaps"`
	Progression []ProgressionPoint `json:"progression"`
}

type SessionSummary struct {
	ID          string `json:"id"`
	TrackID     string `json:"trackId"`
	TrackName   string `json:"trackName"`
	Type        int    `json:"type"`
	Name        string `json:"name"`
	StartedAt   int64  `json:"startedAt"`
	EndedAt     *int64 `json:"endedAt"`
	LapCount    int    `json:"lapCount"`
	DriverCount int    `json:"driverCount"`
}

type SessionInfoDetail struct {
	ID          string `json:"id"`
	TrackID     string `json:"trackId"`
	TrackName   string `json:"trackName"`
	Type        int    `json:"type"`
	Name        string `json:"name"`
	StartedAt   int64  `json:"startedAt"`
	EndedAt     *int64 `json:"endedAt"`
	DurationMin int    `json:"durationMin"`
	Laps        int    `json:"laps"`
	Weather     string `json:"weather"`
	ResultsFile string `json:"resultsFile"`
}

type SessionClassificationEntry struct {
	Rank       int    `json:"rank"`
	DriverGuid string `json:"driverGuid"`
	DriverName string `json:"driverName"`
	CarModel   string `json:"carModel"`
	CarName    string `json:"carName"`
	BestLapMs  int    `json:"bestLapMs"`
	TotalLaps  int    `json:"totalLaps"`
	ValidLaps  int    `json:"validLaps"`
	Cuts       int    `json:"cuts"`
	GapMs      int    `json:"gapMs"`
}

type SessionDetail struct {
	Session        SessionInfoDetail            `json:"session"`
	Classification []SessionClassificationEntry `json:"classification"`
	Laps           []LeaderboardEntry           `json:"laps"`
}

func (s *Store) GetCarName(ctx context.Context, model string) string {
	var name string
	err := s.db.QueryRowContext(ctx, `SELECT name FROM cars WHERE model = ?`, model).Scan(&name)
	if err != nil || name == "" {
		return model
	}
	return name
}

func (s *Store) GetTrackName(ctx context.Context, trackID string) string {
	var name string
	err := s.db.QueryRowContext(ctx, `SELECT name FROM tracks WHERE id = ?`, trackID).Scan(&name)
	if err != nil || name == "" {
		return trackID
	}
	return name
}

// GetBestLapForDriverCombo returns the driver's fastest valid non-invalidated lap_ms for (trackID, carModel), or 0 if none.
func (s *Store) GetBestLapForDriverCombo(ctx context.Context, trackID, carModel, driverGuid string) (int, error) {
	var best sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT MIN(lap_ms) FROM laps
		WHERE track_id = ? AND car_model = ? AND driver_guid = ?
		  AND valid = 1 AND invalidated_by_admin = 0
	`, trackID, carModel, driverGuid).Scan(&best)
	if err != nil {
		return 0, err
	}
	if !best.Valid {
		return 0, nil
	}
	return int(best.Int64), nil
}

// GetBestLapForCombo returns the fastest valid non-invalidated lap_ms for (trackID, carModel), or 0 if none.
func (s *Store) GetBestLapForCombo(ctx context.Context, trackID, carModel string) (int, error) {
	var best sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT MIN(lap_ms) FROM laps
		WHERE track_id = ? AND car_model = ?
		  AND valid = 1 AND invalidated_by_admin = 0
	`, trackID, carModel).Scan(&best)
	if err != nil {
		return 0, err
	}
	if !best.Valid {
		return 0, nil
	}
	return int(best.Int64), nil
}

// GetBestSectorsForTrack returns the fastest valid non-invalidated s1, s2, s3 on trackID.
func (s *Store) GetBestSectorsForTrack(ctx context.Context, trackID string) (s1, s2, s3 int, err error) {
	var n1, n2, n3 sql.NullInt64
	err = s.db.QueryRowContext(ctx, `
		SELECT
			MIN(CASE WHEN s1_ms > 0 THEN s1_ms END),
			MIN(CASE WHEN s2_ms > 0 THEN s2_ms END),
			MIN(CASE WHEN s3_ms > 0 THEN s3_ms END)
		FROM laps
		WHERE track_id = ? AND valid = 1 AND invalidated_by_admin = 0
	`, trackID).Scan(&n1, &n2, &n3)
	if err != nil {
		return 0, 0, 0, err
	}
	if n1.Valid {
		s1 = int(n1.Int64)
	}
	if n2.Valid {
		s2 = int(n2.Int64)
	}
	if n3.Valid {
		s3 = int(n3.Int64)
	}
	return s1, s2, s3, nil
}

// GetDriverBestSectorsForTrack returns a driver's fastest valid non-invalidated s1, s2, s3 on trackID.
func (s *Store) GetDriverBestSectorsForTrack(ctx context.Context, trackID, driverGuid string) (s1, s2, s3 int, err error) {
	var n1, n2, n3 sql.NullInt64
	err = s.db.QueryRowContext(ctx, `
		SELECT
			MIN(CASE WHEN s1_ms > 0 THEN s1_ms END),
			MIN(CASE WHEN s2_ms > 0 THEN s2_ms END),
			MIN(CASE WHEN s3_ms > 0 THEN s3_ms END)
		FROM laps
		WHERE track_id = ? AND driver_guid = ? AND valid = 1 AND invalidated_by_admin = 0
	`, trackID, driverGuid).Scan(&n1, &n2, &n3)
	if err != nil {
		return 0, 0, 0, err
	}
	if n1.Valid {
		s1 = int(n1.Int64)
	}
	if n2.Valid {
		s2 = int(n2.Int64)
	}
	if n3.Valid {
		s3 = int(n3.Int64)
	}
	return s1, s2, s3, nil
}

func (s *Store) ListTracks(ctx context.Context) ([]TrackSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.name, t.length_m, COUNT(l.id) AS lap_count
		FROM tracks t
		LEFT JOIN laps l ON l.track_id = t.id
		GROUP BY t.id
		ORDER BY lap_count DESC, t.name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]TrackSummary, 0)
	for rows.Next() {
		var item TrackSummary
		if err := rows.Scan(&item.ID, &item.Name, &item.LengthM, &item.LapCount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) ListCars(ctx context.Context) ([]CarSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.model, c.name, c.brand, COUNT(l.id) AS lap_count
		FROM cars c
		LEFT JOIN laps l ON l.car_model = c.model
		GROUP BY c.model
		ORDER BY lap_count DESC, c.name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CarSummary, 0)
	for rows.Next() {
		var item CarSummary
		if err := rows.Scan(&item.Model, &item.Name, &item.Brand, &item.LapCount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetLeaderboard(ctx context.Context, q LeaderboardQuery) (*LeaderboardResponse, error) {
	if q.Limit <= 0 || q.Limit > 500 {
		q.Limit = 100
	}
	trackID := strings.TrimSpace(q.TrackID)
	carModel := strings.TrimSpace(q.CarModel)

	if trackID == "" && carModel == "" {
		var t, c string
		err := s.db.QueryRowContext(ctx, `
			SELECT track_id, car_model
			FROM laps
			GROUP BY track_id, car_model
			ORDER BY COUNT(*) DESC, MAX(recorded_at) DESC
			LIMIT 1
		`).Scan(&t, &c)
		if err == nil {
			trackID = t
			carModel = c
		} else if err != sql.ErrNoRows {
			return nil, err
		}
	}

	resp := &LeaderboardResponse{
		TrackID:  trackID,
		CarModel: carModel,
		Entries:  make([]LeaderboardEntry, 0),
	}
	if trackID == "" && carModel == "" {
		return resp, nil
	}

	var conds []string
	var args []any
	if trackID != "" {
		conds = append(conds, "l.track_id = ?")
		args = append(args, trackID)
	}
	if carModel != "" {
		conds = append(conds, "l.car_model = ?")
		args = append(args, carModel)
	}

	var minRecordedAt int64
	switch q.Period {
	case "7d":
		minRecordedAt = time.Now().Add(-7 * 24 * time.Hour).Unix()
	case "30d":
		minRecordedAt = time.Now().Add(-30 * 24 * time.Hour).Unix()
	}
	if minRecordedAt > 0 {
		conds = append(conds, "l.recorded_at >= ?")
		args = append(args, minRecordedAt)
	}

	// Theoretical best is always computed from valid, non-admin-invalidated laps in the selected scope.
	theoConds := append([]string{}, conds...)
	theoConds = append(theoConds, "l.valid = 1", "l.invalidated_by_admin = 0")
	theoQuery := fmt.Sprintf(`
		SELECT
			MIN(CASE WHEN l.s1_ms > 0 THEN l.s1_ms END),
			MIN(CASE WHEN l.s2_ms > 0 THEN l.s2_ms END),
			MIN(CASE WHEN l.s3_ms > 0 THEN l.s3_ms END)
		FROM laps l
		WHERE %s
	`, strings.Join(theoConds, " AND "))
	var s1, s2, s3 sql.NullInt64
	if err := s.db.QueryRowContext(ctx, theoQuery, args...).Scan(&s1, &s2, &s3); err != nil {
		return nil, err
	}
	if s1.Valid && s2.Valid && s3.Valid && s1.Int64 > 0 && s2.Int64 > 0 && s3.Int64 > 0 {
		resp.TheoreticalBest = &TheoreticalBest{
			LapMs: int(s1.Int64 + s2.Int64 + s3.Int64),
			S1Ms:  int(s1.Int64),
			S2Ms:  int(s2.Int64),
			S3Ms:  int(s3.Int64),
		}
	}

	boardConds := append([]string{}, conds...)
	if q.ValidOnly {
		boardConds = append(boardConds, "l.valid = 1", "l.invalidated_by_admin = 0")
	}

	partitionCols := "l.driver_guid, l.track_id, l.car_model"
	if trackID != "" && carModel != "" {
		partitionCols = "l.driver_guid"
	}

	query := fmt.Sprintf(`
		WITH ranked AS (
			SELECT
				l.id, l.driver_guid, l.car_model, l.track_id, l.lap_ms,
				l.s1_ms, l.s2_ms, l.s3_ms, l.sectors_estimated,
				l.cuts, l.valid, l.grip, l.max_speed_kmh, l.recorded_at,
				l.source, l.invalidated_by_admin,
				ROW_NUMBER() OVER (
					PARTITION BY %s
					ORDER BY
						CASE WHEN l.valid = 1 AND l.invalidated_by_admin = 0 THEN 0 ELSE 1 END ASC,
						l.lap_ms ASC,
						l.recorded_at ASC,
						l.id ASC
				) AS rn
			FROM laps l
			WHERE %s
		)
		SELECT
			r.id, r.driver_guid, COALESCE(d.name, r.driver_guid),
			r.car_model, COALESCE(c.name, r.car_model), r.track_id,
			r.lap_ms, r.s1_ms, r.s2_ms, r.s3_ms, r.sectors_estimated,
			r.cuts, r.valid, r.grip, r.max_speed_kmh, r.recorded_at,
			r.source, r.invalidated_by_admin
		FROM ranked r
		LEFT JOIN drivers d ON d.guid = r.driver_guid
		LEFT JOIN cars c ON c.model = r.car_model
		WHERE r.rn = 1
		ORDER BY
			CASE WHEN r.valid = 1 AND r.invalidated_by_admin = 0 THEN 0 ELSE 1 END ASC,
			r.lap_ms ASC,
			r.recorded_at ASC
		LIMIT ?
	`, partitionCols, strings.Join(boardConds, " AND "))

	argsWithLimit := append(append([]any{}, args...), q.Limit)
	rows, err := s.db.QueryContext(ctx, query, argsWithLimit...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var p1Ms int
	rank := 0
	for rows.Next() {
		entry, err := scanLeaderboardEntry(rows)
		if err != nil {
			return nil, err
		}
		rank++
		entry.Rank = rank
		if rank == 1 {
			p1Ms = entry.LapMs
		}
		entry.GapMs = entry.LapMs - p1Ms
		resp.Entries = append(resp.Entries, entry)
	}
	return resp, rows.Err()
}

func scanLeaderboardEntry(scanner interface {
	Scan(dest ...any) error
}) (LeaderboardEntry, error) {
	var e LeaderboardEntry
	var s1, s2, s3 sql.NullInt64
	var est, valid, inv int
	err := scanner.Scan(
		&e.LapID, &e.DriverGuid, &e.DriverName,
		&e.CarModel, &e.CarName, &e.TrackID,
		&e.LapMs, &s1, &s2, &s3, &est,
		&e.Cuts, &valid, &e.Grip, &e.MaxSpeedKmh, &e.RecordedAt,
		&e.Source, &inv,
	)
	if err != nil {
		return e, err
	}
	if s1.Valid {
		v := int(s1.Int64)
		e.S1Ms = &v
	}
	if s2.Valid {
		v := int(s2.Int64)
		e.S2Ms = &v
	}
	if s3.Valid {
		v := int(s3.Int64)
		e.S3Ms = &v
	}
	e.SectorsEstimated = est != 0
	e.Valid = valid != 0
	e.InvalidatedByAdmin = inv != 0
	return e, nil
}

func (s *Store) GetRecords(ctx context.Context) ([]RecordEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH valid_laps AS (
			SELECT
				l.track_id, l.car_model, l.driver_guid, l.lap_ms, l.recorded_at, l.id,
				ROW_NUMBER() OVER (
					PARTITION BY l.track_id, l.car_model
					ORDER BY l.lap_ms ASC, l.recorded_at ASC, l.id ASC
				) AS rn,
				COUNT(*) OVER (PARTITION BY l.track_id, l.car_model) AS total_laps
			FROM laps l
			WHERE l.valid = 1 AND l.invalidated_by_admin = 0
		)
		SELECT
			v.track_id, COALESCE(t.name, v.track_id),
			v.car_model, COALESCE(c.name, v.car_model),
			v.driver_guid, COALESCE(d.name, v.driver_guid),
			v.lap_ms, v.recorded_at, v.total_laps
		FROM valid_laps v
		LEFT JOIN tracks t ON t.id = v.track_id
		LEFT JOIN cars c ON c.model = v.car_model
		LEFT JOIN drivers d ON d.guid = v.driver_guid
		WHERE v.rn = 1
		ORDER BY v.total_laps DESC, v.track_id ASC, v.car_model ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]RecordEntry, 0)
	for rows.Next() {
		var r RecordEntry
		if err := rows.Scan(
			&r.TrackID, &r.TrackName, &r.CarModel, &r.CarName,
			&r.DriverGuid, &r.DriverName, &r.LapMs, &r.RecordedAt, &r.TotalLaps,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ListDrivers(ctx context.Context) ([]DriverSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			d.guid,
			d.name,
			COUNT(l.id) AS total_laps,
			COALESCE(SUM(CASE WHEN l.valid = 1 AND l.invalidated_by_admin = 0 THEN 1 ELSE 0 END), 0) AS valid_laps,
			COALESCE((
				SELECT l2.track_id
				FROM laps l2
				WHERE l2.driver_guid = d.guid
				GROUP BY l2.track_id
				ORDER BY SUM(CASE WHEN l2.valid = 1 AND l2.invalidated_by_admin = 0 THEN 1 ELSE 0 END) DESC, COUNT(*) DESC, MAX(l2.recorded_at) DESC
				LIMIT 1
			), '') AS best_track,
			d.last_seen
		FROM drivers d
		LEFT JOIN laps l ON l.driver_guid = d.guid
		GROUP BY d.guid
		ORDER BY valid_laps DESC, total_laps DESC, d.last_seen DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]DriverSummary, 0)
	for rows.Next() {
		var item DriverSummary
		if err := rows.Scan(&item.Guid, &item.Name, &item.TotalLaps, &item.ValidLaps, &item.BestTrack, &item.LastSeen); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetDriverDetail(ctx context.Context, guid string) (*DriverDetail, error) {
	var info DriverInfo
	err := s.db.QueryRowContext(ctx, `
		SELECT
			d.guid, d.name, d.first_seen, d.last_seen,
			COUNT(l.id),
			COALESCE(SUM(CASE WHEN l.valid = 1 AND l.invalidated_by_admin = 0 THEN 1 ELSE 0 END), 0)
		FROM drivers d
		LEFT JOIN laps l ON l.driver_guid = d.guid
		WHERE d.guid = ?
		GROUP BY d.guid
	`, guid).Scan(&info.Guid, &info.Name, &info.FirstSeen, &info.LastSeen, &info.TotalLaps, &info.ValidLaps)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	detail := &DriverDetail{
		Driver:      info,
		PBs:         make([]LeaderboardEntry, 0),
		RecentLaps:  make([]LeaderboardEntry, 0),
		Progression: make([]ProgressionPoint, 0),
	}

	pbRows, err := s.db.QueryContext(ctx, `
		WITH pb AS (
			SELECT
				l.*,
				ROW_NUMBER() OVER (
					PARTITION BY l.track_id, l.car_model
					ORDER BY l.lap_ms ASC, l.recorded_at ASC, l.id ASC
				) AS rn,
				(
					SELECT MIN(l2.lap_ms)
					FROM laps l2
					WHERE l2.track_id = l.track_id AND l2.car_model = l.car_model
					  AND l2.valid = 1 AND l2.invalidated_by_admin = 0
				) AS combo_best
			FROM laps l
			WHERE l.driver_guid = ? AND l.valid = 1 AND l.invalidated_by_admin = 0
		)
		SELECT
			p.id, p.driver_guid, COALESCE(d.name, p.driver_guid),
			p.car_model, COALESCE(c.name, p.car_model), p.track_id,
			p.lap_ms, p.s1_ms, p.s2_ms, p.s3_ms, p.sectors_estimated,
			p.cuts, p.valid, p.grip, p.max_speed_kmh, p.recorded_at,
			p.source, p.invalidated_by_admin, COALESCE(p.combo_best, p.lap_ms)
		FROM pb p
		LEFT JOIN drivers d ON d.guid = p.driver_guid
		LEFT JOIN cars c ON c.model = p.car_model
		WHERE p.rn = 1
		ORDER BY p.recorded_at DESC
	`, guid)
	if err != nil {
		return nil, err
	}
	defer pbRows.Close()

	rank := 0
	for pbRows.Next() {
		var e LeaderboardEntry
		var s1, s2, s3 sql.NullInt64
		var est, valid, inv, comboBest int
		if err := pbRows.Scan(
			&e.LapID, &e.DriverGuid, &e.DriverName,
			&e.CarModel, &e.CarName, &e.TrackID,
			&e.LapMs, &s1, &s2, &s3, &est,
			&e.Cuts, &valid, &e.Grip, &e.MaxSpeedKmh, &e.RecordedAt,
			&e.Source, &inv, &comboBest,
		); err != nil {
			return nil, err
		}
		if s1.Valid {
			v := int(s1.Int64)
			e.S1Ms = &v
		}
		if s2.Valid {
			v := int(s2.Int64)
			e.S2Ms = &v
		}
		if s3.Valid {
			v := int(s3.Int64)
			e.S3Ms = &v
		}
		e.SectorsEstimated = est != 0
		e.Valid = valid != 0
		e.InvalidatedByAdmin = inv != 0
		rank++
		e.Rank = rank
		e.GapMs = e.LapMs - comboBest
		detail.PBs = append(detail.PBs, e)
	}
	if err := pbRows.Err(); err != nil {
		return nil, err
	}

	recRows, err := s.db.QueryContext(ctx, `
		SELECT
			l.id, l.driver_guid, COALESCE(d.name, l.driver_guid),
			l.car_model, COALESCE(c.name, l.car_model), l.track_id,
			l.lap_ms, l.s1_ms, l.s2_ms, l.s3_ms, l.sectors_estimated,
			l.cuts, l.valid, l.grip, l.max_speed_kmh, l.recorded_at,
			l.source, l.invalidated_by_admin
		FROM laps l
		LEFT JOIN drivers d ON d.guid = l.driver_guid
		LEFT JOIN cars c ON c.model = l.car_model
		WHERE l.driver_guid = ?
		ORDER BY l.recorded_at DESC, l.id DESC
		LIMIT 50
	`, guid)
	if err != nil {
		return nil, err
	}
	defer recRows.Close()

	for i := 1; recRows.Next(); i++ {
		e, err := scanLeaderboardEntry(recRows)
		if err != nil {
			return nil, err
		}
		e.Rank = i
		detail.RecentLaps = append(detail.RecentLaps, e)
	}
	if err := recRows.Err(); err != nil {
		return nil, err
	}

	progRows, err := s.db.QueryContext(ctx, `
		SELECT recorded_at, lap_ms, (valid = 1 AND invalidated_by_admin = 0), track_id, car_model
		FROM laps
		WHERE driver_guid = ?
		ORDER BY recorded_at ASC, id ASC
		LIMIT 500
	`, guid)
	if err != nil {
		return nil, err
	}
	defer progRows.Close()

	for progRows.Next() {
		var pt ProgressionPoint
		var vInt int
		if err := progRows.Scan(&pt.RecordedAt, &pt.LapMs, &vInt, &pt.TrackID, &pt.CarModel); err != nil {
			return nil, err
		}
		pt.Valid = vInt != 0
		detail.Progression = append(detail.Progression, pt)
	}
	return detail, progRows.Err()
}

func (s *Store) ListSessions(ctx context.Context, limit int) ([]SessionSummary, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			se.id, se.track_id, COALESCE(t.name, se.track_id),
			se.type, se.name, se.started_at, se.ended_at,
			COUNT(l.id) AS lap_count,
			COUNT(DISTINCT l.driver_guid) AS driver_count
		FROM sessions se
		LEFT JOIN tracks t ON t.id = se.track_id
		LEFT JOIN laps l ON l.session_id = se.id
		GROUP BY se.id
		ORDER BY se.started_at DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SessionSummary, 0)
	for rows.Next() {
		var item SessionSummary
		var ended sql.NullInt64
		if err := rows.Scan(
			&item.ID, &item.TrackID, &item.TrackName,
			&item.Type, &item.Name, &item.StartedAt, &ended,
			&item.LapCount, &item.DriverCount,
		); err != nil {
			return nil, err
		}
		if ended.Valid {
			v := ended.Int64
			item.EndedAt = &v
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetSessionDetail(ctx context.Context, id string) (*SessionDetail, error) {
	var sess SessionInfoDetail
	var ended sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT
			se.id, se.track_id, COALESCE(t.name, se.track_id),
			se.type, se.name, se.started_at, se.ended_at,
			se.duration_min, se.laps, se.weather, se.results_file
		FROM sessions se
		LEFT JOIN tracks t ON t.id = se.track_id
		WHERE se.id = ?
	`, id).Scan(
		&sess.ID, &sess.TrackID, &sess.TrackName,
		&sess.Type, &sess.Name, &sess.StartedAt, &ended,
		&sess.DurationMin, &sess.Laps, &sess.Weather, &sess.ResultsFile,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if ended.Valid {
		v := ended.Int64
		sess.EndedAt = &v
	}

	detail := &SessionDetail{
		Session:        sess,
		Classification: make([]SessionClassificationEntry, 0),
		Laps:           make([]LeaderboardEntry, 0),
	}

	clsRows, err := s.db.QueryContext(ctx, `
		SELECT
			l.driver_guid,
			COALESCE(d.name, l.driver_guid),
			MAX(l.car_model) AS car_model,
			COALESCE(c.name, MAX(l.car_model)) AS car_name,
			COALESCE(MIN(CASE WHEN l.valid = 1 AND l.invalidated_by_admin = 0 THEN l.lap_ms END), MIN(l.lap_ms)) AS best_lap_ms,
			COUNT(*) AS total_laps,
			SUM(CASE WHEN l.valid = 1 AND l.invalidated_by_admin = 0 THEN 1 ELSE 0 END) AS valid_laps,
			SUM(l.cuts) AS cuts
		FROM laps l
		LEFT JOIN drivers d ON d.guid = l.driver_guid
		LEFT JOIN cars c ON c.model = l.car_model
		WHERE l.session_id = ?
		GROUP BY l.driver_guid
		ORDER BY
			CASE WHEN SUM(CASE WHEN l.valid = 1 AND l.invalidated_by_admin = 0 THEN 1 ELSE 0 END) > 0 THEN 0 ELSE 1 END ASC,
			best_lap_ms ASC,
			valid_laps DESC,
			total_laps DESC
	`, id)
	if err != nil {
		return nil, err
	}
	defer clsRows.Close()

	var p1Best int
	rank := 0
	for clsRows.Next() {
		var item SessionClassificationEntry
		if err := clsRows.Scan(
			&item.DriverGuid, &item.DriverName, &item.CarModel, &item.CarName,
			&item.BestLapMs, &item.TotalLaps, &item.ValidLaps, &item.Cuts,
		); err != nil {
			return nil, err
		}
		rank++
		item.Rank = rank
		if rank == 1 {
			p1Best = item.BestLapMs
		}
		item.GapMs = item.BestLapMs - p1Best
		detail.Classification = append(detail.Classification, item)
	}
	if err := clsRows.Err(); err != nil {
		return nil, err
	}

	lapRows, err := s.db.QueryContext(ctx, `
		SELECT
			l.id, l.driver_guid, COALESCE(d.name, l.driver_guid),
			l.car_model, COALESCE(c.name, l.car_model), l.track_id,
			l.lap_ms, l.s1_ms, l.s2_ms, l.s3_ms, l.sectors_estimated,
			l.cuts, l.valid, l.grip, l.max_speed_kmh, l.recorded_at,
			l.source, l.invalidated_by_admin
		FROM laps l
		LEFT JOIN drivers d ON d.guid = l.driver_guid
		LEFT JOIN cars c ON c.model = l.car_model
		WHERE l.session_id = ?
		ORDER BY l.recorded_at ASC, l.id ASC
	`, id)
	if err != nil {
		return nil, err
	}
	defer lapRows.Close()

	for i := 1; lapRows.Next(); i++ {
		e, err := scanLeaderboardEntry(lapRows)
		if err != nil {
			return nil, err
		}
		e.Rank = i
		detail.Laps = append(detail.Laps, e)
	}
	return detail, lapRows.Err()
}
