//go:build linux && !docker

package host

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	osauthMocks "github.com/shellhub-io/shellhub/agent/pkg/osauth/mocks"
	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"
)

var (
	sandboxRoot   = &osauth.User{UID: 0, GID: 0, Username: "root", Shell: "/bin/sh", HomeDir: "/root"}
	sandboxNobody = &osauth.User{UID: 65534, GID: 65534, Username: "nobody", Shell: "/bin/sh", HomeDir: "/"}
)

func skipUnlessSandboxable(t *testing.T) {
	t.Helper()

	if os.Geteuid() != 0 {
		t.Skip("building a sandbox needs root")
	}

	probe := exec.CommandContext(t.Context(), "/bin/true")
	probe.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWNS | syscall.CLONE_NEWNET}

	if err := probe.Run(); err != nil {
		t.Skipf("this host cannot create namespaces: %v", err)
	}
}

func deviceTempDir(t *testing.T, pattern string) string {
	t.Helper()

	dir, err := os.MkdirTemp("/var/tmp", pattern) //nolint:usetesting // the sandbox hides /tmp, where t.TempDir lives
	require.NoError(t, err)
	require.NoError(t, os.Chmod(dir, 0o755)) //nolint:gosec // sessions of other users reach it
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	return dir
}

func readOnlyProfile() *sandbox.Profile {
	return &sandbox.Profile{
		Version: sandbox.Version,
		Network: sandbox.Network{Mode: sandbox.NetworkNone},
		Limits:  sandbox.Limits{CPUPercent: 25, MemoryBytes: 128 << 20, Tasks: 128},
	}
}

func loosened(change func(p *sandbox.Profile)) *sandbox.Profile {
	p := readOnlyProfile()
	change(p)

	return p
}

type sandboxRun struct {
	code   int32
	stderr string
}

func (r sandboxRun) assertRuns(t *testing.T) {
	t.Helper()

	assert.Equal(t, int32(0), r.code, "stderr: %s", r.stderr)
}

func (r sandboxRun) assertRefused(t *testing.T, reason string) {
	t.Helper()

	assert.NotEqual(t, int32(0), r.code)
	assert.Contains(t, r.stderr, reason)
}

func mockSessionUser(t *testing.T, user *osauth.User) {
	t.Helper()

	origCheckCredentialSwitch := checkCredentialSwitchFn
	t.Cleanup(func() { checkCredentialSwitchFn = origCheckCredentialSwitch })
	checkCredentialSwitchFn = func() error { return nil }

	osauthMock := &osauthMocks.MockBackend{}
	osauth.Set(t, osauthMock)
	osauthMock.On("LookupUser", user.Username).Return(user, nil)
	osauthMock.On("ListGroups", mock.Anything).Return([]uint32{}, nil).Maybe()
}

func runSandboxedAs(t *testing.T, user *osauth.User, p *sandbox.Profile, script string) sandboxRun {
	t.Helper()

	mockSessionUser(t, user)

	deviceName := "test-device"
	s := NewSessioner(&deviceName, "")

	sess := newFakeSession("session-sandbox", user.Username)
	testCtx, ok := sess.ctx.(*testSSHContext)
	require.True(t, ok)
	testCtx.SetValue(gliderssh.ContextKeyConn, &gossh.ServerConn{Conn: &fakeGosshConn{}})
	sandbox.Attach(testCtx, p)

	sess.rawCommand = script
	sess.command = []string{script}

	stderr := &syncBuffer{}
	sess.stderr = stderr

	if err := s.Exec(sess); err != nil {
		t.Logf("the session ended with %v", err)
	}

	require.Eventually(t, func() bool { return atomic.LoadInt32(&sess.exitCalled) == 1 }, 10*time.Second, 10*time.Millisecond)

	return sandboxRun{code: atomic.LoadInt32(&sess.exitCode), stderr: stderr.String()}
}

func runSandboxed(t *testing.T, p *sandbox.Profile, script string) sandboxRun {
	t.Helper()

	return runSandboxedAs(t, sandboxRoot, p, script)
}

