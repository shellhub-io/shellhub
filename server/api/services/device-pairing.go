package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/devicekey"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/pairingcode"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

const (
	devicePairingRenewal     = 10 * time.Minute
	devicePairingMaxLifetime = time.Hour
	devicePairingAcceptedTTL = 10 * time.Minute
)

type devicePairing struct {
	Hostname  string                 `json:"hostname"`
	Identity  *models.DeviceIdentity `json:"identity"`
	Info      *models.DeviceInfo     `json:"info"`
	PublicKey string                 `json:"public_key"`

	Status    models.DeviceStatus `json:"status"`
	Proven    bool                `json:"proven"`
	TenantID  string              `json:"tenant_id"`
	UID       string              `json:"uid"`
	CreatedAt time.Time           `json:"created_at"`
}

// DevicePairingService issues pairing codes to tenant-less agents and lets a logged-in member
// accept the paired device into a namespace.
type DevicePairingService interface {
	// CreateDevicePairing stores the identity payload of a tenant-less agent and
	// returns a short-lived code that deep-links it into the console's accept
	// page. No device exists until a user accepts the pairing into a namespace.
	//
	// A public key is no secret, so it identifies the device only when the
	// request proves possession of the private half: a challenge issued by
	// CreateDeviceAuthChallenge, signed as a pairing. A request that carries
	// neither a challenge nor a signature, which is what agents older than
	// the proof send, is given a code of its own, and its public key is used
	// neither to look anything up nor to remember the code. A request with
	// only one of the two, with a challenge this server did not issue or that
	// expired, or with a signature that does not verify fails with
	// [ErrDeviceKeyVerificationRefused].
	//
	// What follows applies to a request that proved its key. When an accepted
	// device that verified the same key exists, it returns the accepted status
	// and that device's tenant, with no code. Otherwise, when the request names
	// the code it was given before and that code was issued for the same public
	// key, it returns that code again with the seconds it has left while it is
	// pending, and once it was accepted, the accepted status and the tenant it
	// was accepted into, provided the device the accept created is still
	// accepted there; when that device is gone it drops the code. Only a code
	// this server minted for a request that proved the key is resumed, so a
	// code minted for one that did not, by this server or an older one, is
	// never handed back, whether the request names it or not; any other code,
	// and no code, gets a new one. No code is ever found by its public key. A
	// drop that fails leaves the old code cached until it expires, where
	// AcceptDevicePairing still refuses it.
	//
	// It returns the store's error when it cannot tell whether an accepted
	// device holds the key, or whether the device a named code was accepted as
	// is still accepted, leaving any cached code untouched in both cases, and
	// the cache's error when the new code cannot be stored. ctx bounds every
	// store and cache call; a cancellation surfaces as one of those errors.
	CreateDevicePairing(ctx context.Context, req *requests.DevicePairingCreate) (*models.DevicePairing, error)

	// GetDevicePairingStatus reports the pairing outcome to the agent. The code
	// itself is the secret; unknown or expired codes return not found.
	//
	// Each call on a pending code extends its life to ten minutes from now,
	// never past an hour after its creation, and reports the seconds left. A
	// renewal the cache fails to store is logged, and the seconds left are
	// those before it. ctx bounds every cache call: a cancellation while
	// reading the code returns not found, and one during the renewal is
	// logged like any failed renewal.
	GetDevicePairingStatus(ctx context.Context, code string) (*models.DevicePairingStatus, error)

	// AcceptDevicePairing materializes the pairing payload as a device in the
	// chosen namespace and accepts it. The user must be a member of the chosen
	// namespace with the device status permission. A code is accepted once: an
	// unknown, expired or already accepted code returns not found.
	//
	// When an offline accepted device in the namespace reports the same identity,
	// or, when none does, is the only accepted device holding the same device
	// key, the accept replaces it: the new device takes its name and sessions
	// and its record is deleted. That needs the member to hold the device
	// removal permission, or it returns ErrDeviceReplaceForbidden, and
	// req.Replace to confirm it, or it returns ErrDeviceReplaceUnconfirmed naming
	// the device; in both cases, and when looking up that device fails with the
	// store's error, before the device is created. When that device is online, the device is created and the accept
	// returns ErrDeviceMACConnected, or ErrDeviceKeyConnected for a device that
	// matched by its key, leaving it pending.
	//
	// The response carries the surviving device's owner, which is empty only when
	// the device replaced a team device. It returns ErrNamespaceLegacy when the
	// chosen namespace is legacy, and an error when the accepted device cannot be
	// read back, rather than a response that would read as one.
	AcceptDevicePairing(ctx context.Context, userID string, req *requests.DevicePairingAccept) (*models.DevicePairingAccepted, error)
}

