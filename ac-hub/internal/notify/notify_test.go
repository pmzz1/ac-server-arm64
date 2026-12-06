package notify

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/store"
)

func TestSendTestChannels(t *testing.T) {
	var mu sync.Mutex
	var gotDiscord, gotOneBot, gotWebhook bool
	var oneBotAuth string
	var oneBotGroupID float64

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/discord":
			var p map[string]any
			if err := json.Unmarshal(body, &p); err == nil && p["embeds"] != nil {
				gotDiscord = true
			}
		case "/onebot/send_group_msg":
			oneBotAuth = r.Header.Get("Authorization")
			var p map[string]any
			if err := json.Unmarshal(body, &p); err == nil {
				if gid, ok := p["group_id"].(float64); ok {
					oneBotGroupID = gid
					gotOneBot = true
				}
			}
		case "/webhook":
			var p Event
			if err := json.Unmarshal(body, &p); err == nil && p.Type == "test" {
				gotWebhook = true
			}
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := New(nil, nil)
	defer d.Close()

	if err := d.SendTest("discord", srv.URL+"/discord", "", ""); err != nil {
		t.Fatalf("discord test failed: %v", err)
	}
	if err := d.SendTest("onebot", srv.URL+"/onebot", "secret-token", "123456"); err != nil {
		t.Fatalf("onebot test failed: %v", err)
	}
	if err := d.SendTest("webhook", srv.URL+"/webhook", "wh-token", ""); err != nil {
		t.Fatalf("webhook test failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if !gotDiscord || !gotOneBot || !gotWebhook {
		t.Fatalf("expected all channels hit: discord=%v onebot=%v webhook=%v", gotDiscord, gotOneBot, gotWebhook)
	}
	if oneBotAuth != "Bearer secret-token" || oneBotGroupID != 123456 {
		t.Fatalf("unexpected onebot auth/group: %q %v", oneBotAuth, oneBotGroupID)
	}
}

func TestEmitFiltersByEventsAndEnabled(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "notify.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	var mu sync.Mutex
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits = append(hits, r.URL.Path)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	_, err = st.DB().Exec(`
		INSERT INTO notifiers (id, kind, url, token, target, events_json, enabled) VALUES
		('n1', 'webhook', ?, '', '', '["pb","record"]', 1),
		('n2', 'webhook', ?, '', '', '["session_end"]', 1),
		('n3', 'webhook', ?, '', '', '["pb"]', 0)
	`, srv.URL+"/n1", srv.URL+"/n2", srv.URL+"/n3")
	if err != nil {
		t.Fatalf("insert notifiers: %v", err)
	}

	d := New(st, nil)
	d.Emit(Event{
		Type:    "pb",
		Title:   "New PB",
		Message: "Player set 1:58.420",
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(hits)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	d.Close()

	mu.Lock()
	defer mu.Unlock()
	if len(hits) != 1 || hits[0] != "/n1" {
		t.Fatalf("expected only /n1 hit, got %v", hits)
	}
}