func TestSandboxedSessionFileSystems(t *testing.T) {
	skipUnlessSandboxable(t)

	dir := deviceTempDir(t, "sandbox-test-")
	secret := filepath.Join(dir, "secret")
	require.NoError(t, os.WriteFile(secret, []byte("the-secret"), 0o644)) //nolint:gosec // readable by anyone outside a sandbox
	writable := filepath.Join(dir, "writable")
	require.NoError(t, os.Mkdir(writable, 0o755)) //nolint:gosec // the session writes here

	t.Run("reads what the login can read", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), "cat /etc/passwd > /dev/null").assertRuns(t)
	})

	for _, path := range []string{"/sandbox-probe", "/etc/sandbox-probe", "/root/sandbox-probe"} {
		t.Run("cannot write "+path+", even as root", func(t *testing.T) {
			runSandboxed(t, readOnlyProfile(), "touch "+path).assertRefused(t, "Read-only file system")
			assert.NoFileExists(t, path)
		})
	}

	t.Run("writes in its own scratch directory, which is not the device's /tmp", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), "touch /tmp/sandbox-probe && test -f /tmp/sandbox-probe").assertRuns(t)
		assert.NoFileExists(t, "/tmp/sandbox-probe")
	})

	t.Run("cannot read the shadow file, even as root", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), "cat /etc/shadow").assertRefused(t, "Permission denied")
	})

	t.Run("cannot read a masked file", func(t *testing.T) {
		p := loosened(func(p *sandbox.Profile) { p.Masked = []string{secret} })
		runSandboxed(t, p, "cat "+secret).assertRefused(t, "Permission denied")
	})

	t.Run("cannot list a masked directory", func(t *testing.T) {
		p := loosened(func(p *sandbox.Profile) { p.Masked = []string{writable} })
		runSandboxed(t, p, "ls "+writable).assertRefused(t, "Permission denied")
	})

	t.Run("takes a masked path literally", func(t *testing.T) {
		p := loosened(func(p *sandbox.Profile) { p.Masked = []string{filepath.Join(dir, "*")} })
		runSandboxed(t, p, "cat "+secret+" > /dev/null").assertRuns(t)
	})

	t.Run("writes in a writable path", func(t *testing.T) {
		p := loosened(func(p *sandbox.Profile) { p.Writable = []string{writable} })
		runSandboxed(t, p, "touch "+filepath.Join(writable, "probe")).assertRuns(t)
		assert.FileExists(t, filepath.Join(writable, "probe"), "a write to a writable path reaches the device")
	})

	t.Run("a writable path a symbolic link leads to stays read-only", func(t *testing.T) {
		link := filepath.Join(dir, "link-to-etc")
		require.NoError(t, os.Symlink("/etc", link))

		p := loosened(func(p *sandbox.Profile) { p.Writable = []string{link} })
		runSandboxed(t, p, "touch "+filepath.Join(link, "sandbox-probe")).assertRefused(t, "Read-only file system")
		assert.NoFileExists(t, "/etc/sandbox-probe")
	})

	t.Run("a writable path below a symbolic link stays read-only", func(t *testing.T) {
		link := filepath.Join(dir, "link-to-root")
		require.NoError(t, os.Symlink("/", link))

		p := loosened(func(p *sandbox.Profile) { p.Writable = []string{filepath.Join(link, "etc")} })
		runSandboxed(t, p, "touch /etc/sandbox-probe").assertRefused(t, "Read-only file system")
		assert.NoFileExists(t, "/etc/sandbox-probe")
	})

	t.Run("a writable path under a file stays read-only and the sandbox still builds", func(t *testing.T) {
		parent := filepath.Join(dir, "now-a-file")
		require.NoError(t, os.WriteFile(parent, nil, 0o644)) //nolint:gosec // readable by anyone outside a sandbox

		p := loosened(func(p *sandbox.Profile) { p.Writable = []string{filepath.Join(parent, "storage")} })
		_, err := (&Mode{}).Sandbox(p)
		require.NoError(t, err)
		runSandboxed(t, p, "true").assertRuns(t)
	})

	t.Run("a masked path wins over a writable one", func(t *testing.T) {
		p := loosened(func(p *sandbox.Profile) { p.Writable, p.Masked = []string{dir}, []string{secret} })
		runSandboxed(t, p, "cat "+secret).assertRefused(t, "Permission denied")
	})

	t.Run("has working /dev/null, /dev/zero and /dev/urandom", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), "echo x > /dev/null && head -c 1 /dev/zero > /dev/null && head -c 1 /dev/urandom > /dev/null").assertRuns(t)
	})

	t.Run("cannot write to /proc or /sys", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), "echo h > /proc/sysrq-trigger").assertRefused(t, "Read-only file system")
		runSandboxed(t, readOnlyProfile(), "cat /proc/sysrq-trigger").assertRefused(t, "Permission denied")
		runSandboxed(t, readOnlyProfile(), "ls /proc/sys").assertRefused(t, "Permission denied")
		runSandboxed(t, readOnlyProfile(), "touch /sys/sandbox-probe").assertRefused(t, "Read-only file system")
	})

	t.Run("cannot see another session's terminal", func(t *testing.T) {
		other := openPty(t)
		runSandboxed(t, readOnlyProfile(), "cat "+other.Slave.Name()).assertRefused(t, "No such file")
	})
}

const sandboxProbeEnv = "SHELLHUB_TEST_SANDBOX_PROBE"

func TestSandboxProbeHelper(t *testing.T) {
	probe := os.Getenv(sandboxProbeEnv)
	if probe == "" {
		t.Skip("only runs as the command of another test's session")
	}

	action, target, _ := strings.Cut(probe, " ")

	if err := runProbe(action, target); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	os.Exit(0)
}

