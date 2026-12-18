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
		runSandboxed(t, readOnlyProfile(), probe.command("signal "+victimPID)).assertRefused(t, "operation not permitted")
		assert.NoError(t, syscall.Kill(victim.Process.Pid, 0), "the process outside the session still runs")
	})

	t.Run("can test that a process exists", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), probe.command("exists "+victimPID)).assertRuns(t)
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

	t.Run("signals a process when the sandbox allows it", func(t *testing.T) {
		target := exec.CommandContext(t.Context(), "sleep", "60")
		require.NoError(t, target.Start())

		done := make(chan error, 1)
		go func() { done <- target.Wait() }()

		p := loosened(func(p *sandbox.Profile) { p.Signals = true })
		runSandboxed(t, p, probe.command("signal "+strconv.Itoa(target.Process.Pid))).assertRuns(t)

		select {
		case err := <-done:
			require.ErrorContains(t, err, "terminated", "the sandboxed session's signal ended the process")
		case <-time.After(5 * time.Second):
			_ = target.Process.Kill()
			t.Fatal("the signalled process kept running")
		}
	})
}

func TestSandboxedShellSession(t *testing.T) {
	skipUnlessSandboxable(t)

	mockSessionUser(t, sandboxRoot)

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
		User:            "root",
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // a server the test started
	})
	require.NoError(t, err)

	client := gossh.NewClient(clientConn, chans, reqs)
	t.Cleanup(func() { _ = client.Close() })

	session, err := client.NewSession()
	require.NoError(t, err)

	require.NoError(t, session.RequestPty("xterm", 24, 80, gossh.TerminalModes{}))
	session.Stdin = strings.NewReader("touch /etc/sandbox-probe; exit $?\n")
	require.NoError(t, session.Shell())

	var exit *gossh.ExitError
	require.ErrorAs(t, session.Wait(), &exit)
	assert.NotEqual(t, 0, exit.ExitStatus())
	assert.NoFileExists(t, "/etc/sandbox-probe")
}

func TestHostModeReportsWhatTheSandboxEnforces(t *testing.T) {
	skipUnlessSandboxable(t)

	report, err := (&Mode{}).Sandbox(readOnlyProfile())
	require.NoError(t, err)
	assert.Subset(t, report.Enforced, []string{
		sandbox.EnforcedReadOnly, sandbox.EnforcedMasked, sandbox.EnforcedPrivileges, sandbox.EnforcedNetwork,
		sandbox.EnforcedSockets, sandbox.EnforcedSignals, sandbox.EnforcedPortForwarding,
	})

	open := loosened(func(p *sandbox.Profile) {
		p.Network.Mode = sandbox.NetworkHost
		p.UnixSockets, p.Signals, p.PortForwarding = true, true, true
	})

	report, err = (&Mode{}).Sandbox(open)
	require.NoError(t, err)
	assert.NotContains(t, report.Enforced, sandbox.EnforcedNetwork)
	assert.NotContains(t, report.Enforced, sandbox.EnforcedSockets)
	assert.NotContains(t, report.Enforced, sandbox.EnforcedSignals)
	assert.NotContains(t, report.Enforced, sandbox.EnforcedPortForwarding)
}

func TestHostModeRefusesASandboxItCannotBuild(t *testing.T) {
	skipUnlessSandboxable(t)

	dir := deviceTempDir(t, "sandbox-loop-")
	loop := filepath.Join(dir, "a")
	require.NoError(t, os.Symlink(filepath.Join(dir, "b"), loop))
	require.NoError(t, os.Symlink(loop, filepath.Join(dir, "b")))

	p := loosened(func(p *sandbox.Profile) { p.Writable = []string{loop} })

	_, err := (&Mode{}).Sandbox(p)
	assert.Error(t, err, "a sandbox that cannot be built fails the probe instead of every session")
}

func TestSandboxedSessionDoesNotSeeTheAgentKey(t *testing.T) {
	skipUnlessSandboxable(t)

	key := filepath.Join(deviceTempDir(t, "sandbox-key-"), "agent.key")
	require.NoError(t, os.WriteFile(key, []byte("agent-private-key"), 0o600))

	sandbox.SetAgentKey(key)
	t.Cleanup(func() { sandbox.SetAgentKey("") })

	runSandboxed(t, readOnlyProfile(), "cat "+key).assertRefused(t, "Permission denied")
}

