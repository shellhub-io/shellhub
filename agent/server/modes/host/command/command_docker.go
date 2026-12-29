//go:build docker

package command

import (
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
)

var statFn = os.Stat

func nsenterArgs(present map[string]string) []string {
	args := []string{}

	for _, flag := range present {
		args = append(args, flag)
	}

	return args
}

// CheckCredentialSwitch is a no-op in Docker mode: the agent relies on
// nsenter+setpriv for credential switching, so this check is not applicable.
func CheckCredentialSwitch() error {
	return nil
}

const enterHome = `case $1 in "") false ;; /*) cd -P -- "$1" 2>/dev/null ;; *) cd -P -- "/$1" 2>/dev/null ;; esac || { printf 'Could not chdir to home directory %s\n' "$1" >&2; cd /; }; unset OLDPWD PWD SHLVL; shift; exec "$@"`

// NewCmd builds the process a session runs as u. Unlike the native build it enters the host's
// namespaces through nsenter, because the agent runs in a container while the session must
// land on the host. Between setpriv and nsenter the agent re-executes itself to start the
// session in a session keyring of its own, owned by u and linked to u's user keyring, as
// pam_keyinit sets one up for sshd. The session keeps the agent's keyring when the agent's
// own path is unknown or the kernel refuses the keyring. After nsenter has switched to u, the
// host's /bin/sh enters u's home directory as u, a relative home resolved from /, and then
// replaces itself with the command and the environment nsenter gave it; an empty home or one u
// cannot enter leaves the command in / with a warning on its stderr, as sshd does.
func NewCmd(u *osauth.User, shell, term, host string, envs []string, command ...string) *exec.Cmd {
	groups, err := osauth.ListGroups(u.Username)
	if err != nil {
		groups = []uint32{}
	}

	nscommand, _ := nsenterCommandWrapper(u.UID, u.GID, groups, u.HomeDir, command...)

	cmd := exec.Command(nscommand[0], nscommand[1:]...) //nolint:noctx,gosec // the session runs what its user asks for, and a signal ends it, not a context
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

	return cmd
}

// NewLoginShell builds the process that runs shell as u's login shell on the host. nsenter starts
// the shell with argv[0] set to its path, so the login is asked for with -l, the flag bash, dash,
// zsh, ksh, fish, tcsh and busybox sh all accept.
func NewLoginShell(u *osauth.User, shell, term, host string, envs []string) *exec.Cmd {
	return NewCmd(u, shell, term, host, envs, shell, "-l")
}

func getWrappedCommand(nsArgs []string, uid, gid uint32, groups []uint32, home string) []string {
	gids := []string{}
	for _, g := range groups {
		gids = append(gids, strconv.FormatUint(uint64(g), 10))
	}

	setPrivCmd := []string{
		"/bin/setpriv",
		"--groups=" + strings.Join(gids, ","),
		"--ruid",
		strconv.FormatUint(uint64(uid), 10),
		"--regid",
		strconv.FormatUint(uint64(gid), 10),
	}

	nsenterCmd := append([]string{
		"/usr/bin/nsenter",
		"-t",
		"1",
	}, nsArgs...)

	nsenterCmd = append(
		nsenterCmd,
		[]string{
			"-S",
			strconv.FormatUint(uint64(uid), 10),
			"/bin/sh",
			"-c",
			enterHome,
			"sh",
			home,
		}...,
	)

	if helper, err := keyringHelperPrefix(nsenterCmd[0]); err == nil {
		setPrivCmd = append(setPrivCmd, helper...)
	}

	return append(setPrivCmd, nsenterCmd...)
}

func nsenterCommandWrapper(uid, gid uint32, groups []uint32, home string, command ...string) ([]string, error) {
	if _, err := statFn("/usr/bin/nsenter"); err != nil && !os.IsNotExist(err) {
		return nil, err
	}

	namespaces := map[string]string{
		"mnt":    "-m",
		"uts":    "-u",
		"ipc":    "-i",
		"net":    "-n",
		"pid":    "-p",
		"cgroup": "-C",
	}

	present := map[string]string{}

	for ns, flag := range namespaces {
		if _, err := statFn("/proc/1/ns/" + ns); err != nil {
			continue
		}

		present[ns] = flag
	}

	args := nsenterArgs(present)

	return append(getWrappedCommand(args, uid, gid, groups, home), command...), nil
}

// SFTPSubsystem returns the command line a session's login shell runs to serve SFTP, as sshd's
// default Subsystem runs sftp-server through the shell. The agent's binary is not on the host,
// so the command names the first file the caller must pass the session, /proc/self/fd/3, which
// the kernel resolves to the agent's binary from any mount namespace; the file returned is that
// binary, opened read-only, and the caller closes it once Start has returned. The shell
// runs it as the session's user, so that user must be allowed to execute the agent, and a shell
// that closes inherited descriptors, as tcsh does, cannot start it. It returns an error when
// the agent's binary cannot be opened.
func SFTPSubsystem() (string, []*os.File, error) {
	self, err := os.Open("/proc/self/exe")
	if err != nil {
		return "", nil, err
	}

	return "/proc/self/fd/3 sftp", []*os.File{self}, nil
}
