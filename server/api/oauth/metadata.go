package oauth

import (
	"context"
	"errors"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
)

// ErrGrantNotFound is returned for a grant that is gone or is not the person's.
var ErrGrantNotFound = errors.New("grant not found")

// ProtectedResource is a protected resource's metadata, per RFC 9728.
type ProtectedResource struct {
	Resource               string   `json:"resource"`
	AuthorizationServers   []string `json:"authorization_servers"`
	ScopesSupported        []string `json:"scopes_supported"`
	BearerMethodsSupported []string `json:"bearer_methods_supported"`
}

// AuthorizationServer is the authorization server's metadata, per RFC 8414.
type AuthorizationServer struct {
	Issuer                                     string   `json:"issuer"`
	AuthorizationEndpoint                      string   `json:"authorization_endpoint"`
	TokenEndpoint                              string   `json:"token_endpoint"`
	RegistrationEndpoint                       string   `json:"registration_endpoint"`
	RevocationEndpoint                         string   `json:"revocation_endpoint"`
	ResponseTypesSupported                     []string `json:"response_types_supported"`
	GrantTypesSupported                        []string `json:"grant_types_supported"`
	CodeChallengeMethodsSupported              []string `json:"code_challenge_methods_supported"`
	TokenEndpointAuthMethodsSupported          []string `json:"token_endpoint_auth_methods_supported"`
	RevocationEndpointAuthMethodsSupported     []string `json:"revocation_endpoint_auth_methods_supported"`
	ScopesSupported                            []string `json:"scopes_supported"`
	AuthorizationResponseIssParameterSupported bool     `json:"authorization_response_iss_parameter_supported"`
	ClientIDMetadataDocumentSupported          bool     `json:"client_id_metadata_document_supported"`
}

// ProtectedResourceMetadata returns the metadata of the resource at path, naming this server as its
// only authorization server and the resource's scope as its only one, and false when no resource
// lives at path.
func (s *Server) ProtectedResourceMetadata(path string) (*ProtectedResource, bool) {
	resource, ok := s.resourceAt(path)
	if !ok {
		return nil, false
	}

	return &ProtectedResource{
		Resource:               s.uri(resource),
		AuthorizationServers:   []string{s.issuer},
		ScopesSupported:        []string{resource.Scope},
		BearerMethodsSupported: []string{"header"},
	}, true
}

// AuthorizationServerMetadata returns the server's metadata: every resource's scope, never a
// re-authentication scope, which only a step-up challenge names, and the registration endpoint only
// when a resource takes clients that register themselves.
func (s *Server) AuthorizationServerMetadata() *AuthorizationServer {
	scopes := make([]string, 0, len(s.resources))
	for _, resource := range s.resources {
		scopes = append(scopes, resource.Scope)
	}

	registration := ""
	if _, ok := s.selfRegistration(); ok {
		registration = s.issuer + RegisterPath
	}

	return &AuthorizationServer{
		Issuer:                                     s.issuer,
		AuthorizationEndpoint:                      s.issuer + AuthorizePath,
		TokenEndpoint:                              s.issuer + TokenPath,
		RegistrationEndpoint:                       registration,
		RevocationEndpoint:                         s.issuer + RevokePath,
		ResponseTypesSupported:                     supportedResponseTypes,
		GrantTypesSupported:                        supportedGrantTypes,
		CodeChallengeMethodsSupported:              []string{challengeS256},
		TokenEndpointAuthMethodsSupported:          []string{authMethodNone},
		RevocationEndpointAuthMethodsSupported:     []string{authMethodNone},
		ScopesSupported:                            scopes,
		AuthorizationResponseIssParameterSupported: true,
		ClientIDMetadataDocumentSupported:          s.metadataDocuments && registration != "",
	}
}

// MetadataURL returns the URL of the protected resource metadata of the resource at path, which a
// challenge for that resource points at.
func (s *Server) MetadataURL(path string) string {
	return s.issuer + ProtectedResourcePath + path
}

// Grants returns the grants userID allowed that have not ended, newest first, each with the host
// its person allowed and the kind of client its resource serves, for Connected apps. It returns the
// store's error.
func (s *Server) Grants(ctx context.Context, userID string) ([]models.OAuthGrant, error) {
	grants, err := s.store.OAuthGrantList(ctx, userID, s.clock.Now())
	if err != nil {
		return nil, err
	}

	for i := range grants {
		if resource, known := s.resourceAt(grants[i].ClientResource); known {
			grants[i].ClientKind = resource.Kind
		}
	}

	return grants, nil
}

// RevokeGrant ends the grant id of userID with its refresh tokens and the SSH identities it
// registered. It returns ErrGrantNotFound for a grant that is gone or belongs to someone else, the
// store's error, and the cache's error when it ended the grant but could not forget it.
func (s *Server) RevokeGrant(ctx context.Context, userID, id string) error {
	grant, err := s.store.OAuthGrantGet(ctx, id)
	if errors.Is(err, store.ErrNoDocuments) {
		return ErrGrantNotFound
	}

	if err != nil {
		return err
	}

	if grant.UserID != userID {
		return ErrGrantNotFound
	}

	id = grant.ID

	if err := s.store.OAuthGrantDelete(ctx, id); err != nil {
		if errors.Is(err, store.ErrNoDocuments) {
			return ErrGrantNotFound
		}

		return err
	}

	if err := s.forgetGrant(ctx, id); err != nil {
		return err
	}

	return nil
}