func TestSandboxedSessionDoesNotSeeSSHKeysOfHomesOutsideHome(t *testing.T) {
	skipUnlessSandboxable(t)

	home := deviceTempDir(t, "sandbox-home-")
	keys := filepath.Join(home, ".ssh")
	require.NoError(t, os.Mkdir(keys, 0o755))                                                      //nolint:gosec // readable by anyone outside a sandbox
	require.NoError(t, os.WriteFile(filepath.Join(keys, "id_ed25519"), []byte("user-key"), 0o644)) //nolint:gosec // readable by anyone outside a sandbox

	passwd, err := os.ReadFile("/etc/passwd")
	require.NoError(t, err)

	entry := fmt.Sprintf("sandboxuser:x:4242:4242::%s:/bin/sh\n", home)
	require.NoError(t, os.WriteFile("/etc/passwd", append(passwd, entry...), 0o644)) //nolint:gosec // the system's passwd file
	t.Cleanup(func() { _ = os.WriteFile("/etc/passwd", passwd, 0o644) })             //nolint:gosec // the system's passwd file

	runSandboxed(t, readOnlyProfile(), "cat "+filepath.Join(keys, "id_ed25519")).assertRefused(t, "Permission denied")
}

func TestSandboxedSessionWithIsolatedProcesses(t *testing.T) {
	skipUnlessSandboxable(t)

	isolated := loosened(func(p *sandbox.Profile) { p.IsolateProcesses = true })

	dir := deviceTempDir(t, "sandbox-isolated-")
	secret := filepath.Join(dir, "secret")
	require.NoError(t, os.WriteFile(secret, []byte("the-secret"), 0o644)) //nolint:gosec // readable by anyone outside a sandbox

	neighbour := exec.CommandContext(t.Context(), "sleep", "60")
	neighbour.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: sandboxNobody.UID, Gid: sandboxNobody.GID}}
	require.NoError(t, neighbour.Start())
	t.Cleanup(func() { _ = neighbour.Process.Kill(); _ = neighbour.Wait() })

	through := filepath.Join("/proc", strconv.Itoa(neighbour.Process.Pid), "root") + secret

	t.Run("does not see the device's processes", func(t *testing.T) {
		runSandboxed(t, isolated, "cat /proc/"+strconv.Itoa(neighbour.Process.Pid)+"/status").assertRefused(t, "No such file")
	})

	t.Run("sees the device's processes when not isolated", func(t *testing.T) {
		runSandboxed(t, readOnlyProfile(), "cat /proc/"+strconv.Itoa(neighbour.Process.Pid)+"/status > /dev/null").assertRuns(t)
	})

	t.Run("cannot reach a masked file through another process of its user", func(t *testing.T) {
		p := loosened(func(p *sandbox.Profile) { p.IsolateProcesses, p.Masked = true, []string{secret} })
		runSandboxedAs(t, sandboxNobody, p, "cat "+through).assertRefused(t, "No such file")
	})

	t.Run("a process the session started can signal itself", func(t *testing.T) {
		probe := newSandboxProbe(t)
		runSandboxed(t, isolated, probe.command("self")+"; exit $?").assertRuns(t)
	})

	t.Run("still runs its own commands", func(t *testing.T) {
		runSandboxed(t, isolated, "sleep 0 && ls /proc/self/status > /dev/null").assertRuns(t)
	})

	t.Run("reports the isolation", func(t *testing.T) {
		report, err := (&Mode{}).Sandbox(isolated)
		require.NoError(t, err)
		assert.Contains(t, report.Enforced, sandbox.EnforcedProcesses)

		report, err = (&Mode{}).Sandbox(readOnlyProfile())
		require.NoError(t, err)
		assert.NotContains(t, report.Enforced, sandbox.EnforcedProcesses)
	})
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

	t.Run("the cgroup of an ended session is gone after the next one", func(t *testing.T) {
		runSandboxed(t, limited, "true").assertRuns(t)
		runSandboxed(t, limited, "true").assertRuns(t)

		left, err := filepath.Glob("/sys/fs/cgroup/shellhub.sandbox/*/cgroup.procs")
		require.NoError(t, err)
		assert.LessOrEqual(t, len(left), 1, "only the last session's cgroup may remain: %v", left)
	})

	t.Run("reports the limits", func(t *testing.T) {
		report, err := (&Mode{}).Sandbox(limited)
		require.NoError(t, err)
		assert.True(t, report.Limits)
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
