package session

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Masterminds/semver/v3"
	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/banner"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

type credential struct {
	password string
	gateway  bool
}

var gatewayCredential = credential{password: "", gateway: true}

func (s *Session) mintSigner(ctx context.Context) (gossh.Signer, error) {
	key, err := s.service.MintDeviceSigner(ctx, models.UID(s.Device.UID))
	if err != nil {
		return nil, err
	}

	return gossh.NewSignerFromKey(key)
}

func (s *Session) authMethods(ctx context.Context, cred credential, granted func(context.Context) error) []gossh.AuthMethod {
	if !cred.gateway {
		return []gossh.AuthMethod{gossh.Password(cred.password)}
	}

	return []gossh.AuthMethod{
		gossh.PublicKeysCallback(sync.OnceValues(func() ([]gossh.Signer, error) {
			if err := granted(ctx); err != nil {
				return nil, err
			}

			signer, err := s.mintSigner(ctx)
			if err != nil {
				return nil, err
			}

			return []gossh.Signer{signer}, nil
		})),
	}
}

// Auth is one authentication attempt on a session. The grant a session registers and
// joins the device with comes only from an Auth's Evaluate, or from approving an Auth
// that Evaluate parked, so a session never uses a login to the device on an attempt
// nobody evaluated. The package's own constructors are its only implementations.
//
// The two checks are split by what the client has proven. The SSH protocol lets
// a client ask whether a key would be acceptable without signing anything, and
// x/crypto runs the publickey callback for that query, so it decides by reading
// alone. Its one side effect is the login to the device that accepting a known key
// starts, which generates no key and gives the client nothing before a grant.
type Auth interface {
	// Offer decides whether the credential is acceptable at all. It may run before
	// the client has proven it holds the key, even for a key it does not hold, so
	// it must decide by reading alone. Every read uses ctx, the client connection's context.
	// Only the public key auth reads anything; the others accept. Accepting a key the
	// gateway knows also starts logging in to the device under ctx, which gives the client
	// nothing: the session takes that login only with a grant from Evaluate, and the
	// gateway mints the key an agent may ask for only after it.
	//
	// Unless the instance allows agents below 0.6.0, the public key auth returns
	// ErrInvalidVersion for an agent version it cannot parse and
	// ErrUnsuportedPublicKeyAuth for one below 0.6.0. An agent reporting "latest"
	// skips this check. The key lookup returns ErrForbidden for an empty tenant,
	// ErrNamespaceNotFound when the namespace does not resolve, a disconnect
	// during that lookup included, ErrPublicKeyNotFound for a fingerprint with no
	// match, or the store's error. Once the client has disconnected, the lookup's
	// error wraps ctx's error. It returns ErrEvaluatePublicKey for a key the
	// username or the filter refuses or whose evaluation fails, a disconnect
	// during evaluation included.
	Offer(context.Context, *Session) error

	// Evaluate runs once the credential is proven, and is where anything with a
	// cost or a side effect belongs. On success it returns the grant the attempt
	// earned: the principal the session is recorded as, how the gateway logs in to
	// the device, and the single-use identity to redeem, if any.
	//
	// For an enrolled key the identity auth also records the key as used, so the
	// last-used time moves whether the Access Policy grants or refuses the login. The
	// stamp is written while the rest of the login goes on, and [Session.Auth] and
	// [Session.Resume] return only once it is. One that fails is logged and never
	// refuses the login.
	//
	// Returning ErrApprovalRequired parks the login: the credential is good but
	// a person has to decide, and the gateway asks them over a second
	// authentication method. Evaluate never waits for that decision itself. A
	// session already registered cannot park, and gets ErrInvalidSessionState
	// instead, and one with an approval of that kind already open gets
	// ErrChallengeAlreadyIssued. The identity auths return ErrAccessDenied when no
	// Access Policy grants the principal, and the error from opening the approval.
	// The password auth returns ErrPasswordTooLong for a password over the length
	// it forwards to a device.
	Evaluate(*Session) (grant, error)
}

