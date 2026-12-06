package acudp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"unicode/utf8"
)

// Server -> Plugin packet IDs.
const (
	PacketNewSession       uint8 = 50
	PacketNewConnection    uint8 = 51
	PacketConnectionClosed uint8 = 52
	PacketCarUpdate        uint8 = 53
	PacketCarInfo          uint8 = 54
	PacketEndSession       uint8 = 55
	PacketVersion          uint8 = 56
	PacketChat             uint8 = 57
	PacketClientLoaded     uint8 = 58
	PacketSessionInfo      uint8 = 59
	PacketError            uint8 = 60
	PacketLapCompleted     uint8 = 73
	PacketClientEvent      uint8 = 130
)

// Plugin -> Server packet IDs.
const (
	CmdRealtimePosInterval uint8 = 200
	CmdGetCarInfo          uint8 = 201
	CmdSendChat            uint8 = 202
	CmdBroadcastChat       uint8 = 203
	CmdGetSessionInfo      uint8 = 204
	CmdKickUser            uint8 = 206
	CmdNextSession         uint8 = 207
	CmdRestartSession      uint8 = 208
	CmdAdminCommand        uint8 = 209
)

// Client event types.
const (
	EventCollisionWithCar uint8 = 10
	EventCollisionWithEnv uint8 = 11
)

var (
	ErrTruncated     = errors.New("acudp: truncated packet")
	ErrUnknownPacket = errors.New("acudp: unknown packet id")
)

type SessionPacket struct {
	PacketID            uint8
	Version             uint8
	SessionIndex        uint8
	CurrentSessionIndex uint8
	SessionCount        uint8
	ServerName          string
	Track               string
	TrackConfig         string
	Name                string
	Type                uint8
	Time                uint16
	Laps                uint16
	WaitTime            uint16
	AmbientTemp         uint8
	RoadTemp            uint8
	WeatherGraphics     string
	ElapsedMs           int32
}

type ConnectionPacket struct {
	PacketID   uint8
	DriverName string
	DriverGuid string
	CarID      uint8
	CarModel   string
	CarSkin    string
}

type CarUpdatePacket struct {
	CarID     uint8
	Pos       [3]float32
	Vel       [3]float32
	Gear      uint8
	RPM       uint16
	SplinePos float32
}

type CarInfoPacket struct {
	CarID       uint8
	IsConnected bool
	CarModel    string
	CarSkin     string
	DriverName  string
	DriverTeam  string
	DriverGuid  string
}

type EndSessionPacket struct {
	Filename string
}

type VersionPacket struct {
	Version uint8
}

type ChatPacket struct {
	CarID   uint8
	Message string
}

type ClientLoadedPacket struct {
	CarID uint8
}

type ErrorPacket struct {
	Message string
}

type LapLeaderboardEntry struct {
	CarID     uint8
	Time      uint32
	Laps      uint16
	Completed uint8
}

type LapCompletedPacket struct {
	CarID uint8
	LapTime uint32
	Cuts  uint8
	Cars  []LapLeaderboardEntry
	Grip  float32
}

type ClientEventPacket struct {
	EventType   uint8
	CarID       uint8
	OtherCarID  uint8
	ImpactSpeed float32
	WorldPos    [3]float32
	RelPos      [3]float32
}

type reader struct {
	data []byte
	pos  int
}

func (r *reader) remaining() int {
	return len(r.data) - r.pos
}

func (r *reader) readU8() (uint8, error) {
	if r.remaining() < 1 {
		return 0, ErrTruncated
	}
	v := r.data[r.pos]
	r.pos++
	return v, nil
}

func (r *reader) readU16() (uint16, error) {
	if r.remaining() < 2 {
		return 0, ErrTruncated
	}
	v := binary.LittleEndian.Uint16(r.data[r.pos : r.pos+2])
	r.pos += 2
	return v, nil
}

func (r *reader) readU32() (uint32, error) {
	if r.remaining() < 4 {
		return 0, ErrTruncated
	}
	v := binary.LittleEndian.Uint32(r.data[r.pos : r.pos+4])
	r.pos += 4
	return v, nil
}

func (r *reader) readI32() (int32, error) {
	v, err := r.readU32()
	return int32(v), err
}

func (r *reader) readF32() (float32, error) {
	v, err := r.readU32()
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(v), nil
}

func (r *reader) readVec3() ([3]float32, error) {
	var out [3]float32
	for i := 0; i < 3; i++ {
		v, err := r.readF32()
		if err != nil {
			return out, err
		}
		out[i] = v
	}
	return out, nil
}

func (r *reader) readString() (string, error) {
	n, err := r.readU8()
	if err != nil {
		return "", err
	}
	if r.remaining() < int(n) {
		return "", ErrTruncated
	}
	s := string(r.data[r.pos : r.pos+int(n)])
	r.pos += int(n)
	return s, nil
}

