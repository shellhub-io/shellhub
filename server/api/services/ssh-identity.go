package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"golang.org/x/crypto/ssh"
)

func defaultSSHIdentityName(fingerprint string, data []byte) string {
	algo := "ssh key"
	if pubKey, _, _, _, err := ssh.ParseAuthorizedKey(data); err == nil { //nolint:dogsled
		algo = strings.TrimPrefix(pubKey.Type(), "ssh-")
		if i := strings.IndexByte(algo, '-'); i > 0 {
			algo = algo[:i] // "ecdsa-sha2-nistp256" -> "ecdsa"
		}
	}

	short := strings.TrimPrefix(fingerprint, "SHA256:")
	if len(short) > 8 {
		short = short[:8]
	}

	return fmt.Sprintf("%s (%s)", algo, short)
}

func sshIdentityExpiry(now time.Time, days *int) *time.Time {
	if days == nil {
		return nil
	}

	at := now.AddDate(0, 0, *days)

	return &at
}

// SSHIdentityService owns the enrolled public keys that identify a person to a device, as
// opposed to the namespace-wide keys in [SSHKeysService].
type SSHIdentityService interface {
	// ResolveSSHIdentity looks up an enrolled identity by namespace and
	// fingerprint. found is false (with a nil identity and nil error) when the
	// key is not enrolled. It returns ErrForbidden when the tenant is empty and
	// the store's error when the lookup fails. It writes nothing, so the
	// last-used time stays where it was.
	ResolveSSHIdentity(ctx context.Context, tenantID, fingerprint string) (identity *models.SSHIdentity, found bool, err error)

	// TouchSSHIdentity records now as the last-used time of the identity enrolled
	// under the namespace and fingerprint. A fingerprint with no enrolled identity
	// changes nothing and is not an error; it returns the store's error when the
	// write fails.
	TouchSSHIdentity(ctx context.Context, tenantID, fingerprint string) error

	// ConsumeSSHIdentity atomically burns a single-use identity once its session
	// is established, returning whether this call won the burn. A false means a
	// concurrent session already consumed the key and the caller must be denied.
	ConsumeSSHIdentity(ctx context.Context, tenantID, fingerprint string) (bool, error)

	// ListSSHIdentities returns the caller's own enrolled identities, or every
	// member's when req.AllPrincipals is set. The handler sets AllPrincipals from
	// SSHIdentityManage; nothing here checks permissions.
	//
	// It lists people only. A credential an API key owns is read through that key, at
	// ListAPIKeySSHIdentities, so this listing never mixes a person with an automation.
	ListSSHIdentities(ctx context.Context, req *requests.SSHIdentityList) ([]models.SSHIdentity, error)

	// CreateSSHIdentity enrolls an OpenSSH public key for the caller, one pasted
	// by hand, the web terminal's own or the command line's machine key, and
	// returns the stored identity. It returns ErrForbidden when the tenant is
	// empty, ErrSSHIdentityInvalid when the key does not parse or its
	// authorized-key form is longer than 16384 bytes before its trailing newline,
	// ErrSSHIdentityDuplicated when the fingerprint is already enrolled in the
	// namespace, ErrSSHIdentityLimitReached when the caller already holds 100 live
	// identities there, ctx's error when ctx ends, and the store's error otherwise.
	// Consumed and expired identities are not live. A request carrying an OAuth
	// grant for a key the caller already enrolled in the namespace binds that
	// identity to the grant and returns it, so the key ends with the grant that
	// registered it last, or replaces it with a new one when it is no longer
	// live; it returns ErrSSHIdentityNotFound when that identity is deleted before
	// it is bound.
	CreateSSHIdentity(ctx context.Context, req *requests.SSHIdentityCreate) (*models.SSHIdentity, error)

	// ListAPIKeySSHIdentities returns the SSH identities an API key owns, naming the key by
	// name. It returns ErrAPIKeyNotFound when no key in the namespace carries that name, and
	// ErrForbidden when an API key asks for a key other than itself.
	ListAPIKeySSHIdentities(ctx context.Context, req *requests.APIKeySSHIdentityList) ([]models.SSHIdentity, error)

	// CreateAPIKeySSHIdentity enrolls a pasted OpenSSH public key that an API key owns,
	// naming the key by name and storing the identity against its id. It returns
	// ErrForbidden when the tenant is empty or an API key enrols against a key other
	// than itself, ErrAPIKeyNotFound when the key cannot be resolved, whatever the
	// store's error, ErrSSHIdentityInvalid when the key does not parse or its
	// authorized-key form is longer than 16384 bytes before its trailing newline,
	// ErrSSHIdentityDuplicated when the fingerprint is already enrolled there,
	// ErrSSHIdentityLimitReached when the key already holds 100 live identities,
	// ctx's error when ctx ends after the key is resolved, and the store's error
	// otherwise.
	CreateAPIKeySSHIdentity(ctx context.Context, req *requests.APIKeySSHIdentityCreate) (*models.SSHIdentity, error)

	// RenameSSHIdentity renames an enrolled identity. Renaming the caller's own needs
	// SSHIdentityAdd; renaming another member's, or one an API key owns, needs
	// SSHIdentityManage (signalled by req.Manage, resolved at the handler). It returns
	// ErrForbidden for an empty tenant or when neither holds, ErrSSHIdentityNotFound when the
	// identity cannot be resolved, whatever the store's error, also when a parallel request deletes
	// it before the update, and the store's error otherwise. A ctx cancelled or past its deadline
	// fails the step it reaches with that step's error.
	RenameSSHIdentity(ctx context.Context, req *requests.SSHIdentityUpdate) (*models.SSHIdentity, error)

	// DeleteSSHIdentity revokes an identity. Revoking the caller's own needs
	// SSHIdentityAdd; revoking another member's needs SSHIdentityManage
	// (signalled by req.Manage, resolved at the handler). It returns ErrForbidden for an empty
	// tenant or when neither holds, ErrSSHIdentityNotFound when the identity cannot be resolved,
	// whatever the store's error, also when a parallel request deletes it first, and the store's
	// error otherwise. A ctx cancelled or past its deadline fails the step it reaches with that
	// step's error.
	DeleteSSHIdentity(ctx context.Context, req *requests.SSHIdentityDelete) error
}

