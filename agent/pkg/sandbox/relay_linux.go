//go:build linux

package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
	"golang.org/x/sys/unix"
)

const (
	relayHandoffTimeout = 30 * time.Second
	relayMessageSize    = 1024
	listenBacklog       = 16
)

// LoopbackRelay serves a loopback sandbox's ports from the agent's side: the session's own
// network namespace has nothing behind its loopback, so the helper binds each allowed port there
// and hands the listeners over, and the relay carries every connection to the same port on the
// device's loopback.
type LoopbackRelay struct {
	agent  *os.File
	helper *os.File
}

// NewLoopbackRelay is a relay whose Helper end the session's helper must inherit. Serve starts
// carrying connections. It returns the error of creating the socket pair the ends share.
func NewLoopbackRelay() (*LoopbackRelay, error) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("create the loopback relay: %w", err)
	}

	if err := unix.SetNonblock(fds[0], true); err != nil {
		closeAll(fds[:])

		return nil, fmt.Errorf("create the loopback relay: %w", err)
	}

	return &LoopbackRelay{
		agent:  os.NewFile(uintptr(fds[0]), "sandbox-relay-agent"),
		helper: os.NewFile(uintptr(fds[1]), "sandbox-relay-helper"),
	}, nil
}

// Helper is the end the session's helper inherits.
func (r *LoopbackRelay) Helper() *os.File {
	return r.helper
}

// Serve waits, in its own goroutine, for the helper to hand over its listeners, and from then on
// carries each connection to the same port on the device's loopback until every process of the
// session has let go of the helper's end. When no listener arrives within thirty seconds, the
// helper failed before binding them, and the relay closes.
func (r *LoopbackRelay) Serve() {
	go r.serve()
}

func (r *LoopbackRelay) serve() {
	defer func() { _ = r.agent.Close() }()

	listeners, err := r.receive()
	_ = r.helper.Close()

	if err != nil {
		log.WithError(err).Warn("the sandboxed session handed over no loopback listener")

		return
	}

	ctx, cancel := context.WithCancel(context.Background()) //nolint:contextcheck // the relay outlives the request that started the session
	defer cancel()

	var wg sync.WaitGroup

	for port, listener := range listeners {
		wg.Go(func() { accept(ctx, listener, port) })
	}

	_, _ = io.Copy(io.Discard, r.agent)

	for _, listener := range listeners {
		_ = listener.Close()
	}

	wg.Wait()
}

func (r *LoopbackRelay) receive() (map[int]net.Listener, error) {
	if err := r.agent.SetReadDeadline(time.Now().Add(relayHandoffTimeout)); err != nil { //nolint:forbidigo // a deadline for the helper's handoff
		return nil, err
	}

	buf := make([]byte, relayMessageSize)
	oob := make([]byte, unix.CmsgSpace(4*MaxPorts))

	raw, err := r.agent.SyscallConn()
	if err != nil {
		return nil, err
	}

	var n, oobn int

	var recvErr error

	if err := raw.Read(func(fd uintptr) bool {
		n, oobn, _, _, recvErr = unix.Recvmsg(int(fd), buf, oob, 0)

		return !errors.Is(recvErr, unix.EAGAIN)
	}); err != nil {
		return nil, err
	}

	if recvErr != nil {
		return nil, recvErr
	}

	if err := r.agent.SetReadDeadline(time.Time{}); err != nil {
		return nil, err
	}

	var ports []int
	if err := json.Unmarshal(buf[:n], &ports); err != nil {
		return nil, fmt.Errorf("read the relayed ports: %w", err)
	}

	fds, err := rights(oob[:oobn])
	if err != nil {
		return nil, err
	}

	if len(fds) != len(ports) {
		closeAll(fds)

		return nil, errors.New("the helper handed over a listener per port it did not name")
	}

	listeners := make(map[int]net.Listener, len(ports))

	for i, fd := range fds {
		file := os.NewFile(uintptr(fd), "sandbox-relay-listener")
		listener, err := net.FileListener(file)
		_ = file.Close()

		if err != nil {
			closeAll(fds[i+1:])

			return nil, fmt.Errorf("adopt the listener of port %d: %w", ports[i], err)
		}

		listeners[ports[i]] = listener
	}

	return listeners, nil
}

