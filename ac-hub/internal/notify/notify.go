package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/config"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/store"
)

var _ config.TestNotifier = (*Dispatcher)(nil)

type Event struct {
	Type       string `json:"type"` // "pb" | "record" | "session_end" | "test"
	Title      string `json:"title"`
	Message    string `json:"message"`
	DriverName string `json:"driverName,omitempty"`
	DriverGuid string `json:"driverGuid,omitempty"`
	TrackID    string `json:"trackId,omitempty"`
	TrackName  string `json:"trackName,omitempty"`
	CarModel   string `json:"carModel,omitempty"`
	CarName    string `json:"carName,omitempty"`
	LapMs      int    `json:"lapMs,omitempty"`
	PrevBestMs int    `json:"prevBestMs,omitempty"`
	SessionID  string `json:"sessionId,omitempty"`
	Timestamp  int64  `json:"timestamp"`
}

type sendJob struct {
	notifier store.NotifierConfig
	event    Event
}

// Dispatcher sends notifications asynchronously to configured Discord, OneBot, and Webhook channels.
type Dispatcher struct {
	store  *store.Store
	client *http.Client
	logger *slog.Logger

	queue chan sendJob
	wg    sync.WaitGroup
	once  sync.Once
}

func New(st *store.Store, logger *slog.Logger) *Dispatcher {
	if logger == nil {
		logger = slog.Default()
	}
	d := &Dispatcher{
		store: st,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
		logger: logger,
		queue:  make(chan sendJob, 128),
	}
	d.wg.Add(1)
	go d.worker()
	return d
}

func (d *Dispatcher) worker() {
	defer d.wg.Done()
	for job := range d.queue {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := d.deliver(ctx, job.notifier, job.event); err != nil {
			d.logger.Warn("notify delivery failed", "id", job.notifier.ID, "kind", job.notifier.Kind, "err", err)
		}
		cancel()
	}
}

// Close drains pending queued notifications and stops the worker.
func (d *Dispatcher) Close() {
	d.once.Do(func() {
		close(d.queue)
		d.wg.Wait()
	})
}

// SendTest synchronously sends a test notification to the specified channel.
func (d *Dispatcher) SendTest(kind, url, token, target string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ev := Event{
		Type:      "test",
		Title:     "AC Hub 测试通知",
		Message:   "这是一条来自 AC Hub 的测试通知消息。",
		Timestamp: time.Now().Unix(),
	}
	return d.deliver(ctx, store.NotifierConfig{
		ID:     "test",
		Kind:   kind,
		URL:    url,
		Token:  token,
		Target: target,
	}, ev)
}

// Emit enqueues event delivery to all enabled notifiers subscribed to ev.Type without blocking.
func (d *Dispatcher) Emit(ev Event) {
	if d == nil || d.store == nil {
		return
	}
	if ev.Timestamp == 0 {
		ev.Timestamp = time.Now().Unix()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		notifiers, err := d.store.ListEnabledNotifiers(ctx)
		if err != nil {
			d.logger.Warn("notify list enabled failed", "err", err)
			return
		}
		for _, n := range notifiers {
			if !subscribes(n.Events, ev.Type) {
				continue
			}
			select {
			case d.queue <- sendJob{notifier: n, event: ev}:
			default:
				d.logger.Warn("notify queue full, dropping event", "id", n.ID, "type", ev.Type)
			}
		}
	}()
}

func subscribes(events []string, evType string) bool {
	if len(events) == 0 {
		return false
	}
	for _, e := range events {
		if e == evType || e == "*" {
			return true
		}
	}
	return false
}

func (d *Dispatcher) deliver(ctx context.Context, n store.NotifierConfig, ev Event) error {
	switch strings.ToLower(strings.TrimSpace(n.Kind)) {
	case "discord":
		return d.sendDiscord(ctx, n.URL, ev)
	case "onebot":
		return d.sendOneBot(ctx, n.URL, n.Token, n.Target, ev)
	case "webhook":
		return d.sendWebhook(ctx, n.URL, n.Token, ev)
	default:
		return fmt.Errorf("notify: unsupported notifier kind %q", n.Kind)
	}
}

func (d *Dispatcher) sendDiscord(ctx context.Context, webhookURL string, ev Event) error {
	color := 0x3b82f6
	switch ev.Type {
	case "record":
		color = 0xa855f7
	case "pb":
		color = 0x22c55e
	case "session_end":
		color = 0xeab308
	}
	payload := map[string]any{
		"embeds": []map[string]any{
			{
				"title":       ev.Title,
				"description": ev.Message,
				"color":       color,
				"timestamp":   time.Unix(ev.Timestamp, 0).UTC().Format(time.RFC3339),
			},
		},
	}
	return d.postJSON(ctx, webhookURL, "", payload)
}

func (d *Dispatcher) sendOneBot(ctx context.Context, baseURL, token, target string, ev Event) error {
	endpoint := strings.TrimRight(baseURL, "/")
	if !strings.HasSuffix(endpoint, "/send_group_msg") {
		endpoint += "/send_group_msg"
	}
	var groupID any = target
	if id, err := strconv.ParseInt(strings.TrimSpace(target), 10, 64); err == nil {
		groupID = id
	}
	msg := ev.Title
	if ev.Message != "" {
		msg = ev.Title + "\n" + ev.Message
	}
	payload := map[string]any{
		"group_id": groupID,
		"message":  msg,
	}
	return d.postJSON(ctx, endpoint, token, payload)
}

func (d *Dispatcher) sendWebhook(ctx context.Context, targetURL, token string, ev Event) error {
	return d.postJSON(ctx, targetURL, token, ev)
}

func (d *Dispatcher) postJSON(ctx context.Context, targetURL, token string, payload any) error {
	if strings.TrimSpace(targetURL) == "" {
		return fmt.Errorf("notify: empty url")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("notify: http %d: %s", resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	return nil
}

// FormatLapMs formats milliseconds as M:SS.mmm.
func FormatLapMs(ms int) string {
	if ms <= 0 {
		return "--:--.---"
	}
	mins := ms / 60000
	rem := ms % 60000
	secs := rem / 1000
	millis := rem % 1000
	return fmt.Sprintf("%d:%02d.%03d", mins, secs, millis)
}
