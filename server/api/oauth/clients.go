package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

var (
	// ErrInvalidClient is returned for a client_id that names no client ShellHub can use: one longer
	// than 2048 bytes, an unknown registration, a metadata URL on a server that fetches none,
	// or a metadata document it cannot fetch, that is larger than 64 KiB or not JSON, that breaks a
	// rule or a bound, or that does not describe its own URL.
	ErrInvalidClient = errors.New("invalid client")
	// ErrInvalidClientMetadata is returned for a metadata document or registration that breaks a
	// rule or a bound.
	ErrInvalidClientMetadata = errors.New("invalid client metadata")
	// ErrClientUnreachable is returned when a metadata document cannot be fetched: not over HTTPS,
	// from a non-public address the server was not told to trust, through a redirect, past the time
	// limit, with a status other than 200, or over a connection or a body read that failed.
	ErrClientUnreachable = errors.New("client metadata unreachable")
)

const (
	metadataMaxBytes   = 64 << 10
	metadataTimeout    = 5 * time.Second
	metadataDefaultAge = time.Hour
	metadataMinAge     = time.Minute
	metadataMaxAge     = 24 * time.Hour

	maxRedirectURIs   = 10
	maxURILength      = 2048
	maxClientName     = 100
	maxContacts       = 5
	maxContactLength  = 254
	maxClientIDLength = 2048
)

