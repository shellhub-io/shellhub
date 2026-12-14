package services

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"code.dny.dev/ssrf"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

// ParseEnrollmentWebhookCIDRs parses the comma-separated prefixes a provisioning key webhook may
// reach, for WithEnrollmentWebhookCIDRs. It logs and skips an invalid prefix rather than failing.
func ParseEnrollmentWebhookCIDRs(raw string) []netip.Prefix {
	var prefixes []netip.Prefix

	for cidr := range strings.SplitSeq(raw, ",") {
		cidr = strings.TrimSpace(cidr)
		if cidr == "" {
			continue
		}

		prefix, err := netip.ParsePrefix(cidr)
		if err != nil {
			log.WithError(err).WithField("cidr", cidr).Warn("ignoring invalid webhook allowed CIDR")

			continue
		}

		prefixes = append(prefixes, prefix)
	}

	return prefixes
}

func enrollmentWebhookClient(allowed []netip.Prefix) *http.Client {
	opts := []ssrf.Option{ssrf.WithAnyPort()}

	var v4, v6 []netip.Prefix

	for _, prefix := range allowed {
		if prefix.Addr().Is4() {
			v4 = append(v4, prefix)
		} else {
			v6 = append(v6, prefix)
		}
	}

	if len(v4) > 0 {
		opts = append(opts, ssrf.WithAllowedV4Prefixes(v4...))
	}

	if len(v6) > 0 {
		opts = append(opts, ssrf.WithAllowedV6Prefixes(v6...))
	}

	guard := ssrf.New(opts...)

	return &http.Client{
		Transport: &http.Transport{
			DialContext: (&net.Dialer{Control: guard.Safe}).DialContext,
		},
	}
}

type enrollmentDecision string

const (
	enrollAccept  enrollmentDecision = "accept"
	enrollReject  enrollmentDecision = "reject"
	enrollPending enrollmentDecision = "pending"
)

func (s *service) evaluateEnrollment(ctx context.Context, key *models.ProvisioningKey, req deviceAuth, uid, hostname string, paired bool) enrollmentDecision {
	if key == nil {
		return enrollPending
	}

	if paired {
		return enrollAccept
	}

	switch key.Mode {
	case models.ProvisioningKeyModeAutomatic:
		return enrollAccept
	case models.ProvisioningKeyModeManual:
		return enrollPending
	case models.ProvisioningKeyModeAllowlist:
		identity := strings.ToLower(strings.TrimSpace(claimedIdentity(req)))
		if identity != "" && slices.Contains(key.AllowedIdentities, identity) {
			return enrollAccept
		}

		return enrollReject
	case models.ProvisioningKeyModeWebhook:
		callbackURL := s.enrollmentCallbackURL(key, uid)

		decision, err := s.callEnrollmentWebhook(ctx, key, req, uid, hostname, callbackURL)
		if err != nil {
			log.WithError(err).WithField("provisioning_key", key.Name).Warn("enrollment webhook failed; device remains pending")

			return enrollPending
		}

		return decision
	default:
		return enrollPending
	}
}

func (s *service) applyEnrollmentDecision(ctx context.Context, decision enrollmentDecision, key *models.ProvisioningKey, req deviceAuth, device *models.Device, hostname string, enrollment enrollmentOptions, reRegistration, record bool) models.DeviceStatus {
	uid := device.UID

	if record {
		s.recordEnrollment(ctx, key, req, uid, hostname, reRegistration)
	}

	switch decision {
	case enrollAccept:
		acceptReq := &requests.DeviceUpdateStatus{
			TenantID:      req.TenantID,
			UID:           uid,
			Status:        string(models.DeviceStatusAccepted),
			ReplacePolicy: enrollment.replacePolicy(key),
		}
		if err := s.updateDeviceStatusOwnedBy(ctx, acceptReq, enrollment.ownerID); err != nil {
			switch {
			case errors.Is(err, ErrProvisioningKeyExhausted):
				log.WithError(err).WithField("device_uid", uid).Warn("provisioning key exhausted; device remains pending")
			case errors.Is(err, ErrDeviceLicenseLimit):
				log.WithError(err).WithField("device_uid", uid).Warn("license limit reached; device remains pending")
			case errors.Is(err, ErrDeviceMACConnected):
				log.WithError(err).WithField("device_uid", uid).Warn("a device with the same MAC address is connected; device remains pending")
			case errors.Is(err, ErrDeviceKeyConnected):
				log.WithError(err).WithField("device_uid", uid).Warn("a device with the same device key is connected; device remains pending")
			case errors.Is(err, ErrDeviceReplaceForbidden):
				log.WithError(err).WithField("device_uid", uid).Warn("the accept may not replace the offline device it matched; device remains pending")
			default:
				log.WithError(err).WithField("device_uid", uid).Warn("auto-accept failed; device remains pending")
			}

			return models.DeviceStatusPending
		}

		s.reloadName(ctx, device)

		return models.DeviceStatusAccepted
	case enrollReject:
		rejectReq := &requests.DeviceUpdateStatus{
			TenantID: req.TenantID,
			UID:      uid,
			Status:   string(models.DeviceStatusRejected),
		}
		if err := s.UpdateDeviceStatus(ctx, rejectReq); err != nil {
			log.WithError(err).WithField("device_uid", uid).Warn("enrollment reject failed; device remains pending")

			return models.DeviceStatusPending
		}

		return models.DeviceStatusRejected
	default: // enrollPending
		return models.DeviceStatusPending
	}
}

