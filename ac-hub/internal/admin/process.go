package admin

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/config"
)

const logRingCapacity = 500

type serverStatusResponse struct {
	Managed   bool   `json:"managed"`
	Running   bool   `json:"running"`
	PID       int    `json:"pid"`
	UptimeSec int64  `json:"uptimeSec"`
	Restarts  int    `json:"restarts"`
	LastError string `json:"lastError"`
}

type processManager struct {
	cfg    *config.Config
	logger *slog.Logger

	mu         sync.Mutex
	running    bool
	stopping   bool
	cmd        *exec.Cmd
	pid        int
	startedAt  time.Time
	restarts   int
	lastError  string
	stopCh     chan struct{}
	doneCh     chan struct{}
	logLines   []string
	logSubs    map[chan string]struct{}
	logSubsMu  sync.Mutex
}

func newProcessManager(cfg *config.Config, logger *slog.Logger) *processManager {
	return &processManager{
		cfg:      cfg,
		logger:   logger,
		logLines: make([]string, 0, logRingCapacity),
		logSubs:  make(map[chan string]struct{}),
	}
}

func (p *processManager) appendLog(line string) {
	p.mu.Lock()
	if len(p.logLines) >= logRingCapacity {
		copy(p.logLines, p.logLines[1:])
		p.logLines[len(p.logLines)-1] = line
	} else {
		p.logLines = append(p.logLines, line)
	}
	p.mu.Unlock()

	p.logSubsMu.Lock()
	for ch := range p.logSubs {
		select {
		case ch <- line:
		default:
		}
	}
	p.logSubsMu.Unlock()
}

func (p *processManager) subscribeLogs() (snapshot []string, ch chan string, unsubscribe func()) {
	ch = make(chan string, 128)

	p.logSubsMu.Lock()
	p.mu.Lock()
	snapshot = make([]string, len(p.logLines))
	copy(snapshot, p.logLines)
	p.mu.Unlock()
	p.logSubs[ch] = struct{}{}
	p.logSubsMu.Unlock()

	return snapshot, ch, func() {
		p.logSubsMu.Lock()
		delete(p.logSubs, ch)
		p.logSubsMu.Unlock()
	}
}

func (p *processManager) Status() serverStatusResponse {
	p.mu.Lock()
	defer p.mu.Unlock()

	var uptime int64
	if p.running && !p.startedAt.IsZero() && p.pid > 0 {
		uptime = int64(time.Since(p.startedAt).Seconds())
		if uptime < 0 {
			uptime = 0
		}
	}
	return serverStatusResponse{
		Managed:   p.cfg.Server.Managed,
		Running:   p.running,
		PID:       p.pid,
		UptimeSec: uptime,
		Restarts:  p.restarts,
		LastError: p.lastError,
	}
}

func (p *processManager) IsRunning() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running
}

func (p *processManager) Start() error {
	if !p.cfg.Server.Managed {
		return errors.New("server is not managed")
	}
	if p.cfg.Server.Binary == "" {
		return errors.New("server binary path is empty")
	}

	p.mu.Lock()
	if p.running {
		p.mu.Unlock()
		return errors.New("server is already running")
	}
	p.running = true
	p.stopping = false
	p.lastError = ""
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	p.stopCh = stopCh
	p.doneCh = doneCh
	p.mu.Unlock()

	go p.superviseLoop(stopCh, doneCh)
	return nil
}

func (p *processManager) Stop() error {
	p.mu.Lock()
	if !p.running {
		p.mu.Unlock()
		return nil
	}
	p.stopping = true
	stopCh := p.stopCh
	doneCh := p.doneCh
	cmd := p.cmd
	p.mu.Unlock()

	if stopCh != nil {
		select {
		case <-stopCh:
		default:
			close(stopCh)
		}
	}

	if cmd != nil && cmd.Process != nil {
		if err := cmd.Process.Signal(os.Interrupt); err != nil {
			_ = cmd.Process.Kill()
		} else {
			select {
			case <-doneCh:
				return nil
			case <-time.After(5 * time.Second):
				_ = cmd.Process.Kill()
			}
		}
	}

	if doneCh != nil {
		<-doneCh
	}
	return nil
}

func (p *processManager) Restart() error {
	if err := p.Stop(); err != nil {
		return err
	}
	return p.Start()
}

