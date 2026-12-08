package live

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gopkg.in/ini.v1"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/acudp"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/config"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/notify"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/store"
	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/trackid"
)

const (
	maxChatLog   = 50
	maxEventsLog = 50
)

type Vec3 struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

type SessionState struct {
	ID          string  `json:"id"`
	ServerName  string  `json:"serverName"`
	TrackID     string  `json:"trackId"`
	TrackName   string  `json:"trackName"`
	Name        string  `json:"name"`
	Type        int     `json:"type"`
	TimeSec     int     `json:"timeSec"`
	Laps        int     `json:"laps"`
	ElapsedMs   int     `json:"elapsedMs"`
	AmbientTemp int     `json:"ambientTemp"`
	RoadTemp    int     `json:"roadTemp"`
	Weather     string  `json:"weather"`
	Grip        float64 `json:"grip"`
}

type LiveCar struct {
	CarID         uint8   `json:"carId"`
	Connected     bool    `json:"connected"`
	DriverName    string  `json:"driverName"`
	DriverGuid    string  `json:"driverGuid"`
	CarModel      string  `json:"carModel"`
	CarName       string  `json:"carName"`
	CarSkin       string  `json:"carSkin"`
	Pos           Vec3    `json:"pos"`
	Vel           Vec3    `json:"vel"`
	SpeedKmh      float64 `json:"speedKmh"`
	Gear          int     `json:"gear"`
	RPM           int     `json:"rpm"`
	SplinePos     float64 `json:"splinePos"`
	LapsCompleted int     `json:"lapsCompleted"`
	BestLapMs     int     `json:"bestLapMs"`
	LastLapMs     int     `json:"lastLapMs"`
	LastS1Ms      int     `json:"lastS1Ms"`
	LastS2Ms      int     `json:"lastS2Ms"`
	LastS3Ms      int     `json:"lastS3Ms"`
	BestS1Ms      int     `json:"bestS1Ms"`
	BestS2Ms      int     `json:"bestS2Ms"`
	BestS3Ms      int     `json:"bestS3Ms"`
	GapMs          int     `json:"gapMs"`
	IntervalMs     int     `json:"intervalMs"`
	Position       int     `json:"position"`
	PositionChange int     `json:"positionChange"`
	CurrentSector  int     `json:"currentSector"`
	CurS1Ms        int     `json:"curS1Ms"`
	CurS2Ms        int     `json:"curS2Ms"`
	LastLapCuts    int     `json:"lastLapCuts"`
	MiniSectors    []int   `json:"miniSectors"`
}

type BestSectors struct {
	S1Ms int `json:"s1Ms"`
	S2Ms int `json:"s2Ms"`
	S3Ms int `json:"s3Ms"`
}

type ChatMessage struct {
	Time       int64  `json:"time"`
	DriverName string `json:"driverName"`
	Message    string `json:"message"`
}

type LiveEvent struct {
	Time int64  `json:"time"`
	Type string `json:"type"`
	Text string `json:"text"`
}

type LiveSnapshot struct {
	Session     SessionState  `json:"session"`
	Cars        []LiveCar     `json:"cars"`
	BestSectors BestSectors   `json:"bestSectors"`
	Chat        []ChatMessage `json:"chat"`
	Events      []LiveEvent   `json:"events"`
}

type ServerInfo struct {
	ServerName       string               `json:"serverName"`
	SiteTitle        string               `json:"siteTitle"`
	TrackID          string               `json:"trackId"`
	TrackName        string               `json:"trackName"`
	SessionType      int                  `json:"sessionType"`
	SessionName      string               `json:"sessionName"`
	ConnectedDrivers int                  `json:"connectedDrivers"`
	MaxClients       int                  `json:"maxClients"`
	JoinURL          string               `json:"joinUrl"`
	Managed          bool                 `json:"managed"`
	UDPConnected     bool                 `json:"udpConnected"`
	Cruise           *config.CruiseStatus  `json:"cruise,omitempty"`
	Cruises          []config.CruiseStatus `json:"cruises,omitempty"`
}

type WSMessage struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type CarsBroadcast struct {
	T    int64     `json:"t"`
	Cars []LiveCar `json:"cars"`
}

type LapEventPayload struct {
	CarID            uint8   `json:"carId"`
	DriverName       string  `json:"driverName"`
	DriverGuid       string  `json:"driverGuid"`
	CarModel         string  `json:"carModel"`
	LapMs            int     `json:"lapMs"`
	S1Ms             *int    `json:"s1Ms"`
	S2Ms             *int    `json:"s2Ms"`
	S3Ms             *int    `json:"s3Ms"`
	SectorsEstimated bool    `json:"sectorsEstimated"`
	Cuts             int     `json:"cuts"`
	Valid            bool    `json:"valid"`
	Grip             float64 `json:"grip"`
	IsPB             bool    `json:"isPb"`
	IsRecord         bool    `json:"isRecord"`
}

type carRuntime struct {
	car     LiveCar
	tracker SectorTracker
	raceMs  uint32
}

