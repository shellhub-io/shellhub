package dockerengine

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"syscall"
	"time"
)

// Stream is the byte stream a client speaks the Docker API over, such as an SSH channel. CloseWrite
// ends only the sending half.
type Stream interface {
	io.ReadWriter
	CloseWrite() error
}

// Serve answers the HTTP requests that arrive on client with handler until client ends or ctx is
// cancelled. It returns the error that kept it from starting, and nil otherwise. It does not close
// client, and it returns while a read of client may still be pending.
func Serve(ctx context.Context, client Stream, handler http.Handler) error {
	near, far, err := socketPair()
	if err != nil {
		return err
	}
	defer closeAll(near, far)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stop := context.AfterFunc(ctx, func() { _ = near.Close() })
	defer stop()

	go func() {
		_, _ = io.Copy(near, client)
		_ = near.CloseWrite()
	}()

	listener := &oneConn{conn: far, closed: make(chan struct{})}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: time.Minute,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	go server.Serve(listener) //nolint:errcheck // it ends with the connection, and the copy below sees that

	_, _ = io.Copy(client, near)
	_ = client.CloseWrite()

	cancel()

	return server.Close()
}

func socketPair() (near, far *net.UnixConn, err error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}

	near, nearErr := unixConn(fds[0])
	far, farErr := unixConn(fds[1])

	if err := errors.Join(nearErr, farErr); err != nil {
		closeAll(near, far)

		return nil, nil, err
	}

	return near, far, nil
}

func closeAll(conns ...*net.UnixConn) {
	for _, conn := range conns {
		if conn != nil {
			_ = conn.Close()
		}
	}
}

func unixConn(fd int) (*net.UnixConn, error) {
	file := os.NewFile(uintptr(fd), "docker-engine")
	defer file.Close() //nolint:errcheck // net.FileConn duplicated the descriptor

	conn, err := net.FileConn(file)
	if err != nil {
		return nil, err
	}

	unix, ok := conn.(*net.UnixConn)
	if !ok {
		return nil, net.UnknownNetworkError("unix")
	}

	return unix, nil
}

type oneConn struct {
	conn   net.Conn
	once   sync.Once
	closed chan struct{}
	taken  bool
}

func (l *oneConn) Accept() (net.Conn, error) {
	if !l.taken {
		l.taken = true

		return l.conn, nil
	}

	<-l.closed

	return nil, net.ErrClosed
}

func (l *oneConn) Close() error {
	l.once.Do(func() { close(l.closed) })

	return nil
}

func (l *oneConn) Addr() net.Addr { return l.conn.LocalAddr() }
