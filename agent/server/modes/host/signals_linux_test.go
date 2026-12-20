package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

const (
	foregroundJobEnv       = "SHELLHUB_TEST_FOREGROUND_JOB"
	foregroundJobReportEnv = "SHELLHUB_TEST_FOREGROUND_JOB_REPORT"

	foregroundJobDied          = "died"
	foregroundJobLostItsLeader = "lost-its-leader"
)

// TestForegroundJobHelper is no test of its own: startOnTerminal runs it as the command of a
// session with a terminal. Like a shell, it hands the terminal's foreground to a job it started,
// lets that job's leader exit, and writes the job's process group number to the report file.
func TestForegroundJobHelper(t *testing.T) {
	job := os.Getenv(foregroundJobEnv)
	if job == "" {
		t.Skip("only runs as the command of another test's terminal")
	}

	leader := exec.CommandContext(t.Context(), "sleep", "60")
	leader.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	require.NoError(t, leader.Start())

	group := leader.Process.Pid
	require.NoError(t, unix.IoctlSetPointerInt(int(os.Stdin.Fd()), unix.TIOCSPGRP, group))

	if job == foregroundJobLostItsLeader {
		member := exec.CommandContext(t.Context(), "sleep", "60")
		member.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: group}
		require.NoError(t, member.Start())
	}

	require.NoError(t, leader.Process.Kill())
	_ = leader.Wait()

	report := os.Getenv(foregroundJobReportEnv)
	require.NoError(t, os.WriteFile(report+".tmp", []byte(strconv.Itoa(group)), 0o600)) //nolint:gosec // the parent test names a file in its own temporary directory
	require.NoError(t, os.Rename(report+".tmp", report))                                //nolint:gosec // the parent test names a file in its own temporary directory

	time.Sleep(time.Minute)
}

func startOnTerminal(t *testing.T, job string) (gliderssh.Pty, *exec.Cmd, int) {
	t.Helper()

	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pty to run the command on: %v", err)
	}
	t.Cleanup(func() { _ = master.Close() })

	require.NoError(t, unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0))
	number, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	require.NoError(t, err)

	slave, err := os.OpenFile("/dev/pts/"+strconv.Itoa(number), os.O_RDWR|syscall.O_NOCTTY, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = slave.Close() })

	var pty gliderssh.Pty
	pty.Master, pty.Slave = master, slave

	report := filepath.Join(t.TempDir(), "group")

	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestForegroundJobHelper$") //nolint:gosec // runs the test binary again as the session's command
	cmd.Env = append(os.Environ(), foregroundJobEnv+"="+job, foregroundJobReportEnv+"="+report)
	require.NoError(t, pty.Start(cmd, gliderssh.WithJobControl()))
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	var group int

	require.Eventually(t, func() bool {
		raw, err := os.ReadFile(report) //nolint:gosec // the file lives in the test's own temporary directory
		if err != nil {
			return false
		}

		group, err = strconv.Atoi(strings.TrimSpace(string(raw)))

		return err == nil
	}, 10*time.Second, 10*time.Millisecond, "the command never reported its foreground job")

	return pty, cmd, group
}

func TestForegroundGroup_FallsBackToTheCommandWhenTheTerminalsGroupHasDied(t *testing.T) {
	pty, cmd, died := startOnTerminal(t, foregroundJobDied)

	named, err := unix.IoctlGetInt(int(pty.Master.Fd()), unix.TIOCGPGRP)
	require.NoError(t, err)
	require.Equal(t, died, named, "the terminal no longer names the group that died")

	assert.Equal(t, cmd.Process.Pid, foregroundGroup(pty, cmd, false)(),
		"the terminal still names a group that is gone, and its number is free for any user's next process")
}

func TestForegroundGroup_FollowsAJobWhoseLeaderHasExited(t *testing.T) {
	pty, cmd, job := startOnTerminal(t, foregroundJobLostItsLeader)

	assert.Equal(t, job, foregroundGroup(pty, cmd, false)())
}

func TestGroupInSession(t *testing.T) {
	_, cmd, job := startOnTerminal(t, foregroundJobLostItsLeader)

	session := cmd.Process.Pid
	another, err := unix.Getsid(0)
	require.NoError(t, err)

	assert.True(t, groupInSession(session, session), "the group of the session's leader")
	assert.True(t, groupInSession(job, session), "a group of the session whose leader has exited")
	assert.False(t, groupInSession(session, another), "another session's group")
	assert.False(t, groupInSession(job, another), "another session's group whose leader has exited")
}
