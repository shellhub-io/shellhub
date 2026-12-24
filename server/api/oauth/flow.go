package oauth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	shservices "github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

var (
	// ErrInvalidRedirectURI is returned when a request names a redirect URI its client did not
	// register.
	ErrInvalidRedirectURI = errors.New("invalid redirect URI")
	// ErrRequestNotFound is returned for an authorization request that is unknown, lapsed or
	// already decided.
	ErrRequestNotFound = errors.New("authorization request not found")
	// ErrImpersonated is returned when an impersonation session tries to allow a client.
	ErrImpersonated = errors.New("an impersonation session cannot allow a client")
	// ErrNamespaceNotAllowed is returned when a person ticks no namespace, too many, the same one
	// twice, or one that does not exist or they are not a member of.
	ErrNamespaceNotAllowed = errors.New("namespace not allowed")
	// ErrReauthRequired is returned when a request asks for a fresh sign-in and the person's console
	// session is older than the request.
	ErrReauthRequired = errors.New("the request needs a sign-in made after it")
	// ErrInvalidGrant is returned for a code or refresh token that is unknown, spent, expired or
	// does not match the request redeeming it, and for a grant that ended.
	ErrInvalidGrant = errors.New("invalid grant")
	// ErrInvalidTarget is returned for a token request naming a resource other than the one its
	// client acts on, which RFC 8707 answers with invalid_target.
	ErrInvalidTarget = errors.New("invalid target")
	// ErrInvalidRequest is returned for a token request missing a parameter or naming an
	// unsupported grant type.
	ErrInvalidRequest = errors.New("invalid request")
	// ErrAccessRefused is returned by [Server.ResolveAccess] and [Access.Member] for an access token whose grant ended, belongs to another person or
	// was given to a client of another resource, whose person was deleted or had their tokens
	// revoked, or that does not reach the namespace asked for.
	// It wraps the core's ErrAuthUnathorized, which the authenticator treats as a refused credential.
	ErrAccessRefused = fmt.Errorf("OAuth access refused: %w", shservices.ErrAuthUnathorized)
)

const (
	requestTTL     = 10 * time.Minute
	codeTTL        = time.Minute
	grantTTL       = 30 * 24 * time.Hour
	refreshGrace   = time.Minute
	maxNamespaces  = 50
	refreshPurpose = "oauth-refresh"
	touchInterval  = time.Minute
)

// AuthorizeRequest is what a client sends to the authorization endpoint.
type AuthorizeRequest struct {
	ClientID            string
	RedirectURI         string
	ResponseType        string
	State               string
	Scope               string
	Resource            string
	Machine             string
	MachineName         string
	CodeChallenge       string
	CodeChallengeMethod string
}

// RefusalError is an authorization request [Server.Authorize] refused, by its OAuth error code,
// with the redirect URI it matched against the client's registration and the client's state. The
// authorization endpoint redirects it to a loopback redirect URI, on the person's own machine, and
// shows it to the person for any other.
type RefusalError struct {
	Code        string
	RedirectURI string
	State       string
}

// Location returns the redirect URI carrying the refusal's code, the state and issuer.
func (e *RefusalError) Location(issuer string) string {
	return errorRedirect(e.RedirectURI, e.Code, e.State, issuer)
}

func errorRedirect(redirectURI, code, state, issuer string) string {
	return withQuery(redirectURI, url.Values{"error": {code}, "state": {state}, "iss": {issuer}})
}

func (e *RefusalError) Error() string {
	return "authorization refused: " + e.Code
}

type pendingRequest struct {
	ClientID      string    `json:"client_id"`
	ClientName    string    `json:"client_name"`
	ClientHost    string    `json:"client_host"`
	Machine       string    `json:"machine"`
	MachineName   string    `json:"machine_name"`
	Kind          string    `json:"kind"`
	BuiltIn       bool      `json:"built_in"`
	RedirectURI   string    `json:"redirect_uri"`
	State         string    `json:"state"`
	Reauth        bool      `json:"reauth"`
	CodeChallenge string    `json:"code_challenge"`
	Resource      string    `json:"resource"`
	CreatedAt     time.Time `json:"created_at"`
}