type parked interface {
	Auth
	presented() presentedKey
	approved(session *Session, approval Approval) (grant, error)
}

type publicKeyAuth struct {
	pk gliderssh.PublicKey
}

// AuthPublicKey authenticates the client to the server by the key pk it presented. The device
// is then reached with an ephemeral key minted by the server, not with pk itself.
func AuthPublicKey(pk gliderssh.PublicKey) Auth {
	return &publicKeyAuth{pk: pk}
}

func (*publicKeyAuth) Evaluate(session *Session) (grant, error) {
	return session.legacyGrant(gatewayCredential), nil
}

func (p *publicKeyAuth) Offer(ctx context.Context, session *Session) error {
	if !sshconf.AllowPublickeyAccessBelow060 {
		version := session.Device.Info.Version
		if version != "latest" {
			semverVersion, err := semver.NewVersion(version)
			if err != nil {
				return ErrInvalidVersion
			}

			if semverVersion.LessThan(semver.MustParse("0.6.0")) {
				return ErrUnsuportedPublicKeyAuth
			}
		}
	}

	fingerprint := gossh.FingerprintLegacyMD5(p.pk)

	key, err := session.service.GetPublicKey(ctx, fingerprint, session.Device.TenantID)
	if err != nil {
		return err
	}

	usernameOK, err := session.service.EvaluateKeyUsername(ctx, key, session.Data.Target.Username)
	if err != nil {
		return ErrEvaluatePublicKey
	}

	filterOK, err := session.service.EvaluateKeyFilter(ctx, key, models.UID(session.Device.UID))
	if err != nil {
		return ErrEvaluatePublicKey
	}

	if !usernameOK || !filterOK {
		return ErrEvaluatePublicKey
	}

	session.loginEarly(ctx)

	return nil
}

type passwordAuth struct {
	pwd string
}

const maxPasswordLength = 1024

// AuthPassword authenticates to the device with pwd, which is forwarded as the client typed
// it because only the device can check it against its own accounts. The one exception is a
// password of more than maxPasswordLength bytes: it is refused with ErrPasswordTooLong and
// the device never sees it.
func AuthPassword(pwd string) Auth {
	return &passwordAuth{pwd: pwd}
}

func (p *passwordAuth) Evaluate(session *Session) (grant, error) {
	if len(p.pwd) > maxPasswordLength {
		return grant{}, ErrPasswordTooLong
	}

	return session.legacyGrant(credential{password: p.pwd, gateway: false}), nil
}

func (*passwordAuth) Offer(context.Context, *Session) error {
	return nil
}

func (s *Session) approvalDecision(ctx context.Context) (*models.SSHApprovalStatus, error) {
	status, err := s.service.GetSSHApprovalStatus(ctx, &requests.SSHApprovalStatus{Code: s.ApprovalCode})
	if err != nil {
		if errors.Is(err, services.ErrSSHApprovalCodeNotFound) {
			return nil, ErrApprovalExpired
		}

		return nil, err
	}

	switch status.State {
	case models.SSHApprovalConfirmed:
		return status, nil
	case models.SSHApprovalRejected:
		return nil, ErrApprovalRejected
	default:
		return nil, ErrApprovalPending
	}
}

func (s *Session) authorize(ctx context.Context, principal models.Principal) (*models.Decision, error) {
	dec, err := s.service.Authorize(ctx, s.Namespace.TenantID, principal, s.Device.UID, s.Target.Username, s.IPAddress)
	if err == nil && dec != nil && dec.Allowed {
		return dec, nil
	}

	logger := log.WithFields(s.LogFields()).WithFields(log.Fields{
		"tenant":         s.Namespace.TenantID,
		"subject":        principal.ID,
		"principal_kind": principal.Kind,
	})

	switch {
	case err != nil:
		logger.WithError(err).Error("failed to evaluate the access policies")
	case dec == nil:
		logger.Error("access policy evaluation returned no decision")
	default:
		fields := log.Fields{"reason": dec.Reason, "detail": dec.Message()}
		if dec.PolicyName != "" {
			fields["policy_name"] = dec.PolicyName
		}

		logger.WithFields(fields).Warn("ssh access denied by the access policies")
	}

	return nil, ErrAccessDenied
}

