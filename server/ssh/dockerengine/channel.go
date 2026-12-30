package dockerengine

import (
	"net"
	"time"

	gossh "golang.org/x/crypto/ssh"
)

// ChannelConn is an SSH channel that carries the engine's API stream, as a [net.Conn]. Its deadlines do
// nothing, so a caller that has to stop a read or a write closes it.
type ChannelConn struct{ gossh.Channel }

var channelAddr = &net.UnixAddr{Name: "docker", Net: "ssh"}

// LocalAddr implements [net.Conn] with an address that is the same for every channel.
func (ChannelConn) LocalAddr() net.Addr { return channelAddr }

// RemoteAddr implements [net.Conn] with an address that is the same for every channel.
func (ChannelConn) RemoteAddr() net.Addr { return channelAddr }

// SetDeadline implements [net.Conn] and does nothing.
func (ChannelConn) SetDeadline(time.Time) error { return nil }

// SetReadDeadline implements [net.Conn] and does nothing.
func (ChannelConn) SetReadDeadline(time.Time) error { return nil }

// SetWriteDeadline implements [net.Conn] and does nothing.
func (ChannelConn) SetWriteDeadline(time.Time) error { return nil }