func (s *service) recordEnrollment(ctx context.Context, key *models.ProvisioningKey, req deviceAuth, uid, hostname string, reRegistration bool) {
	if key == nil {
		return
	}

	s.appendProvisioningKeyEvent(ctx, key, req, uid, hostname, reRegistration)
}

var errProvisioningKeyUnusable = errors.New("the provisioning key is a system key or is no longer valid")

func (s *service) presentedProvisioningKey(ctx context.Context, sc scope.Scope, presented string) (*models.ProvisioningKey, error) {
	key, err := s.store.ProvisioningKeyResolve(ctx, sc, store.ProvisioningKeyIDResolver, hashProvisioningKey(presented))
	if err != nil {
		return nil, err
	}

	if key.IsSystem() || !key.IsValid(s.clock.Now()) {
		return nil, errProvisioningKeyUnusable
	}

	return key, nil
}

func (s *service) adoptPresentedKey(ctx context.Context, device *models.Device, req deviceAuth, uid, hostname string) bool {
	if req.ProvisioningKey == "" {
		return false
	}

	sc := scope.MustBounded(device.TenantID)

	key, err := s.presentedProvisioningKey(ctx, sc, req.ProvisioningKey)
	switch {
	case errors.Is(err, store.ErrNoDocuments), errors.Is(err, errProvisioningKeyUnusable):
		return false
	case err != nil:
		log.WithError(err).WithField("device_uid", uid).Warn("failed to resolve the provisioning key a pending device presented")

		return false
	}

	if key.ID == device.ProvisioningKeyID {
		return false
	}

	if err := s.store.DeviceAdoptProvisioningKey(ctx, sc, uid, key); err != nil {
		log.WithError(err).WithFields(log.Fields{"device_uid": uid, "provisioning_key": key.Name}).
			Warn("failed to adopt the provisioning key a pending device presented")

		return false
	}

	device.EnrollWith(key)

	if len(key.TagIDs) > 0 {
		s.applyProvisioningKeyTags(ctx, sc, uid, key.TagIDs)
	}

	s.decideEnrollment(ctx, device, key, req, uid, hostname, true)

	return true
}

func (s *service) decideEnrollment(ctx context.Context, device *models.Device, key *models.ProvisioningKey, req deviceAuth, uid, hostname string, record bool) {
	now := s.clock.Now()
	device.LastEnrollmentAttemptAt = &now

	status := s.applyEnrollmentDecision(ctx, s.evaluateEnrollment(ctx, key, req, uid, hostname, false), key, req, device, hostname, enrollmentOptions{}, false, record)
	if status == models.DeviceStatusPending {
		return
	}

	device.Status = status
	device.StatusUpdatedAt = s.clock.Now()
}

func (s *service) reloadName(ctx context.Context, device *models.Device) {
	stored, err := s.store.DeviceResolve(ctx, scope.MustBounded(device.TenantID), store.DeviceUIDResolver, device.UID)
	if err != nil {
		log.WithError(err).WithField("device_uid", device.UID).Warn("failed to read back an accepted device's name")

		return
	}

	device.Name = stored.Name
}