type issuedCode struct {
	GrantID       string `json:"grant_id"`
	UserID        string `json:"user_id"`
	ClientID      string `json:"client_id"`
	RedirectURI   string `json:"redirect_uri"`
	CodeChallenge string `json:"code_challenge"`
	Resource      string `json:"resource"`
}

func requestKey(id string) string        { return "oauth-request/" + id }
func codeKey(code string) string         { return "oauth-code/" + code }
func codeClaimKey(code string) string    { return "oauth-code-claimed/" + code }
func codeRedeemedKey(code string) string { return "oauth-code-redeemed/" + code }
func touchKey(grantID string) string     { return "oauth-touch/" + grantID }
func decidedKey(id string) string        { return "oauth-request-decided/" + id }

func (s *Server) claimDecision(ctx context.Context, id string) error {
	claimed, err := s.cache.SetNX(ctx, decidedKey(id), true, requestTTL)
	if err != nil {
		return err
	}

	if !claimed {
		return ErrRequestNotFound
	}

	return nil
}

func withQuery(raw string, values url.Values) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}

	query := u.Query()
	for key, vals := range values {
		for _, v := range vals {
			query.Set(key, v)
		}
	}

	u.RawQuery = query.Encode()

	return u.String()
}

var errServerFault = errors.New("the OAuth server failed on its own")

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("%w: %w", errServerFault, err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func digest(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}

	return u.Hostname()
}

func clientHost(clientID, redirectURI string) string {
	receiver := hostOf(redirectURI)
	if publisher := hostOf(clientID); publisher != "" && loopbackHost(receiver) {
		return publisher
	}

	return receiver
}

const maxMachineLength = 253

func machineNamed(client *models.OAuthClient, machine, name string) bool {
	if !client.BuiltIn {
		return machine == "" && name == ""
	}

	return machine != "" && len(machine) <= maxMachineLength && len(name) <= maxMachineLength
}

func parseScope(scope string, resource Resource) (reauth bool, ok bool) {
	for token := range strings.FieldsSeq(scope) {
		switch token {
		case resource.Scope:
		case resource.ReauthScope:
			reauth = true
		default:
			return false, false
		}
	}

	return reauth, true
}

// Authorize checks a client's authorization request and keeps it for requestTTL under the id it
// returns, which the console's consent page shows. It returns ErrInvalidClient or
// ErrInvalidRedirectURI for an unknown client or an unregistered redirect URI, a [RefusalError]
// for any other refusal, and the store's or the cache's error when it could not check or keep the
// request.
func (s *Server) Authorize(ctx context.Context, req *AuthorizeRequest) (string, error) {
	client, err := s.client(ctx, req.ClientID)
	if err != nil {
		return "", err
	}

	if !redirectAllowed(client.RedirectURIs, req.RedirectURI) {
		return "", ErrInvalidRedirectURI
	}

	refuse := func(code string) error {
		return &RefusalError{Code: code, RedirectURI: req.RedirectURI, State: req.State}
	}

	if req.ResponseType != responseTypeCode {
		return "", refuse("unsupported_response_type")
	}

	if req.State == "" || req.CodeChallengeMethod != challengeS256 || len(req.CodeChallenge) < minVerifierLength || len(req.CodeChallenge) > maxVerifierLength {
		return "", refuse("invalid_request")
	}

	resource, known := s.resourceAt(client.Resource)
	if !known || req.Resource != s.uri(resource) {
		return "", refuse("invalid_target")
	}

	reauth, ok := parseScope(req.Scope, resource)
	if !ok {
		return "", refuse("invalid_scope")
	}

	if !machineNamed(client, req.Machine, req.MachineName) {
		return "", refuse("invalid_request")
	}

	id := uuid.Generate()
	if err := s.cache.Set(ctx, requestKey(id), &pendingRequest{
		ClientID:      client.ID,
		ClientName:    client.Name,
		ClientHost:    clientHost(client.ID, req.RedirectURI),
		Machine:       req.Machine,
		MachineName:   req.MachineName,
		Kind:          resource.Kind,
		BuiltIn:       client.BuiltIn,
		RedirectURI:   req.RedirectURI,
		State:         req.State,
		Reauth:        reauth,
		CodeChallenge: req.CodeChallenge,
		Resource:      req.Resource,
		CreatedAt:     s.clock.Now(),
	}, requestTTL); err != nil {
		return "", err
	}

	return id, nil
}