func runProbe(action, target string) error {
	switch action {
	case "tcp", "unix":
		conn, err := (&net.Dialer{Timeout: time.Second}).Dial(action, target)
		if err == nil {
			_ = conn.Close()
		}

		return err
	case "signal", "exists":
		pid, err := strconv.Atoi(target)
		if err != nil {
			return err
		}

		sig := syscall.SIGTERM
		if action == "exists" {
			sig = 0
		}

		return syscall.Kill(pid, sig)
	case "self":
		signal.Ignore(syscall.SIGUSR1)

		return syscall.Kill(os.Getpid(), syscall.SIGUSR1)
	case "userns":
		cmd := exec.Command("/bin/true") //nolint:noctx // a probe that exits at once
		cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWUSER}

		return cmd.Run()
	case "alloc":
		megabytes, err := strconv.Atoi(target)
		if err != nil {
			return err
		}

		block := make([]byte, megabytes<<20)
		for i := 0; i < len(block); i += 4096 {
			block[i] = 1
		}

		return nil
	case "root":
		if os.Geteuid() != 0 {
			return errors.New("not root")
		}

		return nil
	default:
		return fmt.Errorf("unknown probe %q", action)
	}
}

type sandboxProbe struct {
	binary string
}

func newSandboxProbe(t *testing.T) sandboxProbe {
	t.Helper()

	self, err := os.Executable()
	require.NoError(t, err)

	raw, err := os.ReadFile(self) //nolint:gosec // the running test binary
	require.NoError(t, err)

	binary := filepath.Join(deviceTempDir(t, "sandbox-probe-"), "probe")
	require.NoError(t, os.WriteFile(binary, raw, 0o755)) //nolint:gosec // the session runs it

	return sandboxProbe{binary: binary}
}

func (p sandboxProbe) command(probe string) string {
	return fmt.Sprintf("%s=%q %s -test.run=^TestSandboxProbeHelper$", sandboxProbeEnv, probe, p.binary)
}

func (p sandboxProbe) exec(probe string) string {
	return fmt.Sprintf("export %s=%q; exec %s -test.run=^TestSandboxProbeHelper$", sandboxProbeEnv, probe, p.binary)
}

func (p sandboxProbe) setuidRoot(t *testing.T) sandboxProbe {
	t.Helper()

	require.NoError(t, os.Chown(p.binary, 0, 0))
	require.NoError(t, os.Chmod(p.binary, 0o755|os.ModeSetuid)) //nolint:gosec // the test proves a setuid binary gains nothing in a sandbox

	return p
}

func TestSandboxedSessionPrivileges(t *testing.T) {
	skipUnlessSandboxable(t)

	probe := newSandboxProbe(t)

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	unixListener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", filepath.Join(deviceTempDir(t, "sandbox-sock-"), "sock"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = unixListener.Close() })

	victim := exec.CommandContext(t.Context(), "sleep", "60")
	require.NoError(t, victim.Start())
	t.Cleanup(func() { _ = victim.Process.Kill(); _ = victim.Wait() })

	victimPID := strconv.Itoa(victim.Process.Pid)

	t.Run("cannot remount a file system writable", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), "mount -o remount,bind,rw / 2>/dev/null; mount -o remount,bind,rw /etc 2>/dev/null; touch /etc/sandbox-probe").
			assertRefused(t, "Read-only file system")
	})

	t.Run("cannot change a file's owner, even as root", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), "touch /tmp/owned && chown 65534 /tmp/owned").assertRefused(t, "Operation not permitted")
	})

	t.Run("cannot reach the network", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), probe.command("tcp "+listener.Addr().String())).assertRefused(t, "network is unreachable")
	})

	t.Run("cannot open a Unix socket", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), probe.command("unix "+unixListener.Addr().String())).assertRefused(t, "operation not permitted")
	})

	t.Run("cannot signal a process outside the session", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), probe.command("signal "+victimPID)).assertRefused(t, "no such process")
		assert.NoError(t, syscall.Kill(victim.Process.Pid, 0), "the process outside the session still runs")
	})

	t.Run("cannot tell that a process outside the session exists", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), probe.command("exists "+victimPID)).assertRefused(t, "no such process")
	})

	t.Run("can signal itself", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), probe.exec("self")).assertRuns(t)
	})

	t.Run("cannot create a user namespace", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), probe.command("userns")).assertRefused(t, "operation not permitted")
	})

	t.Run("a setuid binary gains nothing", func(t *testing.T) {
		setuid := newSandboxProbe(t).setuidRoot(t)
		runSandboxedAs(t, sandboxNobody, readOnlyProfile(), setuid.command("root")).assertRefused(t, "not root")
	})

	t.Run("opens a Unix socket when the sandbox allows it", func(t *testing.T) {
		p := loosened(func(p *sandbox.Profile) { p.UnixSockets = true })
		runSandboxed(t, p, probe.command("unix "+unixListener.Addr().String())).assertRuns(t)
	})

	t.Run("reaches the device's network in host mode", func(t *testing.T) {
		p := loosened(func(p *sandbox.Profile) { p.Network.Mode = sandbox.NetworkHost })
		runSandboxed(t, p, probe.command("tcp "+listener.Addr().String())).assertRuns(t)
	})
}

