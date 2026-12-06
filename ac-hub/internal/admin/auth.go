package admin

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookieName = "achub_session"
	sessionTTL        = 24 * time.Hour
	alnumCharset      = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
)

type sessionEntry struct {
	username  string
	expiresAt time.Time
}

type authStore struct {
	mu       sync.RWMutex
	sessions map[string]sessionEntry
}

func newAuthStore() *authStore {
	return &authStore{
		sessions: make(map[string]sessionEntry),
	}
}

func (a *authStore) create(username string) (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw[:])

	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, v := range a.sessions {
		if now.After(v.expiresAt) {
			delete(a.sessions, k)
		}
	}
	a.sessions[token] = sessionEntry{
		username:  username,
		expiresAt: now.Add(sessionTTL),
	}
	return token, nil
}

func (a *authStore) lookup(token string) (string, bool) {
	if token == "" {
		return "", false
	}
	a.mu.RLock()
	entry, ok := a.sessions[token]
	a.mu.RUnlock()
	if !ok {
		return "", false
	}
	if time.Now().After(entry.expiresAt) {
		a.mu.Lock()
		delete(a.sessions, token)
		a.mu.Unlock()
		return "", false
	}
	return entry.username, true
}

func (a *authStore) delete(token string) {
	if token == "" {
		return
	}
	a.mu.Lock()
	delete(a.sessions, token)
	a.mu.Unlock()
}

func (m *Manager) ensureInitialAdmin() error {
	var count int
	if err := m.db.QueryRow(`SELECT COUNT(*) FROM admins`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	rawPass, err := generateRandomPassword(20)
	if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(rawPass), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	if _, err := m.db.Exec(`INSERT INTO admins (username, pass_hash) VALUES (?, ?)`, "admin", string(hash)); err != nil {
		return err
	}
	m.logger.Warn("initial admin user created", "username", "admin", "password", rawPass)
	return nil
}

func generateRandomPassword(length int) (string, error) {
	buf := make([]byte, length)
	max := big.NewInt(int64(len(alnumCharset)))
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf[i] = alnumCharset[n.Int64()]
	}
	return string(buf), nil
}

func (m *Manager) authenticateRequest(r *http.Request) (string, string, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return "", "", false
	}
	username, ok := m.auth.lookup(cookie.Value)
	if !ok {
		return "", "", false
	}
	return username, cookie.Value, true
}

func (m *Manager) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := m.authenticateRequest(r); !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodDelete:
			if strings.TrimSpace(r.Header.Get("X-Requested-With")) == "" {
				writeError(w, http.StatusForbidden, "missing X-Requested-With header")
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func isHTTPSRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	if xfp := r.Header.Get("X-Forwarded-Proto"); xfp != "" {
		first := strings.TrimSpace(strings.Split(xfp, ",")[0])
		if strings.EqualFold(first, "https") {
			return true
		}
	}
	return false
}

func (m *Manager) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	var passHash string
	err := m.db.QueryRow(`SELECT pass_hash FROM admins WHERE username = ?`, req.Username).Scan(&passHash)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passHash), []byte(req.Password)); err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	token, err := m.auth.create(req.Username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
	writeJSON(w, http.StatusOK, map[string]string{"username": req.Username})
}

func (m *Manager) handleLogout(w http.ResponseWriter, r *http.Request) {
	if _, token, ok := m.authenticateRequest(r); ok {
		m.auth.delete(token)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) handleMe(w http.ResponseWriter, r *http.Request) {
	username, _, ok := m.authenticateRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"username":      username,
	})
}