func (s *service) CreateDevicePairing(ctx context.Context, req *requests.DevicePairingCreate) (*models.DevicePairing, error) {
	verification, err := s.verifyKeyStatement(devicekey.Statement{
		Challenge: req.Challenge,
		PublicKey: req.PublicKey,
		Pairing:   true,
	}, req.Signature)
	if err != nil {
		return nil, err
	}

	if verification != keyVerified {
		return s.newDevicePairing(ctx, req, false)
	}

	if accepted, ok, err := s.acceptedDevicePairing(ctx, req.PublicKey); err != nil || ok {
		return accepted, err
	}

	held := pairingcode.Normalize(req.Code)
	if !pairingcode.IsValid(held, pairingcode.DeviceCodeLength) {
		return s.newDevicePairing(ctx, req, true)
	}

	existing, expiresAt, err := s.liveDevicePairing(ctx, held)
	if err != nil || !existing.Proven || existing.PublicKey != req.PublicKey {
		return s.newDevicePairing(ctx, req, true)
	}

	if existing.Status == models.DeviceStatusPending {
		return &models.DevicePairing{
			Code:      held,
			ExpiresIn: secondsUntil(expiresAt, s.clock.Now()),
			Status:    models.DeviceStatusPending,
		}, nil
	}

	if accepted, ok, err := s.pairedDevicePairing(ctx, existing); err != nil || ok {
		return accepted, err
	}

	if err := s.cache.Delete(ctx, "pairing_code/"+held); err != nil {
		log.WithError(err).Warn("failed to drop the accepted pairing code; it stays cached until it expires")
	}

	return s.newDevicePairing(ctx, req, true)
}

func (s *service) newDevicePairing(ctx context.Context, req *requests.DevicePairingCreate, proven bool) (*models.DevicePairing, error) {
	code := pairingcode.New(pairingcode.DeviceCodeLength)

	now := s.clock.Now()

	pairing := &devicePairing{
		Hostname:  req.Hostname,
		PublicKey: req.PublicKey,
		Status:    models.DeviceStatusPending,
		Proven:    proven,
		CreatedAt: now,
	}

	if req.Identity != nil {
		pairing.Identity = &models.DeviceIdentity{MAC: req.Identity.MAC}
	}

	pairing.Info = deviceInfoFromRequest(req.Info)

	if err := s.cache.Set(ctx, "pairing_code/"+code, pairing, devicePairingMaxLifetime); err != nil {
		return nil, err
	}

	if err := s.cache.Set(ctx, "pairing_code_expiry/"+code, now.Add(devicePairingRenewal), devicePairingRenewal); err != nil {
		return nil, err
	}

	return &models.DevicePairing{
		Code:      code,
		ExpiresIn: int(devicePairingRenewal.Seconds()),
		Status:    models.DeviceStatusPending,
	}, nil
}

func (s *service) acceptedDevicePairing(ctx context.Context, publicKey string) (*models.DevicePairing, bool, error) {
	verifiedByKey := &query.Filters{Data: []query.Filter{
		{Type: query.FilterTypeOperator, Params: &query.FilterOperator{Name: "and"}},
		{Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "public_key", Operator: "eq", Value: publicKey}},
		{Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "key_verified", Operator: "eq", Value: true}},
	}}

	sc := scope.NewUnbounded(reasonPairingByPublicKey)
	holders, _, err := s.store.DeviceList(ctx, sc, store.DeviceAcceptableAsFalse,
		s.store.Options().WithDeviceStatus(models.DeviceStatusAccepted),
		s.store.Options().Match(verifiedByKey),
		s.store.Options().Paginate(&query.Paginator{Page: 1, PerPage: 1}),
	)
	if err != nil {
		return nil, false, err
	}

	if len(holders) == 0 {
		return nil, false, nil
	}

	return &models.DevicePairing{Status: models.DeviceStatusAccepted, TenantID: holders[0].TenantID}, true, nil
}