// Hub maintains live AC server state, sector timing, track outline capture, and WebSocket broadcasts.
type Hub struct {
	cfg      *config.Config
	store    *store.Store
	notifier *notify.Dispatcher
	udp      *acudp.Client
	logger   *slog.Logger

	mu                sync.RWMutex
	session           SessionState
	maxClients        int
	splits            [2]float64
	hasTrackVisual    bool
	cars              map[uint8]*carRuntime
	bestSectors       BestSectors
	startPositions    map[string]int
	sessionMiniBestNs [MiniSectorCount]int64
	driverMiniBestNs  map[string]*[MiniSectorCount]int64
	chat              []ChatMessage
	events            []LiveEvent
	dirtyCars         bool
	carNameCache      map[string]string

	subMu           sync.RWMutex
	subscribers     map[chan WSMessage]struct{}
	cruiseProvider  func() *config.CruiseStatus
	cruisesProvider func() []config.CruiseStatus
}

func NewHub(cfg *config.Config, st *store.Store, notifier *notify.Dispatcher, udp *acudp.Client, logger *slog.Logger) *Hub {
	if logger == nil {
		logger = slog.Default()
	}
	h := &Hub{
		cfg:          cfg,
		store:        st,
		notifier:     notifier,
		udp:          udp,
		logger:       logger,
		splits:           DefaultSectorSplits,
		cars:             make(map[uint8]*carRuntime),
		startPositions:   make(map[string]int),
		driverMiniBestNs: make(map[string]*[MiniSectorCount]int64),
		chat:             make([]ChatMessage, 0, maxChatLog),
		events:       make([]LiveEvent, 0, maxEventsLog),
		carNameCache: make(map[string]string),
		subscribers:  make(map[chan WSMessage]struct{}),
		session: SessionState{
			ServerName: cfg.Public.ServerName,
			Grip:       1.0,
		},
	}
	h.loadServerCfgDefaults()
	return h
}

func (h *Hub) loadServerCfgDefaults() {
	if h.cfg == nil || h.cfg.ACServerDir == "" {
		return
	}
	iniPath := filepath.Join(h.cfg.ACServerDir, "cfg", "server_cfg.ini")
	f, err := ini.LoadSources(ini.LoadOptions{IgnoreInlineComment: true}, iniPath)
	if err != nil {
		return
	}
	sec := f.Section("SERVER")
	if name := sec.Key("NAME").String(); name != "" && h.session.ServerName == "" {
		h.session.ServerName = name
	} else if name != "" && h.cfg.Public.ServerName == "AC Hub Server" {
		h.session.ServerName = name
	}
	if maxC, err := sec.Key("MAX_CLIENTS").Int(); err == nil && maxC > 0 {
		h.maxClients = maxC
	}
	track := sec.Key("TRACK").String()
	layout := sec.Key("CONFIG_TRACK").String()
	if track != "" {
		normTrackID := trackid.Make(track, layout)
		h.session.TrackID = normTrackID
		tName, _ := h.resolveTrackMeta(track, layout)
		h.session.TrackName = tName
	}
}

// RunBroadcaster runs the 5Hz (200ms) throttled car telemetry WebSocket broadcaster until ctx is cancelled.
func (h *Hub) RunBroadcaster(ctx context.Context) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.mu.Lock()
			if !h.dirtyCars {
				h.mu.Unlock()
				continue
			}
			h.dirtyCars = false
			cars := h.sortedCarsLocked()
			h.mu.Unlock()

			h.broadcast(WSMessage{
				Type: "cars",
				Data: CarsBroadcast{
					T:    time.Now().UnixMilli(),
					Cars: cars,
				},
			})
		}
	}
}

// Subscribe registers a WebSocket subscriber channel.
func (h *Hub) Subscribe() chan WSMessage {
	ch := make(chan WSMessage, 64)
	h.subMu.Lock()
	h.subscribers[ch] = struct{}{}
	h.subMu.Unlock()
	return ch
}

// Unsubscribe removes a subscriber channel and closes it.
func (h *Hub) Unsubscribe(ch chan WSMessage) {
	h.subMu.Lock()
	_, ok := h.subscribers[ch]
	if ok {
		delete(h.subscribers, ch)
	}
	h.subMu.Unlock()
	if ok {
		close(ch)
	}
}

func (h *Hub) broadcast(msg WSMessage) {
	h.subMu.RLock()
	defer h.subMu.RUnlock()
	for ch := range h.subscribers {
		select {
		case ch <- msg:
		default:
			// Drop for slow consumers; never block the state machine.
		}
	}
}

func (h *Hub) SetCruiseProvider(fn func() *config.CruiseStatus) {
	h.mu.Lock()
	h.cruiseProvider = fn
	h.mu.Unlock()
}

func (h *Hub) SetCruisesProvider(fn func() []config.CruiseStatus) {
	h.mu.Lock()
	h.cruisesProvider = fn
	h.mu.Unlock()
}

// ConnectedDrivers returns the current connected driver count tracked by the live hub.
func (h *Hub) ConnectedDrivers() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	connected := 0
	for _, rt := range h.cars {
		if rt.car.Connected {
			connected++
		}
	}
	return connected
}

