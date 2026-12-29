//go:build !docker

package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	osauthMocks "github.com/shellhub-io/shellhub/agent/pkg/osauth/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"
)

type fakeGosshConn struct{}

func (f *fakeGosshConn) User() string          { return "root" }
func (f *fakeGosshConn) SessionID() []byte     { return nil }
func (f *fakeGosshConn) ClientVersion() []byte { return nil }
func (f *fakeGosshConn) ServerVersion() []byte { return nil }
func (f *fakeGosshConn) RemoteAddr() net.Addr  { return &net.TCPAddr{} }
func (f *fakeGosshConn) LocalAddr() net.Addr   { return &net.TCPAddr{} }
func (f *fakeGosshConn) SendRequest(_ string, _ bool, _ []byte) (bool, []byte, error) {
	return false, nil, nil
}

func (f *fakeGosshConn) OpenChannel(_ string, _ []byte) (gossh.Channel, <-chan *gossh.Request, error) {
	return nil, nil, errors.New("not implemented")
}

func (f *fakeGosshConn) Close() error { return nil }

// Wait blocks until the returned channel is closed — used by tests to
// control when the "kill on disconnect" goroutine unblocks.
func (f *fakeGosshConn) Wait() error {
	select {}
}

// TestShell_DeniedCredentialSwitch verifies that Shell() returns a non-nil error
// and calls session.Exit(1) exactly once when checkCredentialSwitchFn returns an
// error. The gate must fire before any call to session.Pty() or
// generateShellCmd, so the test does NOT need a real ServerConn in the session
// context.
func TestShell_DeniedCredentialSwitch(t *testing.T) {
	origCheckCredentialSwitch := checkCredentialSwitchFn

	t.Cleanup(func() {
		checkCredentialSwitchFn = origCheckCredentialSwitch
	})

	checkCredentialSwitchFn = func() error {
		return errors.New("setgroups denied in unprivileged user namespace")
	}

	deviceName := "test-device"
	s := NewSessioner(&deviceName, "")

	sess := newFakeSession("session-cred-switch", "root")

	var retErr error

	assert.NotPanics(t, func() {
		retErr = s.Shell(sess)
	}, "Shell() must not panic when credential switch is denied")

	require.Error(t, retErr, "Shell() must return a non-nil error when credential switch is denied")
	assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCalled), "session.Exit must be called once")
	assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCode), "session.Exit must be called with code 1")
}

// TestExec_DeniedCredentialSwitch verifies that Exec() returns a non-nil error,
// calls session.Exit(1) exactly once with code 1, when checkCredentialSwitchFn
// returns an error. The gate must fire as the FIRST statement inside Exec(),
// before LookupUser, session.Pty(), command.NewCmd, initPtyFn, or cmd.Start.
func TestExec_DeniedCredentialSwitch(t *testing.T) {
	origCheckCredentialSwitch := checkCredentialSwitchFn

	t.Cleanup(func() {
		checkCredentialSwitchFn = origCheckCredentialSwitch
	})

	checkCredentialSwitchFn = func() error {
		return errors.New("setgroups denied in unprivileged user namespace")
	}

	deviceName := "test-device"
	s := NewSessioner(&deviceName, "")

	sess := newFakeSession("session-exec-cred-switch", "root")
	sess.command = []string{"/bin/true"}
	sess.rawCommand = "/bin/true"

	var retErr error

	assert.NotPanics(t, func() {
		retErr = s.Exec(sess)
	}, "Exec() must not panic when credential switch is denied")

	require.Error(t, retErr, "Exec() must return a non-nil error when credential switch is denied")
	assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCalled), "session.Exit must be called once")
	assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCode), "session.Exit must be called with code 1")
}

