package acudp

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/config"
)

var _ config.PluginSender = (*Client)(nil)

// PacketHandler processes a decoded UDP packet from AssettoServer.
type PacketHandler func(pkt any, recvTime time.Time)

// Client manages the Kunos UDP plugin socket and command sending.
type Client struct {
	listenAddr         string
	sendAddr           string
	realtimeIntervalMs uint16
	logger             *slog.Logger

	mu       sync.Mutex
	conn     *net.UDPConn
	peerAddr *net.UDPAddr
	closed   atomic.Bool
	lastRecv atomic.Int64 // unix nano
}

// NewClient creates a new Kunos UDP plugin client.
func NewClient(listenAddr, sendAddr string, realtimeIntervalMs int, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	if realtimeIntervalMs <= 0 {
		realtimeIntervalMs = 100
	}
	if realtimeIntervalMs > 65535 {
		realtimeIntervalMs = 65535
	}
	return &Client{
		listenAddr:         listenAddr,
		sendAddr:           sendAddr,
		realtimeIntervalMs: uint16(realtimeIntervalMs),
		logger:             logger,
	}
}

// Start binds the UDP socket, sends initial discovery packets, and runs the receive loop until ctx is cancelled.
func (c *Client) Start(ctx context.Context, handler PacketHandler) error {
	laddr, err := net.ResolveUDPAddr("udp", c.listenAddr)
	if err != nil {
		return err
	}
	raddr, err := net.ResolveUDPAddr("udp", c.sendAddr)
	if err != nil {
		return err
	}
	conn, err := net.ListenUDP("udp", laddr)
	if err != nil {
		return err
	}

	c.mu.Lock()
	c.conn = conn
	c.peerAddr = raddr
	c.closed.Store(false)
	c.mu.Unlock()

	// Cancel-driven close so ReadFromUDP unblocks cleanly on ctx.Done().
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = c.Close()
		case <-done:
		}
	}()

	// Initial handshake & state sync off the receive loop.
	go c.sendStartupSync(ctx)

	buf := make([]byte, 4096)
	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			if c.closed.Load() || ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			c.logger.Warn("acudp read error", "err", err)
			continue
		}
		if n == 0 {
			continue
		}
		now := time.Now()
		c.lastRecv.Store(now.UnixNano())

		raw := make([]byte, n)
		copy(raw, buf[:n])

		pkt, err := DecodePacket(raw)
		if err != nil {
			c.logger.Debug("acudp decode error", "err", err, "len", n)
			continue
		}

		if sp, ok := pkt.(*SessionPacket); ok && sp.PacketID == PacketNewSession {
			go func() {
				if err := c.SendRealtimePosInterval(c.realtimeIntervalMs); err != nil {
					c.logger.Debug("acudp resend realtime interval failed", "err", err)
				}
			}()
		}

		if handler != nil {
			handler(pkt, now)
		}
	}
}

func (c *Client) sendStartupSync(ctx context.Context) {
	if err := c.GetSessionInfo(-1); err != nil {
		c.logger.Debug("acudp initial GET_SESSION_INFO failed", "err", err)
	}
	if err := c.SendRealtimePosInterval(c.realtimeIntervalMs); err != nil {
		c.logger.Debug("acudp initial REALTIMEPOS_INTERVAL failed", "err", err)
	}
	for carID := uint8(0); carID < 32; carID++ {
		if ctx.Err() != nil {
			return
		}
		if err := c.GetCarInfo(carID); err != nil {
			c.logger.Debug("acudp initial GET_CAR_INFO failed", "carId", carID, "err", err)
			return
		}
	}
}

// Close closes the underlying UDP socket.
func (c *Client) Close() error {
	c.closed.Store(true)
	c.mu.Lock()
	conn := c.conn
	c.conn = nil
	c.mu.Unlock()
	if conn != nil {
		return conn.Close()
	}
	return nil
}

// Connected reports whether any UDP packet has been received from AssettoServer.
func (c *Client) Connected() bool {
	return c.lastRecv.Load() > 0
}

// LastReceivedAt returns the timestamp of the last received UDP packet, or zero time if none.
func (c *Client) LastReceivedAt() time.Time {
	ns := c.lastRecv.Load()
	if ns == 0 {
		return time.Time{}
	}
	return time.Unix(0, ns)
}

func (c *Client) send(payload []byte) error {
	c.mu.Lock()
	conn := c.conn
	peer := c.peerAddr
	c.mu.Unlock()
	if conn == nil || peer == nil {
		return errors.New("acudp: client not started")
	}
	_, err := conn.WriteToUDP(payload, peer)
	return err
}

func (c *Client) SendRealtimePosInterval(intervalMs uint16) error {
	return c.send(EncodeRealtimePosInterval(intervalMs))
}

func (c *Client) GetCarInfo(carID uint8) error {
	return c.send(EncodeGetCarInfo(carID))
}

func (c *Client) GetSessionInfo(sessionIndex int16) error {
	return c.send(EncodeGetSessionInfo(sessionIndex))
}

func (c *Client) SendChat(carID uint8, msg string) error {
	return c.send(EncodeSendChat(carID, msg))
}

func (c *Client) BroadcastChat(msg string) error {
	return c.send(EncodeBroadcastChat(msg))
}

func (c *Client) KickUser(carID uint8) error {
	return c.send(EncodeKickUser(carID))
}

func (c *Client) NextSession() error {
	return c.send(EncodeNextSession())
}

func (c *Client) RestartSession() error {
	return c.send(EncodeRestartSession())
}

func (c *Client) AdminCommand(cmd string) error {
	return c.send(EncodeAdminCommand(cmd))
}
