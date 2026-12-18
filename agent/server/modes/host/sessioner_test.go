package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"testing"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	osauthMocks "github.com/shellhub-io/shellhub/agent/pkg/osauth/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

type devNull struct{}

func (devNull) Read([]byte) (int, error) { return 0, io.EOF }

func (devNull) Write(p []byte) (int, error) { return len(p), nil }

type fakeSession struct {
	user       string
	environ    []string
	pty        gliderssh.Pty
	winCh      <-chan gliderssh.Window
	isPty      bool
	remoteAddr net.Addr
	localAddr  net.Addr
	ctx        gliderssh.Context
	command    []string
	rawCommand string
	signals    chan chan<- gliderssh.Signal
	stderr     io.ReadWriter
	stdin      io.Reader

	exitCalled int32 // atomic: 0 = not called, 1 = called
	exitCode   int32 // atomic: last code passed to Exit()
}

// --- gossh.Channel methods ---

func (f *fakeSession) Read(data []byte) (int, error) {
	if f.stdin != nil {
		return f.stdin.Read(data)
	}

	return 0, io.EOF
}

func (f *fakeSession) Write(data []byte) (int, error) { return len(data), nil }

func (f *fakeSession) Close() error { return nil }

func (f *fakeSession) CloseWrite() error { return nil }

func (f *fakeSession) SendRequest(name string, wantReply bool, payload []byte) (bool, error) {
	return false, nil
}

func (f *fakeSession) Stderr() io.ReadWriter {
	if f.stderr != nil {
		return f.stderr
	}

	return devNull{}
}

// --- gliderssh.Session methods ---

func (f *fakeSession) User() string { return f.user }

func (f *fakeSession) RemoteAddr() net.Addr { return f.remoteAddr }

func (f *fakeSession) LocalAddr() net.Addr { return f.localAddr }

func (f *fakeSession) Environ() []string { return f.environ }

func (f *fakeSession) Exit(code int) error {
	atomic.StoreInt32(&f.exitCalled, 1)
	atomic.StoreInt32(&f.exitCode, int32(code)) //nolint:gosec

	return nil
}

func (f *fakeSession) Command() []string { return f.command }

func (f *fakeSession) RawCommand() string { return f.rawCommand }

func (f *fakeSession) Subsystem() string { return "" }

func (f *fakeSession) PublicKey() gliderssh.PublicKey { return nil }

func (f *fakeSession) Context() gliderssh.Context { return f.ctx }

func (f *fakeSession) Permissions() gliderssh.Permissions {
	return gliderssh.Permissions{}
}

func (f *fakeSession) Pty() (gliderssh.Pty, <-chan gliderssh.Window, bool) {
	return f.pty, f.winCh, f.isPty
}

func (f *fakeSession) EmulatedPty() bool { return false }

func (f *fakeSession) Signals(c chan<- gliderssh.Signal) {
	if f.signals != nil && c != nil {
		f.signals <- c
	}
}

func (f *fakeSession) Break(c chan<- bool) {}

func newFakeSession(sessionID, user string) *fakeSession {
	ctx := &testSSHContext{
		Context:   context.Background(),
		user:      user,
		sessionID: sessionID,
	}
	ctx.SetValue(gliderssh.ContextKeySessionID, sessionID)

	return &fakeSession{
		user:       user,
		remoteAddr: &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 12345},
		localAddr:  &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 22},
		ctx:        ctx,
		winCh:      make(chan gliderssh.Window),
	}
}

var _ gossh.Channel = (*fakeSession)(nil)

// TestPtyFailureHint verifies the ptyFailureHint helper:
//   - wrapping syscall.ENOTTY yields a non-empty hint
//   - an error whose message contains "inappropriate ioctl for device" yields a non-empty hint
//   - an unrelated error yields an empty string
func TestPtyFailureHint(t *testing.T) {
	const wantHint = "the system may not support PTY allocation — ensure /dev/ptmx is accessible and the agent is not in a restricted environment"

	tests := []struct {
		name      string
		err       error
		wantEmpty bool
	}{
		{
			name:      "wrapped ENOTTY yields hint",
			err:       fmt.Errorf("wrapped: %w", syscall.ENOTTY),
			wantEmpty: false,
		},
		{
			name:      "message contains 'inappropriate ioctl for device' yields hint",
			err:       errors.New("inappropriate ioctl for device"),
			wantEmpty: false,
		},
		{
			name:      "unrelated error yields empty hint",
			err:       errors.New("some unrelated error"),
			wantEmpty: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hint := PtyFailureHint(tt.err)

			if tt.wantEmpty {
				assert.Empty(t, hint, "expected empty hint for unrelated error")
			} else {
				assert.Equal(t, wantHint, hint, "expected diagnostic hint for pty failure error")
			}
		})
	}
}