// TestHeredoc_StartFailure verifies that Heredoc() handles cmd.Start() failure
// without panicking. Before the fix, two nil-derefs were possible:
//  1. The kill-goroutine was launched before cmd.Start(), so cmd.Process was nil
//     when serverConn.Wait() returned, causing cmd.Process.Kill() to panic.
//  2. After cmd.Start() failed cmd.Wait() also failed and cmd.ProcessState was nil,
//     causing cmd.ProcessState.ExitCode() to panic.
//
// After the fix: cmd.Start() failure triggers an early-return — log.Warn + session.Exit(1)
// + return err — BEFORE launching any goroutine or reaching cmd.ProcessState.ExitCode().
func TestHeredoc_StartFailure(t *testing.T) {
	osauthMock := &osauthMocks.MockBackend{}
	osauth.Set(t, osauthMock)

	fakeUser := &osauth.User{
		UID:      0,
		GID:      0,
		Username: "root",
		Shell:    "/nonexistent/shell-that-does-not-exist",
		HomeDir:  "/root",
	}

	osauthMock.On("LookupUser", mock.AnythingOfType("string")).Return(fakeUser, nil).Maybe()
	osauthMock.On("ListGroups", mock.AnythingOfType("string")).Return([]uint32{}, nil).Maybe()

	deviceName := "test-device"
	s := NewSessioner(&deviceName, "")

	sess := newFakeSession("session-heredoc-start-fail", "root")

	fakeConn := &gossh.ServerConn{Conn: &fakeGosshConn{}}
	testCtx, ok := sess.ctx.(*testSSHContext)
	require.True(t, ok)
	testCtx.SetValue(gliderssh.ContextKeyConn, fakeConn)

	var retErr error

	assert.NotPanics(t, func() {
		retErr = s.Heredoc(sess)
	}, "Heredoc() must not panic when cmd.Start() fails")

	require.Error(t, retErr, "Heredoc() must return a non-nil error when cmd.Start() fails")
	assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCalled), "session.Exit must be called once")
	assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCode), "session.Exit must be called with exit code 1")
}

// TestHeredoc_DeniedCredentialSwitch verifies that Heredoc() returns a non-nil
// error, calls session.Exit(1) exactly once with code 1, and returns before any
// further work (generateShellCmd, pipe creation, serverConn lookup, cmd.Start)
// when checkCredentialSwitchFn returns an error. Because the gate fires as the
// FIRST statement, no ServerConn injection into the session context is needed.
func TestHeredoc_DeniedCredentialSwitch(t *testing.T) {
	origCheckCredentialSwitch := checkCredentialSwitchFn

	t.Cleanup(func() {
		checkCredentialSwitchFn = origCheckCredentialSwitch
	})

	checkCredentialSwitchFn = func() error {
		return errors.New("setgroups denied in unprivileged user namespace")
	}

	deviceName := "test-device"
	s := NewSessioner(&deviceName, "")

	sess := newFakeSession("session-heredoc-cred-switch", "root")

	var retErr error

	assert.NotPanics(t, func() {
		retErr = s.Heredoc(sess)
	}, "Heredoc() must not panic when credential switch is denied")

	require.Error(t, retErr, "Heredoc() must return a non-nil error when credential switch is denied")
	assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCalled), "session.Exit must be called once")
	assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCode), "session.Exit must be called with code 1")
}

// TestExec_NonPty_SucceedingCommand is a regression guard for the non-PTY path of
// Exec(). It verifies that:
//   - a real command starts and completes
//   - session.Exit is called with the command's actual exit code (0 for success)
//   - cmd.ProcessState nil-guard does not break the happy path
//
// This test is constrained to the native (non-docker) build because the docker
// variant of command.NewCmd wraps the binary inside /usr/bin/nsenter, which exits
// non-zero in environments that are not a real Docker-on-host setup (CI, dev
// containers, etc.).
func TestExec_NonPty_SucceedingCommand(t *testing.T) {
	osauthMock := &osauthMocks.MockBackend{}
	osauth.Set(t, osauthMock)

	fakeUser := &osauth.User{
		UID:      0,
		GID:      0,
		Username: "root",
		Shell:    "/bin/sh",
		HomeDir:  "/root",
	}

	osauthMock.On("LookupUser", mock.AnythingOfType("string")).Return(fakeUser, nil).Maybe()
	osauthMock.On("ListGroups", mock.AnythingOfType("string")).Return([]uint32{}, nil).Maybe()

	deviceName := "test-device"
	s := NewSessioner(&deviceName, "")

	sess := newFakeSession("session-exec-npty", "root")
	sess.isPty = false
	sess.command = []string{"true"}
	sess.rawCommand = "true"

	fakeConn := &gossh.ServerConn{Conn: &fakeGosshConn{}}
	testCtx, ok := sess.ctx.(*testSSHContext)
	require.True(t, ok)
	testCtx.SetValue(gliderssh.ContextKeyConn, fakeConn)

	var retErr error

	assert.NotPanics(t, func() {
		retErr = s.Exec(sess)
	}, "Exec() must not panic for a succeeding non-PTY command")

	require.NoError(t, retErr, "Exec() must return nil for a succeeding command")
	assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCalled), "session.Exit must be called")
	assert.Equal(t, int32(0), atomic.LoadInt32(&sess.exitCode), "session.Exit must be called with code 0 for true")
}

