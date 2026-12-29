package connector

import (
	"errors"
	"io"
	"net"
	"sync"

	"github.com/docker/docker/api/types"
	dockerclient "github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	"github.com/shellhub-io/shellhub/agent/server/modes"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

// ErrUserNotFound is returned when the session carries no authenticated user, which means
// the authenticator did not run or did not store its result.
var ErrUserNotFound = errors.New("user not found on context")

// ErrServerConnNotFound is returned when the session context carries no SSH server connection, so
// the session has no disconnect to watch and its command is never started.
var ErrServerConnNotFound = errors.New("server connection not found on context")

var _ modes.Sessioner = (*Sessioner)(nil)

// Sessioner implements the Sessioner interface when the server is running in connector mode.
type Sessioner struct {
	container *string
	docker    dockerclient.APIClient
}

// NewSessioner creates a new instance of Sessioner for the connector mode.
// The container is a pointer to a string because when the server is created, we don't know the device name yet, that
// is set later.
func NewSessioner(container *string, docker dockerclient.APIClient) *Sessioner {
	return &Sessioner{
		container: container,
		docker:    docker,
	}
}

// Shell handles the server's SSH shell session when server is running in connector mode.
//
// When the client disconnects, Shell closes the attach connection and kills the shell if it is
// still running. It returns ErrUserNotFound when the session carries no authenticated user,
// ErrServerConnNotFound when it carries no SSH server connection, and the Docker client's error
// when the exec cannot be created or attached.
func (s *Sessioner) Shell(session gliderssh.Session) error {
	sspty, _, _ := session.Pty()

	container := *s.container

	user, ok := session.Context().Value("user").(*osauth.User)
	if !ok {
		return ErrUserNotFound
	}

	serverConn, err := sessionServerConn(session)
	if err != nil {
		return err
	}

	resp, id, err := attachShellToContainer(session.Context(), s.docker, container, user, [2]int{sspty.Window.Height, sspty.Window.Width})
	if err != nil {
		return err
	}
	defer resp.Close()

	stopWatch := closeOnDisconnect(serverConn, resp)
	defer stopWatch()

	go func() {
		defer resp.Close()

		copyInput(resp.Conn, session)
	}()

	if _, err := io.Copy(session, resp.Conn); copyFailed(err) {
		log.WithError(err).Error("connector session I/O failed")
	}

	s.exit(session, id)

	return nil
}

// Exec handles the SSH's server exec session when server is running in connector mode.
//
// When the client disconnects, Exec closes the attach connection and kills the command if it is
// still running. It returns ErrUserNotFound when the session carries no authenticated user,
// ErrServerConnNotFound when it carries no SSH server connection, and the Docker client's error
// when the exec cannot be created or attached.
func (s *Sessioner) Exec(session gliderssh.Session) error {
	sspty, _, isPty := session.Pty()

	container := *s.container

	user, ok := session.Context().Value("user").(*osauth.User)
	if !ok {
		return ErrUserNotFound
	}

	serverConn, err := sessionServerConn(session)
	if err != nil {
		return err
	}

	resp, id, err := attachExecToContainer(session.Context(), s.docker, container, user, isPty, session.RawCommand(), [2]int{sspty.Window.Height, sspty.Window.Width})
	if err != nil {
		return err
	}
	defer resp.Close()

	stopWatch := closeOnDisconnect(serverConn, resp)
	defer stopWatch()

	go func() {
		defer resp.CloseWrite() //nolint:errcheck // the program may have closed its input first

		copyInput(resp.Conn, session)
	}()

	if isPty {
		if _, err := io.Copy(session, resp.Reader); copyFailed(err) {
			log.WithError(err).Error("connector session I/O failed")
		}
	} else {
		if _, err := stdcopy.StdCopy(session, session.Stderr(), resp.Reader); copyFailed(err) {
			log.WithError(err).Error("connector session I/O failed")
		}
	}

	s.exit(session, id)

	return nil
}

// Heredoc handles the server's SSH heredoc session when server is running in connector mode.
//
// When the client disconnects, Heredoc closes the attach connection and kills the shell if it is
// still running. It returns ErrUserNotFound when the session carries no authenticated user,
// ErrServerConnNotFound when it carries no SSH server connection, and the Docker client's error
// when the exec cannot be created or attached.
//
// heredoc is special block of code that contains multi-line strings that will be redirected to a stdin of a shell. It
// request a shell, but doesn't allocate a pty.
func (s *Sessioner) Heredoc(session gliderssh.Session) error {
	sspty, _, _ := session.Pty()

	container := *s.container

	user, ok := session.Context().Value("user").(*osauth.User)
	if !ok {
		return ErrUserNotFound
	}

	serverConn, err := sessionServerConn(session)
	if err != nil {
		return err
	}

	resp, id, err := attachHereDocToContainer(session.Context(), s.docker, container, user, [2]int{sspty.Window.Height, sspty.Window.Width})
	if err != nil {
		return err
	}
	defer resp.Close()

	stopWatch := closeOnDisconnect(serverConn, resp)
	defer stopWatch()

	go func() {
		defer resp.CloseWrite() //nolint:errcheck // the program may have closed its input first

		copyInput(resp.Conn, session)
	}()

	if _, err := stdcopy.StdCopy(session, session.Stderr(), resp.Reader); copyFailed(err) {
		log.WithError(err).Error("connector session I/O failed")
	}

	s.exit(session, id)

	return nil
}

func sessionServerConn(session gliderssh.Session) (*gossh.ServerConn, error) {
	serverConn, ok := session.Context().Value(gliderssh.ContextKeyConn).(*gossh.ServerConn)
	if !ok {
		return nil, ErrServerConnNotFound
	}

	return serverConn, nil
}

var connWatches sync.Map

func disconnected(serverConn *gossh.ServerConn) <-chan struct{} {
	gone := make(chan struct{})

	watch, watching := connWatches.LoadOrStore(serverConn, gone)
	if !watching {
		go func() {
			serverConn.Wait() //nolint:errcheck // only the disconnect matters, not how the connection ended

			connWatches.Delete(serverConn)
			close(gone)
		}()
	}

	return watch.(chan struct{}) //nolint:forcetypeassert // connWatches only ever stores chan struct{}
}

func closeOnDisconnect(serverConn *gossh.ServerConn, resp *types.HijackedResponse) (stop func()) {
	ended := make(chan struct{})

	go watchDisconnect(disconnected(serverConn), ended, resp)

	return func() { close(ended) }
}

func watchDisconnect(gone, ended <-chan struct{}, resp *types.HijackedResponse) {
	select {
	case <-gone:
		resp.Close()
	case <-ended:
	}
}

func (s *Sessioner) exit(session gliderssh.Session, id string) {
	code, err := exitCodeExecFromContainer(s.docker, id)
	if err != nil {
		log.WithError(err).Error("connector session I/O failed")
	}

	session.Exit(code) //nolint:errcheck // the client may be gone already
}

func copyFailed(err error) bool {
	return err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed)
}

func copyInput(dst io.Writer, src io.Reader) {
	if _, err := io.Copy(dst, src); copyFailed(err) {
		log.WithError(err).Error("connector session I/O failed")
	}
}