// ConsentRequest is what the consent page shows of a pending authorization request: the client,
// the kind of client its resource serves, whether it ships with ShellHub, the installation a
// built-in client runs on with the name it shows for it, and the tenant IDs the reader's grant for
// that client and installation already ticks, empty on a first sign-in.
type ConsentRequest struct {
	ClientName  string   `json:"client_name"`
	ClientHost  string   `json:"client_host"`
	Kind        string   `json:"kind"`
	BuiltIn     bool     `json:"built_in"`
	Machine     string   `json:"machine"`
	MachineName string   `json:"machine_name"`
	Namespaces  []string `json:"namespaces"`
	Reauth      bool     `json:"reauth"`
}

func (s *Server) pending(ctx context.Context, id string) (*pendingRequest, error) {
	req := new(pendingRequest)
	if err := s.cache.Get(ctx, requestKey(id), req); err != nil {
		return nil, err
	}

	if req.ClientID == "" {
		return nil, ErrRequestNotFound
	}

	return req, nil
}

// Request returns what the consent page shows of the pending request id to the person userID. Any
// signed-in person may read it: a request belongs to nobody until a person allows it, and the grant
// then goes to that person. When userID already holds a grant for the same client and installation,
// the request names that grant's namespaces, so signing in again starts from what it reaches; an
// empty userID skips that lookup. It returns ErrRequestNotFound for an unknown, lapsed or decided
// request, the cache's error, and the store's error when it could not read userID's grants.
func (s *Server) Request(ctx context.Context, id, userID string) (*ConsentRequest, error) {
	req, err := s.pending(ctx, id)
	if err != nil {
		return nil, err
	}

	namespaces := []string{}

	if userID != "" {
		grants, err := s.store.OAuthGrantList(ctx, userID, s.clock.Now())
		if err != nil {
			return nil, err
		}

		for _, grant := range grants {
			if grant.ClientID == req.ClientID && grant.Machine == req.Machine {
				namespaces = append(namespaces, grant.TenantIDs...)
			}
		}
	}

	return &ConsentRequest{
		Namespaces:  namespaces,
		ClientName:  req.ClientName,
		ClientHost:  req.ClientHost,
		Kind:        req.Kind,
		BuiltIn:     req.BuiltIn,
		Machine:     req.Machine,
		MachineName: req.MachineName,
		Reauth:      req.Reauth,
	}, nil
}

// Consent is a person's decision to allow a client, with what the console knows of their session.
type Consent struct {
	UserID       string
	TenantIDs    []string
	SignedInAt   time.Time
	TokenVersion int
	Impersonated bool
}