func TestSFTP_SendsTheSFTPServerExitCode(t *testing.T) {
	cases := []struct {
		name        string
		code        int32
		requireErrs require.ErrorAssertionFunc
	}{
		{name: "sftp server exits cleanly", code: 0, requireErrs: require.NoError},
		{name: "sftp server fails", code: 3, requireErrs: require.Error},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			osauthMock := &osauthMocks.MockBackend{}
			osauth.Set(t, osauthMock)

			osauthMock.On("LookupUser", mock.AnythingOfType("string")).Return(&osauth.User{
				UID:      0,
				GID:      0,
				Username: "root",
				Shell:    "/bin/sh",
				HomeDir:  "/root",
			}, nil)
			osauthMock.On("ListGroups", "root").Return([]uint32{}, nil)

			deviceName := "test-device"
			s := NewSessioner(&deviceName, fmt.Sprintf("exit %d", tc.code))

			sess := newFakeSession("session-sftp", "root")

			testCtx, ok := sess.ctx.(*testSSHContext)
			require.True(t, ok)
			testCtx.SetValue(gliderssh.ContextKeyConn, &gossh.ServerConn{Conn: &fakeGosshConn{}})

			tc.requireErrs(t, s.SFTP(sess))

			assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCalled), "session.Exit must be called")
			assert.Equal(t, tc.code, atomic.LoadInt32(&sess.exitCode))
		})
	}
}

func TestSFTP_DeniedCredentialSwitch(t *testing.T) {
	origCheckCredentialSwitch := checkCredentialSwitchFn

	t.Cleanup(func() {
		checkCredentialSwitchFn = origCheckCredentialSwitch
	})

	checkCredentialSwitchFn = func() error {
		return errors.New("setgroups denied in unprivileged user namespace")
	}

	deviceName := "test-device"
	started := filepath.Join(t.TempDir(), "started")
	s := NewSessioner(&deviceName, "echo started > "+started)

	sess := newFakeSession("session-sftp-cred-switch", "root")

	require.Error(t, s.SFTP(sess))
	assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCalled), "session.Exit must be called once")
	assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCode), "session.Exit must be called with code 1")
	assert.NoFileExists(t, started, "the SFTP server must not start when the credential switch is denied")
}

func TestSFTP_SendsExitStatus1WhenItCannotStart(t *testing.T) {
	cases := []struct {
		description string
		lookupErr   error
		shell       string
	}{
		{description: "the account cannot be looked up", lookupErr: errors.New("no such user"), shell: "/bin/sh"},
		{description: "the account's shell cannot be started", shell: "/nonexistent/shell"},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			origCheckCredentialSwitch := checkCredentialSwitchFn
			t.Cleanup(func() { checkCredentialSwitchFn = origCheckCredentialSwitch })
			checkCredentialSwitchFn = func() error { return nil }

			osauthMock := &osauthMocks.MockBackend{}
			osauth.Set(t, osauthMock)

			var looked *osauth.User
			if tc.lookupErr == nil {
				looked = &osauth.User{Username: "root", Shell: tc.shell, HomeDir: "/root"}
			}

			osauthMock.On("LookupUser", "root").Return(looked, tc.lookupErr)
			osauthMock.On("ListGroups", mock.Anything).Return([]uint32{}, nil).Maybe()

			deviceName := "test-device"
			s := NewSessioner(&deviceName, "exit 0")

			sess := newFakeSession("session-sftp-cannot-start", "root")

			require.Error(t, s.SFTP(sess))
			assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCalled), "session.Exit must be called once")
			assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCode), "session.Exit must be called with code 1")
		})
	}
}