func startSandboxedShell(t *testing.T, user *osauth.User) (*gossh.Client, *gossh.Session) {
	t.Helper()

	mockSessionUser(t, user)

	deviceName := "test-device"
	s := NewSessioner(&deviceName, "")

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := &gliderssh.Server{
		Handler: func(session gliderssh.Session) {
			sandbox.Attach(session.Context(), readOnlyProfile())
			_ = s.Shell(session)
		},
		PtyHandler: gliderssh.AllocatePtyHandler,
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })

	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)

	clientConn, chans, reqs, err := gossh.NewClientConn(conn, listener.Addr().String(), &gossh.ClientConfig{
		User:            user.Username,
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // a server the test started
	})
	require.NoError(t, err)

	client := gossh.NewClient(clientConn, chans, reqs)
	t.Cleanup(func() { _ = client.Close() })

	session, err := client.NewSession()
	require.NoError(t, err)

	require.NoError(t, session.RequestPty("xterm", 24, 80, gossh.TerminalModes{}))

	return client, session
}

func TestSandboxedShellSession(t *testing.T) {
	skipUnlessSandboxable(t)

	_, session := startSandboxedShell(t, sandboxRoot)
	session.Stdin = strings.NewReader("touch /etc/sandbox-probe; exit $?\n")
	require.NoError(t, session.Shell())

	var exit *gossh.ExitError
	require.ErrorAs(t, session.Wait(), &exit)
	assert.NotEqual(t, 0, exit.ExitStatus())
	assert.NoFileExists(t, "/etc/sandbox-probe")
}

func TestSandboxedShellInterruptsItsForegroundCommand(t *testing.T) {
	skipUnlessSandboxable(t)

	_, session := startSandboxedShell(t, sandboxRoot)

	stdin, err := session.StdinPipe()
	require.NoError(t, err)

	var output syncBuffer
	session.Stdout = &output
	require.NoError(t, session.Shell())

	_, err = stdin.Write([]byte("echo s$((1+1)); sleep 30\n"))
	require.NoError(t, err)
	require.Eventually(t, func() bool { return strings.Contains(output.String(), "s2\r\n") }, 10*time.Second, 10*time.Millisecond,
		"the shell never ran the command: %q", output.String())

	_, err = stdin.Write([]byte{0x03})
	require.NoError(t, err)

	_, err = stdin.Write([]byte("echo i$((2+2))\n"))
	require.NoError(t, err)
	require.Eventually(t, func() bool { return strings.Contains(output.String(), "i4\r\n") }, 5*time.Second, 10*time.Millisecond,
		"Ctrl+C did not end the foreground command: %q", output.String())

	_, err = stdin.Write([]byte("exit 7\n"))
	require.NoError(t, err)

	var exit *gossh.ExitError
	require.ErrorAs(t, session.Wait(), &exit)
	assert.Equal(t, 7, exit.ExitStatus())
}

func TestHostModeReportsWhatTheSandboxEnforces(t *testing.T) {
	skipUnlessSandboxable(t)

	report, err := (&Mode{}).Sandbox(readOnlyProfile())
	require.NoError(t, err)
	assert.Subset(t, report.Enforced, []string{
		sandbox.EnforcedReadOnly, sandbox.EnforcedMasked, sandbox.EnforcedPrivileges, sandbox.EnforcedNetwork,
		sandbox.EnforcedSockets, sandbox.EnforcedPortForwarding, sandbox.EnforcedProcesses,
	})

	open := loosened(func(p *sandbox.Profile) {
		p.Network.Mode = sandbox.NetworkHost
		p.UnixSockets, p.PortForwarding = true, true
	})

	report, err = (&Mode{}).Sandbox(open)
	require.NoError(t, err)
	assert.NotContains(t, report.Enforced, sandbox.EnforcedNetwork)
	assert.NotContains(t, report.Enforced, sandbox.EnforcedSockets)
	assert.NotContains(t, report.Enforced, sandbox.EnforcedPortForwarding)
	assert.Contains(t, report.Enforced, sandbox.EnforcedProcesses, "the session's processes are isolated whatever the profile says")
}

func TestHostModeRefusesASandboxItCannotBuild(t *testing.T) {
	skipUnlessSandboxable(t)

	p := loosened(func(p *sandbox.Profile) { p.Masked = []string{"/proc/self/exe"} })

	_, err := (&Mode{}).Sandbox(p)
	assert.ErrorContains(t, err, "hide /proc/self/exe", "a sandbox that cannot be built fails the probe instead of every session")
}

func TestSandboxedSessionDoesNotSeeTheAgentKey(t *testing.T) {
	skipUnlessSandboxable(t)

	key := filepath.Join(deviceTempDir(t, "sandbox-key-"), "agent.key")
	require.NoError(t, os.WriteFile(key, []byte("agent-private-key"), 0o600))

	sandbox.SetAgentKey(key)
	t.Cleanup(func() { sandbox.SetAgentKey("") })

	runSandboxed(t, readOnlyProfile(), "cat "+key).assertRefused(t, "Permission denied")
}

