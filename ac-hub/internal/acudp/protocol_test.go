package acudp

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"net"
	"testing"
	"time"
)

func buildASCII(s string) []byte {
	b := make([]byte, 0, 1+len(s))
	b = append(b, uint8(len(s)))
	b = append(b, []byte(s)...)
	return b
}

func buildWString(s string) []byte {
	return appendWString(nil, s)
}

func buildF32(v float32) []byte {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], math.Float32bits(v))
	return b[:]
}

func buildU16(v uint16) []byte {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], v)
	return b[:]
}

func buildU32(v uint32) []byte {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	return b[:]
}

func TestDecodeSessionPackets50And59(t *testing.T) {
	for _, pktID := range []uint8{PacketNewSession, PacketSessionInfo} {
		var buf bytes.Buffer
		buf.WriteByte(pktID)
		buf.WriteByte(4)                        // version
		buf.WriteByte(0)                        // sessIndex
		buf.WriteByte(1)                        // currentSessionIndex
		buf.WriteByte(2)                        // sessionCount
		buf.Write(buildWString("测试服务器"))        // serverName UTF-32LE
		buf.Write(buildASCII("spa"))            // track
		buf.Write(buildASCII("gp"))             // trackConfig
		buf.Write(buildASCII("Practice"))       // name
		buf.WriteByte(1)                        // type
		buf.Write(buildU16(60))                 // time
		buf.Write(buildU16(0))                  // laps
		buf.Write(buildU16(30))                 // waitTime
		buf.WriteByte(22)                       // ambientTemp
		buf.WriteByte(28)                       // roadTemp
		buf.Write(buildASCII("3_clear"))        // weatherGraphics
		buf.Write(buildU32(uint32(123456)))     // elapsedMs (i32)

		pkt, err := DecodePacket(buf.Bytes())
		if err != nil {
			t.Fatalf("pkt %d decode failed: %v", pktID, err)
		}
		sp, ok := pkt.(*SessionPacket)
		if !ok {
			t.Fatalf("expected *SessionPacket, got %T", pkt)
		}
		if sp.PacketID != pktID || sp.ServerName != "测试服务器" || sp.Track != "spa" || sp.TrackConfig != "gp" {
			t.Fatalf("unexpected session fields: %+v", sp)
		}
		if sp.Name != "Practice" || sp.Type != 1 || sp.Time != 60 || sp.WaitTime != 30 || sp.AmbientTemp != 22 || sp.RoadTemp != 28 || sp.WeatherGraphics != "3_clear" || sp.ElapsedMs != 123456 {
			t.Fatalf("unexpected session values: %+v", sp)
		}
	}
}

func TestDecodeConnectionPackets51And52(t *testing.T) {
	for _, pktID := range []uint8{PacketNewConnection, PacketConnectionClosed} {
		var buf bytes.Buffer
		buf.WriteByte(pktID)
		buf.Write(buildWString("Driver One"))
		buf.Write(buildWString("90000008000000001"))
		buf.WriteByte(3)
		buf.Write(buildASCII("ks_ferrari_f2004"))
		buf.Write(buildASCII("00_default"))

		pkt, err := DecodePacket(buf.Bytes())
		if err != nil {
			t.Fatalf("pkt %d decode failed: %v", pktID, err)
		}
		cp, ok := pkt.(*ConnectionPacket)
		if !ok {
			t.Fatalf("expected *ConnectionPacket, got %T", pkt)
		}
		if cp.PacketID != pktID || cp.DriverName != "Driver One" || cp.DriverGuid != "90000008000000001" || cp.CarID != 3 || cp.CarModel != "ks_ferrari_f2004" || cp.CarSkin != "00_default" {
			t.Fatalf("unexpected connection packet: %+v", cp)
		}
	}
}

func TestDecodeCarUpdate53(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteByte(PacketCarUpdate)
	buf.WriteByte(5)
	buf.Write(buildF32(10.5))
	buf.Write(buildF32(-2.25))
	buf.Write(buildF32(300.75))
	buf.Write(buildF32(30.0))
	buf.Write(buildF32(0.5))
	buf.Write(buildF32(-40.0))
	buf.WriteByte(6)
	buf.Write(buildU16(17200))
	buf.Write(buildF32(0.412))

	pkt, err := DecodePacket(buf.Bytes())
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	cu := pkt.(*CarUpdatePacket)
	if cu.CarID != 5 || cu.Gear != 6 || cu.RPM != 17200 {
		t.Fatalf("unexpected scalar fields: %+v", cu)
	}
	if math.Abs(float64(cu.Pos[0]-10.5)) > 1e-5 || math.Abs(float64(cu.SplinePos-0.412)) > 1e-5 {
		t.Fatalf("unexpected float fields: %+v", cu)
	}
}

