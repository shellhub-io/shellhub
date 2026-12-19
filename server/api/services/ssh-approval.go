package services

import (
	"context"
	"errors"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/pairingcode"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
	"golang.org/x/crypto/ssh"
)

// SSHApprovalTTL is how long an approval the SSH gateway opens can be confirmed
// for. A caller holding a login open while someone decides must outlast it, or it
// cuts off a person the console would still accept. An API key's approval lasts
// [APIKeySSHApprovalTTL] instead.
const SSHApprovalTTL = 90 * time.Second

// APIKeySSHApprovalTTL is how long an API key's request to enroll an SSH key waits for a member to
// allow it before it expires.
const APIKeySSHApprovalTTL = 10 * time.Minute

// SSHApprovalService mediates what needs a person to approve it in the console: a login the
// gateway parks behind a prompt, which the person releases with a code they type back, and an API
// key's request to enroll an SSH key on itself, which binds when a member allows it.
type SSHApprovalService interface {
	// CreateSSHApproval stores a pending approval and returns a short-lived code
	// the SSH gateway shows on its approval prompt. The code itself is the
	// secret; it expires with a short TTL. It returns ErrSSHIdentityInvalid when
	// the key's authorized-key form is longer than 16384 bytes before its trailing
	// newline, and the store's error otherwise.
	CreateSSHApproval(ctx context.Context, req *requests.SSHApprovalCreate) (*models.SSHApprovalCreated, error)

	// GetSSHApprovalStatus reports the decision to the gateway waiting on it. An
	// unknown or expired code returns not found, and so does a confirmation
	// whose approver has had their tokens revoked since making it. It returns
	// ErrUserNotFound when the approver's account cannot be read to tell.
	GetSSHApprovalStatus(ctx context.Context, req *requests.SSHApprovalStatus) (*models.SSHApprovalStatus, error)

	// GetSSHApproval returns the request details the console renders, for a member of the
	// approval's namespace; on an API key approval it also names the API key that asked. It
	// returns ErrSSHApprovalCodeNotFound for an unknown or expired code, for a caller outside
	// that namespace, and for an API key approval whose API key is gone. Any failure reading the
	// approval or its namespace, a ctx cancelled or past its deadline included, also answers
	// ErrSSHApprovalCodeNotFound; a failure reading that API key is returned as it is.
	GetSSHApproval(ctx context.Context, userID, code string) (*models.SSHApprovalRequest, error)

	// RequestAPIKeySSHIdentity opens an approval for the calling API key to enroll an SSH key on
	// itself and answers APIKeySSHIdentityOpened with its code, which the console's approval page
	// takes. The key binds to that API key, and only once a member allows it. A key the API key
	// already holds opens nothing: it answers APIKeySSHIdentityEnrolled while the key is live and
	// APIKeySSHIdentityLapsed once it has expired or been used up.
	//
	// It returns ErrSSHIdentityInvalid when the data is not an OpenSSH public key; ErrForbidden
	// when the request names no namespace; ErrAPIKeyNotFound when the calling key is gone;
	// ErrNamespaceNotFound when its namespace cannot be read; ErrNamespaceLegacy in a legacy
	// namespace, where no SSH key of an API key is ever used;
	// ErrSSHIdentityDuplicated when another principal holds the key in the namespace; and the
	// store's error otherwise. A ctx cancelled or past its deadline fails the step it reaches with
	// that step's error, and no approval is stored unless the insert completed.
	RequestAPIKeySSHIdentity(ctx context.Context, req *requests.APIKeySSHIdentityRequest) (*models.APIKeySSHIdentityRequested, error)

	// ConfirmSSHApproval confirms a pending approval and binds the approving user
	// to it. The user must be a member of the target's namespace with the session
	// approve permission. On an identity approval it binds no key: the key becomes
	// an identity only when RedeemSSHApproval receives the code. On an API key
	// approval the key binds to the API key that asked, at once and expiring with
	// it, and the user must also be able to manage SSH identities.
	//
	// The approval keeps req.TokenVersion, and GetSSHApprovalStatus and
	// RedeemSSHApproval void it once the approver's tokens are revoked. A nil
	// TokenVersion records none, and that confirmation is never voided.
	//
	// It returns the confirmation code to show the approver, which they carry to
	// the terminal the login is waiting at, and an empty code on an API key
	// approval, where no login waits. It returns ErrSSHApprovalCodeNotFound
	// for a malformed, unknown, expired or already decided code;
	// ErrNamespaceNotFound when the target namespace is gone;
	// ErrNamespaceMemberNotFound for a user outside it; ErrRoleForbidden for a
	// role that cannot approve logins or add SSH keys, or manage SSH identities on
	// an API key approval; ErrAPIKeyNotFound when the API key that asked is gone or has expired;
	// ErrForbidden for a reauth approval, which only the step-up route releases;
	// ErrSSHIdentityDuplicated when the key is already another account's identity
	// in the namespace, or on an API key approval when anyone else holds it or the
	// API key's own copy expired or was used up; an API key approval for a live
	// key the API key already holds binds nothing and succeeds;
	// ErrSSHIdentityLimitReached when the key is
	// not yet the user's, or is theirs but expired or used up, and they already
	// hold 100 live identities, or on an API key approval when the API key does;
	// and the store's error otherwise. On an
	// identity approval the limit is read without a lock, so RedeemSSHApproval
	// checks it again; on an API key approval it is read under the lock that binds
	// the key. A ctx cancelled or past its deadline while reading the approval
	// answers ErrSSHApprovalCodeNotFound, and while reading its namespace
	// ErrNamespaceNotFound; at any later step it fails with that step's error. On an
	// API key approval the claim and the bind share one transaction, so a
	// cancellation leaves the approval pending and the key unbound.
	ConfirmSSHApproval(ctx context.Context, userID string, req *requests.SSHApprovalConfirm) (string, error)

	// RedeemSSHApproval binds the key of a confirmed identity approval to the
	// account that confirmed it, once the gateway has the confirmation code typed
	// on the connection that asked. It consumes the approval, so a code binds
	// once. The gateway calls it only for a login the access policy grants the
	// approver.
	//
	// It returns ErrSSHApprovalCodeNotFound when no confirmed, unexpired
	// identity approval matches the code and confirmation code, or when the
	// approver's tokens were revoked after they confirmed it; ErrUserNotFound
	// when the approver's account cannot be read to tell;
	// ErrNamespaceNotFound when the namespace is gone; ErrNamespaceMemberNotFound
	// when the approver has left it and ErrRoleForbidden when their role can no
	// longer add SSH keys, since the approver's authority is read again here;
	// ErrSSHIdentityDuplicated when another account bound the key after the
	// approval was confirmed; ErrSSHIdentityLimitReached when binding a new key,
	// or re-enrolling the approver's own expired or used-up one, would give the
	// approver more than 100 live identities; and the store's
	// error otherwise. On any error the approval stays unconsumed and nothing is
	// bound.
	RedeemSSHApproval(ctx context.Context, req *requests.SSHApprovalRedeem) error

	// RedeemSSHReauth refreshes the re-auth window of the key a confirmed reauth
	// approval was raised for. The gateway calls it once the confirmation code
	// was typed on the connection that asked; the step-up that released the login
	// refreshes nothing by itself, so a client that cannot produce the code finds
	// the key as stale as before. It consumes the approval, so a code refreshes
	// the window once.
	//
	// It returns ErrSSHApprovalCodeNotFound when no confirmed, unexpired reauth
	// approval matches the code and confirmation code, or when the approver's
	// tokens were revoked after they stepped up; ErrUserNotFound when the
	// approver's account cannot be read; ErrSSHIdentityNotFound when the key is
	// no longer an identity of the person who stepped up; and the store's error
	// otherwise. On any error the approval stays unconsumed and
	// nothing is refreshed.
	RedeemSSHReauth(ctx context.Context, req *requests.SSHApprovalRedeem) error

	// RejectSSHApproval requires the same permissions as [SSHApprovalService.ConfirmSSHApproval].
	RejectSSHApproval(ctx context.Context, userID string, req *requests.SSHApprovalReject) error
}