// Allow records that consent's person lets the client of the pending request id act as them in the
// namespaces they ticked, from the host the consent page showed, and returns the client's redirect
// URI carrying a single-use code, the state and the issuer. The grant ends 30 days later, whether
// or not the client keeps using it, and allowing the client again starts another 30 days and ends
// the refresh tokens the grant issued before, so the client goes on with the tokens this code
// buys. A request that asks for a fresh sign-in stamps the grant as signed in now. It returns
// ErrImpersonated for an impersonation session, ErrRequestNotFound for an unknown, lapsed or decided
// request,
// ErrNamespaceNotAllowed for no namespace, more than 50, the same one twice, or one that does not
// exist or the person is not a member of, ErrReauthRequired when the request asks for a fresh
// sign-in and the person's session started before it, the store's or the cache's error, and the
// random source's error, which the allow endpoint answers with 500 and the others with 503.
func (s *Server) Allow(ctx context.Context, id string, consent *Consent) (string, error) {
	if consent.Impersonated {
		return "", ErrImpersonated
	}

	req, err := s.pending(ctx, id)
	if err != nil {
		return "", err
	}

	tenantIDs, err := s.consentedTenants(ctx, consent.UserID, consent.TenantIDs)
	if err != nil {
		return "", err
	}

	if req.Reauth && consent.SignedInAt.Before(req.CreatedAt.Truncate(time.Second)) {
		return "", ErrReauthRequired
	}

	if err := s.claimDecision(ctx, id); err != nil {
		return "", err
	}

	now := s.clock.Now()

	signedInAt := consent.SignedInAt
	if req.Reauth {
		signedInAt = now
	}

	grant, err := s.store.OAuthGrantAllow(ctx, &models.OAuthGrant{
		UserID:       consent.UserID,
		ClientID:     req.ClientID,
		ClientHost:   req.ClientHost,
		Machine:      req.Machine,
		MachineName:  req.MachineName,
		TenantIDs:    tenantIDs,
		SignedInAt:   signedInAt,
		ReauthProof:  req.Reauth,
		TokenVersion: consent.TokenVersion,
		CreatedAt:    now,
		LastUsedAt:   now,
		ExpiresAt:    now.Add(grantTTL),
	})
	if errors.Is(err, store.ErrNoDocuments) {
		return "", ErrRequestNotFound
	}

	if err != nil {
		return "", err
	}

	if err := s.forgetGrant(ctx, grant.ID); err != nil {
		return "", err
	}

	code, err := randomToken()
	if err != nil {
		return "", err
	}

	if err := s.cache.Set(ctx, codeKey(code), &issuedCode{
		GrantID:       grant.ID,
		UserID:        consent.UserID,
		ClientID:      req.ClientID,
		RedirectURI:   req.RedirectURI,
		CodeChallenge: req.CodeChallenge,
		Resource:      req.Resource,
	}, codeTTL); err != nil {
		return "", err
	}

	if err := s.cache.Delete(ctx, requestKey(id)); err != nil {
		log.WithError(err).Warn("failed to delete an allowed authorization request")
	}

	return withQuery(req.RedirectURI, url.Values{"code": {code}, "state": {req.State}, "iss": {s.issuer}}), nil
}

func (s *Server) consentedTenants(ctx context.Context, userID string, ticked []string) ([]string, error) {
	distinct := len(slices.Compact(slices.Sorted(slices.Values(ticked))))
	if len(ticked) == 0 || len(ticked) > maxNamespaces || distinct != len(ticked) {
		return nil, ErrNamespaceNotAllowed
	}

	tenantIDs := make([]string, 0, len(ticked))
	for _, tenantID := range ticked {
		namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		if errors.Is(err, store.ErrNoDocuments) {
			return nil, ErrNamespaceNotAllowed
		}

		if err != nil {
			return nil, err
		}

		if _, ok := namespace.FindMember(userID); !ok || slices.Contains(tenantIDs, namespace.TenantID) {
			return nil, ErrNamespaceNotAllowed
		}

		tenantIDs = append(tenantIDs, namespace.TenantID)
	}

	return tenantIDs, nil
}

// Deny refuses the pending request id and returns the client's redirect URI carrying access_denied,
// the state and the issuer. Any signed-in person may refuse it, as [Server.Request] says. It returns
// ErrRequestNotFound for an unknown, lapsed or decided request, and the cache's error.
func (s *Server) Deny(ctx context.Context, id string) (string, error) {
	req, err := s.pending(ctx, id)
	if err != nil {
		return "", err
	}

	if err := s.claimDecision(ctx, id); err != nil {
		return "", err
	}

	if err := s.cache.Delete(ctx, requestKey(id)); err != nil {
		log.WithError(err).Warn("failed to delete a denied authorization request")
	}

	return errorRedirect(req.RedirectURI, "access_denied", req.State, s.issuer), nil
}

