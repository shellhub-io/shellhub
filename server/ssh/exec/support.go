package exec

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"strings"

	"github.com/shellhub-io/shellhub/server/ssh/pkg/banner"
	gossh "golang.org/x/crypto/ssh"
)

var (
	// ErrNoPolicy is a session the access policies do not allow.
	ErrNoPolicy = errors.New("no access policy grants this login on this device")
	// ErrReauthRequired is a session the allowing policy opens only after a fresh sign-in.
	ErrReauthRequired = errors.New("the access policy demands that the person sign in again; " +
		"reconnect this AI client to ShellHub and sign in when asked, then open the session again")
	// ErrSandboxRequired is a session whose allowing policy runs it in a sandbox the device's agent
	// cannot build, which usually means the agent predates sandboxes.
	ErrSandboxRequired = errors.New("the access policy runs this login in a sandbox and the agent on " +
		"this device cannot build one; the device needs a newer agent, or the policy another sandbox")
	// ErrDeviceRefused is the device turning the login down, which is usually a Unix account that
	// does not exist on it. The policies allowed the run.
	ErrDeviceRefused = errors.New("the device refused this login; check that the user exists on it")
	// ErrUnreachable is the device not answering at all, so nothing was refused and nothing ran.
	ErrUnreachable = errors.New("the device could not be reached")
	// ErrSession is an open session that could not start a command, which usually means the
	// connection to the device closed underneath it.
	ErrSession = errors.New("the exec session could not start the command; it may have closed, so open a new one")
	// ErrTimeout is the command outliving its budget.
	ErrTimeout = errors.New("the command timed out")
)

func ephemeralSigner() (gossh.Signer, error) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}

	return gossh.NewSignerFromKey(private)
}

func signalNumber(sig string) int {
	numbers := map[string]int{
		string(gossh.SIGHUP):  1,
		string(gossh.SIGINT):  2,
		string(gossh.SIGQUIT): 3,
		string(gossh.SIGILL):  4,
		string(gossh.SIGABRT): 6,
		string(gossh.SIGFPE):  8,
		string(gossh.SIGKILL): 9,
		string(gossh.SIGUSR1): 10,
		string(gossh.SIGSEGV): 11,
		string(gossh.SIGUSR2): 12,
		string(gossh.SIGPIPE): 13,
		string(gossh.SIGALRM): 14,
		string(gossh.SIGTERM): 15,
	}

	return numbers[sig]
}

func errorForBanner(kind banner.Kind, err error) error {
	switch {
	case kind == banner.KindAccessDenied:
		return ErrNoPolicy
	case kind == banner.KindReauthRequired:
		return ErrReauthRequired
	case kind == banner.KindSandboxRequired:
		return ErrSandboxRequired
	case kind == banner.KindConnectionFailed:
		return ErrUnreachable
	case strings.Contains(err.Error(), "unable to authenticate"):
		return ErrDeviceRefused
	default:
		return ErrUnreachable
	}
}