func (s *service) CreateSSHApproval(ctx context.Context, req *requests.SSHApprovalCreate) (*models.SSHApprovalCreated, error) {
	if sshIdentityDataTooLong(req.Data) {
		return nil, NewErrSSHIdentityInvalid("", nil)
	}

	code := pairingcode.New(pairingcode.DeviceCodeLength)

	now := s.clock.Now()
	if err := s.store.SSHApprovalCreate(ctx, &models.SSHApproval{
		Code:         code,
		TenantID:     req.TenantID,
		Kind:         req.Kind,
		SessionUID:   req.SessionUID,
		SSHID:        req.SSHID,
		DeviceUID:    req.DeviceUID,
		DeviceName:   req.DeviceName,
		Username:     req.Username,
		IPAddress:    req.IPAddress,
		Fingerprint:  req.Fingerprint,
		Data:         req.Data,
		ReauthPeriod: req.ReauthPeriod,
		State:        models.SSHApprovalPending,
		RequestedAt:  now,
		ExpiresAt:    now.Add(SSHApprovalTTL),
	}); err != nil {
		return nil, err
	}

	return &models.SSHApprovalCreated{
		Code:      code,
		ExpiresIn: int(SSHApprovalTTL.Seconds()),
	}, nil
}

func (s *service) GetSSHApprovalStatus(ctx context.Context, req *requests.SSHApprovalStatus) (*models.SSHApprovalStatus, error) {
	code := pairingcode.Normalize(req.Code)

	approval, err := s.store.SSHApprovalGet(ctx, code, s.clock.Now())
	if err != nil {
		return nil, NewErrSSHApprovalCodeNotFound(code, err)
	}

	if err := s.requireApproverTokenVersion(ctx, approval); err != nil {
		return nil, err
	}

	return &models.SSHApprovalStatus{
		State:            approval.State,
		UserID:           approval.DecidedBy,
		ConfirmationCode: approval.ConfirmationCode,
	}, nil
}