type approvalAuth struct {
	ctx gliderssh.Context
	key presentedKey
}

func (*approvalAuth) Offer(context.Context, *Session) error {
	return nil
}

func (a *approvalAuth) Evaluate(session *Session) (grant, error) {
	if err := session.beginChallenge(a.ctx, a, models.SSHApprovalIdentity, nil); err != nil {
		return grant{}, err
	}

	return grant{}, ErrApprovalRequired
}

func (a *approvalAuth) presented() presentedKey {
	return a.key
}

func (a *approvalAuth) approved(session *Session, approval Approval) (grant, error) {
	principal := models.Principal{Kind: models.PrincipalUser, ID: approval.Approver}

	dec, err := session.authorize(a.ctx, principal)
	if err != nil {
		return grant{}, err
	}

	if err := session.service.RedeemSSHApproval(a.ctx, &requests.SSHApprovalRedeem{
		Code:             session.ApprovalCode,
		ConfirmationCode: approval.ConfirmationCode,
	}); err != nil {
		switch {
		case errors.Is(err, services.ErrSSHApprovalCodeNotFound):
			return grant{}, ErrApprovalExpired
		case errors.Is(err, services.ErrRoleForbidden), errors.Is(err, services.ErrNamespaceMemberNotFound):
			return grant{}, ErrAccessDenied
		case errors.Is(err, services.ErrSSHIdentityLimitReached):
			return grant{}, ErrSSHIdentityLimit
		default:
			return grant{}, err
		}
	}

	if !dec.RequireReauth {
		return grant{principal: principal, login: gatewayCredential, redeems: ""}, nil
	}

	identity, found, err := session.service.ResolveSSHIdentity(a.ctx, session.Namespace.TenantID, a.key.fingerprint)
	if err != nil {
		return grant{}, err
	}

	if !found || !identity.Active(session.clock.Now()) {
		return grant{}, ErrAccessDenied
	}

	return (&identityAuth{ctx: a.ctx, key: a.key, identity: identity}).Evaluate(session)
}

type identityAuth struct {
	ctx      gliderssh.Context
	key      presentedKey
	identity *models.SSHIdentity
}

func (*identityAuth) Offer(ctx context.Context, session *Session) error {
	session.loginEarly(ctx)

	return nil
}

func (a *identityAuth) Evaluate(session *Session) (grant, error) {
	ctx := context.WithoutCancel(a.ctx)

	session.stamping.Go(func() {
		if err := session.service.TouchSSHIdentity(ctx, session.Namespace.TenantID, a.key.fingerprint); err != nil {
			log.WithFields(session.LogFields()).WithError(err).WithField("fingerprint", a.key.fingerprint).
				Warn("failed to stamp ssh identity last-used; connection proceeds")
		}
	})

	g := identityGrant(a.identity, a.key)

	dec, err := session.authorize(a.ctx, g.principal)
	if err != nil {
		if session.Web {
			sendBanner(a.ctx, banner.Message(banner.KindAccessDenied))
		}

		return grant{}, err
	}

	if !dec.RequireReauth || !needsReauth(session.clock.Now(), a.identity.LastReauthAt, dec.ReauthPeriod) {
		return g, nil
	}

	if err := session.beginChallenge(a.ctx, a, models.SSHApprovalReauth, dec.ReauthPeriod); err != nil {
		return grant{}, err
	}

	return grant{}, ErrApprovalRequired
}

func (a *identityAuth) presented() presentedKey {
	return a.key
}