func TestSFTP_RunsTheServerThroughTheLoginShell(t *testing.T) {
	received := filepath.Join(t.TempDir(), "argv")

	shell := filepath.Join(t.TempDir(), "sh")
	require.NoError(t, os.WriteFile(shell, []byte("#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\" > "+received+"\nexit 7\n"), 0o700)) //nolint:gosec // the test's login shell must be executable

	osauthMock := &osauthMocks.MockBackend{}
	osauth.Set(t, osauthMock)
	osauthMock.On("LookupUser", "alice").Return(&osauth.User{UID: uint32(os.Getuid()), GID: uint32(os.Getgid()), Username: "alice", Shell: shell, HomeDir: "/"}, nil) //nolint:gosec // ids are 32-bit
	osauthMock.On("ListGroups", "alice").Return([]uint32{}, nil)

	deviceName := "test-device"
	s := NewSessioner(&deviceName, "/opt/agent sftp")

	sess := newFakeSession("session-sftp-shell", "alice")

	testCtx, ok := sess.ctx.(*testSSHContext)
	require.True(t, ok)
	testCtx.SetValue(gliderssh.ContextKeyConn, &gossh.ServerConn{Conn: &fakeGosshConn{}})

	require.Error(t, s.SFTP(sess))

	got, err := os.ReadFile(received) //nolint:gosec // the path comes from t.TempDir
	require.NoError(t, err)
	assert.Equal(t, shell+"\n-c\n/opt/agent sftp\n", string(got), "the login shell runs the subsystem's command line through -c, as sshd runs sftp-server")
	assert.Equal(t, int32(7), atomic.LoadInt32(&sess.exitCode), "the shell's exit status is the session's")
}

func commandPath(t *testing.T, name string) string {
	t.Helper()

	path, err := exec.LookPath(name)
	require.NoError(t, err)

	return path
}

func TestSFTP_LetsTheLoginShellDecide(t *testing.T) {
	cases := []struct {
		description string
		shell       string
		serves      bool
		code        int32
	}{
		{description: "a shell that exits without running the command refuses it", shell: commandPath(t, "true"), serves: false, code: 0},
		{description: "a shell that fails without running the command refuses it", shell: commandPath(t, "false"), serves: false, code: 1},
		{description: "a shell that runs commands serves it", shell: "/bin/sh", serves: true, code: 0},
		{description: "an empty shell field means /bin/sh", shell: "", serves: true, code: 0},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			started := filepath.Join(t.TempDir(), "started")

			osauthMock := &osauthMocks.MockBackend{}
			osauth.Set(t, osauthMock)
			osauthMock.On("LookupUser", "svc").Return(&osauth.User{UID: uint32(os.Getuid()), GID: uint32(os.Getgid()), Username: "svc", Shell: tc.shell, HomeDir: "/"}, nil) //nolint:gosec // ids are 32-bit
			osauthMock.On("ListGroups", "svc").Return([]uint32{}, nil)

			deviceName := "test-device"
			s := NewSessioner(&deviceName, "echo started > "+started)

			sess := newFakeSession("session-sftp-shell-decides", "svc")

			testCtx, ok := sess.ctx.(*testSSHContext)
			require.True(t, ok)
			testCtx.SetValue(gliderssh.ContextKeyConn, &gossh.ServerConn{Conn: &fakeGosshConn{}})

			_ = s.SFTP(sess)

			if tc.serves {
				assert.FileExists(t, started, "the shell runs the SFTP server; an empty shell field means /bin/sh, as for sshd")
			} else {
				assert.NoFileExists(t, started, "a shell that runs no command never starts the SFTP server")
			}

			assert.Equal(t, tc.code, atomic.LoadInt32(&sess.exitCode), "the session ends with the shell's exit status")
		})
	}
}