func TestDecodeCarInfo54(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteByte(PacketCarInfo)
	buf.WriteByte(2)
	buf.WriteByte(1)
	buf.Write(buildWString("ks_porsche_911_gt3_r_2016"))
	buf.Write(buildWString("01_white"))
	buf.Write(buildWString("Alice"))
	buf.Write(buildWString("Team A"))
	buf.Write(buildWString("90000008000000002"))

	pkt, err := DecodePacket(buf.Bytes())
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	ci := pkt.(*CarInfoPacket)
	if ci.CarID != 2 || !ci.IsConnected || ci.CarModel != "ks_porsche_911_gt3_r_2016" || ci.DriverTeam != "Team A" || ci.DriverGuid != "90000008000000002" {
		t.Fatalf("unexpected car info: %+v", ci)
	}
}

func TestDecodeSimplePackets55_56_57_58_60(t *testing.T) {
	// 55 END_SESSION
	{
		var buf bytes.Buffer
		buf.WriteByte(PacketEndSession)
		buf.Write(buildWString("results/2026_session.json"))
		pkt, err := DecodePacket(buf.Bytes())
		if err != nil || pkt.(*EndSessionPacket).Filename != "results/2026_session.json" {
			t.Fatalf("55 failed: %+v %v", pkt, err)
		}
	}
	// 56 VERSION
	{
		pkt, err := DecodePacket([]byte{PacketVersion, 4})
		if err != nil || pkt.(*VersionPacket).Version != 4 {
			t.Fatalf("56 failed: %+v %v", pkt, err)
		}
	}
	// 57 CHAT
	{
		var buf bytes.Buffer
		buf.WriteByte(PacketChat)
		buf.WriteByte(7)
		buf.Write(buildWString("hello 世界"))
		pkt, err := DecodePacket(buf.Bytes())
		if err != nil || pkt.(*ChatPacket).CarID != 7 || pkt.(*ChatPacket).Message != "hello 世界" {
			t.Fatalf("57 failed: %+v %v", pkt, err)
		}
	}
	// 58 CLIENT_LOADED
	{
		pkt, err := DecodePacket([]byte{PacketClientLoaded, 9})
		if err != nil || pkt.(*ClientLoadedPacket).CarID != 9 {
			t.Fatalf("58 failed: %+v %v", pkt, err)
		}
	}
	// 60 ERROR
	{
		var buf bytes.Buffer
		buf.WriteByte(PacketError)
		buf.Write(buildWString("bad command"))
		pkt, err := DecodePacket(buf.Bytes())
		if err != nil || pkt.(*ErrorPacket).Message != "bad command" {
			t.Fatalf("60 failed: %+v %v", pkt, err)
		}
	}
}

func TestDecodeLapCompleted73(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteByte(PacketLapCompleted)
	buf.WriteByte(1)
	buf.Write(buildU32(118890))
	buf.WriteByte(0)
	buf.WriteByte(2) // carsCount
	// car 0
	buf.WriteByte(1)
	buf.Write(buildU32(118890))
	buf.Write(buildU16(3))
	buf.WriteByte(1)
	// car 1
	buf.WriteByte(0)
	buf.Write(buildU32(119500))
	buf.Write(buildU16(2))
	buf.WriteByte(0)
	// grip
	buf.Write(buildF32(0.985))

	pkt, err := DecodePacket(buf.Bytes())
	if err != nil {
		t.Fatalf("73 failed: %v", err)
	}
	lp := pkt.(*LapCompletedPacket)
	if lp.CarID != 1 || lp.LapTime != 118890 || lp.Cuts != 0 || len(lp.Cars) != 2 {
		t.Fatalf("unexpected lap packet: %+v", lp)
	}
	if lp.Cars[0].Laps != 3 || lp.Cars[1].CarID != 0 || math.Abs(float64(lp.Grip-0.985)) > 1e-5 {
		t.Fatalf("unexpected lap leaderboard/grip: %+v", lp)
	}
}

func TestDecodeClientEvent130(t *testing.T) {
	// Type 10: car collision
	{
		var buf bytes.Buffer
		buf.WriteByte(PacketClientEvent)
		buf.WriteByte(EventCollisionWithCar)
		buf.WriteByte(2)
		buf.WriteByte(4)
		buf.Write(buildF32(45.5))
		buf.Write(buildF32(1))
		buf.Write(buildF32(2))
		buf.Write(buildF32(3))
		buf.Write(buildF32(0.1))
		buf.Write(buildF32(0.2))
		buf.Write(buildF32(0.3))
		pkt, err := DecodePacket(buf.Bytes())
		if err != nil {
			t.Fatalf("130/10 failed: %v", err)
		}
		ev := pkt.(*ClientEventPacket)
		if ev.EventType != 10 || ev.CarID != 2 || ev.OtherCarID != 4 || ev.ImpactSpeed != 45.5 {
			t.Fatalf("unexpected event 10: %+v", ev)
		}
	}
	// Type 11: env collision
	{
		var buf bytes.Buffer
		buf.WriteByte(PacketClientEvent)
		buf.WriteByte(EventCollisionWithEnv)
		buf.WriteByte(6)
		buf.Write(buildF32(88.0))
		buf.Write(buildF32(10))
		buf.Write(buildF32(0))
		buf.Write(buildF32(-5))
		buf.Write(buildF32(0))
		buf.Write(buildF32(0))
		buf.Write(buildF32(1))
		pkt, err := DecodePacket(buf.Bytes())
		if err != nil {
			t.Fatalf("130/11 failed: %v", err)
		}
		ev := pkt.(*ClientEventPacket)
		if ev.EventType != 11 || ev.CarID != 6 || ev.ImpactSpeed != 88.0 {
			t.Fatalf("unexpected event 11: %+v", ev)
		}
	}
}