func (s *service) pairedDevicePairing(ctx context.Context, pairing *devicePairing) (*models.DevicePairing, bool, error) {
	if pairing.TenantID == "" {
		return nil, false, nil
	}

	sc := scope.MustBounded(pairing.TenantID)
	device, err := s.store.DeviceResolve(ctx, sc, store.DeviceUIDResolver, pairing.UID, s.store.Options().WithDeviceStatus(models.DeviceStatusAccepted))
	switch {
	case err == nil && device != nil:
		return &models.DevicePairing{Status: models.DeviceStatusAccepted, TenantID: device.TenantID}, true, nil
	case err != nil && !errors.Is(err, store.ErrNoDocuments):
		return nil, false, err
	default:
		return nil, false, nil
	}
}

func (s *service) GetDevicePairingStatus(ctx context.Context, code string) (*models.DevicePairingStatus, error) {
	code = pairingcode.Normalize(code)

	pairing, expiresAt, err := s.liveDevicePairing(ctx, code)
	if err != nil {
		return nil, err
	}

	status := &models.DevicePairingStatus{
		Status:   pairing.Status,
		TenantID: pairing.TenantID,
		UID:      pairing.UID,
		Name:     pairingPreviewName(pairing),
	}

	if pairing.Status == models.DeviceStatusPending {
		status.ExpiresIn = s.renewDevicePairing(ctx, code, pairing, expiresAt)
	}

	return status, nil
}

func (s *service) liveDevicePairing(ctx context.Context, code string) (*devicePairing, time.Time, error) {
	pairing := new(devicePairing)
	if err := s.cache.Get(ctx, "pairing_code/"+code, pairing); err != nil || pairing.PublicKey == "" {
		return nil, time.Time{}, NewErrDevicePairingCodeNotFound(code, err)
	}

	if pairing.Status != models.DeviceStatusPending {
		return pairing, time.Time{}, nil
	}

	var expiresAt time.Time
	if err := s.cache.Get(ctx, "pairing_code_expiry/"+code, &expiresAt); err != nil || !expiresAt.After(s.clock.Now()) {
		return nil, time.Time{}, NewErrDevicePairingCodeNotFound(code, err)
	}

	return pairing, expiresAt, nil
}

func (s *service) renewDevicePairing(ctx context.Context, code string, pairing *devicePairing, expiresAt time.Time) int {
	now := s.clock.Now()

	ttl := min(devicePairingRenewal, pairing.CreatedAt.Add(devicePairingMaxLifetime).Sub(now))
	if renewed := now.Add(ttl); renewed.After(expiresAt) {
		if err := s.cache.Set(ctx, "pairing_code_expiry/"+code, renewed, ttl); err != nil {
			log.WithError(err).Warn("failed to renew the pairing code; it expires on its previous schedule")
		} else {
			expiresAt = renewed
		}
	}

	return secondsUntil(expiresAt, now)
}

func secondsUntil(at, now time.Time) int {
	return int(at.Sub(now).Seconds())
}