func TestSession_WithoutAPtyLeadsItsOwnSession(t *testing.T) {
	leadsItsSession := `test "$(cut -d ' ' -f 6 /proc/$$/stat)" = "$$"`
	if runtime.GOOS != "linux" {
		leadsItsSession = `test "$(ps -o sid= -p $$ | tr -d ' ')" = "$$"`
	}

	cases := []struct {
		description string
		prepare     func(sess *fakeSession)
		run         func(s *Sessioner, sess *fakeSession) error
	}{
		{
			description: "exec without a pty",
			prepare: func(sess *fakeSession) {
				sess.command = []string{"test"}
				sess.rawCommand = leadsItsSession
			},
			run: func(s *Sessioner, sess *fakeSession) error { return s.Exec(sess) },
		},
		{
			description: "heredoc",
			prepare: func(sess *fakeSession) {
				sess.stdin = strings.NewReader(leadsItsSession + "\n")
			},
			run: func(s *Sessioner, sess *fakeSession) error { return s.Heredoc(sess) },
		},
		{
			description: "sftp",
			prepare:     func(*fakeSession) {},
			run:         func(s *Sessioner, sess *fakeSession) error { return s.SFTP(sess) },
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			osauthMock := &osauthMocks.MockBackend{}
			osauth.Set(t, osauthMock)

			osauthMock.On("LookupUser", mock.AnythingOfType("string")).Return(&osauth.User{
				UID:      0,
				GID:      0,
				Username: "root",
				Shell:    "/bin/sh",
				HomeDir:  "/root",
			}, nil).Maybe()
			osauthMock.On("ListGroups", mock.AnythingOfType("string")).Return([]uint32{}, nil).Maybe()

			deviceName := "test-device"
			s := NewSessioner(&deviceName, leadsItsSession)

			sess := newFakeSession("session-own-session", "root")
			tc.prepare(sess)

			testCtx, ok := sess.ctx.(*testSSHContext)
			require.True(t, ok)
			testCtx.SetValue(gliderssh.ContextKeyConn, &gossh.ServerConn{Conn: &fakeGosshConn{}})

			require.NoError(t, tc.run(s, sess))

			require.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCalled), "session.Exit must be called")
			assert.Equal(t, int32(0), atomic.LoadInt32(&sess.exitCode),
				"the command is still in the agent's session, where /dev/tty is the agent's controlling terminal")
		})
	}
}

func TestExec_DeliversASignalToTheCommand(t *testing.T) {
	signals, done, sess := startInterruptTrapExec(t)

	signals <- gliderssh.SIGINT

	requireExecExitedWith(t, done, sess, 3)
}

func TestExec_IgnoresAnUnknownSignal(t *testing.T) {
	signals, done, sess := startInterruptTrapExec(t)

	signals <- gliderssh.Signal("BOGUS")

	select {
	case <-done:
		t.Fatal("an unknown signal ended the command")
	case <-time.After(500 * time.Millisecond):
	}

	signals <- gliderssh.SIGINT

	requireExecExitedWith(t, done, sess, 3)
}

func startInterruptTrapExec(t *testing.T) (chan<- gliderssh.Signal, <-chan struct{}, *fakeSession) {
	t.Helper()

	osauthMock := &osauthMocks.MockBackend{}
	osauth.Set(t, osauthMock)

	osauthMock.On("LookupUser", mock.AnythingOfType("string")).Return(&osauth.User{
		UID:      0,
		GID:      0,
		Username: "root",
		Shell:    "/bin/sh",
		HomeDir:  "/root",
	}, nil).Maybe()
	osauthMock.On("ListGroups", mock.AnythingOfType("string")).Return([]uint32{}, nil).Maybe()

	ready := filepath.Join(t.TempDir(), "ready")

	deviceName := "test-device"
	s := NewSessioner(&deviceName, "")

	sess := newFakeSession("session-exec-signal", "root")
	sess.command = []string{"sh"}
	sess.rawCommand = fmt.Sprintf(`trap 'exit 3' INT; touch %s; for i in $(seq 1 100); do sleep 0.1; done`, ready)
	sess.signals = make(chan chan<- gliderssh.Signal, 1)

	testCtx, ok := sess.ctx.(*testSSHContext)
	require.True(t, ok)
	testCtx.SetValue(gliderssh.ContextKeyConn, &gossh.ServerConn{Conn: &fakeGosshConn{}})

	done := make(chan struct{})

	go func() {
		defer close(done)

		_ = s.Exec(sess)
	}()

	var signals chan<- gliderssh.Signal

	select {
	case signals = <-sess.signals:
	case <-time.After(10 * time.Second):
		t.Fatal("Exec never asked the session for its signals")
	}

	require.Eventually(t, func() bool {
		_, err := os.Stat(ready)

		return err == nil
	}, 10*time.Second, 10*time.Millisecond, "the command never installed its trap")

	return signals, done, sess
}

