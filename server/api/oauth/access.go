package oauth

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/store"
)

// Access is an access token [Server.ResolveAccess] verified: the grant it was issued under, which
// has not ended and belongs to its client's resource, and the person it acts for, who still holds
// the token version the grant was allowed at.
type Access struct {
	Grant *models.OAuthGrant
	User  *models.User

	server *Server
}

// Member returns the namespace that resolver and value name, with the person's role there, when the
// grant ticks it and the person is still a member. It returns [ErrAccessRefused] when the namespace
// does not exist, the grant does not tick it or the person left it, and the store's error when it
// could not read the namespace.
func (a *Access) Member(ctx context.Context, resolver store.NamespaceResolver, value string) (*models.Namespace, authorizer.Role, error) {
	ns, role, err := a.server.memberOf(ctx, a.Grant, a.User.ID, resolver, value)
	if errors.Is(err, errGrantRefused) {
		return nil, authorizer.RoleInvalid, ErrAccessRefused
	}

	return ns, role, err
}

// Namespaces returns the namespaces the grant ticks that still exist and the person is still a
// member of, with the person's role in each. It returns the store's error when it could not read
// one.
func (a *Access) Namespaces(ctx context.Context) ([]authctx.GrantNamespace, error) {
	return a.server.grantNamespaces(ctx, a.Grant, a.User.ID)
}

func (s *Server) resourceFor(audience []string) (Resource, bool) {
	for _, resource := range s.resources {
		if slices.Contains(audience, s.uri(resource)) {
			return resource, true
		}
	}

	return Resource{}, false
}

// ResolveAccess returns the caller an access token acts as on request c: the resource the token's
// audience names resolves it, through its Resolve, once the grant is checked, and the grant's use
// is recorded at most once a minute. It returns no caller and no error when no resource of this
// server is the token's audience, or that resource does not serve c. It returns [ErrAccessRefused]
// for a grant that ended, belongs to another person or to a client of another resource, or whose
// person was deleted or had their tokens revoked, and the store's error when it could not check;
// past those, it returns what Resolve returns.
func (s *Server) ResolveAccess(c *echo.Context, claims *authorizer.OAuthAccessClaims) (*identity.Identity, error) {
	resource, known := s.resourceFor(claims.Audience)
	if !known || resource.Serves == nil || resource.Resolve == nil || !resource.Serves(c) {
		return nil, nil
	}

	ctx := c.Request().Context()

	grant, user, err := s.grantFor(ctx, claims.GrantID, claims.UserID)
	if errors.Is(err, errGrantRefused) || (err == nil && grant.ClientResource != resource.Path) {
		return nil, ErrAccessRefused
	}

	if err != nil {
		return nil, err
	}

	caller, err := resource.Resolve(c, &Access{Grant: grant, User: user, server: s})
	if err != nil || caller == nil {
		return nil, err
	}

	s.touch(ctx, grant.ID)

	return caller, nil
}

// Challenge returns the WWW-Authenticate value for a request c without a valid credential, naming
// the metadata and the scope of the first resource that serves c, and false when none does.
func (s *Server) Challenge(c *echo.Context) (string, bool) {
	for _, resource := range s.resources {
		if resource.Serves != nil && resource.Serves(c) {
			return fmt.Sprintf(`Bearer resource_metadata=%q, scope=%q`, s.MetadataURL(resource.Path), resource.Scope), true
		}
	}

	return "", false
}