func (h *Hub) ServerInfo() ServerInfo {
	h.mu.RLock()
	connected := 0
	for _, rt := range h.cars {
		if rt.car.Connected {
			connected++
		}
	}
	udpConnected := false
	if h.udp != nil {
		udpConnected = h.udp.Connected()
	}
	serverName := h.session.ServerName
	if serverName == "" {
		serverName = h.cfg.Public.ServerName
	}
	siteTitle := strings.TrimSpace(h.cfg.Public.SiteTitle)
	if siteTitle == "" {
		siteTitle = "AC Hub"
	}
	cruiseFn := h.cruiseProvider
	cruisesFn := h.cruisesProvider
	info := ServerInfo{
		ServerName:       serverName,
		SiteTitle:        siteTitle,
		TrackID:          h.session.TrackID,
		TrackName:        h.session.TrackName,
		SessionType:      h.session.Type,
		SessionName:      h.session.Name,
		ConnectedDrivers: connected,
		MaxClients:       h.maxClients,
		JoinURL:          h.cfg.Public.JoinURL,
		Managed:          h.cfg.Server.Managed,
		UDPConnected:     udpConnected,
	}
	h.mu.RUnlock()

	if cruisesFn != nil {
		list := cruisesFn()
		if len(list) > 0 {
			info.Cruises = list
			first := list[0]
			info.Cruise = &first
		}
	} else if cruiseFn != nil {
		info.Cruise = cruiseFn()
	}
	return info
}

func (h *Hub) Snapshot() LiveSnapshot {
	h.mu.Lock()
	defer h.mu.Unlock()

	chatCopy := make([]ChatMessage, len(h.chat))
	copy(chatCopy, h.chat)
	evCopy := make([]LiveEvent, len(h.events))
	copy(evCopy, h.events)

	return LiveSnapshot{
		Session:     h.session,
		Cars:        h.sortedCarsLocked(),
		BestSectors: h.bestSectors,
		Chat:        chatCopy,
		Events:      evCopy,
	}
}

// HandlePacket processes a decoded Kunos UDP packet.
func (h *Hub) HandlePacket(pkt any, recvTime time.Time) {
	switch p := pkt.(type) {
	case *acudp.SessionPacket:
		h.handleSession(p, recvTime)
	case *acudp.ConnectionPacket:
		h.handleConnection(p, recvTime)
	case *acudp.CarInfoPacket:
		h.handleCarInfo(p, recvTime)
	case *acudp.CarUpdatePacket:
		h.handleCarUpdate(p, recvTime)
	case *acudp.LapCompletedPacket:
		h.handleLapCompleted(p, recvTime)
	case *acudp.EndSessionPacket:
		h.handleEndSession(p, recvTime)
	case *acudp.ChatPacket:
		h.handleChat(p, recvTime)
	case *acudp.ClientEventPacket:
		h.handleClientEvent(p, recvTime)
	case *acudp.ClientLoadedPacket:
		// Optional telemetry hook; connection state already tracked.
	case *acudp.ErrorPacket:
		h.logger.Warn("ac server plugin error", "msg", p.Message)
	}
}

func (h *Hub) handleSession(p *acudp.SessionPacket, recvTime time.Time) {
	ctx := context.Background()
	trackID := trackid.Make(p.Track, p.TrackConfig)
	trackName, lengthM := h.resolveTrackMeta(p.Track, p.TrackConfig)
	if h.store != nil && trackID != "" {
		_ = h.store.UpsertTrack(ctx, trackID, trackName, lengthM)
	}

	splits := DefaultSectorSplits
	if h.store != nil && trackID != "" {
		if sp, err := h.store.GetTrackSectorSplits(ctx, trackID); err == nil {
			splits = sp
		}
	}

	hasVisual := h.checkTrackHasVisual(ctx, p.Track, p.TrackConfig, trackID)

	h.mu.Lock()
	isNewSession := p.PacketID == acudp.PacketNewSession || h.session.ID == ""
	prevSessionID := h.session.ID
	prevTrackID := h.session.TrackID

	if isNewSession {
		if prevSessionID != "" && h.store != nil {
			_ = h.store.EndSession(ctx, prevSessionID, recvTime.Unix(), "")
		}
		h.session.ID = uuid.NewString()
		h.bestSectors = BestSectors{}
		h.startPositions = make(map[string]int)
		h.sessionMiniBestNs = [MiniSectorCount]int64{}
		h.driverMiniBestNs = make(map[string]*[MiniSectorCount]int64)
		for _, rt := range h.cars {
			rt.car.LapsCompleted = 0
			rt.car.BestLapMs = 0
			rt.car.LastLapMs = 0
			rt.car.LastS1Ms = 0
			rt.car.LastS2Ms = 0
			rt.car.LastS3Ms = 0
			rt.car.BestS1Ms = 0
			rt.car.BestS2Ms = 0
			rt.car.BestS3Ms = 0
			rt.car.GapMs = 0
			rt.car.IntervalMs = 0
			rt.car.PositionChange = 0
			rt.car.CurS1Ms = 0
			rt.car.CurS2Ms = 0
			rt.car.LastLapCuts = 0
			rt.car.MiniSectors = make([]int, MiniSectorCount)
			rt.raceMs = 0
			rt.tracker.Reset()
		}
	}

	if p.ServerName != "" {
		h.session.ServerName = p.ServerName
	}
	h.session.TrackID = trackID
	h.session.TrackName = trackName
	h.session.Name = p.Name
	h.session.Type = int(p.Type)
	h.session.TimeSec = int(p.Time) * 60
	h.session.Laps = int(p.Laps)
	h.session.ElapsedMs = int(p.ElapsedMs)
	h.session.AmbientTemp = int(p.AmbientTemp)
	h.session.RoadTemp = int(p.RoadTemp)
	h.session.Weather = p.WeatherGraphics
	if h.session.Grip == 0 {
		h.session.Grip = 1.0
	}
	h.splits = splits
	h.hasTrackVisual = hasVisual
	sessCopy := h.session
	h.mu.Unlock()

	if isNewSession || prevTrackID != trackID {
		if h.store != nil {
			_ = h.store.CreateSession(ctx, store.SessionInput{
				ID:          sessCopy.ID,
				TrackID:     sessCopy.TrackID,
				Type:        sessCopy.Type,
				Name:        sessCopy.Name,
				StartedAt:   recvTime.Unix(),
				DurationMin: int(p.Time),
				Laps:        int(p.Laps),
				Weather:     sessCopy.Weather,
			})
		}
		h.broadcast(WSMessage{Type: "session", Data: sessCopy})
	}
}