func requireExecExitedWith(t *testing.T, done <-chan struct{}, sess *fakeSession, code int32) {
	t.Helper()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the command did not react to the signal")
	}

	assert.Equal(t, code, atomic.LoadInt32(&sess.exitCode))
}

type disconnectableGosshConn struct {
	fakeGosshConn
	disconnected chan struct{}
}

func (c *disconnectableGosshConn) Wait() error {
	<-c.disconnected

	return nil
}

func newDisconnectableSession(t *testing.T, sessionID string) (*fakeSession, func()) {
	t.Helper()

	sess := newFakeSession(sessionID, "root")
	conn := &disconnectableGosshConn{disconnected: make(chan struct{})}

	testCtx, ok := sess.ctx.(*testSSHContext)
	require.True(t, ok)
	testCtx.SetValue(gliderssh.ContextKeyConn, &gossh.ServerConn{Conn: conn})

	return sess, func() { close(conn.disconnected) }
}

type disconnectCase struct {
	description string
	prepare     func(t *testing.T, sess *fakeSession, script string)
	run         func(s *Sessioner, sess *fakeSession) error
}

func disconnectCases() []disconnectCase {
	return []disconnectCase{
		{
			description: "exec without a pty",
			prepare: func(t *testing.T, sess *fakeSession, script string) {
				t.Helper()

				sess.command = []string{"sh"}
				sess.rawCommand = script
			},
			run: func(s *Sessioner, sess *fakeSession) error { return s.Exec(sess) },
		},
		{
			description: "heredoc",
			prepare: func(t *testing.T, sess *fakeSession, script string) {
				t.Helper()

				sess.stdin = strings.NewReader(script + "\n")
			},
			run: func(s *Sessioner, sess *fakeSession) error { return s.Heredoc(sess) },
		},
	}
}

func rootSessioner(t *testing.T) *Sessioner {
	t.Helper()

	osauthMock := &osauthMocks.MockBackend{}
	osauth.Set(t, osauthMock)

	osauthMock.On("LookupUser", mock.AnythingOfType("string")).Return(&osauth.User{
		UID:      0,
		GID:      0,
		Username: "root",
		Shell:    "/bin/sh",
		HomeDir:  "/root",
	}, nil).Maybe()
	osauthMock.On("ListGroups", mock.AnythingOfType("string")).Return([]uint32{}, nil).Maybe()

	deviceName := "test-device"

	return NewSessioner(&deviceName, "")
}

func runInBackground(run func() error) <-chan struct{} {
	done := make(chan struct{})

	go func() {
		defer close(done)

		_ = run()
	}()

	return done
}

func requireEnds(t *testing.T, done <-chan struct{}) {
	t.Helper()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the session never ended after the connection closed")
	}
}

func TestDisconnect_KillsTheCommandsBackgroundChildren(t *testing.T) {
	for _, tc := range disconnectCases() {
		t.Run(tc.description, func(t *testing.T) {
			s := rootSessioner(t)
			sess, disconnect := newDisconnectableSession(t, "session-disconnect")
			script, childPID := backgroundChildScript(t)
			tc.prepare(t, sess, script)

			done := runInBackground(func() error { return tc.run(s, sess) })
			child := childPID()

			disconnect()

			require.Eventually(t, func() bool { return processGone(child) }, 10*time.Second, 10*time.Millisecond,
				"the command's background child outlived the connection")
			requireEnds(t, done)
		})
	}
}