func (p *processManager) superviseLoop(stopCh <-chan struct{}, doneCh chan struct{}) {
	defer func() {
		p.mu.Lock()
		p.running = false
		p.pid = 0
		p.cmd = nil
		p.startedAt = time.Time{}
		p.mu.Unlock()
		close(doneCh)
	}()

	backoff := time.Second
	const maxBackoff = 30 * time.Second

	for {
		select {
		case <-stopCh:
			return
		default:
		}

		runStart := time.Now()
		err := p.runOnce(stopCh)

		p.mu.Lock()
		stopping := p.stopping
		if err != nil && !stopping {
			p.lastError = err.Error()
		}
		p.pid = 0
		p.cmd = nil
		p.startedAt = time.Time{}
		p.mu.Unlock()

		if stopping {
			return
		}

		if err != nil {
			p.appendLog(fmt.Sprintf("[achub] AssettoServer exited: %v", err))
		} else {
			p.appendLog("[achub] AssettoServer exited unexpectedly")
		}

		if !p.cfg.Server.RestartBackoff {
			return
		}

		if time.Since(runStart) > 30*time.Second {
			backoff = time.Second
		}

		p.appendLog(fmt.Sprintf("[achub] restarting AssettoServer in %s", backoff))
		timer := time.NewTimer(backoff)
		select {
		case <-stopCh:
			timer.Stop()
			return
		case <-timer.C:
		}

		p.mu.Lock()
		p.restarts++
		p.mu.Unlock()

		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (p *processManager) runOnce(stopCh <-chan struct{}) error {
	cmd := exec.Command(p.cfg.Server.Binary)
	if p.cfg.ACServerDir != "" {
		cmd.Dir = p.cfg.ACServerDir
	}

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return err
	}

	p.mu.Lock()
	p.cmd = cmd
	p.pid = cmd.Process.Pid
	p.startedAt = time.Now()
	p.mu.Unlock()

	p.appendLog(fmt.Sprintf("[achub] started AssettoServer (pid=%d)", cmd.Process.Pid))

	scanDone := make(chan struct{})
	go func() {
		defer close(scanDone)
		scanner := bufio.NewScanner(pr)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			p.appendLog(scanner.Text())
		}
	}()

	// Ensure process is terminated if stopCh closes between Start and Wait.
	watchStop := make(chan struct{})
	go func() {
		select {
		case <-stopCh:
			if cmd.Process != nil {
				if err := cmd.Process.Signal(os.Interrupt); err != nil {
					_ = cmd.Process.Kill()
				}
			}
		case <-watchStop:
		}
	}()

	waitErr := cmd.Wait()
	close(watchStop)
	_ = pw.Close()
	<-scanDone
	_ = pr.Close()
	return waitErr
}

func (m *Manager) handleServerStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, m.proc.Status())
}

func (m *Manager) handleServerStart(w http.ResponseWriter, r *http.Request) {
	if !m.cfg.Server.Managed {
		writeError(w, http.StatusConflict, "Phase A 只读观察模式下不允许操作受控服务")
		return
	}
	if err := m.proc.Start(); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) handleServerStop(w http.ResponseWriter, r *http.Request) {
	if !m.cfg.Server.Managed {
		writeError(w, http.StatusConflict, "Phase A 只读观察模式下不允许操作受控服务")
		return
	}
	if err := m.proc.Stop(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) handleServerRestart(w http.ResponseWriter, r *http.Request) {
	if !m.cfg.Server.Managed {
		writeError(w, http.StatusConflict, "Phase A 只读观察模式下不允许操作受控服务")
		return
	}
	if err := m.proc.Restart(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) handleLogsWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Drain client frames so close/disconnect is detected immediately.
	go func() {
		defer cancel()
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	}()

	snapshot, ch, unsubscribe := m.proc.subscribeLogs()
	defer unsubscribe()

	for _, line := range snapshot {
		if err := wsjson.Write(ctx, conn, map[string]string{"line": line}); err != nil {
			return
		}
	}

	for {
		select {
		case <-ctx.Done():
			return
		case line := <-ch:
			if err := wsjson.Write(ctx, conn, map[string]string{"line": line}); err != nil {
				return
			}
		}
	}
}
