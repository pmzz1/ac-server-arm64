package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type presetSummary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	UpdatedAt int64  `json:"updatedAt"`
}

type presetDetail struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Config    ServerFullConfig `json:"config"`
	UpdatedAt int64            `json:"updatedAt"`
}

type presetUpsertRequest struct {
	Name   string           `json:"name"`
	Config ServerFullConfig `json:"config"`
}

func (m *Manager) ensureInitialPreset() error {
	var count int
	if err := m.db.QueryRow(`SELECT COUNT(*) FROM presets`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	full, err := m.readServerFullConfig()
	if err != nil {
		m.logger.Warn("failed to read existing server cfg during initial preset import; using defaults", "err", err)
		full = defaultServerFullConfig()
	}

	raw, err := json.Marshal(full)
	if err != nil {
		return err
	}

	_, err = m.db.Exec(
		`INSERT INTO presets (id, name, json, updated_at) VALUES (?, ?, ?, ?)`,
		uuid.NewString(), "当前配置", string(raw), time.Now().Unix(),
	)
	return err
}

func (m *Manager) handleListPresets(w http.ResponseWriter, r *http.Request) {
	rows, err := m.db.Query(`SELECT id, name, updated_at FROM presets ORDER BY updated_at DESC, name ASC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	list := make([]presetSummary, 0)
	for rows.Next() {
		var p presetSummary
		if err := rows.Scan(&p.ID, &p.Name, &p.UpdatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
		list = append(list, p)
	}
	writeJSON(w, http.StatusOK, list)
}

func (m *Manager) handleGetPreset(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var name, raw string
	var updatedAt int64
	err := m.db.QueryRow(`SELECT name, json, updated_at FROM presets WHERE id = ?`, id).Scan(&name, &raw, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "preset not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	var cfg ServerFullConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		writeError(w, http.StatusInternalServerError, "corrupt preset json")
		return
	}
	writeJSON(w, http.StatusOK, presetDetail{
		ID:        id,
		Name:      name,
		Config:    cfg,
		UpdatedAt: updatedAt,
	})
}

func (m *Manager) handleCreatePreset(w http.ResponseWriter, r *http.Request) {
	var req presetUpsertRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "preset name is required")
		return
	}

	raw, err := json.Marshal(req.Config)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid config payload")
		return
	}
	id := uuid.NewString()
	now := time.Now().Unix()

	_, err = m.db.Exec(
		`INSERT INTO presets (id, name, json, updated_at) VALUES (?, ?, ?, ?)`,
		id, req.Name, string(raw), now,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "preset name already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	writeJSON(w, http.StatusCreated, presetSummary{
		ID:        id,
		Name:      req.Name,
		UpdatedAt: now,
	})
}

func (m *Manager) handleUpdatePreset(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req presetUpsertRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "preset name is required")
		return
	}

	raw, err := json.Marshal(req.Config)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid config payload")
		return
	}
	now := time.Now().Unix()

	res, err := m.db.Exec(
		`UPDATE presets SET name = ?, json = ?, updated_at = ? WHERE id = ?`,
		req.Name, string(raw), now, id,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "preset name already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "preset not found")
		return
	}

	writeJSON(w, http.StatusOK, presetSummary{
		ID:        id,
		Name:      req.Name,
		UpdatedAt: now,
	})
}

func (m *Manager) handleDeletePreset(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	res, err := m.db.Exec(`DELETE FROM presets WHERE id = ?`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "preset not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) handleApplyPreset(w http.ResponseWriter, r *http.Request) {
	if !m.cfg.Server.Managed {
		writeError(w, http.StatusConflict, "Phase A 只读观察模式下不允许重写并重启受控服务")
		return
	}

	id := chi.URLParam(r, "id")
	var raw string
	err := m.db.QueryRow(`SELECT json FROM presets WHERE id = ?`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "preset not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	var cfg ServerFullConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		writeError(w, http.StatusInternalServerError, "corrupt preset json")
		return
	}
	m.cfgMu.Lock()
	if err := m.validateServerFullConfig(cfg); err != nil {
		m.cfgMu.Unlock()
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := m.writeServerFullConfig(cfg); err != nil {
		m.cfgMu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	m.cfgMu.Unlock()

	if m.proc.IsRunning() {
		if err := m.proc.Restart(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