func (s *service) GetSSHApproval(ctx context.Context, userID, code string) (*models.SSHApprovalRequest, error) {
	code = pairingcode.Normalize(code)

	now := s.clock.Now()

	approval, err := s.store.SSHApprovalGet(ctx, code, now)
	if err != nil {
		return nil, NewErrSSHApprovalCodeNotFound(code, err)
	}

	namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, approval.TenantID)
	if err != nil {
		return nil, NewErrSSHApprovalCodeNotFound(code, err)
	}

	if _, ok := namespace.FindMember(userID); !ok {
		return nil, NewErrSSHApprovalCodeNotFound(code, nil)
	}

	var apiKeyName string
	if approval.Kind == models.SSHApprovalAPIKey {
		apiKey, err := s.resolveAPIKeyByID(ctx, approval.TenantID, approval.APIKeyID)
		switch {
		case errors.Is(err, ErrAPIKeyNotFound):
			return nil, NewErrSSHApprovalCodeNotFound(code, err)
		case err != nil:
			return nil, err
		}

		apiKeyName = apiKey.Name
	}

	return &models.SSHApprovalRequest{
		APIKeyName:   apiKeyName,
		SSHID:        approval.SSHID,
		DeviceName:   approval.DeviceName,
		Username:     approval.Username,
		IPAddress:    approval.IPAddress,
		RequestedAt:  approval.RequestedAt,
		State:        approval.State,
		Code:         code,
		Fingerprint:  approval.Fingerprint,
		Kind:         approval.Kind,
		ReauthPeriod: approval.ReauthPeriod,
		ExpiresIn:    int(approval.ExpiresAt.Sub(now).Seconds()),
		Namespace:    namespace.Name,
	}, nil
}

func (s *service) ConfirmSSHApproval(ctx context.Context, userID string, req *requests.SSHApprovalConfirm) (string, error) {
	return s.decideSSHApproval(ctx, req.Code, models.SSHApprovalDecision{
		State:               models.SSHApprovalConfirmed,
		DecidedBy:           userID,
		DecidedTokenVersion: req.TokenVersion,
		IdentityExpiresIn:   req.ExpiresIn,
	})
}