func (h *Hub) handleConnection(p *acudp.ConnectionPacket, recvTime time.Time) {
	ctx := context.Background()
	now := recvTime.Unix()
	isConnect := p.PacketID == acudp.PacketNewConnection

	carName, brand, skinsJSON := h.resolveCarMeta(p.CarModel)
	if isConnect && h.store != nil {
		_ = h.store.UpsertDriver(ctx, p.DriverGuid, p.DriverName, now)
		_ = h.store.UpsertCar(ctx, p.CarModel, carName, brand, skinsJSON)
	}

	h.mu.Lock()
	rt := h.ensureCarLocked(p.CarID)
	rt.car.Connected = isConnect
	if p.DriverName != "" {
		rt.car.DriverName = p.DriverName
	}
	if p.DriverGuid != "" {
		rt.car.DriverGuid = p.DriverGuid
	}
	if p.CarModel != "" {
		rt.car.CarModel = p.CarModel
		rt.car.CarName = carName
	}
	if p.CarSkin != "" {
		rt.car.CarSkin = p.CarSkin
	}
	if !isConnect {
		rt.tracker.Reset()
		rt.car.CurS1Ms = 0
		rt.car.CurS2Ms = 0
		rt.car.MiniSectors = make([]int, MiniSectorCount)
	}
	h.sortedCarsLocked()
	carCopy := copyLiveCar(rt.car)

	evType := "connect"
	evText := carCopy.DriverName + " 加入服务器"
	if !isConnect {
		evType = "disconnect"
		evText = carCopy.DriverName + " 离开服务器"
	}
	ev := LiveEvent{Time: now, Type: evType, Text: evText}
	h.appendEventLocked(ev)
	h.dirtyCars = true
	h.mu.Unlock()

	h.broadcast(WSMessage{Type: evType, Data: carCopy})
	h.broadcast(WSMessage{Type: "event", Data: ev})
}

func (h *Hub) handleCarInfo(p *acudp.CarInfoPacket, recvTime time.Time) {
	ctx := context.Background()
	now := recvTime.Unix()
	carName, brand, skinsJSON := h.resolveCarMeta(p.CarModel)
	if p.IsConnected && h.store != nil {
		_ = h.store.UpsertDriver(ctx, p.DriverGuid, p.DriverName, now)
		_ = h.store.UpsertCar(ctx, p.CarModel, carName, brand, skinsJSON)
	}

	h.mu.Lock()
	rt := h.ensureCarLocked(p.CarID)
	rt.car.Connected = p.IsConnected
	if p.DriverName != "" {
		rt.car.DriverName = p.DriverName
	}
	if p.DriverGuid != "" {
		rt.car.DriverGuid = p.DriverGuid
	}
	if p.CarModel != "" {
		rt.car.CarModel = p.CarModel
		rt.car.CarName = carName
	}
	if p.CarSkin != "" {
		rt.car.CarSkin = p.CarSkin
	}
	if !p.IsConnected {
		rt.tracker.Reset()
		rt.car.CurS1Ms = 0
		rt.car.CurS2Ms = 0
		rt.car.MiniSectors = make([]int, MiniSectorCount)
	}
	h.sortedCarsLocked()
	h.dirtyCars = true
	h.mu.Unlock()
}

