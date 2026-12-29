//go:build !docker

package command

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	log "github.com/sirupsen/logrus"
)

var geteuidFn = os.Geteuid

var readSetgroupsPolicyFn = func() ([]byte, error) {
	return os.ReadFile("/proc/self/setgroups")
}

func setgroupsDenied() bool {
	data, err := readSetgroupsPolicyFn()
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.WithError(err).Warn("failed to read /proc/self/setgroups; assuming setgroups is allowed")
		}

		return false
	}

	return strings.TrimSpace(string(data)) == "deny"
}

// CheckCredentialSwitch reports whether the process can switch credentials via
// setgroups(2).  It is a pre-flight check that must be called before attempting
// to execute a command as a different user.
//
// Short-circuit: when the effective UID is not root (euid != 0), credential
// switching is a no-op and the check always succeeds (nil).
//
// When euid == 0, the kernel may still forbid setgroups inside an unprivileged
// user namespace (Linux ≥ 3.19).  In that case the function returns a sentinel
// error whose message contains "setgroups denied in unprivileged user namespace".
func CheckCredentialSwitch() error {
	if geteuidFn() != 0 {
		return nil
	}

	if setgroupsDenied() {
		return errors.New("setgroups denied in unprivileged user namespace")
	}

	return nil
}

// NewCmd builds the process a session runs as u, with the environment and supplementary groups
// the account is entitled to. A group lookup failure leaves the set empty rather than failing the
// session. The process starts as the agent itself, re-executed as a session helper that prepares
// the session as sshd's do_child does: it enters /, switches to u's groups, gid and uid when the
// agent runs as root, joins a session keyring of u's own on Linux, linked to u's user keyring
// when the kernel allows, enters u's home directory, a relative home resolved from /, or writes
// "Could not chdir to home directory" to the session's stderr and stays in /, and then executes
// the command. The agent never runs any part of the session as u, so u cannot stop a process the
// agent waits on. When the program cannot be found, or the agent's own path is unknown, cmd.Err
// is set and Start returns it; on Linux the helper is /proc/self/exe, so Start fails when /proc
// is not mounted. When / cannot be entered, the credential switch is refused or the program
// cannot be executed as u, the helper writes the reason to the session's stderr and exits with
// status 1, as sshd does.
func NewCmd(u *osauth.User, shell, term, host string, envs []string, command ...string) *exec.Cmd {
	cmd, groups := newCmd(u, shell, term, host, envs, command...)
	throughSessionHelper(cmd, u, groups)

	return cmd
}

func newCmd(u *osauth.User, shell, term, host string, envs []string, command ...string) (*exec.Cmd, []uint32) {
	groups, err := osauth.ListGroups(u.Username)
	if err != nil {
		groups = []uint32{}
	}

	cmd := exec.Command(command[0], command[1:]...) //nolint:noctx,gosec // the session runs what its user asks for, and a signal ends it, not a context
	cmd.Env = []string{
		"TERM=" + term,
		"HOME=" + u.HomeDir,
		"SHELL=" + shell,
		"USER=" + u.Username,
		"LOGNAME=" + u.Username,
		"SHELLHUB_HOST=" + host,
		"SSH_CLIENT=127.0.0.1 0 0",
	}
	cmd.Env = append(cmd.Env, envs...)

	return cmd, groups
}

// NewLoginShell builds the process that runs shell as u's login shell, the way sshd starts one:
// argv[0] is the shell's base name prefixed with "-", the convention every shell reads as a login
// shell, and no option is passed, since shells disagree on the spelling of a login flag. Otherwise
// it is built as NewCmd builds it, through the same session helper and with the same failures.
func NewLoginShell(u *osauth.User, shell, term, host string, envs []string) *exec.Cmd {
	cmd, groups := newCmd(u, shell, term, host, envs, shell)
	cmd.Args[0] = "-" + filepath.Base(shell)
	throughSessionHelper(cmd, u, groups)

	return cmd
}

// SFTPSubsystem returns the command line a session's login shell runs to serve SFTP, as sshd's
// default Subsystem runs sftp-server through the shell: the agent's own binary, by the path the
// kernel reports for it with links resolved, quoted for the shell, with its sftp subcommand. The
// shell runs it as the session's user, so that user must be allowed to execute the agent. It
// returns an error when the agent's path is unknown. The files are always nil; the docker build
// hands the shell a descriptor instead.
func SFTPSubsystem() (string, []*os.File, error) {
	self, err := os.Executable()
	if err != nil {
		return "", nil, err
	}

	return sftpSubsystemAt(self), nil, nil
}

func sftpSubsystemAt(path string) string {
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "' sftp"
}