// TokenRequest is what a client sends to the token endpoint.
type TokenRequest struct {
	GrantType    string
	Code         string
	CodeVerifier string
	RedirectURI  string
	ClientID     string
	Resource     string
	RefreshToken string
}

// TokenResponse is what the token endpoint answers.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
	// Namespaces are the tenant IDs of the namespaces the person ticked, which a client names in
	// the X-Tenant-ID header of an API request.
	Namespaces []string `json:"namespaces"`
}

// Token redeems an authorization code or a refresh token for an access token and a refresh token. A
// code is checked against the client, redirect URI, resource and PKCE verifier before it counts as
// redeemed, so a redemption that fails those checks leaves the code to its client. Redeeming a code
// a second time after it issued tokens ends the grant the first redemption started. A redemption
// that hits an outage releases the code for a retry; when the release fails too, or the grant
// ended, the code answers ErrInvalidGrant from then on and the grant is left as it is. A refresh
// token works until its grant ends, 30 days after the person allowed the client, or until the
// person allows the client again, which ends the refresh tokens from before. expires_in never runs
// past the grant's end. A code or refresh token of a person who may no longer sign in, as the
// core's MaySignIn tells it, ends the grant, so its access tokens stop too. It returns
// ErrInvalidRequest for an unsupported grant type or a missing parameter, ErrInvalidGrant for a
// code or refresh token it does not honour, a code redeemed before, a grant that ended or a person
// who may no longer sign in, ErrInvalidTarget for a resource other than the client's, which leaves
// the code or refresh token unspent, the store's, the cache's, the signer's or the random source's
// error, the core's error when it could not tell whether the person may sign in, and an error when
// the grant's client names a resource this server no longer serves; the token endpoint answers the
// signer's, the random source's and the unserved resource's with 500 and the others with 503.
func (s *Server) Token(ctx context.Context, req *TokenRequest) (*TokenResponse, error) {
	switch req.GrantType {
	case grantAuthorizationCode:
		return s.redeemCode(ctx, req)
	case grantRefreshToken:
		return s.refresh(ctx, req)
	default:
		return nil, ErrInvalidRequest
	}
}

func (s *Server) redeemCode(ctx context.Context, req *TokenRequest) (*TokenResponse, error) {
	if req.Code == "" || req.CodeVerifier == "" {
		return nil, ErrInvalidRequest
	}

	issued := new(issuedCode)
	if err := s.cache.Get(ctx, codeKey(req.Code), issued); err != nil {
		return nil, err
	}

	if issued.GrantID == "" {
		return nil, ErrInvalidGrant
	}

	verifier := sha256.Sum256([]byte(req.CodeVerifier))
	challenge := base64.RawURLEncoding.EncodeToString(verifier[:])

	sameRequest := req.ClientID == issued.ClientID && req.RedirectURI == issued.RedirectURI
	if !sameRequest || subtle.ConstantTimeCompare([]byte(challenge), []byte(issued.CodeChallenge)) != 1 {
		return nil, ErrInvalidGrant
	}

	if req.Resource != issued.Resource {
		return nil, ErrInvalidTarget
	}

	claimed, err := s.cache.SetNX(ctx, codeClaimKey(req.Code), true, codeTTL)
	if err != nil {
		return nil, err
	}

	if !claimed {
		return nil, s.secondRedemption(ctx, req.Code, issued.GrantID)
	}

	tokens, err := s.issueForCode(ctx, issued.GrantID)
	if err == nil {
		err = s.cache.Set(context.WithoutCancel(ctx), codeRedeemedKey(req.Code), true, codeTTL)
	}

	if err != nil {
		if !errors.Is(err, ErrInvalidGrant) {
			s.releaseCode(ctx, req.Code)
		}

		return nil, err
	}

	return tokens, nil
}

func (s *Server) releaseCode(ctx context.Context, code string) {
	if err := s.cache.Delete(context.WithoutCancel(ctx), codeClaimKey(code)); err != nil {
		log.WithError(err).Warn("failed to release an authorization code whose redemption failed")
	}
}