func (s *service) AcceptDevicePairing(ctx context.Context, userID string, req *requests.DevicePairingAccept) (*models.DevicePairingAccepted, error) {
	code := pairingcode.Normalize(req.Code)
	if !pairingcode.IsValid(code, pairingcode.DeviceCodeLength) {
		return nil, NewErrDevicePairingCodeNotFound(code, nil)
	}

	pairing, _, err := s.liveDevicePairing(ctx, code)
	if err != nil {
		return nil, err
	}

	if pairing.Status != models.DeviceStatusPending {
		return nil, NewErrDevicePairingCodeNotFound(code, nil)
	}

	namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID)
	if err != nil {
		return nil, NewErrNamespaceNotFound(req.TenantID, err)
	}

	member, ok := namespace.FindMember(userID)
	if !ok {
		return nil, NewErrNamespaceMemberNotFound(userID, nil)
	}

	if !member.Role.HasPermission(authorizer.DeviceStatusUpdate) {
		return nil, NewErrRoleForbidden()
	}

	if namespace.Settings.IsLegacy() {
		return nil, NewErrNamespaceLegacy(namespace.TenantID)
	}

	replace := requests.NewDeviceReplace(member.Role.HasPermission(authorizer.DeviceRemove), req.Replace)
	if err := s.confirmPairingReplacement(ctx, pairing, namespace.TenantID, replace); err != nil {
		return nil, err
	}

	auth, err := s.acceptPairingDevice(ctx, pairing, namespace.TenantID, userID, replace)
	if err != nil {
		return nil, err
	}

	pairing.Status = models.DeviceStatusAccepted
	pairing.TenantID = namespace.TenantID
	pairing.UID = auth.UID

	if err := s.cache.Set(ctx, "pairing_code/"+code, pairing, devicePairingAcceptedTTL); err != nil {
		log.WithError(err).WithField("device_uid", auth.UID).
			Warn("device accepted but failed to store the pairing outcome; the agent will not learn its tenant from this code")
	}

	accepted := &models.DevicePairingAccepted{
		UID:       auth.UID,
		TenantID:  namespace.TenantID,
		Namespace: namespace.Name,
	}

	device, err := s.store.DeviceResolve(ctx, scope.MustBounded(namespace.TenantID), store.DeviceUIDResolver, auth.UID)
	if err != nil {
		return nil, err
	}

	accepted.OwnerID = device.OwnerID

	return accepted, nil
}

func (s *service) confirmPairingReplacement(ctx context.Context, pairing *devicePairing, tenantID string, replace requests.DeviceReplace) error {
	twin, err := s.pairingTwin(ctx, pairing, tenantID)
	if err != nil || twin == nil {
		return err
	}

	return refuseReplacement(replace, twin)
}

func (s *service) pairingTwin(ctx context.Context, pairing *devicePairing, tenantID string) (*models.Device, error) {
	sc := scope.MustBounded(tenantID)
	acceptedOnly := s.store.Options().WithDeviceStatus(models.DeviceStatusAccepted)

	mac := ""
	if pairing.Identity != nil {
		mac = pairing.Identity.MAC

		sameIdentity, err := s.store.DeviceResolve(ctx, sc, store.DeviceMACResolver, mac, acceptedOnly)
		switch {
		case errors.Is(err, store.ErrNoDocuments):
		case err != nil:
			return nil, err
		case sameIdentity.Online, sameIdentity.PublicKey == pairing.PublicKey:
			return nil, nil
		default:
			return sameIdentity, nil
		}
	}

	sameKey, err := s.soleAcceptedHolderOfKey(ctx, sc, pairing.PublicKey, acceptedOnly)
	switch {
	case err != nil:
		return nil, err
	case sameKey == nil, sameKey.Online, sameKey.Identity.MAC == mac:
		return nil, nil
	default:
		return sameKey, nil
	}
}

func (s *service) acceptPairingDevice(ctx context.Context, pairing *devicePairing, tenantID, ownerID string, replace requests.DeviceReplace) (*models.DeviceAuthResponse, error) {
	authReq := requests.DeviceAuth{
		Hostname:  pairing.Hostname,
		PublicKey: pairing.PublicKey,
		TenantID:  tenantID,
	}

	if pairing.Identity != nil {
		authReq.Identity = &requests.DeviceIdentity{MAC: pairing.Identity.MAC}
	}

	if pairing.Info != nil {
		info := requests.DeviceInfo(*pairing.Info)
		authReq.Info = &info
	}

	auth, err := s.authDevice(ctx, deviceAuth{DeviceAuth: authReq}, enrollmentOptions{paired: true, ownerID: ownerID, verification: keyNotAsked, replace: replace})
	if err != nil {
		return nil, err
	}

	accept := &requests.DeviceUpdateStatus{
		TenantID:      tenantID,
		UID:           auth.UID,
		Status:        string(models.DeviceStatusAccepted),
		ReplacePolicy: replace,
	}
	if err := s.updateDeviceStatusOwnedBy(ctx, accept, ownerID); err != nil && !errors.Is(err, ErrDeviceStatusAccepted) {
		return nil, err
	}

	return auth, nil
}

func pairingPreviewName(pairing *devicePairing) string {
	var mac string
	if pairing.Identity != nil {
		mac = pairing.Identity.MAC
	}

	return strings.ToLower(deviceHostname(pairing.Hostname, mac))
}