func (s *service) ResolveSSHIdentity(ctx context.Context, tenantID, fingerprint string) (*models.SSHIdentity, bool, error) {
	sc, err := BoundTo(tenantID)
	if err != nil {
		return nil, false, err
	}

	identity, err := s.store.SSHIdentityResolve(ctx, sc, store.SSHIdentityFingerprintResolver, fingerprint)
	if err != nil {
		if errors.Is(err, store.ErrNoDocuments) {
			return nil, false, nil
		}

		return nil, false, err
	}

	return identity, true, nil
}

func (s *service) TouchSSHIdentity(ctx context.Context, tenantID, fingerprint string) error {
	return s.store.SSHIdentityTouchLastUsed(ctx, tenantID, fingerprint)
}

func (s *service) ConsumeSSHIdentity(ctx context.Context, tenantID, fingerprint string) (bool, error) {
	return s.store.SSHIdentityConsume(ctx, tenantID, fingerprint)
}

const (
	maxSSHIdentitiesPerPrincipal = 100
	maxSSHIdentityDataLength     = 16384
)

func (s *service) enrollSSHIdentity(ctx context.Context, identity *models.SSHIdentity) (*models.SSHIdentity, error) {
	existing, err := s.resolveEnrolledSSHIdentity(ctx, identity.TenantID, identity.Fingerprint)
	if err != nil {
		return nil, err
	}

	if existing != nil {
		return nil, NewErrSSHIdentityDuplicated(identity.Fingerprint, nil)
	}

	return s.persistSSHIdentity(ctx, identity)
}

func (s *service) reenrollSSHIdentity(ctx context.Context, identity *models.SSHIdentity) (*models.SSHIdentity, error) {
	existing, err := s.resolveEnrolledSSHIdentity(ctx, identity.TenantID, identity.Fingerprint)
	if err != nil {
		return nil, err
	}

	if existing == nil {
		return s.persistSSHIdentity(ctx, identity)
	}

	if existing.PrincipalID != identity.PrincipalID {
		return nil, NewErrSSHIdentityDuplicated(identity.Fingerprint, nil)
	}

	if existing.Active(s.clock.Now()) {
		return existing, nil
	}

	var replaced *models.SSHIdentity

	err = s.store.WithTransaction(ctx, func(ctx context.Context) error {
		if err := s.store.SSHIdentityDelete(ctx, existing); err != nil && !errors.Is(err, store.ErrNoDocuments) {
			return err
		}

		replaced, err = s.persistSSHIdentity(ctx, identity)

		return err
	})
	if err != nil {
		return nil, err
	}

	return replaced, nil
}

