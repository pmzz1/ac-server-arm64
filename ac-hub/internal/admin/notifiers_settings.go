package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type notifierItem struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	URL     string   `json:"url"`
	Token   string   `json:"token"`
	Target  string   `json:"target"`
	Events  []string `json:"events"`
	Enabled bool     `json:"enabled"`
}

func validateNotifierReq(req *notifierItem) string {
	req.Kind = strings.TrimSpace(req.Kind)
	req.URL = strings.TrimSpace(req.URL)
	if req.Kind != "discord" && req.Kind != "onebot" && req.Kind != "webhook" {
		return "kind must be discord, onebot, or webhook"
	}
	if req.URL == "" {
		return "url is required"
	}
	if req.Events == nil {
		req.Events = []string{"pb", "record", "session_end"}
	}
	return ""
}

func (m *Manager) handleListNotifiers(w http.ResponseWriter, r *http.Request) {
	rows, err := m.db.Query(`SELECT id, kind, url, token, target, events_json, enabled FROM notifiers ORDER BY id ASC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	list := make([]notifierItem, 0)
	for rows.Next() {
		var item notifierItem
		var eventsJSON string
		var enabledInt int
		if err := rows.Scan(&item.ID, &item.Kind, &item.URL, &item.Token, &item.Target, &eventsJSON, &enabledInt); err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
		item.Enabled = enabledInt != 0
		item.Events = make([]string, 0)
		_ = json.Unmarshal([]byte(eventsJSON), &item.Events)
		if item.Events == nil {
			item.Events = make([]string, 0)
		}
		list = append(list, item)
	}
	writeJSON(w, http.StatusOK, list)
}

func (m *Manager) handleCreateNotifier(w http.ResponseWriter, r *http.Request) {
	var req notifierItem
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if errMsg := validateNotifierReq(&req); errMsg != "" {
		writeError(w, http.StatusBadRequest, errMsg)
		return
	}

	req.ID = uuid.NewString()
	eventsRaw, _ := json.Marshal(req.Events)
	enabledInt := 0
	if req.Enabled {
		enabledInt = 1
	}

	_, err := m.db.Exec(
		`INSERT INTO notifiers (id, kind, url, token, target, events_json, enabled) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		req.ID, req.Kind, req.URL, req.Token, req.Target, string(eventsRaw), enabledInt,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusCreated, req)
}

func (m *Manager) handleUpdateNotifier(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req notifierItem
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if errMsg := validateNotifierReq(&req); errMsg != "" {
		writeError(w, http.StatusBadRequest, errMsg)
		return
	}

	req.ID = id
	eventsRaw, _ := json.Marshal(req.Events)
	enabledInt := 0
	if req.Enabled {
		enabledInt = 1
	}

	res, err := m.db.Exec(
		`UPDATE notifiers SET kind = ?, url = ?, token = ?, target = ?, events_json = ?, enabled = ? WHERE id = ?`,
		req.Kind, req.URL, req.Token, req.Target, string(eventsRaw), enabledInt, id,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "notifier not found")
		return
	}
	writeJSON(w, http.StatusOK, req)
}