func (h *Hub) handleCarUpdate(p *acudp.CarUpdatePacket, recvTime time.Time) {
	speedMs := math.Sqrt(float64(p.Vel[0]*p.Vel[0] + p.Vel[1]*p.Vel[1] + p.Vel[2]*p.Vel[2]))
	speedKmh := math.Round(speedMs*3.6*10) / 10
	gear := int(p.Gear) - 1

	h.mu.Lock()
	rt := h.ensureCarLocked(p.CarID)
	rt.car.Connected = true
	rt.car.Pos = Vec3{X: float64(p.Pos[0]), Y: float64(p.Pos[1]), Z: float64(p.Pos[2])}
	rt.car.Vel = Vec3{X: float64(p.Vel[0]), Y: float64(p.Vel[1]), Z: float64(p.Vel[2])}
	rt.car.SpeedKmh = speedKmh
	rt.car.Gear = gear
	rt.car.RPM = int(p.RPM)
	rt.car.SplinePos = float64(p.SplinePos)
	rt.car.CurrentSector = SectorForSpline(float64(p.SplinePos), h.splits)

	upd := rt.tracker.OnUpdate(
		float64(p.SplinePos),
		float64(p.Pos[0]),
		float64(p.Pos[2]),
		speedKmh,
		recvTime.UnixNano(),
		h.splits,
		!h.hasTrackVisual,
	)
	rt.car.CurS1Ms, rt.car.CurS2Ms = rt.tracker.CurrentSectorsMs()
	key := carPositionKey(rt.car)
	if upd.PrevLapSeg23 != nil {
		h.scoreMiniSectorLocked(key, upd.PrevLapSeg23.Index, upd.PrevLapSeg23.DurationNs)
	}
	if upd.NewLap {
		rt.car.MiniSectors = make([]int, MiniSectorCount)
	}
	if len(rt.car.MiniSectors) != MiniSectorCount {
		rt.car.MiniSectors = make([]int, MiniSectorCount)
	}
	for _, seg := range upd.Completed {
		if seg.Index >= 0 && seg.Index < MiniSectorCount {
			rt.car.MiniSectors[seg.Index] = h.scoreMiniSectorLocked(key, seg.Index, seg.DurationNs)
		}
	}
	h.dirtyCars = true
	h.mu.Unlock()
}