func (s *service) RequestAPIKeySSHIdentity(ctx context.Context, req *requests.APIKeySSHIdentityRequest) (*models.APIKeySSHIdentityRequested, error) {
	pubKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(req.Data)) //nolint:dogsled // only the public key is enrolled; comment, options and rest are unused
	if err != nil {
		return nil, NewErrSSHIdentityInvalid(req.Data, err)
	}

	apiKey, err := s.resolveAPIKeyByID(ctx, req.TenantID, req.APIKeyID)
	if err != nil {
		return nil, err
	}

	namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID)
	if err != nil {
		return nil, NewErrNamespaceNotFound(req.TenantID, err)
	}

	if namespace.Settings.IsLegacy() {
		return nil, NewErrNamespaceLegacy(req.TenantID)
	}

	fingerprint := ssh.FingerprintSHA256(pubKey)

	existing, err := s.resolveEnrolledSSHIdentity(ctx, req.TenantID, fingerprint)
	if err != nil {
		return nil, err
	}

	outcome, foreign := heldKeyOutcome(existing, apiKey.ID, s.clock.Now())
	if foreign {
		return nil, NewErrSSHIdentityDuplicated(fingerprint, nil)
	}

	if outcome != "" {
		return &models.APIKeySSHIdentityRequested{Outcome: outcome}, nil
	}

	code := pairingcode.New(pairingcode.DeviceCodeLength)
	now := s.clock.Now()

	if err := s.store.SSHApprovalCreate(ctx, &models.SSHApproval{
		Code:        code,
		TenantID:    req.TenantID,
		Kind:        models.SSHApprovalAPIKey,
		APIKeyID:    apiKey.ID,
		IPAddress:   req.IPAddress,
		Fingerprint: fingerprint,
		Data:        ssh.MarshalAuthorizedKey(pubKey),
		State:       models.SSHApprovalPending,
		RequestedAt: now,
		ExpiresAt:   now.Add(APIKeySSHApprovalTTL),
	}); err != nil {
		return nil, err
	}

	return &models.APIKeySSHIdentityRequested{
		Outcome:   models.APIKeySSHIdentityOpened,
		Code:      code,
		ExpiresIn: int(APIKeySSHApprovalTTL.Seconds()),
	}, nil
}

func (s *service) RejectSSHApproval(ctx context.Context, userID string, req *requests.SSHApprovalReject) error {
	_, err := s.decideSSHApproval(ctx, req.Code, models.SSHApprovalDecision{
		State:               models.SSHApprovalRejected,
		DecidedBy:           userID,
		DecidedTokenVersion: nil,
		ConfirmationCode:    "",
		IdentityExpiresIn:   nil,
	})

	return err
}

func (s *service) RedeemSSHApproval(ctx context.Context, req *requests.SSHApprovalRedeem) error {
	code := pairingcode.Normalize(req.Code)
	confirmationCode := pairingcode.Normalize(req.ConfirmationCode)

	err := s.redeemSSHApproval(ctx, code, confirmationCode)
	if errors.Is(err, ErrSSHIdentityDuplicated) {
		err = s.redeemSSHApproval(ctx, code, confirmationCode)
	}

	return err
}

func (s *service) redeemApprovalOfKind(ctx context.Context, code, confirmationCode string, kind models.SSHApprovalKind) (*models.SSHApproval, error) {
	approval, err := s.store.SSHApprovalRedeem(ctx, code, confirmationCode, s.clock.Now())
	if errors.Is(err, store.ErrNoDocuments) {
		return nil, NewErrSSHApprovalCodeNotFound(code, err)
	}

	if err != nil {
		return nil, err
	}

	if approval.Kind != kind {
		return nil, NewErrSSHApprovalCodeNotFound(code, nil)
	}

	return approval, nil
}

func (s *service) redeemSSHApproval(ctx context.Context, code, confirmationCode string) error {
	return s.store.WithTransaction(ctx, func(ctx context.Context) error {
		approval, err := s.redeemApprovalOfKind(ctx, code, confirmationCode, models.SSHApprovalIdentity)
		if err != nil {
			return err
		}

		if err := s.requireSSHApprovalBinder(ctx, approval); err != nil {
			return err
		}

		return s.bindSSHApprovalKey(ctx, approval)
	})
}

func (s *service) RedeemSSHReauth(ctx context.Context, req *requests.SSHApprovalRedeem) error {
	code := pairingcode.Normalize(req.Code)
	confirmationCode := pairingcode.Normalize(req.ConfirmationCode)

	return s.store.WithTransaction(ctx, func(ctx context.Context) error {
		approval, err := s.redeemApprovalOfKind(ctx, code, confirmationCode, models.SSHApprovalReauth)
		if err != nil {
			return err
		}

		if err := s.requireApproverTokenVersion(ctx, approval); err != nil {
			return err
		}

		identity, err := requireOwnSSHIdentity(ctx, s.store, approval.TenantID, approval.DecidedBy, approval.Fingerprint)
		if err != nil {
			return err
		}

		tokenVersion, err := s.reauthTokenVersion(ctx, approval)
		if err != nil {
			return err
		}

		if err := s.store.SSHIdentityTouchReauth(ctx, approval.TenantID, identity.ID, tokenVersion); err != nil {
			return sshIdentityStoreError(approval.Fingerprint, err)
		}

		return nil
	})
}

