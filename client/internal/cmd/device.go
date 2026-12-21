package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/spf13/cobra"
	gossh "golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
	"golang.org/x/term"
)

type deviceClient struct {
	*gossh.Client

	closeTransport func()
}

func (c *deviceClient) Close() error {
	err := c.Client.Close()
	c.closeTransport()

	return err
}

type noPromptsKey struct{}

func withoutPrompts(ctx context.Context) context.Context {
	return context.WithValue(ctx, noPromptsKey{}, true)
}

func splitLogin(arg string) (string, string) {
	if login, device, found := strings.Cut(arg, "@"); found {
		return login, device
	}

	return localUsername(), arg
}

func echoTarget(cmd *cobra.Command, resolved target) {
	if resolved.Source != "" {
		cmd.PrintErrf("→ %s\n", resolved.Name())
	}
}

var defaultKeyFiles = []string{"id_ed25519", "id_ecdsa", "id_rsa"}

type encryptedKey struct {
	path   string
	data   []byte
	public gossh.PublicKey
}

func personalSigners(ctx context.Context) ([]gossh.Signer, []encryptedKey, func()) {
	signers := make([]gossh.Signer, 0)
	encrypted := make([]encryptedKey, 0)
	closeAgent := func() {}

	if authSock := environmentOf(ctx).authSock; authSock != "" {
		if conn, err := new(net.Dialer).DialContext(ctx, "unix", authSock); err == nil {
			closeAgent = func() { _ = conn.Close() }

			if listed, err := agent.NewClient(conn).Signers(); err == nil {
				signers = append(signers, listed...)
			}
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return signers, encrypted, closeAgent
	}

	for _, name := range defaultKeyFiles {
		path := filepath.Join(home, ".ssh", name)

		data, err := os.ReadFile(path) //nolint:gosec // the person's own default key files
		if err != nil {
			continue
		}

		signer, err := gossh.ParsePrivateKey(data)
		if missing, ok := errors.AsType[*gossh.PassphraseMissingError](err); ok && missing.PublicKey != nil {
			encrypted = append(encrypted, encryptedKey{path: path, data: data, public: missing.PublicKey})

			continue
		}

		if err == nil {
			signers = append(signers, signer)
		}
	}

	return signers, encrypted, closeAgent
}

type promptedSigner struct {
	ctx          context.Context //nolint:containedctx // the signer asks for the passphrase only when the handshake uses it, inside that handshake's context
	key          encryptedKey
	beforePrompt func()

	once   sync.Once
	signer gossh.Signer
	err    error
}

func (p *promptedSigner) PublicKey() gossh.PublicKey { return p.key.public }

func (p *promptedSigner) unlock() (gossh.Signer, error) {
	p.once.Do(func() {
		p.beforePrompt()
		_, _ = fmt.Fprintf(os.Stderr, "Enter passphrase for key '%s': ", p.key.path)

		secret, err := readSecret(p.ctx)
		if err != nil {
			p.err = err

			return
		}

		p.signer, p.err = gossh.ParsePrivateKeyWithPassphrase(p.key.data, []byte(secret))
	})

	return p.signer, p.err
}

func (p *promptedSigner) Sign(random io.Reader, data []byte) (*gossh.Signature, error) {
	signer, err := p.unlock()
	if err != nil {
		return nil, err
	}

	return signer.Sign(random, data)
}

func (p *promptedSigner) SignWithAlgorithm(random io.Reader, data []byte, algorithm string) (*gossh.Signature, error) {
	signer, err := p.unlock()
	if err != nil {
		return nil, err
	}

	if algorithmSigner, ok := signer.(gossh.AlgorithmSigner); ok {
		return algorithmSigner.SignWithAlgorithm(random, data, algorithm)
	}

	return signer.Sign(random, data)
}

// Printable returns text with every control character but a newline replaced by '?', for text a
// device or the server chose that is about to reach a terminal, where escape sequences could
// rewrite the screen, the window title or the clipboard.
func Printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) || r == '\n' {
			return r
		}

		return '?'
	}, text)
}

func printableCell(text string) string {
	return strings.ReplaceAll(Printable(text), "\n", "?")
}

const exitInterrupted = 130

func interrupted(ctx context.Context, err error) error {
	if err != nil && ctx.Err() != nil {
		return ExitStatusError(exitInterrupted)
	}

	return err
}

func readSecret(ctx context.Context) (string, error) {
	stdin := int(os.Stdin.Fd())

	state, err := term.GetState(stdin)
	if err != nil {
		return "", err
	}

	stop := context.AfterFunc(ctx, func() {
		_ = term.Restore(stdin, state)
		_, _ = fmt.Fprintln(os.Stderr)
		os.Exit(exitInterrupted)
	})
	defer stop()

	secret, err := term.ReadPassword(stdin)
	_, _ = fmt.Fprintln(os.Stderr)

	return string(secret), err
}

func passwordPrompt(ctx context.Context, beforePrompt func(), login, name string) func() (string, error) {
	return func() (string, error) {
		beforePrompt()
		_, _ = fmt.Fprintf(os.Stderr, "%s@%s's password: ", login, name)

		return readSecret(ctx)
	}
}

func keyboardPrompt(ctx context.Context, beforePrompt func(), login, name string) gossh.KeyboardInteractiveChallenge {
	return func(_, instruction string, questions []string, echos []bool) ([]string, error) {
		beforePrompt()

		if instruction != "" {
			_, _ = fmt.Fprintln(os.Stderr, Printable(instruction))
		}

		answers := make([]string, len(questions))

		for i, question := range questions {
			if !echos[i] && question == "" {
				question = login + "@" + name + "'s password: "
			}

			_, _ = fmt.Fprint(os.Stderr, Printable(question))

			secret, err := readSecret(ctx)
			if err != nil {
				return nil, err
			}

			answers[i] = secret
		}

		return answers, nil
	}
}

