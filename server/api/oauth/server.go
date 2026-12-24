// Package oauth is ShellHub's OAuth 2.1 authorization server: a person lets a client act as them in
// namespaces they choose, and the client reaches one protected resource with an access token for
// that grant. Which resources exist, and which clients each one takes, is the caller's to say.
package oauth

import (
	"context"
	"strings"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
)

// Core is what the server needs from the core API's service: a signer for access tokens, a key to
// derive refresh token successors from, and whether a person may still sign in, which
// MaySignIn answers with nil, with an error that wraps the core's ErrAuthUnathorized when the
// person may not, and with any other error when it could not tell; ctx bounds what it reads.
type Core interface {
	IssueOAuthAccessToken(claims authorizer.OAuthAccessClaims, resource string) (string, error)
	DeriveKey(purpose string) []byte
	MaySignIn(ctx context.Context, user *models.User) error
}

const (
	grantAuthorizationCode = "authorization_code"
	grantRefreshToken      = "refresh_token"
	responseTypeCode       = "code"
	authMethodNone         = "none"
	challengeS256          = "S256"
)

var (
	supportedGrantTypes    = []string{grantAuthorizationCode, grantRefreshToken}
	supportedResponseTypes = []string{responseTypeCode}
)

// Resource is a protected resource the server issues tokens for. Path is where it lives under the
// issuer, and its canonical URI is the issuer followed by Path. Scope is the scope a token for it
// carries and ReauthScope the one a client asks with to prove a fresh sign-in. Kind names the sort
// of client it serves, which the consent page and Connected apps read to word what they show. A
// resource with SelfRegistration takes the clients that register themselves or present a metadata
// document; at most one resource may. BuiltIn lists the clients the server defines for it, stored
// by [Server.Seed].
//
// Serves reports whether a request is one the resource's tokens are a credential on; a token is no
// credential anywhere else, and a request it serves that carries no valid credential is challenged
// for it. Resolve turns a token [Server.ResolveAccess] verified into the caller on that request, or
// into nil when the token is no credential there. It returns [ErrAccessRefused] for a token it
// refuses and any other error when it could not check.
type Resource struct {
	Path             string
	Scope            string
	ReauthScope      string
	Kind             string
	SelfRegistration bool
	BuiltIn          []BuiltInClient
	Serves           func(c *echo.Context) bool
	Resolve          func(c *echo.Context, access *Access) (*identity.Identity, error)
}

// BuiltInClient is a public client the server defines: its client_id, the name the consent page
// shows, and the redirect URIs it may use, loopback ones matching any port.
type BuiltInClient struct {
	ID           string
	Name         string
	RedirectURIs []string
}

// Config is how a server is set up. Issuer is the server's own address and Resources the protected
// resources it issues tokens for. MetadataDocuments is whether it fetches clients' metadata
// documents, which a server that cannot reach the internet turns off so its clients register
// instead. MetadataPrivateHosts names the hosts whose metadata documents it fetches even from a
// private address, for an AI client hosted inside the network; every other host must resolve to a
// public one.
type Config struct {
	Issuer               string
	Resources            []Resource
	MetadataDocuments    bool
	MetadataPrivateHosts []string
}

// Server is the OAuth authorization server for the protected resources its [Config] names.
type Server struct {
	store             store.Store
	cache             cache.Cache
	core              Core
	clock             clock.Clock
	fetcher           metadataSource
	issuer            string
	resources         []Resource
	metadataDocuments bool
}

// New returns an authorization server over st, keeping pending requests and codes in c, which must
// be a real cache: the null cache keeps nothing, so no request would survive to its consent.
func New(st store.Store, c cache.Cache, core Core, clk clock.Clock, cfg Config) *Server {
	return &Server{
		store:             st,
		cache:             c,
		core:              core,
		clock:             clk,
		fetcher:           newMetadataFetcher(publicAddress, cfg.MetadataPrivateHosts),
		issuer:            cfg.Issuer,
		resources:         cfg.Resources,
		metadataDocuments: cfg.MetadataDocuments,
	}
}

func (s *Server) uri(resource Resource) string {
	return s.issuer + resource.Path
}

func (s *Server) resourceAt(path string) (Resource, bool) {
	for _, resource := range s.resources {
		if resource.Path == path {
			return resource, true
		}
	}

	return Resource{}, false
}

func (s *Server) selfRegistration() (Resource, bool) {
	for _, resource := range s.resources {
		if resource.SelfRegistration {
			return resource, true
		}
	}

	return Resource{}, false
}

func (s *Server) builtInName(name string) bool {
	for _, resource := range s.resources {
		for _, client := range resource.BuiltIn {
			if strings.EqualFold(client.Name, name) {
				return true
			}
		}
	}

	return false
}

// Seed stores the built-in clients of every resource, replacing what an earlier start stored under
// their IDs. It returns the store's error.
func (s *Server) Seed(ctx context.Context) error {
	now := s.clock.Now()

	for _, resource := range s.resources {
		for _, client := range resource.BuiltIn {
			if err := s.store.OAuthClientSave(ctx, &models.OAuthClient{
				ID:           client.ID,
				Name:         client.Name,
				RedirectURIs: client.RedirectURIs,
				Registered:   true,
				BuiltIn:      true,
				Resource:     resource.Path,
				CreatedAt:    now,
				ExpiresAt:    now,
			}); err != nil {
				return err
			}
		}
	}

	return nil
}