func (s *service) reauthTokenVersion(ctx context.Context, approval *models.SSHApproval) (int, error) {
	if approval.DecidedTokenVersion != nil {
		return *approval.DecidedTokenVersion, nil
	}

	user, err := s.store.UserResolve(ctx, store.UserIDResolver, approval.DecidedBy)
	if err != nil {
		return 0, NewErrUserNotFound(approval.DecidedBy, err)
	}

	return user.TokenVersion, nil
}

func (s *service) decideSSHApproval(ctx context.Context, code string, decision models.SSHApprovalDecision) (string, error) {
	code = pairingcode.Normalize(code)
	if !pairingcode.IsValid(code, pairingcode.DeviceCodeLength) {
		return "", NewErrSSHApprovalCodeNotFound(code, nil)
	}

	now := s.clock.Now()

	approval, err := s.store.SSHApprovalGet(ctx, code, now)
	if err != nil {
		return "", NewErrSSHApprovalCodeNotFound(code, err)
	}

	namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, approval.TenantID)
	if err != nil {
		return "", NewErrNamespaceNotFound(approval.TenantID, err)
	}

	member, ok := namespace.FindMember(decision.DecidedBy)
	if !ok {
		return "", NewErrNamespaceMemberNotFound(decision.DecidedBy, nil)
	}

	if !member.Role.HasPermission(authorizer.SessionApprove) {
		return "", NewErrRoleForbidden()
	}

	if decision.State != models.SSHApprovalConfirmed {
		return "", s.claimSSHApproval(ctx, code, decision, now)
	}

	switch approval.Kind {
	case models.SSHApprovalReauth:
		return "", NewErrForbidden(ErrForbidden, nil)
	case models.SSHApprovalAPIKey:
		return "", s.confirmAPIKeySSHApproval(ctx, code, approval, member.Role, decision, now)
	default:
		return s.confirmIdentitySSHApproval(ctx, code, approval, member.Role, decision, now)
	}
}

func (s *service) confirmIdentitySSHApproval(ctx context.Context, code string, approval *models.SSHApproval, role authorizer.Role, decision models.SSHApprovalDecision, now time.Time) (string, error) {
	if !role.HasPermission(authorizer.SSHIdentityAdd) {
		return "", NewErrRoleForbidden()
	}

	if err := s.requireSSHApprovalKeyBindable(ctx, approval, decision.DecidedBy); err != nil {
		return "", err
	}

	decision.ConfirmationCode = pairingcode.New(pairingcode.DeviceCodeLength)

	return decision.ConfirmationCode, s.claimSSHApproval(ctx, code, decision, now)
}

func (s *service) confirmAPIKeySSHApproval(ctx context.Context, code string, approval *models.SSHApproval, role authorizer.Role, decision models.SSHApprovalDecision, now time.Time) error {
	if !role.HasPermission(authorizer.SSHIdentityManage) {
		return NewErrRoleForbidden()
	}

	return s.store.WithTransaction(ctx, func(ctx context.Context) error {
		if err := s.claimSSHApproval(ctx, code, decision, now); err != nil {
			return err
		}

		return s.bindAPIKeySSHApprovalKey(ctx, approval)
	})
}

func (s *service) claimSSHApproval(ctx context.Context, code string, decision models.SSHApprovalDecision, now time.Time) error {
	claimed, err := s.store.SSHApprovalDecide(ctx, code, decision, now)
	if err != nil {
		return err
	}

	if !claimed {
		return NewErrSSHApprovalCodeNotFound(code, nil)
	}

	return nil
}

func heldKeyOutcome(existing *models.SSHIdentity, apiKeyID string, now time.Time) (outcome models.APIKeySSHIdentityOutcome, foreign bool) {
	switch {
	case existing == nil:
		return "", false
	case !existing.HeldBy(apiKeyID):
		return "", true
	case existing.Active(now):
		return models.APIKeySSHIdentityEnrolled, false
	default:
		return models.APIKeySSHIdentityLapsed, false
	}
}