func (s *Server) secondRedemption(ctx context.Context, code, grantID string) error {
	var redeemed bool
	if err := s.cache.Get(ctx, codeRedeemedKey(code), &redeemed); err != nil {
		return err
	}

	if !redeemed {
		return ErrInvalidGrant
	}

	return s.endGrantAsInvalid(ctx, grantID)
}

func (s *Server) issueForCode(ctx context.Context, grantID string) (*TokenResponse, error) {
	grant, err := s.liveGrant(ctx, grantID)
	if err != nil {
		return nil, err
	}

	refresh, err := randomToken()
	if err != nil {
		return nil, err
	}

	if err := s.store.OAuthRefreshTokenCreate(ctx, grant.ID, digest(refresh), s.clock.Now()); err != nil {
		if errors.Is(err, store.ErrNoDocuments) {
			return nil, ErrInvalidGrant
		}

		return nil, err
	}

	return s.tokens(grant, refresh)
}

func (s *Server) successorOf(token string) string {
	mac := hmac.New(sha256.New, s.core.DeriveKey(refreshPurpose))
	mac.Write([]byte(token))

	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) refresh(ctx context.Context, req *TokenRequest) (*TokenResponse, error) {
	if req.RefreshToken == "" {
		return nil, ErrInvalidRequest
	}

	token, err := s.store.OAuthRefreshTokenGet(ctx, digest(req.RefreshToken))
	if errors.Is(err, store.ErrNoDocuments) {
		return nil, ErrInvalidGrant
	}

	if err != nil {
		return nil, err
	}

	now := s.clock.Now()
	successor := s.successorOf(req.RefreshToken)

	if refreshSpent(token, successor, now) {
		return nil, s.endGrantAsInvalid(ctx, token.GrantID)
	}

	grant, err := s.liveGrant(ctx, token.GrantID)
	if err != nil {
		return nil, err
	}

	if grant.ClientID != req.ClientID {
		return nil, ErrInvalidGrant
	}

	if resource, known := s.resourceAt(grant.ClientResource); req.Resource != "" && (!known || req.Resource != s.uri(resource)) {
		return nil, ErrInvalidTarget
	}

	if token.RotatedAt == nil {
		if err := s.rotate(ctx, token.Digest, successor, now); err != nil {
			return nil, err
		}
	}

	return s.touchAndIssue(ctx, grant, successor)
}

func refreshSpent(token *models.OAuthRefreshToken, successor string, now time.Time) bool {
	if token.RotatedAt == nil {
		return false
	}

	return now.Sub(*token.RotatedAt) > refreshGrace || token.SuccessorDigest != digest(successor)
}

func (s *Server) rotate(ctx context.Context, tokenDigest, successor string, now time.Time) error {
	rotated, err := s.store.OAuthRefreshTokenRotate(ctx, tokenDigest, digest(successor), now)
	if err != nil || rotated {
		return err
	}

	token, err := s.store.OAuthRefreshTokenGet(ctx, tokenDigest)
	if errors.Is(err, store.ErrNoDocuments) {
		return ErrInvalidGrant
	}

	if err != nil {
		return err
	}

	if token.RotatedAt == nil || token.SuccessorDigest != digest(successor) {
		return ErrInvalidGrant
	}

	return nil
}

func (s *Server) touchAndIssue(ctx context.Context, grant *models.OAuthGrant, refresh string) (*TokenResponse, error) {
	err := s.store.OAuthGrantTouch(ctx, grant.ID, s.clock.Now())
	if errors.Is(err, store.ErrNoDocuments) {
		return nil, ErrInvalidGrant
	}

	if err != nil {
		return nil, err
	}

	return s.tokens(grant, refresh)
}

func (s *Server) revoke(ctx context.Context, grantID string) error {
	if err := s.forgetGrant(ctx, grantID); err != nil {
		return err
	}

	return s.store.OAuthGrantDelete(ctx, grantID)
}

