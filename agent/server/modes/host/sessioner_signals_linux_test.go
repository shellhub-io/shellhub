//go:build !docker

package host

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	osauthMocks "github.com/shellhub-io/shellhub/agent/pkg/osauth/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

type signalDisarmSession struct {
	gliderssh.Session
	onDisarm func()
}

func (s *signalDisarmSession) Signals(c chan<- gliderssh.Signal) {
	if c == nil && s.onDisarm != nil {
		s.onDisarm()
	}

	s.Session.Signals(c)
}

func currentTestOSUser(t *testing.T, shell string) *osauth.User {
	t.Helper()

	cur, err := user.Current()
	require.NoError(t, err)

	uid, err := strconv.ParseUint(cur.Uid, 10, 32)
	require.NoError(t, err)

	gid, err := strconv.ParseUint(cur.Gid, 10, 32)
	require.NoError(t, err)

	return &osauth.User{
		UID:      uint32(uid),
		GID:      uint32(gid),
		Username: cur.Username,
		HomeDir:  t.TempDir(),
		Shell:    shell,
	}
}

func systemShell(*testing.T, string) string {
	return "/bin/sh"
}

func shellThatReportsItsPID(t *testing.T, pidFile string) string {
	t.Helper()

	script := filepath.Join(t.TempDir(), "login-shell")
	body := fmt.Sprintf("#!/bin/sh\necho $$ > %q\nexit 0\n", pidFile)
	require.NoError(t, os.WriteFile(script, []byte(body), 0o700)) //nolint:gosec // the test's login shell must be executable

	return script
}

func TestSessioner_DisarmsSignalsWhilePIDIsStillHeld(t *testing.T) {
	cases := []struct {
		name       string
		loginShell func(t *testing.T, pidFile string) string
		run        func(t *testing.T, s *Sessioner, u *osauth.User, pidFile string, onDisarm func()) error
	}{
		{
			name:       "exec without pty",
			loginShell: systemShell,
			run: func(t *testing.T, s *Sessioner, u *osauth.User, pidFile string, onDisarm func()) error {
				t.Helper()
				base := newFakeSession("sig-disarm-exec-nopty", u.Username)
				base.ctx.SetValue(gliderssh.ContextKeyConn, &gossh.ServerConn{Conn: &fakeGosshConn{}})
				base.rawCommand = fmt.Sprintf("echo $$ > %q; exit 0", pidFile)
				base.command = []string{"sh", "-c", base.rawCommand}

				return s.Exec(&signalDisarmSession{Session: base, onDisarm: onDisarm})
			},
		},
		{
			name:       "exec with pty",
			loginShell: systemShell,
			run: func(t *testing.T, s *Sessioner, u *osauth.User, pidFile string, onDisarm func()) error {
				t.Helper()
				base := newFakeSession("sig-disarm-exec-pty", u.Username)
				base.ctx.SetValue(gliderssh.ContextKeyConn, &gossh.ServerConn{Conn: &fakeGosshConn{}})
				base.pty = openPty(t)
				base.isPty = true
				base.rawCommand = fmt.Sprintf("echo $$ > %q; exit 0", pidFile)
				base.command = []string{"sh", "-c", base.rawCommand}

				return s.Exec(&signalDisarmSession{Session: base, onDisarm: onDisarm})
			},
		},
		{
			name:       "heredoc",
			loginShell: systemShell,
			run: func(t *testing.T, s *Sessioner, u *osauth.User, pidFile string, onDisarm func()) error {
				t.Helper()
				base := newFakeSession("sig-disarm-heredoc", u.Username)
				base.ctx.SetValue(gliderssh.ContextKeyConn, &gossh.ServerConn{Conn: &fakeGosshConn{}})
				base.stdin = strings.NewReader(fmt.Sprintf("echo $$ > %q\nexit 0\n", pidFile))

				return s.Heredoc(&signalDisarmSession{Session: base, onDisarm: onDisarm})
			},
		},
		{
			name:       "shell",
			loginShell: shellThatReportsItsPID,
			run: func(t *testing.T, s *Sessioner, _ *osauth.User, _ string, onDisarm func()) error {
				t.Helper()
				handlerDone := make(chan error, 1)
				_ = shellOverSSH(t, func(session gliderssh.Session) {
					handlerDone <- s.Shell(&signalDisarmSession{Session: session, onDisarm: onDisarm})
				}, "")

				return <-handlerDone
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			origCheck := checkCredentialSwitchFn
			t.Cleanup(func() { checkCredentialSwitchFn = origCheck })
			checkCredentialSwitchFn = func() error { return nil }

			pidFile := filepath.Join(t.TempDir(), "child.pid")

			u := currentTestOSUser(t, tc.loginShell(t, pidFile))

			osauthMock := &osauthMocks.MockBackend{}
			osauth.Set(t, osauthMock)
			osauthMock.On("LookupUser", mock.AnythingOfType("string")).Return(u, nil).Maybe()
			osauthMock.On("ListGroups", mock.AnythingOfType("string")).Return([]uint32{u.GID}, nil).Maybe()

			var (
				mu             sync.Mutex
				disarmCalled   bool
				heldAtDisarm   bool
				exitedAtDisarm bool
				childPID       int
			)

			onDisarm := func() {
				mu.Lock()
				defer mu.Unlock()

				disarmCalled = true
				raw, err := os.ReadFile(pidFile) //nolint:gosec // temp file created by this test
				if err != nil {
					return
				}
				pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
				if err != nil {
					return
				}
				childPID = pid
				_, statErr := os.Stat(fmt.Sprintf("/proc/%d", pid))
				heldAtDisarm = statErr == nil
				exitedAtDisarm = processGone(pid)
			}

			deviceName := "test-device"
			s := NewSessioner(&deviceName, "")
			require.NoError(t, tc.run(t, s, u, pidFile, onDisarm))

			mu.Lock()
			called := disarmCalled
			held := heldAtDisarm
			exited := exitedAtDisarm
			pid := childPID
			mu.Unlock()

			require.True(t, called, "forwardSignals was never disarmed")
			require.Positive(t, pid, "child command did not record its PID")
			assert.True(t, held, "PID %d was already reaped before signal forwarding stopped, allowing signals to target a reused process group", pid)
			assert.True(t, exited, "signal forwarding stopped while PID %d still ran, so the command would miss a signal", pid)
			_, statErr := os.Stat(fmt.Sprintf("/proc/%d", pid))
			assert.True(t, os.IsNotExist(statErr), "child PID %d was not reaped after session ended", pid)
		})
	}
}
