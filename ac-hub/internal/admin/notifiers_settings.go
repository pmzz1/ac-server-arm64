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