func rights(oob []byte) ([]int, error) {
	messages, err := unix.ParseSocketControlMessage(oob)
	if err != nil {
		return nil, fmt.Errorf("read the relayed listeners: %w", err)
	}

	var fds []int

	for _, message := range messages {
		received, err := unix.ParseUnixRights(&message)
		if err != nil {
			return nil, fmt.Errorf("read the relayed listeners: %w", err)
		}

		fds = append(fds, received...)
	}

	return fds, nil
}

func closeAll(fds []int) {
	for _, fd := range fds {
		_ = unix.Close(fd)
	}
}

func accept(ctx context.Context, listener net.Listener, port int) {
	target := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))

	for {
		session, err := listener.Accept()
		if err != nil {
			return
		}

		go relay(ctx, session, target)
	}
}

func relay(ctx context.Context, session net.Conn, target string) {
	defer func() { _ = session.Close() }()

	device, err := (&net.Dialer{}).DialContext(ctx, "tcp", target)
	if err != nil {
		return
	}
	defer func() { _ = device.Close() }()

	done := make(chan struct{})

	go func() {
		_, _ = io.Copy(device, session)
		closeWrite(device)
		close(done)
	}()

	_, _ = io.Copy(session, device)
	closeWrite(session)
	<-done
}

func closeWrite(conn net.Conn) {
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.CloseWrite()
	}
}

func bindLoopbackPorts(ports []int) ([]int, error) {
	fds := make([]int, 0, len(ports))

	for _, port := range ports {
		fd, err := unix.Socket(unix.AF_INET, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
		if err != nil {
			closeAll(fds)

			return nil, fmt.Errorf("open the listener of port %d: %w", port, err)
		}

		fds = append(fds, fd)

		if err := unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_REUSEADDR, 1); err != nil {
			closeAll(fds)

			return nil, fmt.Errorf("open the listener of port %d: %w", port, err)
		}

		if err := unix.Bind(fd, &unix.SockaddrInet4{Port: port, Addr: [4]byte{127, 0, 0, 1}}); err != nil {
			closeAll(fds)

			return nil, fmt.Errorf("bind port %d: %w", port, err)
		}

		if err := unix.Listen(fd, listenBacklog); err != nil {
			closeAll(fds)

			return nil, fmt.Errorf("listen on port %d: %w", port, err)
		}
	}

	return fds, nil
}

func bringLoopbackUp() error {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("bring the loopback up: %w", err)
	}
	defer func() { _ = unix.Close(fd) }()

	req, err := unix.NewIfreq("lo")
	if err != nil {
		return fmt.Errorf("bring the loopback up: %w", err)
	}

	if err := unix.IoctlIfreq(fd, unix.SIOCGIFFLAGS, req); err != nil {
		return fmt.Errorf("bring the loopback up: %w", err)
	}

	req.SetUint16(req.Uint16() | unix.IFF_UP)

	if err := unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, req); err != nil {
		return fmt.Errorf("bring the loopback up: %w", err)
	}

	return nil
}

func handOverLoopback(p *Profile, relay int) error {
	if err := bringLoopbackUp(); err != nil {
		return err
	}

	fds, err := bindLoopbackPorts(p.Network.Ports)
	if err != nil {
		return err
	}
	defer closeAll(fds)

	ports, err := json.Marshal(p.Network.Ports)
	if err != nil {
		return err
	}

	if err := unix.Sendmsg(relay, ports, unix.UnixRights(fds...), nil, 0); err != nil {
		return fmt.Errorf("hand the loopback listeners to the agent: %w", err)
	}

	return nil
}