func (s *Server) endGrantAsInvalid(ctx context.Context, grantID string) error {
	forgetErr := s.forgetGrant(ctx, grantID)

	if err := s.store.OAuthGrantDelete(ctx, grantID); err != nil && !errors.Is(err, store.ErrNoDocuments) {
		return err
	}

	if forgetErr != nil {
		if err := s.forgetGrant(ctx, grantID); err != nil {
			return err
		}
	}

	return ErrInvalidGrant
}

func (s *Server) liveGrant(ctx context.Context, id string) (*models.OAuthGrant, error) {
	grant, err := s.store.OAuthGrantGet(ctx, id)
	if errors.Is(err, store.ErrNoDocuments) {
		return nil, ErrInvalidGrant
	}

	if err != nil {
		return nil, err
	}

	if now := s.clock.Now(); !now.Before(grant.ExpiresAt) {
		if err := s.store.OAuthGrantDeleteIfEnded(ctx, id, now); err != nil {
			return nil, err
		}

		if err := s.forgetGrant(ctx, id); err != nil {
			return nil, err
		}

		return nil, ErrInvalidGrant
	}

	user, err := s.liveHolder(ctx, grant)
	if err == nil {
		err = s.maySignIn(ctx, user)
	}

	if errors.Is(err, errGrantRefused) {
		return nil, s.endGrantAsInvalid(ctx, id)
	}

	if err != nil {
		return nil, err
	}

	return grant, nil
}

func (s *Server) maySignIn(ctx context.Context, user *models.User) error {
	err := s.core.MaySignIn(ctx, user)
	if errors.Is(err, shservices.ErrAuthUnathorized) {
		return errGrantRefused
	}

	return err
}

func (s *Server) liveHolder(ctx context.Context, grant *models.OAuthGrant) (*models.User, error) {
	if !s.clock.Now().Before(grant.ExpiresAt) {
		return nil, errGrantRefused
	}

	user, err := s.store.UserResolve(ctx, store.UserIDResolver, grant.UserID)
	if errors.Is(err, store.ErrNoDocuments) {
		return nil, errGrantRefused
	}

	if err != nil {
		return nil, err
	}

	if user.TokenVersion != grant.TokenVersion {
		return nil, errGrantRefused
	}

	return user, nil
}

func (s *Server) tokens(grant *models.OAuthGrant, refresh string) (*TokenResponse, error) {
	resource, known := s.resourceAt(grant.ClientResource)
	if !known {
		return nil, fmt.Errorf("%w: the grant's client names no resource this server serves", errServerFault)
	}

	access, err := s.core.IssueOAuthAccessToken(authorizer.OAuthAccessClaims{GrantID: grant.ID, UserID: grant.UserID}, s.uri(resource))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errServerFault, err)
	}

	return &TokenResponse{
		AccessToken:  access,
		TokenType:    "Bearer",
		ExpiresIn:    int(min(jwttoken.OAuthAccessTokenTTL, grant.ExpiresAt.Sub(s.clock.Now())).Seconds()),
		RefreshToken: refresh,
		Scope:        resource.Scope,
		Namespaces:   append(make([]string, 0, len(grant.TenantIDs)), grant.TenantIDs...),
	}, nil
}

// Revoke ends the grant a refresh token belongs to, with its refresh tokens and the SSH identities
// it registered, per RFC 7009: an unknown token is not an error. It forgets the cached grant before
// it deletes the grant, so a revoke that fails leaves the token to name the grant again. It returns
// the cache's error when it could not forget the grant, and the store's error when it could not
// look the token up or end the grant.
func (s *Server) Revoke(ctx context.Context, token string) error {
	found, err := s.store.OAuthRefreshTokenGet(ctx, digest(token))
	if errors.Is(err, store.ErrNoDocuments) {
		return nil
	}

	if err != nil {
		return err
	}

	if err := s.revoke(ctx, found.GrantID); err != nil && !errors.Is(err, store.ErrNoDocuments) {
		return err
	}

	return nil
}

