package services

import (
	"context"
	"crypto/rsa"
	"errors"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"golang.org/x/crypto/ssh"
)

// PublicKeyFilterFields maps each filter field the public key list endpoint
// accepts to the set of operators valid for it.
var PublicKeyFilterFields = query.NewFieldConstraints(map[string][]string{
	"name":        {"contains", "eq", "ne"},
	"fingerprint": {"contains", "eq", "ne"},
})

// SSHKeysService owns a namespace's public keys and the rules restricting which devices and
// usernames each may reach.
type SSHKeysService interface {
	// EvaluateKeyFilter reports whether the filter of key selects the device uid, matched against
	// the name and tags stored for it in the namespace that owns key at that moment. It reads the
	// device with ctx. It returns ErrForbidden when key carries no namespace, ErrDeviceNotFound when
	// the device cannot be resolved in that namespace, a cancelled ctx included, and the regexp error
	// when the filter's hostname pattern does not compile.
	EvaluateKeyFilter(ctx context.Context, key *models.PublicKey, uid models.UID) (bool, error)
	EvaluateKeyUsername(ctx context.Context, key *models.PublicKey, username string) (bool, error)
	ListPublicKeys(ctx context.Context, req *requests.ListPublicKeys) ([]models.PublicKey, int64, error)
	GetPublicKey(ctx context.Context, fingerprint, tenant string) (*models.PublicKey, error)
	// CreatePublicKey adds a public key to the namespace tenant and returns it as stored. It returns
	// ErrForbidden for an empty tenant, ErrNoTags when the namespace's tags cannot be listed,
	// ErrTagNameNotFound for a tag name the namespace does not hold, ErrPublicKeyDataInvalid when
	// the key does not parse, ErrPublicKeyNotFound when the fingerprint lookup fails,
	// ErrPublicKeyDuplicated when the namespace already holds the key, also when a request made at
	// the same time stored it first, ErrPublicKeyLimitReached
	// when the namespace already holds 100 keys, and the store's error otherwise. Requests made at
	// the same time do not get past that cap together.
	CreatePublicKey(ctx context.Context, req requests.PublicKeyCreate, tenant string) (*responses.PublicKeyCreate, error)
	// UpdatePublicKey replaces the name, username and filter of the public key carrying fingerprint
	// in the namespace tenant and returns it as stored. It returns ErrForbidden for an empty tenant,
	// ErrPublicKeyNotFound when the key cannot be resolved, whatever the store's error, also when a
	// parallel request deletes it before the update or before it is read back, ErrNoTags when the
	// namespace's tags cannot be listed, ErrTagNameNotFound for a tag name the namespace does not
	// hold, and the store's error otherwise. A ctx cancelled or past its deadline fails the step it
	// reaches with that step's error.
	UpdatePublicKey(ctx context.Context, fingerprint, tenant string, key requests.PublicKeyUpdate) (*models.PublicKey, error)
	// DeletePublicKey deletes the public key carrying fingerprint from the namespace tenant. It
	// returns ErrForbidden for an empty tenant, ErrNamespaceNotFound when the namespace cannot be
	// resolved, ErrPublicKeyNotFound when the key cannot be resolved, whatever the store's error,
	// also when a parallel request deletes it first, and the store's error otherwise. A ctx
	// cancelled or past its deadline fails the step it reaches with that step's error.
	DeletePublicKey(ctx context.Context, fingerprint, tenant string) error
	// MintDeviceSigner generates the key the SSH gateway logs in to device with, and keeps it for a
	// minute, bound to device, so the device's agent can have [AuthService.AuthPublicKey] vouch for
	// it. ctx bounds only the cache write, not the key generation. It returns the key generation's
	// error, or the cache's, ctx's cancellation included, when the key cannot be kept.
	MintDeviceSigner(ctx context.Context, device models.UID) (*rsa.PrivateKey, error)
}

func (s *service) EvaluateKeyFilter(ctx context.Context, key *models.PublicKey, uid models.UID) (bool, error) {
	sc, err := BoundTo(key.TenantID)
	if err != nil {
		return false, err
	}

	d, err := s.store.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
	if err != nil {
		return false, NewErrDeviceNotFound(uid, err)
	}

	return key.Filter.Matches(d)
}

func (s *service) EvaluateKeyUsername(_ context.Context, key *models.PublicKey, username string) (bool, error) {
	return models.MatchPattern(key.Username, username)
}

func (s *service) GetPublicKey(ctx context.Context, fingerprint, tenant string) (*models.PublicKey, error) {
	sc, err := BoundTo(tenant)
	if err != nil {
		return nil, err
	}

	if _, err := s.store.NamespaceGetWithoutMembers(ctx, tenant); err != nil {
		return nil, NewErrNamespaceNotFound(tenant, err)
	}

	publicKey, err := s.store.PublicKeyResolve(ctx, sc, store.PublicKeyFingerprintResolver, fingerprint)
	if err != nil {
		return nil, publicKeyStoreError(fingerprint, err)
	}

	return publicKey, nil
}

const maxPublicKeysPerNamespace = 100