// ClientMetadata is an AI client's description of itself, per RFC 7591: sent to [Server.Register],
// or published at the URL that is its client ID.
type ClientMetadata struct {
	ClientID                string   `json:"client_id"`
	ClientName              string   `json:"client_name"`
	ClientURI               string   `json:"client_uri"`
	LogoURI                 string   `json:"logo_uri"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	Contacts                []string `json:"contacts"`
}

func invalidMetadata(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidClientMetadata, fmt.Sprintf(format, args...))
}

func normalizeClientMetadata(m *ClientMetadata) error {
	if len(m.ClientName) > maxClientName {
		return invalidMetadata("client_name is longer than %d characters", maxClientName)
	}

	if len(m.ClientURI) > maxURILength || len(m.LogoURI) > maxURILength {
		return invalidMetadata("client_uri or logo_uri is longer than %d characters", maxURILength)
	}

	if len(m.RedirectURIs) == 0 || len(m.RedirectURIs) > maxRedirectURIs {
		return invalidMetadata("redirect_uris needs between 1 and %d entries", maxRedirectURIs)
	}

	usable := make([]string, 0, len(m.RedirectURIs))

	var refused error

	for _, redirect := range m.RedirectURIs {
		if err := validateRedirectURI(redirect); err != nil {
			log.WithError(err).WithField("client_name", m.ClientName).Debug("dropped a redirect URI an OAuth client cannot use")

			refused = err

			continue
		}

		usable = append(usable, redirect)
	}

	if len(usable) == 0 {
		return refused
	}

	m.RedirectURIs = usable
	m.ClientName = displayName(m.ClientName)

	if len(m.GrantTypes) > len(supportedGrantTypes) || len(m.ResponseTypes) > len(supportedResponseTypes) {
		return invalidMetadata("grant_types holds more than %d entries or response_types more than %d", len(supportedGrantTypes), len(supportedResponseTypes))
	}

	for _, grant := range m.GrantTypes {
		if !slices.Contains(supportedGrantTypes, grant) {
			return invalidMetadata("grant type %q is not supported", grant)
		}
	}

	for _, response := range m.ResponseTypes {
		if !slices.Contains(supportedResponseTypes, response) {
			return invalidMetadata("response type %q is not supported", response)
		}
	}

	if m.TokenEndpointAuthMethod != "" && m.TokenEndpointAuthMethod != authMethodNone {
		return invalidMetadata("only public clients, with token_endpoint_auth_method none, are supported")
	}

	if len(m.Contacts) > maxContacts {
		return invalidMetadata("contacts holds more than %d entries", maxContacts)
	}

	for _, contact := range m.Contacts {
		if len(contact) > maxContactLength {
			return invalidMetadata("a contact is longer than %d characters", maxContactLength)
		}
	}

	return nil
}

func displayName(name string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}

		return r
	}, name))
}

func validateRedirectURI(raw string) error {
	if len(raw) > maxURILength {
		return invalidMetadata("a redirect URI is longer than %d characters", maxURILength)
	}

	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Fragment != "" || strings.Contains(raw, "#") {
		return invalidMetadata("redirect URI %q is not an absolute URI without a fragment", raw)
	}

	switch {
	case u.Scheme == "https":
		return nil
	case u.Scheme == "http" && loopbackHost(u.Hostname()):
		return nil
	default:
		return invalidMetadata("redirect URI %q is neither HTTPS nor loopback HTTP", raw)
	}
}

func loopbackRedirect(raw string) bool {
	u, err := url.Parse(raw)

	return err == nil && u.Scheme == "http" && loopbackHost(u.Hostname())
}

func loopbackHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func redirectAllowed(registered []string, redirect string) bool {
	if slices.Contains(registered, redirect) {
		return true
	}

	asked, err := url.Parse(redirect)
	if err != nil || asked.Scheme != "http" || !loopbackHost(asked.Hostname()) || strings.Contains(redirect, "#") {
		return false
	}

	for _, candidate := range registered {
		known, err := url.Parse(candidate)
		if err != nil || known.Scheme != "http" {
			continue
		}

		if known.Hostname() == asked.Hostname() && known.EscapedPath() == asked.EscapedPath() && known.RawQuery == asked.RawQuery {
			return true
		}
	}

	return false
}

func isMetadataURL(clientID string) bool {
	u, err := url.Parse(clientID)

	return err == nil && u.Scheme == "https" && u.Host != "" && u.Path != "" && u.Path != "/"
}

var nonPublicPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("fec0::/10"),
}

var (
	nat64Prefix = netip.MustParsePrefix("64:ff9b::/96")
	sixToFour   = netip.MustParsePrefix("2002::/16")
)

func embeddedIPv4(addr netip.Addr) (netip.Addr, bool) {
	raw := addr.As16()

	switch {
	case nat64Prefix.Contains(addr):
		return netip.AddrFrom4([4]byte(raw[12:16])), true
	case sixToFour.Contains(addr):
		return netip.AddrFrom4([4]byte(raw[2:6])), true
	default:
		return netip.Addr{}, false
	}
}

func publicAddress(addr netip.Addr) bool {
	addr = addr.Unmap()

	if embedded, ok := embeddedIPv4(addr); ok {
		return publicAddress(embedded)
	}

	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() {
		return false
	}

	for _, prefix := range nonPublicPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}

	return true
}

type metadataSource interface {
	fetch(ctx context.Context, rawURL string) (*ClientMetadata, time.Duration, error)
}

type metadataFetcher struct {
	client *http.Client
}

func newMetadataFetcher(allow func(netip.Addr) bool, privateHosts []string) *metadataFetcher {
	dialer := &net.Dialer{
		Timeout: metadataTimeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}

			addr, err := netip.ParseAddr(host)
			if err != nil || !allow(addr) {
				return fmt.Errorf("%w: %s is not a public address", ErrClientUnreachable, host)
			}

			return nil
		},
	}

	unguarded := &net.Dialer{Timeout: metadataTimeout}

	transport := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert // net/http initialises DefaultTransport as an *http.Transport and nothing here replaces it
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		if err == nil && host != "" && slices.Contains(privateHosts, host) {
			return unguarded.DialContext(ctx, network, address)
		}

		return dialer.DialContext(ctx, network, address)
	}

	return &metadataFetcher{
		client: &http.Client{
			Timeout:   metadataTimeout,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (f *metadataFetcher) fetch(ctx context.Context, rawURL string) (*ClientMetadata, time.Duration, error) {
	if !isMetadataURL(rawURL) {
		return nil, 0, fmt.Errorf("%w: %s is not an HTTPS URL", ErrClientUnreachable, rawURL)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %w", ErrClientUnreachable, err)
	}

	req.Header.Set("Accept", "application/json")

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %w", ErrClientUnreachable, err)
	}
	defer resp.Body.Close() //nolint:errcheck // the body is only read; a failed close loses nothing

	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("%w: the document answered %d", ErrClientUnreachable, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, metadataMaxBytes+1))
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %w", ErrClientUnreachable, err)
	}

	if len(body) > metadataMaxBytes {
		return nil, 0, invalidMetadata("the document is larger than %d bytes", metadataMaxBytes)
	}

	meta := new(ClientMetadata)
	if err := json.Unmarshal(body, meta); err != nil {
		return nil, 0, invalidMetadata("the document is not JSON: %v", err)
	}

	return meta, maxAge(resp.Header.Get("Cache-Control")), nil
}

func maxAge(cacheControl string) time.Duration {
	for directive := range strings.SplitSeq(cacheControl, ",") {
		name, value, found := strings.Cut(strings.TrimSpace(directive), "=")
		if !found || !strings.EqualFold(name, "max-age") {
			continue
		}

		seconds, err := strconv.Atoi(value)
		if err != nil {
			break
		}

		return min(max(time.Duration(seconds)*time.Second, metadataMinAge), metadataMaxAge)
	}

	return metadataDefaultAge
}

func (s *Server) client(ctx context.Context, clientID string) (*models.OAuthClient, error) {
	if len(clientID) > maxClientIDLength {
		return nil, ErrInvalidClient
	}

	selfRegistration, takesSelfRegistered := s.selfRegistration()

	metadataURL := isMetadataURL(clientID)
	if metadataURL && (!s.metadataDocuments || !takesSelfRegistered) {
		return nil, ErrInvalidClient
	}

	stored, err := s.store.OAuthClientGet(ctx, clientID)
	if err != nil && !errors.Is(err, store.ErrNoDocuments) {
		return nil, err
	}

	if !metadataURL {
		if stored == nil || !stored.Registered {
			return nil, ErrInvalidClient
		}

		if _, served := s.resourceAt(stored.Resource); !served {
			return nil, ErrInvalidClient
		}

		return stored, nil
	}

	now := s.clock.Now()
	if stored != nil && !stored.Registered && now.Before(stored.ExpiresAt) {
		return stored, nil
	}

	meta, age, err := s.fetcher.fetch(ctx, clientID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidClient, err)
	}

	if meta.ClientID != clientID {
		return nil, fmt.Errorf("%w: the document names %q, not its own URL", ErrInvalidClient, meta.ClientID)
	}

	if err := normalizeClientMetadata(meta); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidClient, err)
	}

	if s.builtInName(meta.ClientName) {
		return nil, fmt.Errorf("%w: the document takes the name of a built-in client", ErrInvalidClient)
	}

	client := &models.OAuthClient{
		ID:           clientID,
		Name:         meta.ClientName,
		URI:          meta.ClientURI,
		RedirectURIs: meta.RedirectURIs,
		Resource:     selfRegistration.Path,
		CreatedAt:    now,
		ExpiresAt:    now.Add(age),
	}

	if err := s.store.OAuthClientSave(ctx, client); err != nil {
		return nil, err
	}

	return client, nil
}