func TestDisconnect_EndsTheSessionWhenAProcessOutsideTheGroupHoldsThePipes(t *testing.T) {
	if _, err := exec.LookPath("setsid"); err != nil {
		t.Skip("setsid is not available on this system")
	}

	for _, tc := range disconnectCases() {
		t.Run(tc.description, func(t *testing.T) {
			s := rootSessioner(t)
			sess, disconnect := newDisconnectableSession(t, "session-disconnect-detached")
			script, childPID := childScript(t, "setsid sleep 60 & echo $! > %[1]s.tmp && mv %[1]s.tmp %[1]s")
			tc.prepare(t, sess, script)

			done := runInBackground(func() error { return tc.run(s, sess) })
			child := childPID()
			t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })

			require.Eventually(t, func() bool {
				session, err := unix.Getsid(child)

				return err == nil && session == child
			}, 10*time.Second, 10*time.Millisecond, "the background child never left the command's session")

			disconnect()

			requireEnds(t, done)
			assert.False(t, processGone(child), "the disconnect killed a process that had left the command's process group")
		})
	}
}

func TestDisconnect_KillsOnlyTheCommandWhenItSharesTheAgentsGroup(t *testing.T) {
	sess, disconnect := newDisconnectableSession(t, "session-disconnect-shared-group")
	script, childPID := backgroundChildScript(t)

	cmd := exec.CommandContext(t.Context(), "sh", "-c", script) //nolint:gosec // the test builds the script from its own temp dir
	require.NoError(t, cmd.Start())

	go func() { _ = cmd.Wait() }()

	_, err := armReap(sess, cmd)
	require.NoError(t, err)

	child := childPID()

	disconnect()

	require.Eventually(t, func() bool { return processGone(cmd.Process.Pid) }, 10*time.Second, 10*time.Millisecond,
		"the command outlived the connection")
	assert.Never(t, func() bool { return processGone(child) }, 300*time.Millisecond, 10*time.Millisecond,
		"the reap signalled the agent's own process group")
}

func TestDisconnect_AfterTheSessionEndedSignalsNothing(t *testing.T) {
	sess, disconnect := newDisconnectableSession(t, "session-disconnect-after-end")

	ended := exec.CommandContext(t.Context(), "true")
	startInOwnSession(ended)
	require.NoError(t, ended.Start())
	require.NoError(t, ended.Wait())

	reused := exec.CommandContext(t.Context(), "sleep", "60")
	startInOwnSession(reused)
	require.NoError(t, reused.Start())
	t.Cleanup(func() { _ = reused.Process.Kill(); _ = reused.Wait() })

	ended.Process = reused.Process

	stop, err := armReap(sess, ended)
	require.NoError(t, err)

	stop()
	disconnect()

	assert.Never(t, func() bool { return processGone(reused.Process.Pid) }, 300*time.Millisecond, 10*time.Millisecond,
		"the reap killed a process that took the ended command's PID")
}

func backgroundChildScript(t *testing.T) (string, func() int) {
	t.Helper()

	return childScript(t, "sleep 60 & echo $! > %[1]s.tmp && mv %[1]s.tmp %[1]s; wait")
}

func childScript(t *testing.T, format string) (string, func() int) {
	t.Helper()

	dir := t.TempDir()
	pidFile := filepath.Join(dir, "child.pid")
	script := fmt.Sprintf(format, pidFile)

	return script, func() int {
		var pid int

		require.Eventually(t, func() bool {
			raw, err := os.ReadFile(pidFile) //nolint:gosec // the path is inside the test's own temp dir
			if err != nil {
				return false
			}

			pid, err = strconv.Atoi(strings.TrimSpace(string(raw)))

			return err == nil
		}, 10*time.Second, 10*time.Millisecond, "the command never started its background child")

		proc, err := os.FindProcess(pid)
		require.NoError(t, err)
		t.Cleanup(func() {
			_ = proc.Kill()
			_ = proc.Release()
		})

		return pid
	}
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