func (a *identityAuth) approved(session *Session, approval Approval) (grant, error) {
	identity, found, err := session.service.ResolveSSHIdentity(a.ctx, session.Namespace.TenantID, a.key.fingerprint)
	if err != nil {
		return grant{}, err
	}

	if !found || identity.ID != a.identity.ID || !identity.Active(session.clock.Now()) {
		return grant{}, ErrAccessDenied
	}

	g := identityGrant(identity, a.key)

	if _, err := session.authorize(a.ctx, g.principal); err != nil {
		return grant{}, err
	}

	if err := session.service.RedeemSSHReauth(a.ctx, &requests.SSHApprovalRedeem{
		Code:             session.ApprovalCode,
		ConfirmationCode: approval.ConfirmationCode,
	}); err != nil {
		switch {
		case errors.Is(err, services.ErrSSHApprovalCodeNotFound):
			return grant{}, ErrApprovalExpired
		case errors.Is(err, services.ErrSSHIdentityNotFound):
			return grant{}, ErrAccessDenied
		default:
			return grant{}, err
		}
	}

	return g, nil
}

func needsReauth(now time.Time, lastReauthAt *time.Time, period *int) bool {
	if period == nil || *period == 0 {
		return true
	}

	if lastReauthAt == nil {
		return true
	}

	return now.Sub(*lastReauthAt) >= time.Duration(*period)*time.Second
}

type execAuth struct {
	ctx gliderssh.Context
}

func (*execAuth) Offer(ctx context.Context, session *Session) error {
	session.loginEarly(ctx)

	return nil
}

func (a *execAuth) Evaluate(session *Session) (grant, error) {
	principal := session.Exec.Principal

	dec, err := session.authorize(a.ctx, principal)
	if err != nil {
		sendBanner(a.ctx, banner.Message(banner.KindAccessDenied))

		return grant{}, err
	}

	fresh, err := satisfiesReauth(a.ctx, session.Exec, *dec, session.clock.Now())
	if err != nil {
		log.WithError(err).WithFields(session.LogFields()).Error("failed to read an exec session's proof of a fresh sign-in")
		sendBanner(a.ctx, banner.Message(banner.KindConnectionFailed))

		return grant{}, err
	}

	if !fresh {
		log.WithFields(session.LogFields()).WithField("subject", principal.ID).
			Info("exec session refused until the person signs in again")
		sendBanner(a.ctx, banner.Message(banner.KindReauthRequired))

		return grant{}, ErrReauthRequired
	}

	return grant{principal: principal, login: gatewayCredential, redeems: ""}, nil
}

func satisfiesReauth(ctx context.Context, e *webhandoff.Exec, dec models.Decision, now time.Time) (bool, error) {
	switch dec.Reauth() {
	case models.ReauthNone:
		return true, nil
	case models.ReauthWithinPeriod:
		return dec.SignedInRecently(now, e.SignedInAt), nil
	case models.ReauthEveryLogin:
		if e.SpendReauthProof == nil {
			return false, nil
		}

		return e.SpendReauthProof(ctx)
	}

	return false, nil
}

func (s *Session) execIntent() string {
	if s.Exec == nil {
		return ""
	}

	return s.Exec.Intent
}

func (s *Session) execClientName() string {
	if s.Exec == nil {
		return ""
	}

	return s.Exec.ClientName
}

type preAuthConnCtxKey struct{}

// StorePreAuthConn stashes the x/crypto pre-auth connection so a banner can be
// sent mid-handshake, after the presented key is known. The gateway calls it
// from PreAuthConnCallback.
func StorePreAuthConn(ctx gliderssh.Context, conn gossh.ServerPreAuthConn) {
	ctx.SetValue(preAuthConnCtxKey{}, conn)
}

func sendBanner(ctx gliderssh.Context, msg string) {
	if conn, ok := ctx.Value(preAuthConnCtxKey{}).(gossh.ServerPreAuthConn); ok && conn != nil {
		_ = conn.SendAuthBanner(msg)
	}
}

