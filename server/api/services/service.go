package services

import (
	"context"
	"crypto/hkdf"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"net/netip"
	"slices"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/shellhub-io/shellhub/pkg/geoip"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/validator"
	"github.com/shellhub-io/shellhub/server/api/store"
)

// APIService is the concrete implementation of [Service]. It is a thin wrapper so that the
// enterprise build can embed it and override individual methods.
type APIService struct {
	*service
}

var _ Service = (*APIService)(nil)

type service struct {
	store             store.Store
	privKey           *rsa.PrivateKey
	pubKey            *rsa.PublicKey
	cache             cache.Cache
	locator           geoip.Locator
	validator         *validator.Validator
	billing           BillingProvider
	licenseEvaluator  LicenseEvaluator
	firewallEvaluator FirewallEvaluator
	selectorSources   []DeviceSelectorSource
	recordingPruner   SessionRecordingPruner
	issuer            string
	challengeKey      []byte
	clock             clock.Clock

	namespaceRequireVerifiedDeviceKey bool

	edition      envs.Edition
	version      string
	sshPort      string
	sshHostKeys  func() []string
	development  bool
	webhookCIDRs []netip.Prefix

	signInMethods  map[models.UserAuthMethod]func(ctx context.Context) error
	signInAccounts map[models.UserAuthMethod]func(ctx context.Context, user *models.User) error

	telemetry                      TelemetrySender
	telemetryDisabledByEnvironment bool

	hooks                Hooks
	openSignup           bool
	directMembership     bool
	nonAdminProvisioning bool
}

// Service is the whole service layer, composed from the per-resource interfaces above. A
// handler takes this and asserts down to what it needs.
type Service interface {
	TagsService
	DeviceService
	DeviceLoginCodeService
	DevicePairingService
	SSHApprovalService
	AccessPolicyService
	ContainerPolicyService
	ContainerActivityService
	ContainerService
	SSHIdentityService
	WebReauthService
	UserService
	SSHKeysService
	SessionService
	NamespaceService
	MemberService
	InvitationService
	AuthService
	SignInService
	UserSessionService
	StatsService
	SetupService
	SystemService
	APIKeyService
	InstanceAPIKeyService
	ProvisioningKeyService
	FirewallService
	LicenseService
	BillingService
	TelemetryService
}

// Option configures the service at construction. Most supply a capability the community build
// has no implementation for, which the enterprise binary passes; the rest carry a value the
// server knows and the service layer does not, such as the token issuer.
type Option func(service *APIService)

// WithLocator resolves IP addresses to locations, for session geolocation.
func WithLocator(locator geoip.Locator) Option {
	return func(service *APIService) {
		service.locator = locator
	}
}

// WithBilling attaches the billing system, without which billing is never consulted.
func WithBilling(billing BillingProvider) Option {
	return func(service *APIService) {
		service.billing = billing
	}
}

// WithLicenseEvaluator attaches licence enforcement, without which nothing is licence-gated.
func WithLicenseEvaluator(le LicenseEvaluator) Option {
	return func(service *APIService) {
		service.licenseEvaluator = le
	}
}

// WithFirewallEvaluator attaches firewall evaluation, without which no rule is applied.
func WithFirewallEvaluator(fe FirewallEvaluator) Option {
	return func(service *APIService) {
		service.firewallEvaluator = fe
	}
}

// WithSessionRecordingPruner attaches the pruner that removes session recordings before retention
// and the device cleanups remove their rows, and after a namespace delete removes them. Without it
// those deletes leave the recordings in storage.
func WithSessionRecordingPruner(rp SessionRecordingPruner) Option {
	return func(service *APIService) {
		service.recordingPruner = rp
	}
}

// WithClock makes the service read the time from c. Without it the service reads the wall clock.
func WithClock(c clock.Clock) Option {
	return func(service *APIService) {
		service.clock = c
	}
}

// WithIssuer sets the identifier written to the iss claim of every token the service signs.
// Without it tokens are signed with an empty issuer.
func WithIssuer(issuer string) Option {
	return func(service *APIService) {
		service.issuer = issuer
	}
}

// WithNamespaceRequireVerifiedDeviceKey sets whether a namespace the service creates starts out
// requiring verified device keys, refusing agents released before device key verification. Without
// it a new namespace does not require them. It changes nothing for a namespace that already exists.
func WithNamespaceRequireVerifiedDeviceKey(required bool) Option {
	return func(service *APIService) {
		service.namespaceRequireVerifiedDeviceKey = required
	}
}