func TestPtyStartOptionsBoundsTheOwnerID(t *testing.T) {
	original := geteuidFn
	t.Cleanup(func() { geteuidFn = original })

	geteuidFn = func() int { return 0 }

	cases := []struct {
		description string
		uid         uint32
		wantOwner   bool
	}{
		{
			description: "hands the pty over for an ordinary account",
			uid:         1000,
			wantOwner:   true,
		},
		{
			description: "hands it over at the largest id an int can hold everywhere",
			uid:         math.MaxInt32,
			wantOwner:   true,
		},
		{
			description: "skips the hand-over rather than wrap the id negative",
			uid:         math.MaxInt32 + 1,
			wantOwner:   false,
		},
		{
			description: "skips (uid_t)-1, which is not an account",
			uid:         math.MaxUint32,
			wantOwner:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			opts := ptyStartOptions(tc.uid)
			if tc.wantOwner {
				assert.Len(t, opts, 2)
			} else {
				assert.Len(t, opts, 1)
			}
		})
	}
}

func TestPtyStartOptionsSkipsTheHandOverWhenNotRoot(t *testing.T) {
	original := geteuidFn
	t.Cleanup(func() { geteuidFn = original })

	geteuidFn = func() int { return 1000 }

	assert.Len(t, ptyStartOptions(1000), 1)
}

func TestCommandPipes_ClosesTheChildsEndsWhenTheStderrPipeIsRefused(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "/bin/true")
	stderrAlreadySet := io.Discard
	cmd.Stderr = stderrAlreadySet

	stdin, stdout, stderr, err := commandPipes(cmd)
	require.Error(t, err)

	assert.Nil(t, stdin)
	assert.Nil(t, stdout)
	assert.Nil(t, stderr)

	for _, end := range []any{cmd.Stdin, cmd.Stdout} {
		file, ok := end.(*os.File)
		require.True(t, ok)

		assert.ErrorIs(t, file.Close(), os.ErrClosed)
	}
}

func TestSessionsWithoutAPtyEndWhenThePipesCannotBeOpened(t *testing.T) {
	cases := []struct {
		name string
		run  func(s *Sessioner, sess *fakeSession) error
	}{
		{name: "exec without a pty", run: func(s *Sessioner, sess *fakeSession) error { return s.Exec(sess) }},
		{name: "heredoc", run: func(s *Sessioner, sess *fakeSession) error { return s.Heredoc(sess) }},
		{name: "sftp", run: func(s *Sessioner, sess *fakeSession) error { return s.SFTP(sess) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			origCheckCredentialSwitch := checkCredentialSwitchFn
			origCommandPipes := commandPipesFn

			t.Cleanup(func() {
				checkCredentialSwitchFn = origCheckCredentialSwitch
				commandPipesFn = origCommandPipes
			})

			checkCredentialSwitchFn = func() error { return nil }
			commandPipesFn = func(*exec.Cmd) (io.WriteCloser, io.ReadCloser, io.ReadCloser, error) {
				return nil, nil, nil, syscall.EMFILE
			}

			osauthMock := &osauthMocks.MockBackend{}
			osauth.Set(t, osauthMock)
			osauthMock.On("LookupUser", "root").Return(&osauth.User{
				Username: "root",
				Shell:    "/bin/sh",
				HomeDir:  "/root",
			}, nil)
			osauthMock.On("ListGroups", mock.Anything).Return([]uint32{}, nil).Maybe()

			deviceName := "test-device"
			sess := newFakeSession("session-pipe-failure", "root")
			sess.command = []string{"/bin/true"}
			sess.rawCommand = "/bin/true"

			var err error

			require.NotPanics(t, func() {
				err = tc.run(NewSessioner(&deviceName, ""), sess)
			})

			require.ErrorIs(t, err, syscall.EMFILE)
			assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCalled))
			assert.Equal(t, int32(1), atomic.LoadInt32(&sess.exitCode))
		})
	}
}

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