func TestEncodeCommands200To209(t *testing.T) {
	if got := EncodeRealtimePosInterval(100); !bytes.Equal(got, []byte{200, 100, 0}) {
		t.Fatalf("200 mismatch: %v", got)
	}
	if got := EncodeGetCarInfo(12); !bytes.Equal(got, []byte{201, 12}) {
		t.Fatalf("201 mismatch: %v", got)
	}
	if got := EncodeSendChat(3, "hi"); !bytes.Equal(got, []byte{202, 3, 2, 'h', 0, 0, 0, 'i', 0, 0, 0}) {
		t.Fatalf("202 mismatch: %v", got)
	}
	if got := EncodeBroadcastChat("go"); !bytes.Equal(got, []byte{203, 2, 'g', 0, 0, 0, 'o', 0, 0, 0}) {
		t.Fatalf("203 mismatch: %v", got)
	}
	if got := EncodeGetSessionInfo(-1); !bytes.Equal(got, []byte{204, 0xff, 0xff}) {
		t.Fatalf("204 mismatch: %v", got)
	}
	if got := EncodeKickUser(7); !bytes.Equal(got, []byte{206, 7}) {
		t.Fatalf("206 mismatch: %v", got)
	}
	if got := EncodeNextSession(); !bytes.Equal(got, []byte{207}) {
		t.Fatalf("207 mismatch: %v", got)
	}
	if got := EncodeRestartSession(); !bytes.Equal(got, []byte{208}) {
		t.Fatalf("208 mismatch: %v", got)
	}
	if got := EncodeAdminCommand("/kick 1"); !bytes.Equal(got, append([]byte{209}, buildWString("/kick 1")...)) {
		t.Fatalf("209 mismatch: %v", got)
	}
}

func TestClientStartupAndNewSessionResend(t *testing.T) {
	serverConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("listen server udp: %v", err)
	}
	defer serverConn.Close()

	// Pick free port for client listen.
	probeConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("probe udp: %v", err)
	}
	clientAddr := probeConn.LocalAddr().String()
	probeConn.Close()

	client := NewClient(clientAddr, serverConn.LocalAddr().String(), 150, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	gotNewSess := make(chan struct{}, 1)
	go func() {
		_ = client.Start(ctx, func(pkt any, _ time.Time) {
			if sp, ok := pkt.(*SessionPacket); ok && sp.PacketID == PacketNewSession {
				select {
				case gotNewSess <- struct{}{}:
				default:
				}
			}
		})
	}()

	// Expect GET_SESSION_INFO(-1), REALTIMEPOS_INTERVAL(150), and 32x GET_CAR_INFO(0..31).
	_ = serverConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	seen := make(map[uint8]int)
	var clientPeer *net.UDPAddr
	buf := make([]byte, 512)
	for i := 0; i < 34; i++ {
		n, addr, err := serverConn.ReadFromUDP(buf)
		if err != nil {
			t.Fatalf("expected startup packet %d: %v", i, err)
		}
		clientPeer = addr
		if n > 0 {
			seen[buf[0]]++
		}
	}
	if seen[CmdGetSessionInfo] != 1 || seen[CmdRealtimePosInterval] != 1 || seen[CmdGetCarInfo] != 32 {
		t.Fatalf("unexpected startup packet counts: %+v", seen)
	}

	// Send NEW_SESSION(50) from fake server -> client should resend REALTIMEPOS_INTERVAL(150).
	var newSess bytes.Buffer
	newSess.WriteByte(PacketNewSession)
	newSess.WriteByte(4)
	newSess.WriteByte(0)
	newSess.WriteByte(0)
	newSess.WriteByte(1)
	newSess.Write(buildWString("Test"))
	newSess.Write(buildASCII("spa"))
	newSess.Write(buildASCII(""))
	newSess.Write(buildASCII("Practice"))
	newSess.WriteByte(1)
	newSess.Write(buildU16(10))
	newSess.Write(buildU16(0))
	newSess.Write(buildU16(0))
	newSess.WriteByte(20)
	newSess.WriteByte(25)
	newSess.Write(buildASCII("3_clear"))
	newSess.Write(buildU32(0))
	if _, err := serverConn.WriteToUDP(newSess.Bytes(), clientPeer); err != nil {
		t.Fatalf("write new session: %v", err)
	}

	select {
	case <-gotNewSess:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for NewSession callback")
	}

	_ = serverConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, _, err := serverConn.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("expected resent REALTIMEPOS_INTERVAL: %v", err)
	}
	if !bytes.Equal(buf[:n], EncodeRealtimePosInterval(150)) {
		t.Fatalf("unexpected resent packet: %v", buf[:n])
	}
	if !client.Connected() {
		t.Fatal("expected client.Connected() == true")
	}
}