func (r *reader) readWString() (string, error) {
	n, err := r.readU8()
	if err != nil {
		return "", err
	}
	byteLen := int(n) * 4
	if r.remaining() < byteLen {
		return "", ErrTruncated
	}
	runes := make([]rune, int(n))
	for i := 0; i < int(n); i++ {
		cp := binary.LittleEndian.Uint32(r.data[r.pos : r.pos+4])
		r.pos += 4
		if cp > utf8.MaxRune {
			runes[i] = utf8.RuneError
		} else {
			runes[i] = rune(cp)
		}
	}
	return string(runes), nil
}

// DecodePacket decodes a single Kunos UDP server-to-plugin packet.
// Returns one of *SessionPacket, *ConnectionPacket, *CarUpdatePacket, *CarInfoPacket,
// *EndSessionPacket, *VersionPacket, *ChatPacket, *ClientLoadedPacket, *ErrorPacket,
// *LapCompletedPacket, or *ClientEventPacket.
func DecodePacket(data []byte) (any, error) {
	r := &reader{data: data}
	pktID, err := r.readU8()
	if err != nil {
		return nil, err
	}

	switch pktID {
	case PacketNewSession, PacketSessionInfo:
		return decodeSession(pktID, r)
	case PacketNewConnection, PacketConnectionClosed:
		return decodeConnection(pktID, r)
	case PacketCarUpdate:
		return decodeCarUpdate(r)
	case PacketCarInfo:
		return decodeCarInfo(r)
	case PacketEndSession:
		fn, err := r.readWString()
		if err != nil {
			return nil, err
		}
		return &EndSessionPacket{Filename: fn}, nil
	case PacketVersion:
		v, err := r.readU8()
		if err != nil {
			return nil, err
		}
		return &VersionPacket{Version: v}, nil
	case PacketChat:
		carID, err := r.readU8()
		if err != nil {
			return nil, err
		}
		msg, err := r.readWString()
		if err != nil {
			return nil, err
		}
		return &ChatPacket{CarID: carID, Message: msg}, nil
	case PacketClientLoaded:
		carID, err := r.readU8()
		if err != nil {
			return nil, err
		}
		return &ClientLoadedPacket{CarID: carID}, nil
	case PacketError:
		msg, err := r.readWString()
		if err != nil {
			return nil, err
		}
		return &ErrorPacket{Message: msg}, nil
	case PacketLapCompleted:
		return decodeLapCompleted(r)
	case PacketClientEvent:
		return decodeClientEvent(r)
	default:
		return nil, fmt.Errorf("%w: %d", ErrUnknownPacket, pktID)
	}
}

func decodeSession(pktID uint8, r *reader) (*SessionPacket, error) {
	var p SessionPacket
	p.PacketID = pktID
	var err error
	if p.Version, err = r.readU8(); err != nil {
		return nil, err
	}
	if p.SessionIndex, err = r.readU8(); err != nil {
		return nil, err
	}
	if p.CurrentSessionIndex, err = r.readU8(); err != nil {
		return nil, err
	}
	if p.SessionCount, err = r.readU8(); err != nil {
		return nil, err
	}
	if p.ServerName, err = r.readWString(); err != nil {
		return nil, err
	}
	if p.Track, err = r.readString(); err != nil {
		return nil, err
	}
	if p.TrackConfig, err = r.readString(); err != nil {
		return nil, err
	}
	if p.Name, err = r.readString(); err != nil {
		return nil, err
	}
	if p.Type, err = r.readU8(); err != nil {
		return nil, err
	}
	if p.Time, err = r.readU16(); err != nil {
		return nil, err
	}
	if p.Laps, err = r.readU16(); err != nil {
		return nil, err
	}
	if p.WaitTime, err = r.readU16(); err != nil {
		return nil, err
	}
	if p.AmbientTemp, err = r.readU8(); err != nil {
		return nil, err
	}
	if p.RoadTemp, err = r.readU8(); err != nil {
		return nil, err
	}
	if p.WeatherGraphics, err = r.readString(); err != nil {
		return nil, err
	}
	if p.ElapsedMs, err = r.readI32(); err != nil {
		return nil, err
	}
	return &p, nil
}

func decodeConnection(pktID uint8, r *reader) (*ConnectionPacket, error) {
	var p ConnectionPacket
	p.PacketID = pktID
	var err error
	if p.DriverName, err = r.readWString(); err != nil {
		return nil, err
	}
	if p.DriverGuid, err = r.readWString(); err != nil {
		return nil, err
	}
	if p.CarID, err = r.readU8(); err != nil {
		return nil, err
	}
	if p.CarModel, err = r.readString(); err != nil {
		return nil, err
	}
	if p.CarSkin, err = r.readString(); err != nil {
		return nil, err
	}
	return &p, nil
}

func decodeCarUpdate(r *reader) (*CarUpdatePacket, error) {
	var p CarUpdatePacket
	var err error
	if p.CarID, err = r.readU8(); err != nil {
		return nil, err
	}
	if p.Pos, err = r.readVec3(); err != nil {
		return nil, err
	}
	if p.Vel, err = r.readVec3(); err != nil {
		return nil, err
	}
	if p.Gear, err = r.readU8(); err != nil {
		return nil, err
	}
	if p.RPM, err = r.readU16(); err != nil {
		return nil, err
	}
	if p.SplinePos, err = r.readF32(); err != nil {
		return nil, err
	}
	return &p, nil
}

