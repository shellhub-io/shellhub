// Package oauth is the command line client's side of the server's OAuth authorization server: it
// discovers the endpoints, trades an authorization code or a refresh token for tokens, and revokes
// a refresh token. The client is the built-in public client, so no request carries a secret.
package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

// ClientID is the built-in client the command line signs in as.
const ClientID = "shellhub-cli"

// Scope is what the command line asks for: the API, on the person's behalf.
const Scope = "api"

const (
	metadataPath = "/.well-known/oauth-authorization-server"
	apiPath      = "/api"
	timeout      = 15 * time.Second
	maxBody      = 1 << 20
)

// ErrGrantEnded is returned when the server refused a refresh token: the grant it belonged to was
// revoked, expired, or replaced by a newer sign-in. Only signing in again gets tokens back.
var ErrGrantEnded = errors.New("the sign-in ended; run `shellhub login`")

// Metadata is what the client keeps of the authorization server's metadata document.
type Metadata struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	RevocationEndpoint    string `json:"revocation_endpoint"`
}

// Resource is the canonical URI of the API the tokens are for.
func (m *Metadata) Resource() string {
	return m.Issuer + apiPath
}

// Tokens is what the token endpoint answers.
type Tokens struct {
	AccessToken  string   `json:"access_token"`
	RefreshToken string   `json:"refresh_token"`
	ExpiresIn    int      `json:"expires_in"`
	Namespaces   []string `json:"namespaces"`
}

type tokenError struct {
	Error       string `json:"error"`
	Description string `json:"error_description"`
}

var errForeignOrigin = errors.New("the server named an address off its own origin")

const maxRedirects = 10

var client = &http.Client{Timeout: timeout, CheckRedirect: stayOnOrigin} //nolint:exhaustruct // the remaining fields keep their defaults

func origin(address *url.URL) (string, error) {
	host := address.Hostname()
	if strings.ContainsFunc(host, func(r rune) bool { return r > unicode.MaxASCII }) {
		return "", fmt.Errorf("%w: the host %q is not ASCII; name it in its xn-- form", errForeignOrigin, host)
	}

	port := address.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[strings.ToLower(address.Scheme)]
	}

	return strings.ToLower(address.Scheme) + "://" + strings.ToLower(host) + ":" + port, nil
}

func sameOrigin(a, b *url.URL) (bool, error) {
	first, err := origin(a)
	if err != nil {
		return false, err
	}

	second, err := origin(b)
	if err != nil {
		return false, err
	}

	return first == second, nil
}

func stayOnOrigin(request *http.Request, via []*http.Request) error {
	same, err := sameOrigin(request.URL, via[0].URL)
	if err != nil {
		return err
	}

	if !same {
		return fmt.Errorf("%w: a redirect to %s", errForeignOrigin, request.URL.Redacted())
	}

	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}

	return nil
}

// Discover reads the authorization server's metadata from server, an address with its scheme. It
// returns an error when server does not parse as a request URL, when the server cannot be reached
// or ctx ends, when it redirects off its own origin or answers anything but 200 or a document that
// does not decode, and when the document names no issuer, authorization endpoint or token endpoint.
// It also returns an error when the issuer carries user information, a query or a fragment, when
// the issuer or an endpoint does not parse or is not on server's origin, the same scheme, host
// and port, and when an endpoint carries user information or a fragment. A host that is not ASCII
// is on no origin: the transport maps it through IDNA, which can reach another domain than the one
// it was compared as. The issuer of a server reached under another name is not on its origin: the
// error names the issuer to sign in to instead.
func Discover(ctx context.Context, server string) (*Metadata, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(server, "/")+metadataPath, nil)
	if err != nil {
		return nil, err
	}

	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("could not reach %s: %w", server, err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s does not serve sign-in through the browser (status %d); is it a ShellHub server?", server, response.StatusCode)
	}

	metadata := new(Metadata)
	if err := json.NewDecoder(io.LimitReader(response.Body, maxBody)).Decode(metadata); err != nil {
		return nil, fmt.Errorf("%s answered an unreadable sign-in description: %w", server, err)
	}

	if metadata.Issuer == "" || metadata.AuthorizationEndpoint == "" || metadata.TokenEndpoint == "" {
		return nil, fmt.Errorf("%s describes no sign-in endpoints", server)
	}

	if err := metadata.keepToOrigin(request.URL); err != nil {
		return nil, err
	}

	return metadata, nil
}