// ResolveKeyAuth resolves the presented key to a ShellHub identity (identity
// mode) and returns the auth to run: a hit yields the identity auth (authorize +
// mint, no browser); a miss yields the approval auth, which arranges the browser
// approval once the client has proven it holds the key. A session the exec
// bridge opened skips the lookup and yields the exec auth whatever the key: the
// bridge mints that key per session and enrolls it nowhere, and the session is
// judged by the person the bridge handed off.
//
// It is a lookup and nothing more. It runs for a key the client has only
// offered, so it writes nothing to the session: what it resolved lives in the
// returned auth. It returns ErrAccessDenied for an identity that is consumed or
// expired, and for an unknown key on a web session, and the lookup's error.
func (s *Session) ResolveKeyAuth(ctx gliderssh.Context, publicKey gliderssh.PublicKey) (Auth, error) {
	if s.Bridge == webhandoff.KindExec {
		return &execAuth{ctx: ctx}, nil
	}

	key := presentKey(publicKey)

	identity, found, err := s.service.ResolveSSHIdentity(ctx, s.Namespace.TenantID, key.fingerprint)
	if err != nil {
		return nil, err
	}

	if found {
		if !identity.Active(s.clock.Now()) {
			return nil, ErrAccessDenied
		}

		return &identityAuth{ctx: ctx, key: key, identity: identity}, nil
	}

	if s.Web {
		return nil, ErrAccessDenied
	}

	return &approvalAuth{ctx: ctx, key: key}, nil
}

var (
	// ErrApprovalRejected is returned when the user rejects the login in the console.
	ErrApprovalRejected = errors.New("ssh login denied")
	// ErrAccessDenied is returned when no Access Policy grants the approved
	// identity access to the target device as the requested login.
	ErrAccessDenied = errors.New("ssh access denied by policy")
	// ErrApprovalRequired is returned by Evaluate when the credential is good
	// but a person still has to decide. It is not a failure: the caller parks
	// the login and asks the client over a second authentication method. Resume
	// hands it back as well, when the key it has just bound falls under a policy
	// that wants a re-authentication the approval did not provide.
	ErrApprovalRequired = errors.New("ssh login needs approval")
	// ErrApprovalPending is returned when the client answered its challenge but
	// nobody has decided yet.
	ErrApprovalPending = errors.New("ssh login not approved yet")
	// ErrApprovalExpired is returned when the approval is no longer on record,
	// which is what a client that sat at the prompt past the approval's TTL
	// gets. Reconnecting mints a new one.
	ErrApprovalExpired = errors.New("ssh login approval expired")
	// ErrSSHIdentityLimit is returned when binding the approved key would give
	// the approver more SSH identities than the namespace allows. Connecting
	// again fails the same way until they remove one.
	ErrSSHIdentityLimit = errors.New("ssh identity limit reached")
	// ErrConfirmationMismatch is returned when the answer typed at the terminal
	// is not the confirmation code the console showed the approver.
	ErrConfirmationMismatch = errors.New("ssh login confirmation code does not match")
	// ErrInvalidSessionState is returned when a connection asks to authenticate
	// from a state the session cannot serve, which is a client reusing a context
	// the gateway has already taken past that point.
	ErrInvalidSessionState = errors.New("invalid session state")
	// ErrPromptDismissed is returned when the challenge came back with no answer
	// at all, which is a dismissed dialog or a client with nobody to ask. Unlike
	// a wrong code it is not worth asking again for.
	ErrPromptDismissed = errors.New("ssh login prompt dismissed")
	// ErrChallengeAlreadyIssued is returned when a connection asks a second time
	// about the same thing, which is how a client holding several unenrolled keys
	// is kept to a single enrollment prompt. A different kind still gets asked: a
	// key that is enrolled and needs a re-auth is another question about another
	// key, and refusing it would strand a client whose earlier prompt was
	// dismissed.
	ErrChallengeAlreadyIssued = errors.New("ssh login already prompted for approval")
	// ErrPasswordTooLong is returned when the password the client sent has more
	// than maxPasswordLength bytes. It is refused without being forwarded to the
	// device.
	ErrPasswordTooLong = errors.New("ssh password too long")
	// ErrReauthRequired is returned when the policy allowing an exec session asks
	// for a fresher sign-in than the person behind it holds.
	ErrReauthRequired = errors.New("ssh login needs a fresh sign-in")
)
