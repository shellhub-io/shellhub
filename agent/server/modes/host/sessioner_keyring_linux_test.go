//go:build linux && !docker

package host

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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

const keyringReportEnv = "SHELLHUB_TEST_KEYRING_REPORT"

func sessionKeyring() (int, error) {
	return unix.KeyctlGetKeyringID(unix.KEY_SPEC_SESSION_KEYRING, false)
}

func TestKeyringReportHelper(t *testing.T) {
	report := os.Getenv(keyringReportEnv)
	if report == "" {
		t.Skip("only runs as the command of another test's session")
	}

	id, err := sessionKeyring()
	require.NoError(t, err)

	lines := []string{describeKey(t, id)}

	raw := make([]byte, 4096)
	n, err := unix.KeyctlBuffer(unix.KEYCTL_READ, id, raw, 0)
	require.NoError(t, err)

	for i := 0; i+4 <= n; i += 4 {
		lines = append(lines, describeKey(t, int(int32(binary.NativeEndian.Uint32(raw[i:i+4]))))) //nolint:gosec // key serials are 32-bit
	}

	require.NoError(t, os.WriteFile(report+".tmp", []byte(strings.Join(lines, "\n")), 0o600)) //nolint:gosec // the parent test names a file in its own directory
	require.NoError(t, os.Rename(report+".tmp", report))                                      //nolint:gosec // the parent test names a file in its own directory
}

func describeKey(t *testing.T, id int) string {
	t.Helper()

	description, err := unix.KeyctlString(unix.KEYCTL_DESCRIBE, id)
	require.NoError(t, err)

	return description
}

func openPty(t *testing.T) gliderssh.Pty {
	t.Helper()

	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pty here: %v", err)
	}
	t.Cleanup(func() { _ = master.Close() })

	require.NoError(t, unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0))
	number, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	require.NoError(t, err)

	slave, err := os.OpenFile("/dev/pts/"+strconv.Itoa(number), os.O_RDWR|syscall.O_NOCTTY, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = slave.Close() })

	go func() { _, _ = io.Copy(io.Discard, master) }()

	return gliderssh.Pty{Term: "xterm", Master: master, Slave: slave}
}

func shellOverSSH(t *testing.T, handler gliderssh.Handler, input string) error {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := &gliderssh.Server{
		Handler:    handler,
		PtyHandler: gliderssh.AllocatePtyHandler,
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })

	address := listener.Addr().String()

	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", address)
	require.NoError(t, err)

	sshConn, channels, requests, err := gossh.NewClientConn(conn, address, &gossh.ClientConfig{
		User:            "nobody",
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // a server the test started
	})
	require.NoError(t, err)

	client := gossh.NewClient(sshConn, channels, requests)
	t.Cleanup(func() { _ = client.Close() })

	session, err := client.NewSession()
	require.NoError(t, err)

	require.NoError(t, session.RequestPty("xterm", 24, 80, gossh.TerminalModes{}))
	session.Stdin = strings.NewReader(input)

	if err := session.Shell(); err != nil {
		return err
	}

	return session.Wait()
}

func TestSessionsStartInAKeyringOfTheirUsersOwn(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("starting a session as another user needs root")
	}

	if _, err := sessionKeyring(); errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EPERM) {
		t.Skipf("no kernel keyrings here: %v", err)
	}

	const nobody = 65534

	dir := t.TempDir()
	require.NoError(t, os.Chmod(filepath.Dir(dir), 0o755)) //nolint:gosec // the session's user reaches the directory below
	require.NoError(t, os.Chmod(dir, 0o777))               //nolint:gosec // the session's user runs the helper and writes its report here

	helper, err := filepath.Abs(os.Args[0])
	require.NoError(t, err)

	for path := filepath.Dir(helper); path != "/" && path != os.TempDir(); path = filepath.Dir(path) {
		require.NoError(t, os.Chmod(path, 0o755)) //nolint:gosec // the session's user runs the test binary, which is also the keyring helper
	}

	helperCommand := func(report string) string {
		return fmt.Sprintf("%s=%s %s -test.run=^TestKeyringReportHelper$", keyringReportEnv, report, helper)
	}

	cases := []struct {
		name string
		run  func(t *testing.T, s *Sessioner, sess *fakeSession, report string) error
	}{
		{name: "exec without a pty", run: func(_ *testing.T, s *Sessioner, sess *fakeSession, report string) error {
			sess.rawCommand = helperCommand(report)
			sess.command = []string{sess.rawCommand}

			return s.Exec(sess)
		}},
		{name: "exec with a pty", run: func(t *testing.T, s *Sessioner, sess *fakeSession, report string) error {
			t.Helper()

			sess.pty, sess.isPty = openPty(t), true
			sess.rawCommand = helperCommand(report)
			sess.command = []string{sess.rawCommand}

			return s.Exec(sess)
		}},
		{name: "heredoc", run: func(_ *testing.T, s *Sessioner, sess *fakeSession, report string) error {
			sess.stdin = strings.NewReader(helperCommand(report) + "\n")

			return s.Heredoc(sess)
		}},
		{name: "shell", run: func(t *testing.T, s *Sessioner, _ *fakeSession, report string) error {
			t.Helper()

			return shellOverSSH(t, func(session gliderssh.Session) { _ = s.Shell(session) }, helperCommand(report)+"; exit\n")
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			origCheckCredentialSwitch := checkCredentialSwitchFn
			t.Cleanup(func() { checkCredentialSwitchFn = origCheckCredentialSwitch })
			checkCredentialSwitchFn = func() error { return nil }

			osauthMock := &osauthMocks.MockBackend{}
			osauth.Set(t, osauthMock)
			osauthMock.On("LookupUser", "nobody").Return(&osauth.User{
				UID:      nobody,
				GID:      nobody,
				Username: "nobody",
				Shell:    "/bin/sh",
				HomeDir:  "/",
			}, nil)
			osauthMock.On("ListGroups", mock.Anything).Return([]uint32{}, nil).Maybe()

			deviceName := "test-device"
			s := NewSessioner(&deviceName, "")

			sess := newFakeSession("session-keyring-"+tc.name, "nobody")
			testCtx, ok := sess.ctx.(*testSSHContext)
			require.True(t, ok)
			testCtx.SetValue(gliderssh.ContextKeyConn, &gossh.ServerConn{Conn: &fakeGosshConn{}})

			report := filepath.Join(dir, strings.ReplaceAll(tc.name, " ", "-"))

			if err := tc.run(t, s, sess, report); err != nil {
				t.Logf("the session ended with %v", err)
			}

			var raw []byte
			require.Eventually(t, func() bool {
				raw, err = os.ReadFile(report) //nolint:gosec // a file in the test's own directory

				return err == nil
			}, 10*time.Second, 10*time.Millisecond, "the session's command never reported its keyring")

			lines := strings.Split(string(raw), "\n")
			assert.Equal(t, "keyring;65534;65534;3f030000;_ses", lines[0], "the session keyring belongs to the session's user")
			assert.Condition(t, func() bool {
				for _, line := range lines[1:] {
					if strings.HasSuffix(line, ";_uid.65534") {
						return true
					}
				}

				return false
			}, "the user's own keyring is linked into the session keyring: %v", lines[1:])
		})
	}
}