func (m *Metadata) keepToOrigin(server *url.URL) error {
	issuer, err := url.Parse(m.Issuer)
	if err != nil {
		return fmt.Errorf("%w: the issuer: %w", errForeignOrigin, err)
	}

	if issuer.User != nil || issuer.RawQuery != "" || issuer.ForceQuery || issuer.Fragment != "" {
		return fmt.Errorf("%w: the issuer %q is not an origin and path", errForeignOrigin, m.Issuer)
	}

	same, err := sameOrigin(issuer, server)
	if err != nil {
		return err
	}

	if !same {
		return fmt.Errorf("%w: %s signs in as %q; if that is the same server, run `shellhub login` with that address", errForeignOrigin, server.Host, m.Issuer)
	}

	endpoints := []struct {
		name     string
		address  string
		optional bool
	}{
		{name: "authorization", address: m.AuthorizationEndpoint, optional: false},
		{name: "token", address: m.TokenEndpoint, optional: false},
		{name: "revocation", address: m.RevocationEndpoint, optional: true},
	}

	for _, endpoint := range endpoints {
		if endpoint.optional && endpoint.address == "" {
			continue
		}

		parsed, err := url.Parse(endpoint.address)
		if err != nil {
			return fmt.Errorf("%w: the %s endpoint: %w", errForeignOrigin, endpoint.name, err)
		}

		same, err := sameOrigin(parsed, server)
		if err != nil {
			return fmt.Errorf("the %s endpoint: %w", endpoint.name, err)
		}

		if !same || parsed.User != nil || parsed.Fragment != "" {
			return fmt.Errorf("%w: the %s endpoint %q is not on the origin of %s", errForeignOrigin, endpoint.name, endpoint.address, server.Host)
		}
	}

	return nil
}

// AuthorizeURL is where the browser goes to sign in and tick namespaces, for a code that comes back
// to redirectURI with state, bound to challenge. machine identifies this installation, and
// machineName is the name the consent page and Connected apps show for it. It returns an error
// when the authorization endpoint does not parse as a URL.
func (m *Metadata) AuthorizeURL(redirectURI, state, challenge, machine, machineName string) (string, error) {
	authorize, err := url.Parse(m.AuthorizationEndpoint)
	if err != nil {
		return "", fmt.Errorf("the authorization endpoint: %w", err)
	}

	parameters := url.Values{
		"response_type":         {"code"},
		"client_id":             {ClientID},
		"redirect_uri":          {redirectURI},
		"state":                 {state},
		"scope":                 {Scope},
		"resource":              {m.Resource()},
		"machine":               {machine},
		"machine_name":          {machineName},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}

	query := authorize.Query()
	maps.Copy(query, parameters)

	authorize.RawQuery = query.Encode()

	return authorize.String(), nil
}

// Exchange trades code, which came back to redirectURI, and the PKCE verifier it was created for,
// for tokens. It returns an error asking for a new `shellhub login` when the server answers
// invalid_grant, an error naming the status and the server's reason for any other refusal, and an
// error when the token endpoint is malformed, the server cannot be reached, redirects off its
// origin or ctx ends, or it answers unreadable tokens or none.
func (m *Metadata) Exchange(ctx context.Context, code, verifier, redirectURI string) (*Tokens, error) {
	tokens, err := m.token(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {redirectURI},
		"client_id":     {ClientID},
		"resource":      {m.Resource()},
	})
	if errors.Is(err, ErrGrantEnded) {
		return nil, errors.New("the server refused the sign-in; run `shellhub login` again")
	}

	return tokens, err
}

// Refresh trades refreshToken for new tokens; the server rotates the refresh token, so the old one
// must not be used again. It returns [ErrGrantEnded] when the server answers invalid_grant, an
// error naming the status and the server's reason for any other refusal, and an error when the
// token endpoint is malformed, the server cannot be reached, redirects off its origin or ctx ends,
// or it answers unreadable tokens or none.
func (m *Metadata) Refresh(ctx context.Context, refreshToken string) (*Tokens, error) {
	return m.token(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {ClientID},
		"resource":      {m.Resource()},
	})
}

// Revoke ends the grant refreshToken belongs to. An unknown token is not an error. It returns an
// error when the server advertised no revocation endpoint or a malformed one, when it cannot be
// reached, redirects off its origin or ctx ends, and when it answers anything but 200.
func (m *Metadata) Revoke(ctx context.Context, refreshToken string) error {
	if m.RevocationEndpoint == "" {
		return errors.New("the server offers no way to end a sign-in")
	}

	response, err := m.post(ctx, m.RevocationEndpoint, url.Values{
		"token":           {refreshToken},
		"token_type_hint": {"refresh_token"},
		"client_id":       {ClientID},
	})
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the server did not end the sign-in (status %d)", response.StatusCode)
	}

	return nil
}

func (m *Metadata) token(ctx context.Context, form url.Values) (*Tokens, error) {
	response, err := m.post(ctx, m.TokenEndpoint, form)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()

	body := io.LimitReader(response.Body, maxBody)

	if response.StatusCode != http.StatusOK {
		refusal := new(tokenError)
		_ = json.NewDecoder(body).Decode(refusal)

		if refusal.Error == "invalid_grant" {
			return nil, ErrGrantEnded
		}

		return nil, fmt.Errorf("the server refused the token request (status %d): %s %s", response.StatusCode, refusal.Error, refusal.Description)
	}

	tokens := new(Tokens)
	if err := json.NewDecoder(body).Decode(tokens); err != nil {
		return nil, fmt.Errorf("the server answered unreadable tokens: %w", err)
	}

	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		return nil, errors.New("the server answered no tokens")
	}

	return tokens, nil
}

func (m *Metadata) post(ctx context.Context, endpoint string, form url.Values) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}

	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("could not reach the server: %w", err)
	}

	return response, nil
}