func (s *service) CreatePublicKey(ctx context.Context, req requests.PublicKeyCreate, tenant string) (*responses.PublicKeyCreate, error) {
	sc, err := BoundTo(tenant)
	if err != nil {
		return nil, err
	}

	tagIDs := []string{}
	if req.Filter.Tags != nil {
		tags, _, err := s.store.TagList(ctx, sc)
		if err != nil {
			return nil, NewErrTagEmpty(tenant, err)
		}

		for _, tagName := range req.Filter.Tags {
			found := false
			for _, tag := range tags {
				if tagName == tag.Name {
					tagIDs = append(tagIDs, tag.ID)
					found = true

					break
				}
			}

			if !found {
				return nil, NewErrTagNotFound(tagName, nil)
			}
		}
	}

	pubKey, _, _, _, err := ssh.ParseAuthorizedKey(req.Data) //nolint:dogsled
	if err != nil {
		return nil, NewErrPublicKeyDataInvalid(req.Data, nil)
	}

	req.Fingerprint = ssh.FingerprintLegacyMD5(pubKey)

	returnedKey, err := s.store.PublicKeyResolve(ctx, sc, store.PublicKeyFingerprintResolver, req.Fingerprint)
	if err != nil && !errors.Is(err, store.ErrNoDocuments) {
		return nil, NewErrPublicKeyNotFound(req.Fingerprint, err)
	}

	if returnedKey != nil {
		return nil, NewErrPublicKeyDuplicated([]string{req.Fingerprint}, err)
	}

	model := models.PublicKey{
		Data:        ssh.MarshalAuthorizedKey(pubKey),
		Fingerprint: req.Fingerprint,
		CreatedAt:   s.clock.Now(),
		TenantID:    req.TenantID,
		Name:        req.Name,
		Username:    req.Username,
		Filter: models.PublicKeyFilter{
			Hostname: req.Filter.Hostname,
			Taggable: models.Taggable{TagIDs: tagIDs, Tags: nil},
		},
	}

	if err := s.store.WithTransaction(ctx, func(ctx context.Context) error {
		held, err := s.store.PublicKeyLockNamespace(ctx, sc)
		if err != nil {
			return err
		}

		if held >= maxPublicKeysPerNamespace {
			return NewErrPublicKeyLimitReached(maxPublicKeysPerNamespace, nil)
		}

		if _, err := s.store.PublicKeyCreate(ctx, &model); err != nil {
			if errors.Is(err, store.ErrDuplicate) {
				return NewErrPublicKeyDuplicated([]string{req.Fingerprint}, err)
			}

			return err
		}

		return nil
	}); err != nil {
		return nil, err
	}

	return &responses.PublicKeyCreate{
		Data:        model.Data,
		Filter:      responses.PublicKeyFilter{Hostname: model.Filter.Hostname, Tags: req.Filter.Tags},
		Name:        model.Name,
		Username:    model.Username,
		TenantID:    model.TenantID,
		Fingerprint: model.Fingerprint,
	}, nil
}

func (s *service) ListPublicKeys(ctx context.Context, req *requests.ListPublicKeys) ([]models.PublicKey, int64, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return nil, 0, err
	}

	return s.store.PublicKeyList(
		ctx,
		sc,
		s.store.Options().Match(&req.Filters),
		s.store.Options().Paginate(&req.Paginator),
	)
}

func (s *service) UpdatePublicKey(ctx context.Context, fingerprint, tenant string, key requests.PublicKeyUpdate) (*models.PublicKey, error) {
	sc, err := BoundTo(tenant)
	if err != nil {
		return nil, err
	}

	publicKey, err := s.store.PublicKeyResolve(ctx, sc, store.PublicKeyFingerprintResolver, fingerprint)
	if err != nil {
		return nil, NewErrPublicKeyNotFound(fingerprint, err)
	}

	tagIDs := []string{}
	if key.Filter.Tags != nil {
		tags, _, err := s.store.TagList(ctx, sc)
		if err != nil {
			return nil, NewErrTagEmpty(tenant, err)
		}

		for _, tagName := range key.Filter.Tags {
			found := false
			for _, tag := range tags {
				if tagName == tag.Name {
					tagIDs = append(tagIDs, tag.ID)
					found = true

					break
				}
			}

			if !found {
				return nil, NewErrTagNotFound(tagName, nil)
			}
		}
	}

	publicKey.Name = key.Name
	publicKey.Username = key.Username
	publicKey.Filter.Hostname = key.Filter.Hostname
	publicKey.Filter.TagIDs = tagIDs
	publicKey.Filter.Tags = nil

	if err := s.store.PublicKeyUpdate(ctx, publicKey); err != nil {
		return nil, publicKeyStoreError(fingerprint, err)
	}

	updated, err := s.store.PublicKeyResolve(ctx, sc, store.PublicKeyFingerprintResolver, fingerprint)
	if err != nil {
		return nil, publicKeyStoreError(fingerprint, err)
	}

	return updated, nil
}

func (s *service) DeletePublicKey(ctx context.Context, fingerprint, tenant string) error {
	sc, err := BoundTo(tenant)
	if err != nil {
		return err
	}

	if _, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenant); err != nil {
		return NewErrNamespaceNotFound(tenant, err)
	}

	publicKey, err := s.store.PublicKeyResolve(ctx, sc, store.PublicKeyFingerprintResolver, fingerprint)
	if err != nil {
		return NewErrPublicKeyNotFound(fingerprint, err)
	}

	if err := s.store.PublicKeyDelete(ctx, publicKey); err != nil {
		return publicKeyStoreError(fingerprint, err)
	}

	return nil
}

func publicKeyStoreError(fingerprint string, err error) error {
	if errors.Is(err, store.ErrNoDocuments) {
		return NewErrPublicKeyNotFound(fingerprint, err)
	}

	return err
}