func (s *service) resolveEnrolledSSHIdentity(ctx context.Context, tenantID, fingerprint string) (*models.SSHIdentity, error) {
	sc, err := BoundTo(tenantID)
	if err != nil {
		return nil, err
	}

	existing, err := s.store.SSHIdentityResolve(ctx, sc, store.SSHIdentityFingerprintResolver, fingerprint)
	if err != nil && !errors.Is(err, store.ErrNoDocuments) {
		return nil, err
	}

	return existing, nil
}

func sshIdentityDataTooLong(data []byte) bool {
	return len(bytes.TrimRight(data, "\n")) > maxSSHIdentityDataLength
}

func (s *service) persistSSHIdentity(ctx context.Context, identity *models.SSHIdentity) (*models.SSHIdentity, error) {
	if sshIdentityDataTooLong(identity.Data) {
		return nil, NewErrSSHIdentityInvalid("", nil)
	}

	if identity.Name == "" {
		identity.Name = defaultSSHIdentityName(identity.Fingerprint, identity.Data)
	}

	if identity.Source == "" {
		identity.Source = models.SSHIdentitySourceManual
	}

	sc, err := BoundTo(identity.TenantID)
	if err != nil {
		return nil, err
	}

	var persisted *models.SSHIdentity
	err = s.store.WithTransaction(ctx, func(ctx context.Context) error {
		if err := s.claimSSHIdentityCapRoom(ctx, sc, identity); err != nil {
			return err
		}

		id, err := s.store.SSHIdentityCreate(ctx, identity)
		if err != nil {
			if errors.Is(err, store.ErrDuplicate) {
				return NewErrSSHIdentityDuplicated(identity.Fingerprint, err)
			}

			return err
		}

		persisted, err = s.store.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, id)

		return err
	})
	if err != nil {
		return nil, err
	}

	return persisted, nil
}

func (s *service) claimSSHIdentityCapRoom(ctx context.Context, sc scope.Scope, identity *models.SSHIdentity) error {
	principal := models.Principal{Kind: identity.PrincipalType, ID: identity.PrincipalID}
	if err := s.store.SSHIdentityLockPrincipal(ctx, sc, principal); err != nil {
		return err
	}

	return s.requireSSHIdentityCapRoom(ctx, sc, principal)
}

func (s *service) requireSSHIdentityCapRoom(ctx context.Context, sc scope.Scope, principal models.Principal) error {
	live, err := s.store.SSHIdentityCountLive(ctx, sc, principal)
	if err != nil {
		return err
	}

	if live >= maxSSHIdentitiesPerPrincipal {
		return NewErrSSHIdentityLimitReached(maxSSHIdentitiesPerPrincipal, nil)
	}

	return nil
}

func (s *service) ListSSHIdentities(ctx context.Context, req *requests.SSHIdentityList) ([]models.SSHIdentity, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return nil, err
	}

	opts := []store.QueryOption{s.store.Options().WithoutAPIKeyOwner()}
	if !req.AllPrincipals {
		opts = append(opts, s.store.Options().WithUserID(req.UserID))
	}

	identities, _, err := s.store.SSHIdentityList(ctx, sc, opts...)
	if err != nil {
		return nil, err
	}

	return identities, nil
}

func (s *service) CreateSSHIdentity(ctx context.Context, req *requests.SSHIdentityCreate) (*models.SSHIdentity, error) {
	pubKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(req.Data)) //nolint:dogsled
	if err != nil {
		return nil, NewErrSSHIdentityInvalid(req.Data, err)
	}

	fingerprint := ssh.FingerprintSHA256(pubKey)
	data := ssh.MarshalAuthorizedKey(pubKey)

	identity := &models.SSHIdentity{
		TenantID:     req.TenantID,
		PrincipalID:  req.UserID,
		Fingerprint:  fingerprint,
		Data:         data,
		Name:         req.Name,
		Source:       req.Source,
		OAuthGrantID: req.OAuthGrantID,
		ExpiresAt:    sshIdentityExpiry(s.clock.Now(), req.ExpiresIn),
	}

	if req.OAuthGrantID == "" {
		return s.enrollSSHIdentity(ctx, identity)
	}

	enrolled, err := s.reenrollSSHIdentity(ctx, identity)
	if err != nil || enrolled.OAuthGrantID == req.OAuthGrantID {
		return enrolled, err
	}

	if err := s.store.SSHIdentityBindGrant(ctx, req.TenantID, enrolled.ID, req.OAuthGrantID); err != nil {
		if errors.Is(err, store.ErrNoDocuments) {
			return nil, NewErrSSHIdentityNotFound(enrolled.ID, err)
		}

		return nil, err
	}

	enrolled.OAuthGrantID = req.OAuthGrantID

	return enrolled, nil
}