func (h *Hub) handleLapCompleted(p *acudp.LapCompletedPacket, recvTime time.Time) {
	ctx := context.Background()
	now := recvTime.Unix()
	lapMs := int(p.LapTime)
	valid := p.Cuts == 0 && lapMs > 0
	grip := math.Round(float64(p.Grip)*1000) / 1000
	if grip <= 0 {
		grip = 1.0
	}

	h.mu.Lock()
	rt := h.ensureCarLocked(p.CarID)
	secRes := rt.tracker.OnLapCompleted(lapMs)
	rt.car.LapsCompleted++
	rt.car.LastLapMs = lapMs
	rt.car.LastLapCuts = int(p.Cuts)
	rt.car.CurS1Ms, rt.car.CurS2Ms = rt.tracker.CurrentSectorsMs()
	if secRes.S1Ms != nil && secRes.S2Ms != nil && secRes.S3Ms != nil {
		rt.car.LastS1Ms = *secRes.S1Ms
		rt.car.LastS2Ms = *secRes.S2Ms
		rt.car.LastS3Ms = *secRes.S3Ms
	} else {
		rt.car.LastS1Ms = 0
		rt.car.LastS2Ms = 0
		rt.car.LastS3Ms = 0
	}
	if valid {
		if rt.car.BestLapMs == 0 || lapMs < rt.car.BestLapMs {
			rt.car.BestLapMs = lapMs
		}
		if secRes.S1Ms != nil && (rt.car.BestS1Ms == 0 || *secRes.S1Ms < rt.car.BestS1Ms) {
			rt.car.BestS1Ms = *secRes.S1Ms
		}
		if secRes.S2Ms != nil && (rt.car.BestS2Ms == 0 || *secRes.S2Ms < rt.car.BestS2Ms) {
			rt.car.BestS2Ms = *secRes.S2Ms
		}
		if secRes.S3Ms != nil && (rt.car.BestS3Ms == 0 || *secRes.S3Ms < rt.car.BestS3Ms) {
			rt.car.BestS3Ms = *secRes.S3Ms
		}
		if secRes.S1Ms != nil && (h.bestSectors.S1Ms == 0 || *secRes.S1Ms < h.bestSectors.S1Ms) {
			h.bestSectors.S1Ms = *secRes.S1Ms
		}
		if secRes.S2Ms != nil && (h.bestSectors.S2Ms == 0 || *secRes.S2Ms < h.bestSectors.S2Ms) {
			h.bestSectors.S2Ms = *secRes.S2Ms
		}
		if secRes.S3Ms != nil && (h.bestSectors.S3Ms == 0 || *secRes.S3Ms < h.bestSectors.S3Ms) {
			h.bestSectors.S3Ms = *secRes.S3Ms
		}
	}
	for _, entry := range p.Cars {
		other := h.ensureCarLocked(entry.CarID)
		other.car.LapsCompleted = int(entry.Laps)
		other.raceMs = entry.Time
	}
	h.session.Grip = grip
	h.sortedCarsLocked()

	driverGuid := rt.car.DriverGuid
	driverName := rt.car.DriverName
	carModel := rt.car.CarModel
	carName := rt.car.CarName
	trackID := h.session.TrackID
	trackName := h.session.TrackName
	sessionID := h.session.ID
	needOutline := !h.hasTrackVisual && valid && len(secRes.Points) >= 30
	h.dirtyCars = true
	h.mu.Unlock()

	// Save track outline if track had no map.png or existing outline.
	if needOutline && h.store != nil && trackID != "" {
		outline := BuildTrackOutline(secRes.Points)
		if len(outline) >= 20 {
			if err := h.store.SaveTrackOutline(ctx, trackID, outline, now); err == nil {
				h.mu.Lock()
				h.hasTrackVisual = true
				h.mu.Unlock()
			}
		}
	}

	var isPB, isRecord bool
	var prevPB, prevRecord int
	if h.store != nil && driverGuid != "" && trackID != "" && carModel != "" && lapMs > 0 {
		if sessionID == "" {
			sessionID = uuid.NewString()
			h.mu.Lock()
			if h.session.ID == "" {
				h.session.ID = sessionID
			} else {
				sessionID = h.session.ID
			}
			h.mu.Unlock()
			_ = h.store.CreateSession(ctx, store.SessionInput{
				ID:        sessionID,
				TrackID:   trackID,
				Type:      h.session.Type,
				Name:      h.session.Name,
				StartedAt: now,
			})
		}

		if valid {
			prevPB, _ = h.store.GetBestLapForDriverCombo(ctx, trackID, carModel, driverGuid)
			prevRecord, _ = h.store.GetBestLapForCombo(ctx, trackID, carModel)
			isPB = prevPB == 0 || lapMs < prevPB
			isRecord = prevRecord == 0 || lapMs < prevRecord
		}

		_ = h.store.UpsertDriver(ctx, driverGuid, driverName, now)
		_, _, err := h.store.InsertLap(ctx, store.LapInput{
			SessionID:        sessionID,
			DriverGuid:       driverGuid,
			CarModel:         carModel,
			TrackID:          trackID,
			LapMs:            lapMs,
			S1Ms:             secRes.S1Ms,
			S2Ms:             secRes.S2Ms,
			S3Ms:             secRes.S3Ms,
			SectorsEstimated: secRes.SectorsEstimated,
			Cuts:             int(p.Cuts),
			Valid:            valid,
			Grip:             grip,
			MaxSpeedKmh:      secRes.MaxSpeedKmh,
			RecordedAt:       now,
			Source:           "live",
		})
		if err != nil {
			h.logger.Warn("live insert lap failed", "err", err)
		}
	}

	evText := driverName + " 完圈 " + notify.FormatLapMs(lapMs)
	if !valid {
		evText += " (无效)"
	} else if isRecord {
		evText += " [组合新纪录]"
	} else if isPB {
		evText += " [PB]"
	}

	ev := LiveEvent{Time: now, Type: "lap", Text: evText}
	h.mu.Lock()
	h.appendEventLocked(ev)
	h.mu.Unlock()

	h.broadcast(WSMessage{
		Type: "lap",
		Data: LapEventPayload{
			CarID:            p.CarID,
			DriverName:       driverName,
			DriverGuid:       driverGuid,
			CarModel:         carModel,
			LapMs:            lapMs,
			S1Ms:             secRes.S1Ms,
			S2Ms:             secRes.S2Ms,
			S3Ms:             secRes.S3Ms,
			SectorsEstimated: secRes.SectorsEstimated,
			Cuts:             int(p.Cuts),
			Valid:            valid,
			Grip:             grip,
			IsPB:             isPB,
			IsRecord:         isRecord,
		},
	})
	h.broadcast(WSMessage{Type: "event", Data: ev})

	if h.notifier != nil && valid {
		if isPB {
			h.notifier.Emit(notify.Event{
				Type:       "pb",
				Title:      "个人最佳圈速刷新 (PB)",
				Message:    driverName + " 在 " + trackName + " (" + carName + ") 跑出 " + notify.FormatLapMs(lapMs),
				DriverName: driverName,
				DriverGuid: driverGuid,
				TrackID:    trackID,
				TrackName:  trackName,
				CarModel:   carModel,
				CarName:    carName,
				LapMs:      lapMs,
				PrevBestMs: prevPB,
				SessionID:  sessionID,
				Timestamp:  now,
			})
		}
		if isRecord {
			h.notifier.Emit(notify.Event{
				Type:       "record",
				Title:      "赛道组合纪录刷新!",
				Message:    driverName + " 打破了 " + trackName + " (" + carName + ") 纪录: " + notify.FormatLapMs(lapMs),
				DriverName: driverName,
				DriverGuid: driverGuid,
				TrackID:    trackID,
				TrackName:  trackName,
				CarModel:   carModel,
				CarName:    carName,
				LapMs:      lapMs,
				PrevBestMs: prevRecord,
				SessionID:  sessionID,
				Timestamp:  now,
			})
		}
	}
}

func (h *Hub) handleEndSession(p *acudp.EndSessionPacket, recvTime time.Time) {
	now := recvTime.Unix()
	h.mu.Lock()
	sess := h.session
	h.mu.Unlock()

	if sess.ID != "" && h.store != nil {
		_ = h.store.EndSession(context.Background(), sess.ID, now, p.Filename)
	}
	if h.notifier != nil && sess.ID != "" {
		h.notifier.Emit(notify.Event{
			Type:      "session_end",
			Title:     "会话已结束",
			Message:   sess.Name + " @ " + sess.TrackName + " 已结束",
			TrackID:   sess.TrackID,
			TrackName: sess.TrackName,
			SessionID: sess.ID,
			Timestamp: now,
		})
	}
}