func (s *service) bindAPIKeySSHApprovalKey(ctx context.Context, approval *models.SSHApproval) error {
	apiKey, err := s.resolveAPIKeyByID(ctx, approval.TenantID, approval.APIKeyID)
	if err != nil {
		return err
	}

	if !apiKey.IsValid(s.clock.Now()) {
		return NewErrAPIKeyNotFound(apiKey.ID, nil)
	}

	existing, err := s.resolveEnrolledSSHIdentity(ctx, approval.TenantID, approval.Fingerprint)
	if err != nil {
		return err
	}

	if outcome, _ := heldKeyOutcome(existing, apiKey.ID, s.clock.Now()); outcome == models.APIKeySSHIdentityEnrolled {
		return nil
	}

	var expiresAt *time.Time
	if apiKey.ExpiresIn > 0 {
		at := time.Unix(apiKey.ExpiresIn, 0)
		expiresAt = &at
	}

	_, err = s.enrollSSHIdentity(ctx, &models.SSHIdentity{
		TenantID:      approval.TenantID,
		PrincipalID:   apiKey.ID,
		PrincipalType: models.PrincipalAPIKey,
		Fingerprint:   approval.Fingerprint,
		Data:          approval.Data,
		Source:        models.SSHIdentitySourceApproval,
		ExpiresAt:     expiresAt,
	})

	return err
}

func (s *service) requireSSHApprovalBinder(ctx context.Context, approval *models.SSHApproval) error {
	namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, approval.TenantID)
	if err != nil {
		return NewErrNamespaceNotFound(approval.TenantID, err)
	}

	member, ok := namespace.FindMember(approval.DecidedBy)
	if !ok {
		return NewErrNamespaceMemberNotFound(approval.DecidedBy, nil)
	}

	if !member.Role.HasPermission(authorizer.SSHIdentityAdd) {
		return NewErrRoleForbidden()
	}

	return s.requireApproverTokenVersion(ctx, approval)
}

func (s *service) requireApproverTokenVersion(ctx context.Context, approval *models.SSHApproval) error {
	if approval.DecidedTokenVersion == nil {
		return nil
	}

	user, err := s.store.UserResolve(ctx, store.UserIDResolver, approval.DecidedBy)
	if err != nil {
		return NewErrUserNotFound(approval.DecidedBy, err)
	}

	if user.TokenVersion != *approval.DecidedTokenVersion {
		return NewErrSSHApprovalCodeNotFound(approval.Code, nil)
	}

	return nil
}

func (s *service) requireSSHApprovalKeyBindable(ctx context.Context, approval *models.SSHApproval, userID string) error {
	existing, err := s.resolveEnrolledSSHIdentity(ctx, approval.TenantID, approval.Fingerprint)
	if err != nil {
		return err
	}

	if existing != nil {
		if existing.PrincipalID != userID {
			return NewErrSSHIdentityDuplicated(approval.Fingerprint, nil)
		}

		if existing.Active(s.clock.Now()) {
			return nil
		}
	}

	sc, err := BoundTo(approval.TenantID)
	if err != nil {
		return err
	}

	return s.requireSSHIdentityCapRoom(ctx, sc, models.Principal{Kind: models.PrincipalUser, ID: userID})
}

func (s *service) bindSSHApprovalKey(ctx context.Context, approval *models.SSHApproval) error {
	if _, err := s.reenrollSSHIdentity(ctx, &models.SSHIdentity{
		TenantID:    approval.TenantID,
		PrincipalID: approval.DecidedBy,
		Fingerprint: approval.Fingerprint,
		Data:        approval.Data,
		Source:      models.SSHIdentitySourceApproval,
		ExpiresAt:   sshIdentityExpiry(s.clock.Now(), approval.IdentityExpiresIn),
	}); err != nil {
		return err
	}

	if err := s.store.SSHIdentityTouchLastUsed(ctx, approval.TenantID, approval.Fingerprint); err != nil {
		log.WithError(err).WithField("fingerprint", approval.Fingerprint).
			Warn("failed to stamp ssh identity last-used on approval; connection proceeds")
	}

	return nil
}
