//go:build !docker

package command

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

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

// NewCmd builds the process a session runs as u, with the environment and supplementary
// groups the account is entitled to. A group lookup failure leaves the set empty rather
// than failing the session. The process starts in u's home directory, a relative home
// resolved from / as sshd resolves it. It starts in / instead, and logs why, when the agent's
// walk of the home's path as u fails: the home is empty, a directory on the path or the home
// is missing, is not a directory or cannot be read by the agent, its links loop, or the mode
// bits along the path keep u out of it. When the kernel still refuses the home, through an
// ACL, a security module or a home changed before Start, Start returns the chdir error. When
// the program cannot be found, cmd.Err is set and Start returns it. On Linux the process
// starts in a session keyring of its own, owned by u and linked to u's user keyring, as
// pam_keyinit sets one up for sshd. It keeps the agent's keyring instead when the agent's own
// path is unknown, when u cannot execute the program, so that Start fails as it would without
// the keyring, when u cannot execute the agent, which is logged, or when the kernel refuses
// the keyring.
func NewCmd(u *osauth.User, shell, term, host string, envs []string, command ...string) *exec.Cmd {
	cmd := newCmd(u, shell, term, host, envs, command...)
	throughKeyringHelper(cmd)

	return cmd
}

func newCmd(u *osauth.User, shell, term, host string, envs []string, command ...string) *exec.Cmd {
	groups, err := osauth.ListGroups(u.Username)
	if err != nil {
		groups = []uint32{}
	}

	cmd := exec.Command(command[0], command[1:]...) //nolint:noctx,gosec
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

	if geteuidFn() == 0 {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
		cmd.SysProcAttr.Credential = &syscall.Credential{Uid: u.UID, Gid: u.GID, Groups: groups}
	}

	cmd.Dir = rootedHome(u.HomeDir)
	if err := homeEnterableBy(cmd.Dir, credentialOf(cmd)); err != nil {
		log.WithError(err).WithField("dir", u.HomeDir).Warn("the session's user cannot enter their home directory; the session starts in /")

		cmd.Dir = "/"
	}

	return cmd
}

// NewLoginShell builds the process that runs shell as u's login shell, the way sshd starts one:
// argv[0] is the shell's base name prefixed with "-", the convention every shell reads as a login
// shell, and no option is passed, since shells disagree on the spelling of a login flag. Otherwise
// it is built as NewCmd builds it: cmd.Err is set for a shell that cannot be found, and the shell
// starts in a session keyring of its own with the same fallbacks.
func NewLoginShell(u *osauth.User, shell, term, host string, envs []string) *exec.Cmd {
	cmd := newCmd(u, shell, term, host, envs, shell)
	cmd.Args[0] = "-" + filepath.Base(shell)
	throughKeyringHelper(cmd)

	return cmd
}

// SFTPServerCommand creates the command used by agent to start the SFTP server used in a SFTP connection.
func SFTPServerCommand() *exec.Cmd {
	return exec.Command("/proc/self/exe", []string{"sftp", string(SFTPServerModeNative)}...) //nolint:noctx,gosec
}