func (m *Manager) handleDeleteNotifier(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	res, err := m.db.Exec(`DELETE FROM notifiers WHERE id = ?`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "notifier not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) handleTestNotifier(w http.ResponseWriter, r *http.Request) {
	if m.testNotifier == nil {
		writeError(w, http.StatusServiceUnavailable, "test notifier unavailable")
		return
	}
	id := chi.URLParam(r, "id")
	var kind, url, token, target string
	err := m.db.QueryRow(`SELECT kind, url, token, target FROM notifiers WHERE id = ?`, id).Scan(&kind, &url, &token, &target)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "notifier not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if err := m.testNotifier.SendTest(kind, url, token, target); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type adminModerationLap struct {
	LapID              int64   `json:"lapId"`
	DriverGUID         string  `json:"driverGuid"`
	DriverName         string  `json:"driverName"`
	CarModel           string  `json:"carModel"`
	CarName            string  `json:"carName"`
	TrackID            string  `json:"trackId"`
	LapMs              int     `json:"lapMs"`
	S1Ms               *int    `json:"s1Ms,omitempty"`
	S2Ms               *int    `json:"s2Ms,omitempty"`
	S3Ms               *int    `json:"s3Ms,omitempty"`
	SectorsEstimated   bool    `json:"sectorsEstimated"`
	Cuts               int     `json:"cuts"`
	Valid              bool    `json:"valid"`
	Grip               float64 `json:"grip"`
	MaxSpeedKmh        float64 `json:"maxSpeedKmh"`
	RecordedAt         int64   `json:"recordedAt"`
	Source             string  `json:"source"`
	InvalidatedByAdmin bool    `json:"invalidatedByAdmin"`
}

func (m *Manager) handleListAdminLaps(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 100
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			if n > 200 {
				n = 200
			}
			limit = n
		}
	}
	onlyInvalidated := strings.EqualFold(q.Get("onlyInvalidated"), "true") || q.Get("onlyInvalidated") == "1"
	trackFilter := strings.TrimSpace(q.Get("track"))

	conds := []string{"1=1"}
	args := make([]any, 0, 3)
	if onlyInvalidated {
		conds = append(conds, "l.invalidated_by_admin = 1")
	}
	if trackFilter != "" {
		conds = append(conds, "l.track_id = ?")
		args = append(args, trackFilter)
	}
	args = append(args, limit)

	query := `
		SELECT
			l.id, l.driver_guid, COALESCE(d.name, l.driver_guid),
			l.car_model, COALESCE(c.name, l.car_model), l.track_id,
			l.lap_ms, l.s1_ms, l.s2_ms, l.s3_ms, l.sectors_estimated,
			l.cuts, l.valid, l.grip, l.max_speed_kmh, l.recorded_at,
			l.source, l.invalidated_by_admin
		FROM laps l
		LEFT JOIN drivers d ON d.guid = l.driver_guid
		LEFT JOIN cars c ON c.model = l.car_model
		WHERE ` + strings.Join(conds, " AND ") + `
		ORDER BY l.recorded_at DESC, l.id DESC
		LIMIT ?`

	rows, err := m.db.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	list := make([]adminModerationLap, 0)
	for rows.Next() {
		var item adminModerationLap
		var s1, s2, s3 sql.NullInt64
		var secEst, validInt, invInt int
		var grip, maxSpd sql.NullFloat64
		if err := rows.Scan(
			&item.LapID, &item.DriverGUID, &item.DriverName,
			&item.CarModel, &item.CarName, &item.TrackID,
			&item.LapMs, &s1, &s2, &s3, &secEst,
			&item.Cuts, &validInt, &grip, &maxSpd, &item.RecordedAt,
			&item.Source, &invInt,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
		if s1.Valid {
			v := int(s1.Int64)
			item.S1Ms = &v
		}
		if s2.Valid {
			v := int(s2.Int64)
			item.S2Ms = &v
		}
		if s3.Valid {
			v := int(s3.Int64)
			item.S3Ms = &v
		}
		item.SectorsEstimated = secEst != 0
		item.Valid = validInt != 0
		if grip.Valid {
			item.Grip = grip.Float64
		}
		if maxSpd.Valid {
			item.MaxSpeedKmh = maxSpd.Float64
		}
		item.InvalidatedByAdmin = invInt != 0
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

type invalidateLapRequest struct {
	Invalidated *bool `json:"invalidated"`
}

func (m *Manager) handleInvalidateLap(w http.ResponseWriter, r *http.Request) {
	lapID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || lapID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid lap id")
		return
	}

	var req invalidateLapRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	invalidated := true
	if req.Invalidated != nil {
		invalidated = *req.Invalidated
	}
	val := 0
	if invalidated {
		val = 1
	}

	res, err := m.db.Exec(`UPDATE laps SET invalidated_by_admin = ? WHERE id = ?`, val, lapID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "lap not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"id":          lapID,
		"invalidated": invalidated,
	})
}

func (m *Manager) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	rows, err := m.db.Query(`SELECT key, value_json FROM settings`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	out := make(map[string]json.RawMessage)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
		if json.Valid([]byte(v)) {
			out[k] = json.RawMessage(v)
		} else {
			b, _ := json.Marshal(v)
			out[k] = json.RawMessage(b)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (m *Manager) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var req map[string]json.RawMessage
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}

	tx, err := m.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback()

	for k, v := range req {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if !json.Valid(v) {
			writeError(w, http.StatusBadRequest, "invalid json value for setting "+k)
			return
		}
		if _, err := tx.Exec(
			`INSERT INTO settings (key, value_json) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json`,
			k, string(v),
		); err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	m.handleGetSettings(w, r)
}
