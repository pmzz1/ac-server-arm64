package admin

import (
	"net/http"
	"strings"
)

func (m *Manager) handleSessionNext(w http.ResponseWriter, r *http.Request) {
	if m.sender == nil {
		writeError(w, http.StatusServiceUnavailable, "udp plugin sender unavailable")
		return
	}
	if err := m.sender.NextSession(); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) handleSessionRestart(w http.ResponseWriter, r *http.Request) {
	if m.sender == nil {
		writeError(w, http.StatusServiceUnavailable, "udp plugin sender unavailable")
		return
	}
	if err := m.sender.RestartSession(); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type chatRequest struct {
	CarID   *int   `json:"carId"`
	Message string `json:"message"`
}

func (m *Manager) handleChat(w http.ResponseWriter, r *http.Request) {
	if m.sender == nil {
		writeError(w, http.StatusServiceUnavailable, "udp plugin sender unavailable")
		return
	}
	var req chatRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		writeError(w, http.StatusBadRequest, "message is required")
		return
	}

	if req.CarID == nil || *req.CarID < 0 {
		if err := m.sender.BroadcastChat(msg); err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
	} else {
		if *req.CarID > 255 {
			writeError(w, http.StatusBadRequest, "carId out of range (0-255)")
			return
		}
		if err := m.sender.SendChat(uint8(*req.CarID), msg); err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type kickRequest struct {
	CarID *int `json:"carId"`
}

func (m *Manager) handleKick(w http.ResponseWriter, r *http.Request) {
	if m.sender == nil {
		writeError(w, http.StatusServiceUnavailable, "udp plugin sender unavailable")
		return
	}
	var req kickRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if req.CarID == nil || *req.CarID < 0 || *req.CarID > 255 {
		writeError(w, http.StatusBadRequest, "valid carId (0-255) is required")
		return
	}
	if err := m.sender.KickUser(uint8(*req.CarID)); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