func addPasswdHome(t *testing.T, user string, uid int, home string) {
	t.Helper()

	passwd, err := os.ReadFile("/etc/passwd")
	require.NoError(t, err)

	entry := fmt.Sprintf("%s:x:%d:%d::%s:/bin/sh\n", user, uid, uid, home)
	require.NoError(t, os.WriteFile("/etc/passwd", append(passwd, entry...), 0o644)) //nolint:gosec // the system's passwd file
	t.Cleanup(func() { _ = os.WriteFile("/etc/passwd", passwd, 0o644) })             //nolint:gosec // the system's passwd file
}

func TestSandboxedSessionDoesNotSeeSSHKeysOfHomesOutsideHome(t *testing.T) {
	skipUnlessSandboxable(t)

	home := deviceTempDir(t, "sandbox-home-")
	keys := filepath.Join(home, ".ssh")
	require.NoError(t, os.Mkdir(keys, 0o755))                                                      //nolint:gosec // readable by anyone outside a sandbox
	require.NoError(t, os.WriteFile(filepath.Join(keys, "id_ed25519"), []byte("user-key"), 0o644)) //nolint:gosec // readable by anyone outside a sandbox
	addPasswdHome(t, "sandboxuser", 4242, home)

	runSandboxed(t, readOnlyProfile(), "cat "+filepath.Join(keys, "id_ed25519")).assertRefused(t, "Permission denied")
}

func TestSandboxIsBuiltWhenAUserLoopsTheirSSHDirectory(t *testing.T) {
	skipUnlessSandboxable(t)

	home := deviceTempDir(t, "sandbox-loop-home-")
	require.NoError(t, os.Symlink(".ssh", filepath.Join(home, ".ssh")))
	addPasswdHome(t, "sandboxloop", 4243, home)

	_, err := (&Mode{}).Sandbox(readOnlyProfile())
	require.NoError(t, err, "a link a user loops on itself is nothing to hide")
	runSandboxed(t, readOnlyProfile(), "true").assertRuns(t)
}

func linkedHome(t *testing.T, user string, uid int, target string, linkOwner int) {
	t.Helper()

	home := deviceTempDir(t, "sandbox-home-")
	link := filepath.Join(home, ".ssh")
	require.NoError(t, os.Symlink(target, link))
	require.NoError(t, os.Lchown(link, linkOwner, linkOwner))
	addPasswdHome(t, user, uid, home)
}

func TestSandboxFollowsALinkOnlyWhereItsOwnerMayPointIt(t *testing.T) {
	skipUnlessSandboxable(t)

	const uid = 4244

	system := deviceTempDir(t, "sandbox-system-")
	program := filepath.Join(system, "program")
	require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\nexit 0\n"), 0o755)) //nolint:gosec // the session runs it
	linkedHome(t, "sandboxlinker", uid, system, uid)

	moved := deviceTempDir(t, "sandbox-moved-ssh-")
	require.NoError(t, os.WriteFile(filepath.Join(moved, "id_ed25519"), []byte("user-key"), 0o644)) //nolint:gosec // readable by anyone outside a sandbox
	require.NoError(t, os.Chown(moved, uid+1, uid+1))
	linkedHome(t, "sandboxmover", uid+1, moved, uid+1)

	ownFile := filepath.Join(deviceTempDir(t, "sandbox-key-file-"), "key")
	require.NoError(t, os.WriteFile(ownFile, []byte("user-key"), 0o644)) //nolint:gosec // readable by anyone outside a sandbox
	require.NoError(t, os.Chown(ownFile, uid+2, uid+2))
	linkedHome(t, "sandboxfile", uid+2, ownFile, uid+2)

	provisioned := filepath.Join(deviceTempDir(t, "sandbox-provisioned-"), "key")
	require.NoError(t, os.WriteFile(provisioned, []byte("user-key"), 0o644)) //nolint:gosec // readable by anyone outside a sandbox
	require.NoError(t, os.Chown(provisioned, uid+3, uid+3))
	linkedHome(t, "sandboxprovisioned", uid+3, provisioned, 0)

	rootsLink := filepath.Join(deviceTempDir(t, "sandbox-roots-link-"), "tool")
	require.NoError(t, os.Symlink(system, rootsLink))

	secondName := deviceTempDir(t, "sandbox-home-")
	require.NoError(t, os.Link(rootsLink, filepath.Join(secondName, ".ssh")))
	addPasswdHome(t, "sandboxhardlinker", uid+5, secondName)

	t.Run("builds with every link in place", func(t *testing.T) {
		_, err := (&Mode{}).Sandbox(readOnlyProfile())
		require.NoError(t, err)
	})

	t.Run("a user's link to what the user does not own masks nothing", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), program).assertRuns(t)
	})

	t.Run("a second name for one of root's links masks nothing", func(t *testing.T) {
		info, err := os.Lstat(filepath.Join(secondName, ".ssh"))
		require.NoError(t, err)
		require.Equal(t, os.ModeSymlink, info.Mode()&os.ModeSymlink, "the hardlink names root's link itself")

		runSandboxed(t, readOnlyProfile(), program).assertRuns(t)
	})

	t.Run("a user's link to their own directory hides it", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), "cat "+filepath.Join(moved, "id_ed25519")).assertRefused(t, "Permission denied")
	})

	t.Run("a user's link to their own file hides it", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), "cat "+ownFile).assertRefused(t, "Permission denied")
	})

	t.Run("root's link to another user's file hides it", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), "cat "+provisioned).assertRefused(t, "Permission denied")
	})

	t.Run("a masked link root owns hides another user's file", func(t *testing.T) {
		secret := filepath.Join(deviceTempDir(t, "sandbox-app-"), "credentials")
		require.NoError(t, os.WriteFile(secret, []byte("app-secret"), 0o644)) //nolint:gosec // readable by anyone outside a sandbox
		require.NoError(t, os.Chown(secret, uid+4, uid+4))

		link := filepath.Join(deviceTempDir(t, "sandbox-etc-"), "credentials")
		require.NoError(t, os.Symlink(secret, link))

		p := loosened(func(p *sandbox.Profile) { p.Masked = []string{link} })
		runSandboxed(t, p, "cat "+secret).assertRefused(t, "Permission denied")
	})
}