func (h *Hub) handleChat(p *acudp.ChatPacket, recvTime time.Time) {
	now := recvTime.Unix()
	h.mu.Lock()
	driverName := "Server"
	if rt, ok := h.cars[p.CarID]; ok && rt.car.DriverName != "" {
		driverName = rt.car.DriverName
	} else if p.CarID != 255 {
		driverName = "Car #" + strconv.Itoa(int(p.CarID))
	}
	msg := ChatMessage{
		Time:       now,
		DriverName: driverName,
		Message:    p.Message,
	}
	h.chat = append(h.chat, msg)
	if len(h.chat) > maxChatLog {
		h.chat = h.chat[len(h.chat)-maxChatLog:]
	}
	h.mu.Unlock()

	h.broadcast(WSMessage{Type: "chat", Data: msg})
}

func (h *Hub) handleClientEvent(p *acudp.ClientEventPacket, recvTime time.Time) {
	now := recvTime.Unix()
	h.mu.Lock()
	nameA := "Car #" + strconv.Itoa(int(p.CarID))
	if rt, ok := h.cars[p.CarID]; ok && rt.car.DriverName != "" {
		nameA = rt.car.DriverName
	}
	var text string
	if p.EventType == acudp.EventCollisionWithCar {
		nameB := "Car #" + strconv.Itoa(int(p.OtherCarID))
		if rt, ok := h.cars[p.OtherCarID]; ok && rt.car.DriverName != "" {
			nameB = rt.car.DriverName
		}
		text = nameA + " 与 " + nameB + " 发生碰撞 (" + strconv.Itoa(int(math.Round(float64(p.ImpactSpeed)))) + " km/h)"
	} else {
		text = nameA + " 碰撞赛道护栏 (" + strconv.Itoa(int(math.Round(float64(p.ImpactSpeed)))) + " km/h)"
	}
	ev := LiveEvent{Time: now, Type: "collision", Text: text}
	h.appendEventLocked(ev)
	h.mu.Unlock()

	h.broadcast(WSMessage{Type: "event", Data: ev})
}

func (h *Hub) ensureCarLocked(carID uint8) *carRuntime {
	rt, ok := h.cars[carID]
	if !ok {
		rt = &carRuntime{
			car: LiveCar{
				CarID:         carID,
				CurrentSector: 1,
				MiniSectors:   make([]int, MiniSectorCount),
			},
		}
		h.cars[carID] = rt
	}
	return rt
}

func carPositionKey(c LiveCar) string {
	if c.DriverGuid != "" {
		return "guid:" + c.DriverGuid
	}
	return "car:" + strconv.Itoa(int(c.CarID))
}

func copyLiveCar(c LiveCar) LiveCar {
	ms := make([]int, MiniSectorCount)
	copy(ms, c.MiniSectors)
	c.MiniSectors = ms
	return c
}

func (h *Hub) scoreMiniSectorLocked(key string, index int, durNs int64) int {
	if index < 0 || index >= MiniSectorCount || durNs <= 0 {
		return 0
	}
	pb := h.driverMiniBestNs[key]
	if pb == nil {
		pb = &[MiniSectorCount]int64{}
		h.driverMiniBestNs[key] = pb
	}

	isSessionBest := h.sessionMiniBestNs[index] == 0 || durNs < h.sessionMiniBestNs[index]
	isPersonalBest := pb[index] == 0 || durNs < pb[index]

	if isSessionBest {
		h.sessionMiniBestNs[index] = durNs
		if isPersonalBest {
			pb[index] = durNs
		}
		return 3
	}
	if isPersonalBest {
		pb[index] = durNs
		return 2
	}
	return 1
}

func (h *Hub) appendEventLocked(ev LiveEvent) {
	h.events = append(h.events, ev)
	if len(h.events) > maxEventsLog {
		h.events = h.events[len(h.events)-maxEventsLog:]
	}
}

