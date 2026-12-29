package connector

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/docker/docker/api/types"
	dockercontainer "github.com/docker/docker/api/types/container"
	dockerclient "github.com/docker/docker/client"
	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

var errExecRefused = errors.New("exec refused by the fake docker client")

type recordingDockerClient struct {
	dockerclient.APIClient
	cmd []string
}

func (c *recordingDockerClient) ContainerExecCreate(_ context.Context, _ string, options dockercontainer.ExecOptions) (dockercontainer.ExecCreateResponse, error) {
	c.cmd = options.Cmd

	return dockercontainer.ExecCreateResponse{}, errExecRefused
}

type userContext struct {
	gliderssh.Context
	user *osauth.User
	conn *gossh.ServerConn
}

func (c *userContext) Value(key any) any {
	switch {
	case key == "user":
		return c.user
	case key == gliderssh.ContextKeyConn && c.conn != nil:
		return c.conn
	default:
		return nil
	}
}

type execSession struct {
	gliderssh.Session
	ctx        *userContext
	isPty      bool
	rawCommand string
	command    []string
	stdin      io.Reader
	exitCodes  chan int
}

func (s *execSession) Read(p []byte) (int, error) { return s.stdin.Read(p) }

func (s *execSession) Write(p []byte) (int, error) { return len(p), nil }

func (s *execSession) Stderr() io.ReadWriter { return &bytes.Buffer{} }

func (s *execSession) Exit(code int) error {
	s.exitCodes <- code

	return nil
}

func (s *execSession) Context() gliderssh.Context { return s.ctx }

func (s *execSession) RawCommand() string { return s.rawCommand }

func (s *execSession) Command() []string { return s.command }

func (s *execSession) Pty() (gliderssh.Pty, <-chan gliderssh.Window, bool) {
	return gliderssh.Pty{}, nil, s.isPty
}

func TestExec_RunsTheCommandThroughTheLoginShell(t *testing.T) {
	cases := []struct {
		name  string
		isPty bool
	}{
		{name: "without a pty", isPty: false},
		{name: "with a pty", isPty: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			docker := &recordingDockerClient{}
			container := "container"
			s := NewSessioner(&container, docker)

			err := s.Exec(&execSession{
				ctx:        &userContext{user: &osauth.User{Username: "git", Shell: "/usr/bin/git-shell"}, conn: connectedServerConn()},
				isPty:      tc.isPty,
				rawCommand: "touch /tmp/hook && echo $HOME",
				command:    []string{"touch", "/tmp/hook", "&&", "echo", "$HOME"},
			})
			require.ErrorIs(t, err, errExecRefused)

			assert.Equal(t, []string{"/usr/bin/git-shell", "-c", "touch /tmp/hook && echo $HOME"}, docker.cmd)
		})
	}
}

func TestExec_FallsBackToShWhenTheAccountHasNoShell(t *testing.T) {
	docker := &recordingDockerClient{}
	container := "container"
	s := NewSessioner(&container, docker)

	err := s.Exec(&execSession{
		ctx:        &userContext{user: &osauth.User{Username: "app"}, conn: connectedServerConn()},
		rawCommand: "id",
		command:    []string{"id"},
	})
	require.ErrorIs(t, err, errExecRefused)

	assert.Equal(t, []string{"/bin/sh", "-c", "id"}, docker.cmd)
}

type disconnectableConn struct {
	gossh.Conn
	disconnected chan struct{}
}

func (c *disconnectableConn) Wait() error {
	<-c.disconnected

	return nil
}

func connectedServerConn() *gossh.ServerConn {
	return &gossh.ServerConn{Conn: &disconnectableConn{disconnected: make(chan struct{})}}
}

type runningExecDockerClient struct {
	dockerclient.APIClient
	agentSide net.Conn
	pid       int
	exited    bool
	exitCode  int
}

func (c *runningExecDockerClient) ContainerExecCreate(_ context.Context, _ string, _ dockercontainer.ExecOptions) (dockercontainer.ExecCreateResponse, error) {
	return dockercontainer.ExecCreateResponse{ID: "exec"}, nil
}

func (c *runningExecDockerClient) ContainerExecAttach(_ context.Context, _ string, _ dockercontainer.ExecAttachOptions) (types.HijackedResponse, error) {
	return types.HijackedResponse{Conn: c.agentSide, Reader: bufio.NewReader(c.agentSide)}, nil
}