func deviceAuth(ctx context.Context, notice io.Writer, ns *session.Namespace, login, name string, beforePrompt func()) ([]gossh.AuthMethod, func(), error) {
	methods := make([]gossh.AuthMethod, 0, 3) //nolint:mnd // a key, a password and keyboard-interactive
	done := func() {}
	promptable := ctx.Value(noPromptsKey{}) == nil && term.IsTerminal(int(os.Stdin.Fd()))

	if !ns.Legacy {
		signer, err := machineSigner()
		if err != nil {
			return nil, nil, err
		}

		methods = append(methods, gossh.PublicKeys(signer))
	} else {
		signers, encrypted, closeAgent := personalSigners(ctx)
		done = closeAgent

		for _, key := range encrypted {
			if !promptable {
				_, _ = fmt.Fprintf(notice, "skipping %s: it needs a passphrase; add it to your ssh agent\n", key.path)

				continue
			}

			signers = append(signers, &promptedSigner{ctx: ctx, key: key, beforePrompt: beforePrompt}) //nolint:exhaustruct // unlocked on first use
		}

		if len(signers) > 0 {
			methods = append(methods, gossh.PublicKeys(signers...))
		}
	}

	if promptable {
		methods = append(methods,
			gossh.PasswordCallback(passwordPrompt(ctx, beforePrompt, login, name)),
			gossh.KeyboardInteractive(keyboardPrompt(ctx, beforePrompt, login, name)),
		)
	}

	return methods, done, nil
}

func connectDevice(ctx context.Context, notice io.Writer, s *session.Session, resolved target, login string) (*deviceClient, error) {
	var deadline struct {
		once     sync.Once
		stop     func() bool
		prompted bool
	}

	beforePrompt := func() {
		deadline.once.Do(func() {
			deadline.prompted = true

			if deadline.stop != nil {
				deadline.stop()
			}
		})
	}

	auth, doneAuth, err := deviceAuth(ctx, notice, resolved.Namespace, login, resolved.Name(), beforePrompt)
	if err != nil {
		return nil, err
	}
	defer doneAuth()

	knownHosts, err := session.File(knownHostsName)
	if err != nil {
		return nil, err
	}

	verify, err := knownhosts.New(knownHosts)
	if err != nil {
		return nil, err
	}

	raw, closeTransport, err := dialDevice(ctx, s, resolved.Namespace, resolved.Name())
	if err != nil {
		return nil, err
	}

	handshake, cancel := context.WithTimeout(context.WithoutCancel(ctx), handshakeTimeout)
	defer cancel()

	abandon := context.AfterFunc(handshake, func() { _ = raw.Close() })
	deadline.stop = abandon
	interrupt := context.AfterFunc(ctx, func() { _ = raw.Close() })

	conn, channels, requests, err := gossh.NewClientConn(raw, resolved.Name()+hostSuffix+":22", &gossh.ClientConfig{ //nolint:exhaustruct // the remaining fields keep their defaults
		User:            login,
		Auth:            auth,
		HostKeyCallback: verify,
	})
	if !interrupt() && err == nil {
		err = ctx.Err()
	}

	if !abandon() && err == nil && !deadline.prompted {
		err = handshake.Err()
	}

	if err != nil {
		closeTransport()

		return nil, fmt.Errorf("%s: %w", resolved.Name(), err)
	}

	return &deviceClient{Client: gossh.NewClient(conn, channels, requests), closeTransport: closeTransport}, nil
}

var signalNumbers = map[gossh.Signal]int{
	gossh.SIGHUP: 1, gossh.SIGINT: 2, gossh.SIGQUIT: 3, gossh.SIGILL: 4, gossh.SIGABRT: 6, gossh.SIGFPE: 8,
	gossh.SIGKILL: 9, gossh.SIGUSR1: 10, gossh.SIGSEGV: 11, gossh.SIGUSR2: 12, gossh.SIGPIPE: 13,
	gossh.SIGALRM: 14, gossh.SIGTERM: 15,
}

func remoteStatus(err error) error {
	if err == nil {
		return nil
	}

	exit, ok := errors.AsType[*gossh.ExitError](err)
	if !ok {
		return err
	}

	if signal := gossh.Signal(exit.Signal()); signal != "" {
		return ExitStatusError(128 + signalNumbers[signal])
	}

	return ExitStatusError(exit.ExitStatus())
}

func closeOnCancel(ctx context.Context, closer io.Closer) func() bool {
	return context.AfterFunc(ctx, func() { _ = closer.Close() })
}

func openDevice(cmd *cobra.Command, login, device, namespace string, echo bool) (*deviceClient, target, func(), error) {
	s, err := session.Load()
	if err != nil {
		return nil, target{}, nil, err
	}

	resolved, err := resolveTarget(cmd.Context(), s, device, namespace)
	if err != nil {
		return nil, target{}, nil, err
	}

	if echo {
		echoTarget(cmd, resolved)
	}

	client, err := connectDevice(cmd.Context(), cmd.ErrOrStderr(), s, resolved, login)
	if err != nil {
		return nil, target{}, nil, err
	}

	stop := closeOnCancel(cmd.Context(), client)

	return client, resolved, func() {
		stop()
		_ = client.Close()
	}, nil
}