func (h *Hub) sortedCarsLocked() []LiveCar {
	list := make([]*carRuntime, 0, len(h.cars))
	for _, rt := range h.cars {
		if rt.car.Connected {
			list = append(list, rt)
		}
	}
	isRace := h.session.Type == 3
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if isRace {
			if a.car.LapsCompleted != b.car.LapsCompleted {
				return a.car.LapsCompleted > b.car.LapsCompleted
			}
			if a.car.SplinePos != b.car.SplinePos {
				return a.car.SplinePos > b.car.SplinePos
			}
			return a.car.CarID < b.car.CarID
		}
		aHas := a.car.BestLapMs > 0
		bHas := b.car.BestLapMs > 0
		if aHas != bHas {
			return aHas
		}
		if aHas && a.car.BestLapMs != b.car.BestLapMs {
			return a.car.BestLapMs < b.car.BestLapMs
		}
		if a.car.LapsCompleted != b.car.LapsCompleted {
			return a.car.LapsCompleted > b.car.LapsCompleted
		}
		return a.car.CarID < b.car.CarID
	})

	out := make([]LiveCar, len(list))
	leaderBest := 0
	if len(list) > 0 && list[0].car.BestLapMs > 0 {
		leaderBest = list[0].car.BestLapMs
	}
	for i, rt := range list {
		c := copyLiveCar(rt.car)
		c.Position = i + 1
		if !isRace && leaderBest > 0 && c.BestLapMs > 0 {
			c.GapMs = c.BestLapMs - leaderBest
		} else if isRace && i > 0 && list[0].raceMs > 0 && rt.raceMs > list[0].raceMs {
			c.GapMs = int(rt.raceMs - list[0].raceMs)
		} else {
			c.GapMs = 0
		}
		if i > 0 {
			prev := list[i-1]
			if !isRace && prev.car.BestLapMs > 0 && c.BestLapMs > 0 {
				c.IntervalMs = c.BestLapMs - prev.car.BestLapMs
			} else if isRace && prev.raceMs > 0 && rt.raceMs > prev.raceMs {
				c.IntervalMs = int(rt.raceMs - prev.raceMs)
			} else {
				c.IntervalMs = 0
			}
		} else {
			c.IntervalMs = 0
		}

		key := carPositionKey(c)
		startPos, exists := h.startPositions[key]
		if !exists {
			startPos = c.Position
			h.startPositions[key] = startPos
		}
		c.PositionChange = startPos - c.Position

		out[i] = c
	}
	return out
}

func (h *Hub) checkTrackHasVisual(ctx context.Context, track, layout, trackID string) bool {
	track = trackid.StripCSP(track)
	trackID = trackid.NormalizeID(trackID)
	if h.cfg != nil && h.cfg.ACServerDir != "" && track != "" {
		base := filepath.Join(h.cfg.ACServerDir, "content", "tracks", track)
		var pngPath, iniPath string
		if layout != "" {
			pngPath = filepath.Join(base, layout, "map.png")
			iniPath = filepath.Join(base, layout, "data", "map.ini")
		} else {
			pngPath = filepath.Join(base, "map.png")
			iniPath = filepath.Join(base, "data", "map.ini")
		}
		if _, err := os.Stat(pngPath); err == nil {
			if _, err2 := os.Stat(iniPath); err2 == nil {
				return true
			}
		}
	}
	if h.store != nil && trackID != "" {
		pts, err := h.store.GetTrackOutline(ctx, trackID)
		if err == nil && len(pts) > 0 {
			return true
		}
	}
	return false
}

func (h *Hub) resolveTrackMeta(track, layout string) (string, int) {
	track = trackid.StripCSP(track)
	trackID := trackid.Make(track, layout)
	if h.cfg == nil || h.cfg.ACServerDir == "" || track == "" {
		return trackID, 0
	}
	candidates := []string{
		filepath.Join(h.cfg.ACServerDir, "content", "tracks", track, "ui", "ui_track.json"),
	}
	if layout != "" {
		candidates = append([]string{
			filepath.Join(h.cfg.ACServerDir, "content", "tracks", track, "ui", layout, "ui_track.json"),
		}, candidates...)
	}
	for _, p := range candidates {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var meta struct {
			Name   string `json:"name"`
			Length string `json:"length"`
		}
		if json.Unmarshal(raw, &meta) == nil {
			name := strings.TrimSpace(meta.Name)
			if name == "" {
				name = trackID
			}
			lengthM := parseTrackLengthMeters(meta.Length)
			return name, lengthM
		}
	}
	return trackID, 0
}

func parseTrackLengthMeters(s string) int {
	var digits strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	if digits.Len() == 0 {
		return 0
	}
	n, _ := strconv.Atoi(digits.String())
	return n
}

func (h *Hub) resolveCarMeta(model string) (name, brand, skinsJSON string) {
	if model == "" {
		return "", "", "[]"
	}
	name = model
	skinsJSON = "[]"
	if h.cfg == nil || h.cfg.ACServerDir == "" {
		return name, "", skinsJSON
	}
	uiPath := filepath.Join(h.cfg.ACServerDir, "content", "cars", model, "ui", "ui_car.json")
	if raw, err := os.ReadFile(uiPath); err == nil {
		var meta struct {
			Name  string `json:"name"`
			Brand string `json:"brand"`
		}
		if json.Unmarshal(raw, &meta) == nil {
			if strings.TrimSpace(meta.Name) != "" {
				name = strings.TrimSpace(meta.Name)
			}
			brand = strings.TrimSpace(meta.Brand)
		}
	}
	skinsDir := filepath.Join(h.cfg.ACServerDir, "content", "cars", model, "skins")
	if entries, err := os.ReadDir(skinsDir); err == nil {
		skins := make([]string, 0, len(entries))
		for _, e := range entries {
			if e.IsDir() {
				skins = append(skins, e.Name())
			}
		}
		if b, err := json.Marshal(skins); err == nil {
			skinsJSON = string(b)
		}
	}
	return name, brand, skinsJSON
}