func (c *runningExecDockerClient) ContainerExecInspect(_ context.Context, _ string) (dockercontainer.ExecInspect, error) {
	return dockercontainer.ExecInspect{Running: !c.exited && !processGone(c.pid), Pid: c.pid, ExitCode: c.exitCode}, nil
}

type attachedExec struct {
	sessioner  *Sessioner
	session    *execSession
	stdin      *io.PipeWriter
	dockerSide net.Conn
	disconnect func()
}

func newAttachedExec(t *testing.T, docker *runningExecDockerClient, isPty bool) *attachedExec {
	t.Helper()

	agentSide, dockerSide := socketPair(t)

	stdinReader, stdinWriter := io.Pipe()
	t.Cleanup(func() { _ = stdinWriter.Close() })
	conn := &disconnectableConn{disconnected: make(chan struct{})}

	var once sync.Once
	disconnect := func() {
		once.Do(func() {
			close(conn.disconnected)
			_ = stdinWriter.Close()
		})
	}
	t.Cleanup(disconnect)

	docker.agentSide = agentSide
	container := "container"

	return &attachedExec{
		sessioner: NewSessioner(&container, docker),
		session: &execSession{
			ctx:        &userContext{user: &osauth.User{Username: "app"}, conn: &gossh.ServerConn{Conn: conn}},
			isPty:      isPty,
			rawCommand: "sleep 300",
			command:    []string{"sleep", "300"},
			stdin:      stdinReader,
			exitCodes:  make(chan int, 1),
		},
		stdin:      stdinWriter,
		dockerSide: dockerSide,
		disconnect: disconnect,
	}
}

func socketPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			close(accepted)

			return
		}
		accepted <- conn
	}()

	dialer := &net.Dialer{}
	agentSide, err := dialer.DialContext(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = agentSide.Close() })

	dockerSide := receiveWithin(t, accepted, "the fake docker side never accepted the attach")
	require.NotNil(t, dockerSide)
	t.Cleanup(func() { _ = dockerSide.Close() })

	return agentSide, dockerSide
}

func startSleep(t *testing.T) int {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "sleep", "300")
	require.NoError(t, cmd.Start())

	reaped := make(chan struct{})

	go func() {
		defer close(reaped)

		_ = cmd.Wait()
	}()
	t.Cleanup(func() { <-reaped })

	return cmd.Process.Pid
}

func processGone(pid int) bool {
	if runtime.GOOS != "linux" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		state, err := exec.CommandContext(ctx, "ps", "-o", "state=", "-p", strconv.Itoa(pid)).Output() //nolint:gosec // the only argument that varies is a PID

		return err != nil || bytes.HasPrefix(state, []byte("Z"))
	}

	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return true
	}

	afterName := bytes.LastIndexByte(stat, ')')

	return afterName >= 0 && afterName+2 < len(stat) && stat[afterName+2] == 'Z'
}

func receiveWithin[T any](t *testing.T, ch <-chan T, failure string) T {
	t.Helper()

	select {
	case value := <-ch:
		return value
	case <-time.After(10 * time.Second):
		t.Fatal(failure)

		return *new(T)
	}
}

func runInBackground(run func() error) <-chan error {
	done := make(chan error, 1)
	go func() { done <- run() }()

	return done
}

var sessionHandlers = []struct {
	name           string
	isPty          bool
	endsOnStdinEOF bool
	run            func(s *Sessioner, session gliderssh.Session) error
}{
	{name: "shell", isPty: true, endsOnStdinEOF: true, run: (*Sessioner).Shell},
	{name: "exec without a pty", run: (*Sessioner).Exec},
	{name: "exec with a pty", isPty: true, run: (*Sessioner).Exec},
	{name: "heredoc", run: (*Sessioner).Heredoc},
}

func TestDisconnect_KillsTheCommandAndEndsTheSession(t *testing.T) {
	for _, handler := range sessionHandlers {
		t.Run(handler.name, func(t *testing.T) {
			pid := startSleep(t)
			attached := newAttachedExec(t, &runningExecDockerClient{pid: pid}, handler.isPty)
			logs := logtest.NewGlobal()
			t.Cleanup(logs.Reset)

			done := runInBackground(func() error { return handler.run(attached.sessioner, attached.session) })

			attached.disconnect()

			require.Eventually(t, func() bool { return processGone(pid) }, 10*time.Second, 10*time.Millisecond,
				"the command outlived the connection")

			require.NoError(t, receiveWithin(t, done, "the session never ended after the connection closed"))

			assert.Empty(t, logs.AllEntries(), "a client disconnect was logged as a failure")
		})
	}
}