func TestSandboxedSessionSeesOnlyItsOwnProcesses(t *testing.T) {
	skipUnlessSandboxable(t)

	dir := deviceTempDir(t, "sandbox-isolated-")
	secret := filepath.Join(dir, "secret")
	require.NoError(t, os.WriteFile(secret, []byte("the-secret"), 0o644)) //nolint:gosec // readable by anyone outside a sandbox

	neighbour := exec.CommandContext(t.Context(), "sleep", "60")
	neighbour.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: sandboxNobody.UID, Gid: sandboxNobody.GID}}
	require.NoError(t, neighbour.Start())
	t.Cleanup(func() { _ = neighbour.Process.Kill(); _ = neighbour.Wait() })

	neighbourProc := filepath.Join("/proc", strconv.Itoa(neighbour.Process.Pid))

	t.Run("does not see the device's processes", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), "cat "+neighbourProc+"/status").assertRefused(t, "No such file")
	})

	t.Run("cannot reach a masked file through another process of its user", func(t *testing.T) {
		p := loosened(func(p *sandbox.Profile) { p.Masked = []string{secret} })
		runSandboxedAs(t, sandboxNobody, p, "cat "+neighbourProc+"/root"+secret).assertRefused(t, "No such file")
	})

	t.Run("does not see the device's System V shared memory", func(t *testing.T) {
		const key = 0x5348b0c5

		id, err := unix.SysvShmGet(key, 4096, unix.IPC_CREAT|0o600)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = unix.SysvShmCtl(id, unix.IPC_RMID, nil) })

		visible, err := os.ReadFile("/proc/sysvipc/shm")
		require.NoError(t, err)
		require.Contains(t, string(visible), strconv.Itoa(key), "the segment exists outside the sandbox")

		runSandboxed(t, readOnlyProfile(), "! grep -q "+strconv.Itoa(key)+" /proc/sysvipc/shm").assertRuns(t)
	})

	t.Run("a process the session started can signal itself", func(t *testing.T) {
		probe := newSandboxProbe(t)
		runSandboxed(t, readOnlyProfile(), probe.command("self")+"; exit $?").assertRuns(t)
	})

	t.Run("still runs its own commands", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), "sleep 0 && ls /proc/self/status > /dev/null").assertRuns(t)
	})
}

func TestSandboxedExecEndsOnTheClientsSignal(t *testing.T) {
	skipUnlessSandboxable(t)

	mockSessionUser(t, sandboxRoot)

	dir := deviceTempDir(t, "sandbox-signal-")
	ready := filepath.Join(dir, "ready")

	deviceName := "test-device"
	s := NewSessioner(&deviceName, "")

	sess := newFakeSession("session-sandbox-signal", "root")
	sess.rawCommand = "touch " + ready + "; exec sleep 30"
	sess.command = []string{sess.rawCommand}
	sess.signals = make(chan chan<- gliderssh.Signal, 1)

	testCtx, ok := sess.ctx.(*testSSHContext)
	require.True(t, ok)
	testCtx.SetValue(gliderssh.ContextKeyConn, &gossh.ServerConn{Conn: &fakeGosshConn{}})
	sandbox.Attach(testCtx, loosened(func(p *sandbox.Profile) { p.Writable = []string{dir} }))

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
	}, 10*time.Second, 10*time.Millisecond, "the command never started")

	signals <- gliderssh.SIGTERM

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the sandboxed command ignored the client's signal")
	}

	assert.NotEqual(t, int32(0), atomic.LoadInt32(&sess.exitCode))
}