func (s *service) reconcileEnrollment(ctx context.Context, device *models.Device, req deviceAuth, uid, hostname string) {
	if device.ProvisioningKeyID == "" {
		return
	}

	if device.LastEnrollmentAttemptAt != nil && s.clock.Now().Sub(*device.LastEnrollmentAttemptAt) < models.EnrollmentReconcileInterval {
		return
	}

	key, err := s.store.ProvisioningKeyResolve(ctx, scope.MustBounded(device.TenantID), store.ProvisioningKeyIDResolver, device.ProvisioningKeyID)
	if err != nil || key == nil || !key.IsValid(s.clock.Now()) || !key.ReconcilableOnAuth() {
		return
	}

	s.decideEnrollment(ctx, device, key, req, uid, hostname, false)
}

type enrollmentWebhookRequest struct {
	TenantID            string               `json:"tenant_id"`
	ProvisioningKeyID   string               `json:"provisioning_key_id"`
	ProvisioningKeyName string               `json:"provisioning_key_name"`
	DeviceUID           string               `json:"device_uid"`
	Identity            string               `json:"identity"`
	Hostname            string               `json:"hostname"`
	Info                *requests.DeviceInfo `json:"info,omitempty"`
	SourceIP            string               `json:"source_ip"`
	Timestamp           time.Time            `json:"timestamp"`
	CallbackURL         string               `json:"callback_url,omitempty"`
}

const enrollDeferDecision = "defer"

const enrollmentWebhookResponseMaxBytes = 4 << 10

type enrollmentWebhookResponse struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason,omitempty"`
}

func signEnrollmentWebhook(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)

	return hex.EncodeToString(mac.Sum(nil))
}

func (s *service) enrollmentCallbackURL(key *models.ProvisioningKey, uid string) string {
	ttl := time.Duration(key.WebhookCallbackTTLOrDefault()) * time.Second
	token, err := jwttoken.EncodeEnrollmentDecisionClaims(jwttoken.EnrollmentDecisionClaims{
		DeviceUID:         uid,
		TenantID:          key.TenantID,
		ProvisioningKeyID: key.ID,
	}, ttl, s.issuer, s.privKey, s.clock.Now())
	if err != nil {
		log.WithError(err).Warn("failed to mint enrollment callback token")

		return ""
	}

	return s.issuer + "/api/devices/enroll/callback/" + token
}

func claimedIdentity(req deviceAuth) string {
	if req.Identity == nil {
		return ""
	}

	return req.Identity.MAC
}

func (s *service) callEnrollmentWebhook(ctx context.Context, key *models.ProvisioningKey, req deviceAuth, uid, hostname, callbackURL string) (enrollmentDecision, error) {
	payload := enrollmentWebhookRequest{
		TenantID:            key.TenantID,
		ProvisioningKeyID:   key.ID,
		ProvisioningKeyName: key.Name,
		DeviceUID:           uid,
		Identity:            claimedIdentity(req),
		Hostname:            hostname,
		Info:                req.Info,
		SourceIP:            req.clientIP,
		Timestamp:           s.clock.Now(),
		CallbackURL:         callbackURL,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, time.Duration(key.WebhookTimeoutOrDefault())*time.Second)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, key.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-ShellHub-Signature", signEnrollmentWebhook(key.WebhookSecret, body))

	client := enrollmentWebhookClient(s.webhookCIDRs)
	defer client.CloseIdleConnections()

	resp, err := client.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close() //nolint:errcheck // the decision is made by then, and a failed close has nothing left to undo

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("enrollment webhook returned status %d", resp.StatusCode)
	}

	answer, err := io.ReadAll(io.LimitReader(resp.Body, enrollmentWebhookResponseMaxBytes+1))
	if err != nil {
		return "", err
	}

	if len(answer) > enrollmentWebhookResponseMaxBytes {
		return "", fmt.Errorf("enrollment webhook answer exceeds %d bytes", enrollmentWebhookResponseMaxBytes)
	}

	var decoded enrollmentWebhookResponse
	if err := json.Unmarshal(answer, &decoded); err != nil {
		return "", err
	}

	switch decoded.Decision {
	case string(enrollAccept):
		return enrollAccept, nil
	case string(enrollReject):
		return enrollReject, nil
	case enrollDeferDecision, string(enrollPending):
		return enrollPending, nil
	default:
		return "", fmt.Errorf("enrollment webhook returned invalid decision %q", decoded.Decision)
	}
}