func (s *service) ListAPIKeySSHIdentities(ctx context.Context, req *requests.APIKeySSHIdentityList) ([]models.SSHIdentity, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return nil, err
	}

	apiKey, err := s.store.APIKeyResolve(ctx, sc, store.APIKeyNameResolver, req.KeyName)
	if err != nil {
		return nil, NewErrAPIKeyNotFound(req.KeyName, err)
	}

	if req.CallerAPIKeyID != "" && req.CallerAPIKeyID != apiKey.ID {
		return nil, NewErrForbidden(ErrForbidden, nil)
	}

	identities, _, err := s.store.SSHIdentityList(ctx, sc, s.store.Options().WithAPIKeyID(apiKey.ID))
	if err != nil {
		return nil, err
	}

	return identities, nil
}

func (s *service) CreateAPIKeySSHIdentity(ctx context.Context, req *requests.APIKeySSHIdentityCreate) (*models.SSHIdentity, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return nil, err
	}

	apiKey, err := s.store.APIKeyResolve(ctx, sc, store.APIKeyNameResolver, req.KeyName)
	if err != nil {
		return nil, NewErrAPIKeyNotFound(req.KeyName, err)
	}

	if req.CallerAPIKeyID != "" && req.CallerAPIKeyID != apiKey.ID {
		return nil, NewErrForbidden(ErrForbidden, nil)
	}

	pubKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(req.Data)) //nolint:dogsled
	if err != nil {
		return nil, NewErrSSHIdentityInvalid(req.Data, err)
	}

	return s.enrollSSHIdentity(ctx, &models.SSHIdentity{
		TenantID:      req.TenantID,
		PrincipalID:   apiKey.ID,
		PrincipalType: models.PrincipalAPIKey,
		Fingerprint:   ssh.FingerprintSHA256(pubKey),
		Data:          ssh.MarshalAuthorizedKey(pubKey),
		Name:          req.Name,
		Source:        models.SSHIdentitySourceManual,
		ExpiresAt:     sshIdentityExpiry(s.clock.Now(), req.ExpiresIn),
		SingleUse:     req.SingleUse,
	})
}

func (s *service) RenameSSHIdentity(ctx context.Context, req *requests.SSHIdentityUpdate) (*models.SSHIdentity, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return nil, err
	}

	identity, err := s.store.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, req.ID)
	if err != nil {
		return nil, NewErrSSHIdentityNotFound(req.ID, err)
	}

	if identity.PrincipalID != req.UserID && !req.Manage {
		return nil, NewErrForbidden(ErrForbidden, nil)
	}

	identity.Name = req.Name

	if err := s.store.SSHIdentityUpdate(ctx, identity); err != nil {
		return nil, sshIdentityStoreError(req.ID, err)
	}

	return identity, nil
}

func (s *service) DeleteSSHIdentity(ctx context.Context, req *requests.SSHIdentityDelete) error {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return err
	}

	identity, err := s.store.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, req.ID)
	if err != nil {
		return NewErrSSHIdentityNotFound(req.ID, err)
	}

	if identity.PrincipalID != req.UserID && !req.Manage {
		return NewErrForbidden(ErrForbidden, nil)
	}

	if err := s.store.SSHIdentityDelete(ctx, &models.SSHIdentity{ID: req.ID, TenantID: req.TenantID}); err != nil {
		return sshIdentityStoreError(req.ID, err)
	}

	return nil
}

func sshIdentityStoreError(id string, err error) error {
	if errors.Is(err, store.ErrNoDocuments) {
		return NewErrSSHIdentityNotFound(id, err)
	}

	return err
}