func TestSandboxedSessionGainsNothingFromSudo(t *testing.T) {
	skipUnlessSandboxable(t)

	sudo, err := exec.LookPath("sudo")
	if err != nil {
		t.Skip("sudo is not installed")
	}

	grant := "/etc/sudoers.d/shellhub-sandbox-test"
	require.NoError(t, os.MkdirAll(filepath.Dir(grant), 0o750))
	require.NoError(t, os.WriteFile(grant, []byte("nobody ALL=(ALL) NOPASSWD: ALL\n"), 0o440)) //nolint:gosec // sudo reads its rules only from files no one but root writes
	t.Cleanup(func() { _ = os.Remove(grant) })

	outside := exec.CommandContext(t.Context(), sudo, "-n", "id", "-u") //nolint:gosec // the sudo the host has
	outside.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: sandboxNobody.UID, Gid: sandboxNobody.GID}}

	if out, err := outside.Output(); err != nil || strings.TrimSpace(string(out)) != "0" {
		t.Skipf("sudo does not make nobody root on this host: %v", err)
	}

	runSandboxedAs(t, sandboxNobody, readOnlyProfile(), sudo+" -n id -u").assertRefused(t, "sudo")
}

func skipUnlessCgroupV2(t *testing.T) {
	t.Helper()

	if _, err := os.Stat("/sys/fs/cgroup/cgroup.controllers"); err != nil {
		t.Skip("this host has no unified cgroup hierarchy")
	}
}

func TestSandboxedSessionLimits(t *testing.T) {
	skipUnlessSandboxable(t)
	skipUnlessCgroupV2(t)

	probe := newSandboxProbe(t)
	limited := loosened(func(p *sandbox.Profile) {
		p.Limits = sandbox.Limits{CPUPercent: 25, MemoryBytes: 64 << 20, Tasks: 16}
	})

	t.Run("a command that outgrows the memory limit is ended", func(t *testing.T) {
		r := runSandboxed(t, limited, probe.command("alloc 256"))
		assert.NotEqual(t, int32(0), r.code)
	})

	t.Run("a command within the memory limit runs", func(t *testing.T) {
		runSandboxed(t, limited, probe.command("alloc 8")).assertRuns(t)
	})

	t.Run("a command cannot start more tasks than the limit", func(t *testing.T) {
		runSandboxed(t, limited, "for i in $(seq 32); do sleep 1 & done; wait").assertRefused(t, "fork")
	})

	t.Run("the session's CPU share is capped", func(t *testing.T) {
		runSandboxed(t, limited, `grep -q '^25000 100000$' /sys/fs/cgroup$(cut -d: -f3 /proc/self/cgroup)/cpu.max`).assertRuns(t)
	})

	t.Run("a session without limits runs outside a session cgroup", func(t *testing.T) {
		unlimited := loosened(func(p *sandbox.Profile) { p.Limits = sandbox.Limits{} })
		runSandboxed(t, unlimited, "! grep -q shellhub.sandbox /proc/self/cgroup").assertRuns(t)
	})

	t.Run("the session's cgroup is gone once the session ends", func(t *testing.T) {
		dir := deviceTempDir(t, "sandbox-cgroup-")
		recorded := filepath.Join(dir, "cgroup")
		withRecord := loosened(func(p *sandbox.Profile) {
			p.Limits, p.Writable = limited.Limits, []string{dir}
		})

		runSandboxed(t, withRecord, "cut -d: -f3 /proc/self/cgroup > "+recorded+"; sleep 1 & sleep 1 &").assertRuns(t)

		raw, err := os.ReadFile(recorded) //nolint:gosec // a file the test's session wrote
		require.NoError(t, err)

		cgroup := filepath.Join("/sys/fs/cgroup", strings.TrimSpace(string(raw)))
		require.Contains(t, cgroup, "session-", "the session ran in a cgroup of its own")
		assert.Eventually(t, func() bool {
			_, err := os.Stat(cgroup) //nolint:gosec // a cgroup the test's session reported

			return errors.Is(err, os.ErrNotExist)
		}, 5*time.Second, 10*time.Millisecond, "the cgroup %s remains", cgroup)
	})

	t.Run("the next session removes an empty cgroup a killed session left", func(t *testing.T) {
		if info, err := os.Stat("/run/systemd/system"); err == nil && info.IsDir() {
			t.Skip("systemd removes a session's scope itself; the agent sweeps cgroups only without it")
		}

		dir := deviceTempDir(t, "sandbox-cgroup-")
		recorded := filepath.Join(dir, "cgroup")
		withRecord := loosened(func(p *sandbox.Profile) {
			p.Limits, p.Writable = limited.Limits, []string{dir}
		})

		runSandboxed(t, withRecord, "cut -d: -f3 /proc/self/cgroup > "+recorded).assertRuns(t)

		raw, err := os.ReadFile(recorded) //nolint:gosec // a file the test's session wrote
		require.NoError(t, err)

		left := filepath.Join("/sys/fs/cgroup", filepath.Dir(strings.TrimSpace(string(raw))), "session-left-by-a-killed-launcher")
		require.NoError(t, os.Mkdir(left, 0o755)) //nolint:gosec // cgroup directories are world-readable

		runSandboxed(t, limited, "true").assertRuns(t)
		assert.NoDirExists(t, left)
	})

	t.Run("reports the limits, and leaves no cgroup from building the sandbox", func(t *testing.T) {
		report, err := (&Mode{}).Sandbox(limited)
		require.NoError(t, err)
		assert.True(t, report.Limits)

		var left []string

		require.NoError(t, filepath.WalkDir("/sys/fs/cgroup", func(path string, entry os.DirEntry, err error) error {
			if err == nil && entry.IsDir() && filepath.Base(filepath.Dir(path)) == "shellhub.sandbox" {
				left = append(left, path)
			}

			return nil
		}))
		assert.Empty(t, left)
	})
}