func TestDisconnect_EndsTheSessionWhoseInputIsNotRead(t *testing.T) {
	for _, handler := range sessionHandlers {
		t.Run(handler.name, func(t *testing.T) {
			pid := startSleep(t)
			attached := newAttachedExec(t, &runningExecDockerClient{pid: pid}, handler.isPty)

			done := runInBackground(func() error { return handler.run(attached.sessioner, attached.session) })

			var written atomic.Int64
			go func() {
				chunk := make([]byte, 32*1024)
				for {
					n, err := attached.stdin.Write(chunk)
					written.Add(int64(n))
					if err != nil {
						return
					}
				}
			}()
			require.Eventually(t, func() bool {
				before := written.Load()
				time.Sleep(100 * time.Millisecond)

				return before > 0 && written.Load() == before
			}, 10*time.Second, 10*time.Millisecond, "the input never filled the attach connection")

			attached.disconnect()

			require.Eventually(t, func() bool { return processGone(pid) }, 10*time.Second, 10*time.Millisecond,
				"the command outlived the connection")

			require.NoError(t, receiveWithin(t, done, "the session never ended after the connection closed"))
		})
	}
}

func TestStdinEOF_KeepsTheCommandRunningWhileConnected(t *testing.T) {
	for _, handler := range sessionHandlers {
		if handler.endsOnStdinEOF {
			continue
		}

		t.Run(handler.name, func(t *testing.T) {
			pid := startSleep(t)
			attached := newAttachedExec(t, &runningExecDockerClient{pid: pid}, handler.isPty)

			done := runInBackground(func() error { return handler.run(attached.sessioner, attached.session) })

			require.NoError(t, attached.stdin.Close())

			assert.Never(t, func() bool { return len(done) > 0 || processGone(pid) }, 300*time.Millisecond, 10*time.Millisecond,
				"stdin EOF ended the session or killed the command")

			require.NoError(t, attached.dockerSide.Close())
			require.NoError(t, receiveWithin(t, done, "the session never ended after the output closed"))
		})
	}
}

func TestFinishedCommand_ReportsItsExitCode(t *testing.T) {
	for _, handler := range sessionHandlers {
		t.Run(handler.name, func(t *testing.T) {
			pid := startSleep(t)
			attached := newAttachedExec(t, &runningExecDockerClient{pid: pid, exited: true, exitCode: 3}, handler.isPty)

			done := runInBackground(func() error { return handler.run(attached.sessioner, attached.session) })

			require.NoError(t, attached.dockerSide.Close())
			require.NoError(t, receiveWithin(t, done, "the session never ended after the output closed"))

			assert.Equal(t, 3, receiveWithin[int](t, attached.session.exitCodes, "the session never reported an exit code"))
			assert.False(t, processGone(pid), "a finished command's PID was killed")
		})
	}
}

func TestMissingServerConnection_StartsNothingInTheContainer(t *testing.T) {
	for _, handler := range sessionHandlers {
		t.Run(handler.name, func(t *testing.T) {
			docker := &recordingDockerClient{}
			container := "container"

			err := handler.run(NewSessioner(&container, docker), &execSession{
				ctx:        &userContext{user: &osauth.User{Username: "app"}},
				isPty:      handler.isPty,
				rawCommand: "sleep 300",
				command:    []string{"sleep", "300"},
			})
			require.ErrorIs(t, err, ErrServerConnNotFound)

			assert.Nil(t, docker.cmd, "an exec started without a connection to watch")
		})
	}
}

func watchersRunning() int {
	stacks := make([]byte, 1<<20)
	n := runtime.Stack(stacks, true)

	return bytes.Count(stacks[:n], []byte("connector.watchDisconnect("))
}

func TestFinishedSession_LeavesNoWatcherOnTheConnection(t *testing.T) {
	for _, handler := range sessionHandlers {
		t.Run(handler.name, func(t *testing.T) {
			pid := startSleep(t)
			attached := newAttachedExec(t, &runningExecDockerClient{pid: pid, exited: true}, handler.isPty)

			done := runInBackground(func() error { return handler.run(attached.sessioner, attached.session) })

			require.Eventually(t, func() bool { return watchersRunning() > 0 }, 5*time.Second, 10*time.Millisecond,
				"the running session never started watching its connection")

			require.NoError(t, attached.dockerSide.Close())
			require.NoError(t, receiveWithin(t, done, "the session never ended after the output closed"))

			require.Eventually(t, func() bool { return watchersRunning() == 0 }, 5*time.Second, 10*time.Millisecond,
				"a finished session kept waiting for its connection to end")
		})
	}
}
