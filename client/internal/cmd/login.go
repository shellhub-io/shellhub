package cmd

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/shellhub-io/shellhub/client/internal/machinekey"
	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/shellhub-io/shellhub/client/internal/user"
	"github.com/shellhub-io/shellhub/pkg/api/client"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/spf13/cobra"
)

const loginTimeout = 5 * time.Minute

var (
	errLoginState   = errors.New("the browser came back with another login's state; run shellhub login again")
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

func waitForCode(ctx context.Context, listener net.Listener, state, landing string) (string, error) {
	done := make(chan callback, 1)

	server := &http.Server{ //nolint:exhaustruct // the remaining fields keep their defaults
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/callback" {
				http.NotFound(w, r)

				return
			}

			if r.URL.Query().Get("state") != state {
				http.Redirect(w, r, landing+"&refused=1", http.StatusFound)
				done <- callback{err: errLoginState}

				return
			}

			http.Redirect(w, r, landing, http.StatusFound)
			done <- callback{code: r.URL.Query().Get("code")}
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

func registerMachineKey(ctx context.Context, cli user.Client, key *machinekey.Key, userID string) error {
	hostname, _ := os.Hostname()

	_, err := cli.CreateSSHIdentity(ctx, key.AuthorizedKey(), identityName(hostname))
	if err == nil {
		return nil
	}

	if !errors.Is(err, client.ErrConflict) {
		return err
	}

	identities, err := cli.ListSSHIdentities(ctx)
	if err != nil {
		return err
	}

	for _, identity := range identities {
		if identity.Fingerprint == key.Fingerprint {
			if identity.PrincipalID == userID {
				return nil
			}

			return errKeyTaken
		}
	}

	return errKeyTaken
}

func identityName(hostname string) string {
	name := "shellhub CLI on " + hostname
	if hostname == "" {
		name = "shellhub CLI"
	}

	if len(name) > 64 {
		name = name[:64]
	}

	return name
}

func newLoginCommand() *cobra.Command {
	var newKey bool

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "login [server]",
		Short: "Sign in through the browser and register this machine's key",
		Long: "Opens the console in the browser to sign in, so MFA and single sign-on work as they do there. " +
			"The machine key, generated once in the CLI's config directory, is then registered as your SSH identity in the namespace.",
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

			return browserLogin(cmd, server, newKey)
		},
	}

	command.Flags().BoolVar(&newKey, "new-key", false, "generate a new machine key before registering it")

	return command
}

func browserLogin(cmd *cobra.Command, server string, newKey bool) error {
	ctx := cmd.Context()

	verifier, err := randomToken(32)
	if err != nil {
		return err
	}

	state, err := randomToken(24)
	if err != nil {
		return err
	}

	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}

	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return errors.New("the loopback listener has no TCP address")
	}

	port := address.Port

	query := url.Values{}
	query.Set("port", strconv.Itoa(port))
	query.Set("state", state)
	query.Set("challenge", pkceChallenge(verifier))
	loginURL := server + "/cli/login?" + query.Encode()

	cmd.Println("Opening the browser to sign in. If it does not open, visit:")
	cmd.Println("  " + loginURL)

	if err := openBrowser(ctx, loginURL); err != nil {
		cmd.PrintErrln("could not open the browser:", err)
	}

	code, err := waitForCode(ctx, listener, state, server+"/cli/done?step=login")
	if err != nil {
		return err
	}

	anonymous, err := user.New(server)
	if err != nil {
		return err
	}

	auth, err := anonymous.ExchangeCLILoginCode(ctx, code, verifier)
	if err != nil {
		return fmt.Errorf("the server refused the login: %w", err)
	}

	return finishLogin(cmd, server, auth, newKey)
}

func finishLogin(cmd *cobra.Command, server string, auth *models.UserAuthResponse, newKey bool) error {
	ctx := cmd.Context()

	if auth.Tenant == nil || *auth.Tenant == "" {
		return errors.New("the account has no namespace yet; create one in the console first")
	}

	cli, err := user.New(server, user.WithToken(auth.Token))
	if err != nil {
		return err
	}

	info, err := cli.Info(ctx)
	if err != nil {
		return err
	}

	namespace, err := cli.GetNamespace(ctx, *auth.Tenant)
	if err != nil {
		return err
	}

	s := &session.Session{ //nolint:exhaustruct // the transport is found on the first connection
		Server:    server,
		SSH:       info.Endpoints.SSH,
		Token:     auth.Token,
		Tenant:    *auth.Tenant,
		Namespace: namespace.Name,
		User:      auth.User,
		UserID:    auth.ID,
		Legacy:    namespace.Settings.IsLegacy(),
	}

	if err := writeKnownHosts(s, info.Endpoints.SSHHostKeys); err != nil {
		return err
	}

	if !s.Legacy {
		key, err := machineKey(newKey)
		if err != nil {
			return err
		}

		if err := registerMachineKey(ctx, cli, key, auth.ID); err != nil {
			return err
		}
	}

	if err := s.Save(); err != nil {
		return err
	}

	cmd.Printf("Logged in as %s in namespace %s.\n", s.User, s.Namespace)

	if s.Legacy {
		cmd.Println("This namespace authorizes SSH by public keys: add yours on the Public Keys page, and ssh uses your own keys.")
	}

	return nil
}

func machineKey(fresh bool) (*machinekey.Key, error) {
	if fresh {
		return machinekey.Generate()
	}

	return machinekey.Ensure()
}