func listenLoopback(t *testing.T) (*net.TCPListener, int) {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			_, _ = conn.Write([]byte("hello from the device\n"))
			_ = conn.Close()
		}
	}()

	tcp, ok := listener.(*net.TCPListener)
	require.True(t, ok)

	return tcp, tcp.Addr().(*net.TCPAddr).Port //nolint:forcetypeassert // a TCP listener has a TCP address
}

func TestSandboxedSessionOnTheDeviceLoopback(t *testing.T) {
	skipUnlessSandboxable(t)

	probe := newSandboxProbe(t)
	_, allowed := listenLoopback(t)
	_, other := listenLoopback(t)

	loopback := loosened(func(p *sandbox.Profile) {
		p.Network = sandbox.Network{Mode: sandbox.NetworkLoopback, Ports: []int{allowed}}
	})

	t.Run("reaches an allowed port on the device's loopback", func(t *testing.T) {
		runSandboxed(t, loopback, probe.command("tcp 127.0.0.1:"+strconv.Itoa(allowed))).assertRuns(t)
	})

	t.Run("reads what the device's service answers", func(t *testing.T) {
		runSandboxed(t, loopback, "nc 127.0.0.1 "+strconv.Itoa(allowed)+" < /dev/null | grep -q 'hello from the device'").assertRuns(t)
	})

	t.Run("does not reach a port the sandbox does not allow", func(t *testing.T) {
		runSandboxed(t, loopback, probe.command("tcp 127.0.0.1:"+strconv.Itoa(other))).assertRefused(t, "connection refused")
	})

	t.Run("serves several sessions one after another", func(t *testing.T) {
		for range 3 {
			runSandboxed(t, loopback, probe.command("tcp 127.0.0.1:"+strconv.Itoa(allowed))).assertRuns(t)
		}
	})

	t.Run("lets go of a session's relay once it ends", func(t *testing.T) {
		for range 5 {
			runSandboxed(t, loopback, probe.command("tcp 127.0.0.1:"+strconv.Itoa(allowed))).assertRuns(t)
		}

		assert.Eventually(t, func() bool { return relaySockets(t) == 0 }, 5*time.Second, 50*time.Millisecond,
			"the agent keeps the relay of %d ended sessions", relaySockets(t))
	})
}

func relaySockets(t *testing.T) int {
	t.Helper()

	table, err := os.ReadFile("/proc/self/net/unix")
	require.NoError(t, err)

	seqpacket := map[string]bool{}

	for _, line := range strings.Split(string(table), "\n")[1:] {
		fields := strings.Fields(line)
		if len(fields) >= 7 && fields[4] == "0005" {
			seqpacket["socket:["+fields[6]+"]"] = true
		}
	}

	entries, err := os.ReadDir("/proc/self/fd")
	require.NoError(t, err)

	held := 0

	for _, entry := range entries {
		if link, err := os.Readlink(filepath.Join("/proc/self/fd", entry.Name())); err == nil && seqpacket[link] {
			held++
		}
	}

	return held
}

func TestSandboxedSFTPOnTheDeviceLoopback(t *testing.T) {
	skipUnlessSandboxable(t)

	mockSessionUser(t, sandboxRoot)

	deviceName := "test-device"
	s := NewSessioner(&deviceName, "exit 0")

	sess := newFakeSession("session-sandbox-sftp", "root")
	testCtx, ok := sess.ctx.(*testSSHContext)
	require.True(t, ok)
	testCtx.SetValue(gliderssh.ContextKeyConn, &gossh.ServerConn{Conn: &fakeGosshConn{}})
	sandbox.Attach(testCtx, loosened(func(p *sandbox.Profile) {
		p.Network = sandbox.Network{Mode: sandbox.NetworkLoopback, Ports: []int{8080}}
	}))

	stderr := &syncBuffer{}
	sess.stderr = stderr

	require.NoError(t, s.SFTP(sess), "stderr: %s", stderr.String())
	assert.Equal(t, int32(0), atomic.LoadInt32(&sess.exitCode))
}