func decodeCarInfo(r *reader) (*CarInfoPacket, error) {
	var p CarInfoPacket
	var err error
	if p.CarID, err = r.readU8(); err != nil {
		return nil, err
	}
	conn, err := r.readU8()
	if err != nil {
		return nil, err
	}
	p.IsConnected = conn != 0
	if p.CarModel, err = r.readWString(); err != nil {
		return nil, err
	}
	if p.CarSkin, err = r.readWString(); err != nil {
		return nil, err
	}
	if p.DriverName, err = r.readWString(); err != nil {
		return nil, err
	}
	if p.DriverTeam, err = r.readWString(); err != nil {
		return nil, err
	}
	if p.DriverGuid, err = r.readWString(); err != nil {
		return nil, err
	}
	return &p, nil
}

func decodeLapCompleted(r *reader) (*LapCompletedPacket, error) {
	var p LapCompletedPacket
	var err error
	if p.CarID, err = r.readU8(); err != nil {
		return nil, err
	}
	if p.LapTime, err = r.readU32(); err != nil {
		return nil, err
	}
	if p.Cuts, err = r.readU8(); err != nil {
		return nil, err
	}
	carsCount, err := r.readU8()
	if err != nil {
		return nil, err
	}
	p.Cars = make([]LapLeaderboardEntry, int(carsCount))
	for i := 0; i < int(carsCount); i++ {
		if p.Cars[i].CarID, err = r.readU8(); err != nil {
			return nil, err
		}
		if p.Cars[i].Time, err = r.readU32(); err != nil {
			return nil, err
		}
		if p.Cars[i].Laps, err = r.readU16(); err != nil {
			return nil, err
		}
		if p.Cars[i].Completed, err = r.readU8(); err != nil {
			return nil, err
		}
	}
	if p.Grip, err = r.readF32(); err != nil {
		return nil, err
	}
	return &p, nil
}

func decodeClientEvent(r *reader) (*ClientEventPacket, error) {
	var p ClientEventPacket
	var err error
	if p.EventType, err = r.readU8(); err != nil {
		return nil, err
	}
	switch p.EventType {
	case EventCollisionWithCar:
		if p.CarID, err = r.readU8(); err != nil {
			return nil, err
		}
		if p.OtherCarID, err = r.readU8(); err != nil {
			return nil, err
		}
	case EventCollisionWithEnv:
		if p.CarID, err = r.readU8(); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("acudp: unknown client event type: %d", p.EventType)
	}
	if p.ImpactSpeed, err = r.readF32(); err != nil {
		return nil, err
	}
	if p.WorldPos, err = r.readVec3(); err != nil {
		return nil, err
	}
	if p.RelPos, err = r.readVec3(); err != nil {
		return nil, err
	}
	return &p, nil
}

func appendWString(buf []byte, s string) []byte {
	runes := []rune(s)
	if len(runes) > 255 {
		runes = runes[:255]
	}
	buf = append(buf, uint8(len(runes)))
	var tmp [4]byte
	for _, r := range runes {
		binary.LittleEndian.PutUint32(tmp[:], uint32(r))
		buf = append(buf, tmp[:]...)
	}
	return buf
}

func EncodeRealtimePosInterval(intervalMs uint16) []byte {
	buf := make([]byte, 3)
	buf[0] = CmdRealtimePosInterval
	binary.LittleEndian.PutUint16(buf[1:3], intervalMs)
	return buf
}

func EncodeGetCarInfo(carID uint8) []byte {
	return []byte{CmdGetCarInfo, carID}
}

func EncodeSendChat(carID uint8, msg string) []byte {
	buf := make([]byte, 0, 2+1+len(msg)*4)
	buf = append(buf, CmdSendChat, carID)
	return appendWString(buf, msg)
}

func EncodeBroadcastChat(msg string) []byte {
	buf := make([]byte, 0, 1+1+len(msg)*4)
	buf = append(buf, CmdBroadcastChat)
	return appendWString(buf, msg)
}

func EncodeGetSessionInfo(sessionIndex int16) []byte {
	buf := make([]byte, 3)
	buf[0] = CmdGetSessionInfo
	binary.LittleEndian.PutUint16(buf[1:3], uint16(sessionIndex))
	return buf
}

func EncodeKickUser(carID uint8) []byte {
	return []byte{CmdKickUser, carID}
}

func EncodeNextSession() []byte {
	return []byte{CmdNextSession}
}

func EncodeRestartSession() []byte {
	return []byte{CmdRestartSession}
}

func EncodeAdminCommand(cmd string) []byte {
	buf := make([]byte, 0, 1+1+len(cmd)*4)
	buf = append(buf, CmdAdminCommand)
	return appendWString(buf, cmd)
}
