package cmd

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shellhub-io/shellhub/client/internal/machinekey"
	"github.com/shellhub-io/shellhub/client/internal/oauth"
	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/shellhub-io/shellhub/client/internal/user"
	"github.com/shellhub-io/shellhub/pkg/api/client"
	"github.com/spf13/cobra"
)

const loginTimeout = 5 * time.Minute

var (
	errLoginIssuer  = errors.New("the browser came back from another server; run shellhub login again")
	errLoginTimeout = errors.New("the browser did not finish the login in time; run shellhub login again")
	errKeyTaken     = errors.New("this machine's key is registered to another member of the namespace; run `shellhub login --new-key`")
)

func randomToken(size int) (string, error) {
	raw := make([]byte, size)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func normalizeServer(raw string) (string, error) {
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}

	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("%q is not a server address", raw)
	}

	return parsed.Scheme + "://" + parsed.Host, nil
}

type callback struct {
	code string
	err  error
}

const callbackDrain = 3 * time.Second

const strayCallback = "This sign-in is not the one the shellhub login in the terminal waits for. Use the link that command printed."

var errLoginRefused = errors.New("the sign-in was refused in the browser")

func waitForCode(ctx context.Context, listener net.Listener, state, issuer, landing string) (string, error) {
	done := make(chan callback, 1)

	server := &http.Server{ //nolint:exhaustruct // the remaining fields keep their defaults
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/callback" {
				http.NotFound(w, r)

				return
			}

			query := r.URL.Query()

			switch {
			case query.Get("state") != state:
				http.Error(w, strayCallback, http.StatusBadRequest)
			case query.Get("iss") != "" && query.Get("iss") != issuer:
				http.Redirect(w, r, landing+"?refused=1", http.StatusFound)
				done <- callback{err: errLoginIssuer}
			case query.Get("error") != "":
				http.Redirect(w, r, landing+"?declined=1", http.StatusFound)
				done <- callback{err: fmt.Errorf("%w: %s", errLoginRefused, query.Get("error"))}
			default:
				http.Redirect(w, r, landing, http.StatusFound)
				done <- callback{code: query.Get("code")}
			}
		}),
	}

	go func() { _ = server.Serve(listener) }()

	defer func() {
		drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), callbackDrain)
		defer cancel()

		_ = server.Shutdown(drain)
	}()

	timer := time.NewTimer(loginTimeout)
	defer timer.Stop()

	select {
	case result := <-done:
		return result.code, result.err
	case <-timer.C:
		return "", errLoginTimeout
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func registerMachineKey(ctx context.Context, cli *user.Client, key *machinekey.Key) error {
	name := identityName(machineName())

	_, err := cli.CreateSSHIdentity(ctx, key.AuthorizedKey(), name)
	if errors.Is(err, client.ErrConflict) {
		_, err = cli.CreateSSHIdentity(ctx, key.AuthorizedKey(), name)
	}

	if errors.Is(err, client.ErrConflict) {
		return errKeyTaken
	}

	return err
}

func identityName(hostname string) string {
	name := "shellhub CLI on " + hostname
	if hostname == "" {
		name = "shellhub CLI"
	}

	return truncateRunes(name, maxIdentityName)
}

const maxIdentityName = 64

func truncateRunes(s string, limit int) string {
	for len(s) > limit {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}

	return s
}

func newLoginCommand() *cobra.Command {
	var newKey bool

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "login [server]",
		Short: "Sign in through the browser and register this machine's key",
		Long: "Opens the server in the browser to sign in, so MFA and single sign-on work as they do there, and to tick the namespaces the CLI may reach. " +
			"The machine key, generated once in the CLI's config directory, is then registered as your SSH identity in each of them.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var raw string

			switch previous, err := session.Load(); {
			case len(args) == 1:
				raw = args[0]
			case err == nil:
				raw = previous.Server
			default:
				return errors.New("name the server to log in to, as in `shellhub login cloud.shellhub.io`")
			}

			server, err := normalizeServer(raw)
			if err != nil {
				return err
			}

			return session.WithLock(cmd.Context(), func() error {
				s, err := browserLogin(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), server, newKey)
				if err != nil {
					return err
				}

				printLoggedIn(cmd, s)

				return nil
			})
		},
	}

	command.Flags().BoolVar(&newKey, "new-key", false, "generate a new machine key before registering it")

	return command
}

func printLoggedIn(cmd *cobra.Command, s *session.Session) {
	cmd.Printf("Logged in to %s, in %s.\n", s.Server, strings.Join(s.Names(), ", "))

	for _, ns := range s.Namespaces {
		if ns.Legacy {
			cmd.Printf("%s authorizes SSH by public keys: add yours on the Public Keys page, and ssh uses your own keys there.\n", ns.Name)
		}
	}
}

func relogin(ctx context.Context, previous *session.Session) (*session.Session, error) {
	_, _ = fmt.Fprintln(os.Stderr, "The sign-in ended; signing in again through the browser.")

	return browserLogin(ctx, os.Stderr, os.Stderr, previous.Server, false)
}

func machineName() string {
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		return "unknown"
	}

	return truncateRunes(hostname, maxMachineName)
}