var errGrantRefused = errors.New("the grant does not let its person act")

func (s *Server) grantFor(ctx context.Context, grantID, userID string) (*models.OAuthGrant, *models.User, error) {
	grant, err := s.cachedGrant(ctx, grantID)
	if errors.Is(err, store.ErrNoDocuments) {
		return nil, nil, errGrantRefused
	}

	if err != nil {
		return nil, nil, err
	}

	if grant.UserID != userID {
		return nil, nil, errGrantRefused
	}

	user, err := s.liveHolder(ctx, grant)
	if err != nil {
		return nil, nil, err
	}

	return grant, user, nil
}

func (s *Server) memberOf(ctx context.Context, grant *models.OAuthGrant, userID string, resolver store.NamespaceResolver, value string) (*models.Namespace, authorizer.Role, error) {
	if resolver == store.NamespaceTenantIDResolver && !slices.Contains(grant.TenantIDs, value) {
		return nil, authorizer.RoleInvalid, errGrantRefused
	}

	ns, err := s.store.NamespaceResolve(ctx, resolver, value)
	if errors.Is(err, store.ErrNoDocuments) {
		return nil, authorizer.RoleInvalid, errGrantRefused
	}

	if err != nil {
		return nil, authorizer.RoleInvalid, err
	}

	member, ok := ns.FindMember(userID)
	if !ok || !slices.Contains(grant.TenantIDs, ns.TenantID) {
		return nil, authorizer.RoleInvalid, errGrantRefused
	}

	return ns, member.Role, nil
}

func (s *Server) grantNamespaces(ctx context.Context, grant *models.OAuthGrant, userID string) ([]authctx.GrantNamespace, error) {
	namespaces := make([]authctx.GrantNamespace, 0, len(grant.TenantIDs))
	for _, tenantID := range grant.TenantIDs {
		ns, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		if errors.Is(err, store.ErrNoDocuments) {
			continue
		}

		if err != nil {
			return nil, err
		}

		if member, ok := ns.FindMember(userID); ok {
			namespaces = append(namespaces, authctx.GrantNamespace{TenantID: ns.TenantID, Name: ns.Name, Role: member.Role})
		}
	}

	return namespaces, nil
}

// SpendReauthProof spends grantID's single-use proof of a fresh sign-in and reports whether there
// was one to spend. It returns the store's error when it could not tell, and true with the cache's
// error when it spent the proof but could not forget the cached grant.
func (s *Server) SpendReauthProof(ctx context.Context, grantID string) (bool, error) {
	spent, err := s.store.OAuthGrantSpendReauthProof(ctx, grantID)
	if err != nil || !spent {
		return spent, err
	}

	return true, s.forgetGrant(ctx, grantID)
}

// GrantLive reports whether grantID still lets userID act in the namespace tenantID: the grant
// exists, has not ended and belongs to userID, userID still exists with the token version the grant
// was allowed at, the grant ticks tenantID, and userID is still a member of it. It returns the
// store's error when it could not tell.
func (s *Server) GrantLive(ctx context.Context, grantID, userID, tenantID string) (bool, error) {
	grant, _, err := s.grantFor(ctx, grantID, userID)
	if err == nil {
		_, _, err = s.memberOf(ctx, grant, userID, store.NamespaceTenantIDResolver, tenantID)
	}

	if errors.Is(err, errGrantRefused) {
		return false, nil
	}

	return err == nil, err
}

func (s *Server) touch(ctx context.Context, grantID string) {
	first, err := s.cache.SetNX(ctx, touchKey(grantID), true, touchInterval)
	if err != nil {
		log.WithError(err).WithField("grant_id", grantID).Warn("failed to throttle recording an OAuth grant's use")

		return
	}

	if !first {
		return
	}

	if err := s.store.OAuthGrantTouch(ctx, grantID, s.clock.Now()); err != nil {
		log.WithError(err).WithField("grant_id", grantID).Warn("failed to record an OAuth grant's use")
	}
}