// WithEdition sets the edition the service gates its features on. Without it the service runs as
// Community.
func WithEdition(edition envs.Edition) Option {
	return func(service *APIService) {
		service.edition = edition
	}
}

// WithSystemInfo sets the version and the SSH port the service reports in the system info.
func WithSystemInfo(version, sshPort string) Option {
	return func(service *APIService) {
		service.version = version
		service.sshPort = sshPort
	}
}

// WithDevelopmentMode makes setup give the dev namespace its fixed tenant ID. Never pass it to
// relax a security decision; it exists for developer conveniences only.
func WithDevelopmentMode(development bool) Option {
	return func(service *APIService) {
		service.development = development
	}
}

// WithEnrollmentWebhookCIDRs lets a provisioning key webhook reach the given prefixes, which the
// SSRF guard refuses otherwise. See ParseEnrollmentWebhookCIDRs.
func WithEnrollmentWebhookCIDRs(prefixes []netip.Prefix) Option {
	return func(service *APIService) {
		service.webhookCIDRs = prefixes
	}
}

// WithTelemetry sends the telemetry events through sender. Without it the service sends nothing.
func WithTelemetry(sender TelemetrySender) Option {
	return func(service *APIService) {
		service.telemetry = sender
	}
}

// WithTelemetryDisabledByEnvironment records that SHELLHUB_TELEMETRY turned telemetry off, which
// overrides the administrator's setting: the service sends nothing even with a sender.
func WithTelemetryDisabledByEnvironment() Option {
	return func(service *APIService) {
		service.telemetryDisabledByEnvironment = true
	}
}

// WithHooks adds hooks to the lists the service runs on its events, after any added before.
func WithHooks(hooks Hooks) Option {
	return func(service *APIService) {
		service.hooks.add(hooks)
	}
}

// WithOpenSignup lets anyone register an account. Without it registration needs an invitation.
func WithOpenSignup() Option {
	return func(service *APIService) {
		service.openSignup = true
	}
}

// WithDirectMembership lets a namespace administrator add an existing user as a member without an
// invitation the user accepts. The exception is an account whose email is self-assigned
// ([models.User.EmailSelfAssigned]), which still gets an invitation.
func WithDirectMembership() Option {
	return func(service *APIService) {
		service.directMembership = true
	}
}

// WithNonAdminProvisioning lets a namespace administrator who is not an instance administrator
// provision accounts: an account registered from such a member's invitation waits for an instance
// administrator's approval before it can sign in.
func WithNonAdminProvisioning() Option {
	return func(service *APIService) {
		service.nonAdminProvisioning = true
	}
}

// NewService builds the service layer over store, signing tokens with the given key pair, which
// the caller loads with LoadKeys. It panics when privKey is nil, or when no owner holds a
// [DeviceSelectorSource]'s EditPermission or every role that moves or renames tags or renames
// devices holds it.
func NewService(store store.Store, privKey *rsa.PrivateKey, pubKey *rsa.PublicKey, cache cache.Cache, options ...Option) *APIService {
	service := &APIService{
		service: &service{
			store:     store,
			privKey:   privKey,
			pubKey:    pubKey,
			cache:     cache,
			locator:   geoip.NewNullGeoLite(),
			validator: validator.New(),
			edition:   envs.Community,
			clock:     clock.New(),
		},
	}

	for _, option := range options {
		option(service)
	}

	for _, source := range slices.Concat(service.coreSelectorSources(), service.selectorSources) {
		mustSetApart(source)
	}

	service.challengeKey = deriveKey(privKey, "device-auth-challenge")

	return service
}

func deriveKey(privKey *rsa.PrivateKey, purpose string) []byte {
	key, err := hkdf.Key(sha256.New, x509.MarshalPKCS1PrivateKey(privKey), nil, "shellhub-"+purpose+"-v1", sha256.Size)
	if err != nil {
		panic(err)
	}

	return key
}

func (s *service) DeriveKey(purpose string) []byte {
	return deriveKey(s.privKey, purpose)
}

func (s *service) IssueOAuthAccessToken(claims authorizer.OAuthAccessClaims, resource string) (string, error) {
	return jwttoken.EncodeOAuthAccessClaims(claims, resource, s.issuer, s.privKey, s.clock.Now())
}

// WithSSHHostKeys sets where GetSystemInfo reads the SSH gateway's host keys from, as
// authorized_keys lines. The function is read on every call, because the gateway loads its keys
// after the service is built. Without it the system info carries no host keys.
func WithSSHHostKeys(keys func() []string) Option {
	return func(service *APIService) {
		service.sshHostKeys = keys
	}
}