const maxMachineName = 253

func browserLogin(ctx context.Context, out, errOut io.Writer, server string, newKey bool) (*session.Session, error) {
	metadata, err := oauth.Discover(ctx, server)
	if err != nil {
		return nil, err
	}

	verifier, err := randomToken(32)
	if err != nil {
		return nil, err
	}

	state, err := randomToken(24)
	if err != nil {
		return nil, err
	}

	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}

	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return nil, errors.New("the loopback listener has no TCP address")
	}

	redirectURI := "http://127.0.0.1:" + strconv.Itoa(address.Port) + "/callback"
	key, err := machineKey(newKey)
	if err != nil {
		return nil, err
	}

	loginURL, err := metadata.AuthorizeURL(redirectURI, state, pkceChallenge(verifier), key.Fingerprint, machineName())
	if err != nil {
		return nil, err
	}

	_, _ = fmt.Fprintln(out, "Opening the browser to sign in. If it does not open, visit:")
	_, _ = fmt.Fprintln(out, "  "+Printable(loginURL))

	if err := openBrowser(ctx, loginURL); err != nil {
		_, _ = fmt.Fprintln(errOut, "could not open the browser:", err)
	}

	code, err := waitForCode(ctx, listener, state, metadata.Issuer, server+"/cli/done")
	if err != nil {
		return nil, err
	}

	tokens, err := metadata.Exchange(ctx, code, verifier, redirectURI)
	if err != nil {
		return nil, err
	}

	return finishLogin(ctx, errOut, server, metadata, tokens, key)
}

func finishLogin(ctx context.Context, errOut io.Writer, server string, metadata *oauth.Metadata, tokens *oauth.Tokens, key *machinekey.Key) (*session.Session, error) {
	if len(tokens.Namespaces) == 0 {
		return nil, errors.New("no namespace was ticked; run `shellhub login` again and tick at least one")
	}

	s := &session.Session{ //nolint:exhaustruct // the transport is found on the first connection
		Server:       server,
		OAuth:        metadata,
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
	}

	fresh := func(tenant string) (*user.Client, error) {
		return user.New(server, user.WithToken(tokens.AccessToken), user.WithTenant(tenant))
	}

	cli, err := fresh("")
	if err != nil {
		return nil, err
	}

	info, err := cli.Info(ctx)
	if err != nil {
		return nil, err
	}

	if !safeEndpoint(info.Endpoints.SSH) {
		return nil, fmt.Errorf("%w: the SSH endpoint %q is not a host and port", errUnsafeServerValue, info.Endpoints.SSH)
	}

	for _, key := range info.Endpoints.SSHHostKeys {
		if strings.ContainsAny(key, "\r\n") {
			return nil, fmt.Errorf("%w: a host key spans several lines", errUnsafeServerValue)
		}
	}

	s.SSH = info.Endpoints.SSH

	for _, tenant := range tokens.Namespaces {
		scoped, err := fresh(tenant)
		if err != nil {
			return nil, err
		}

		namespace, err := scoped.GetNamespace(ctx, tenant)
		if err != nil {
			return nil, err
		}

		if !safeNamespaceName.MatchString(namespace.Name) {
			return nil, fmt.Errorf("%w: the namespace name %q", errUnsafeServerValue, namespace.Name)
		}

		s.Namespaces = append(s.Namespaces, session.Namespace{Tenant: tenant, Name: namespace.Name, Legacy: namespace.Settings.IsLegacy()})
	}

	if err := writeKnownHosts(s, info.Endpoints.SSHHostKeys); err != nil {
		return nil, err
	}

	for _, ns := range s.Namespaces {
		if ns.Legacy {
			continue
		}

		scoped, err := fresh(ns.Tenant)
		if err != nil {
			return nil, err
		}

		err = registerMachineKey(ctx, scoped, key)
		if errors.Is(err, client.ErrForbidden) {
			_, _ = fmt.Fprintf(errOut, "%s: your role there cannot add SSH keys, so this machine has no key there\n", ns.Name)

			continue
		}

		if err != nil {
			return nil, fmt.Errorf("%s: %w", ns.Name, err)
		}
	}

	if err := key.Save(); err != nil {
		return nil, err
	}

	if previous, err := session.Load(); err == nil && previous.Server == server {
		if _, err := s.Namespace(previous.DefaultNamespace); err == nil {
			s.DefaultNamespace = previous.DefaultNamespace
		}
	}

	if err := s.Save(); err != nil {
		return nil, err
	}

	return s, nil
}

var errUnsafeServerValue = errors.New("the server answered a value the CLI will not write into ssh's files")

var (
	safeHost          = regexp.MustCompile(`^[A-Za-z0-9.:-]+$`)
	safeNamespaceName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

func safeEndpoint(endpoint string) bool {
	host, port, err := net.SplitHostPort(endpoint)
	if err != nil || !safeHost.MatchString(host) {
		return false
	}

	number, err := strconv.Atoi(port)

	return err == nil && number > 0 && number <= 65535
}

func machineKey(fresh bool) (*machinekey.Key, error) {
	if fresh {
		return machinekey.Generate()
	}

	return machinekey.Ensure()
}
