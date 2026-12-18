package services

import (
	stderrors "errors"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/errors"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
)

// ErrLayer is an error level. Each error defined at this level, is container to it.
// ErrLayer is the errors' level for service's error.
const ErrLayer = "service"

// The service layer's error codes, the kinds [errors.HTTPStatus] maps.
const (
	ErrCodeNotFound        = errors.CodeNotFound
	ErrCodeDuplicated      = errors.CodeDuplicated
	ErrCodeLimit           = errors.CodeLimit
	ErrCodeInvalid         = errors.CodeInvalid
	ErrCodePayment         = errors.CodePayment
	ErrCodeUnauthorized    = errors.CodeUnauthorized
	ErrCodeForbidden       = errors.CodeForbidden
	ErrCodeStore           = errors.CodeStore
	ErrCodeNotImplemented  = errors.CodeNotImplemented
	ErrCodeConflict        = errors.CodeConflict
	ErrCodeLocked          = errors.CodeLocked
	ErrCodeInternal        = errors.CodeInternal
	ErrCodeTooManyRequests = errors.CodeTooManyRequests
	ErrCodeUnavailable     = errors.CodeUnavailable
)

// ErrDataNotFound structure should be used to add errors.Data to an error when the resource is not found.
type ErrDataNotFound struct {
	// ID is the identifier of the resource.
	ID string
}

// ErrDataLimit structure should be used to add errors.Data to an error when the resource is reached the limit.
type ErrDataLimit struct {
	// Limit is the max number of resources.
	Limit int
}

// ErrDataInvalid structure should be used to add errors.Data to an error when the resource is invalid.
type ErrDataInvalid struct {
	// Data is a key-value map of the invalid fields. key must be the field name what is invalid and value must be the
	// value of the field.
	Data map[string]any
}

// The service layer's failures. Each carries a layer and a code that the route layer maps to
// an HTTP status, so a service never chooses a status itself.
var (
	ErrReport                          = errors.New("report error", ErrLayer, ErrCodeInvalid)
	ErrPaymentRequired                 = errors.New("payment required", ErrLayer, ErrCodePayment)
	ErrBillingNotAvailable             = errors.New("billing not available", ErrLayer, ErrCodeInvalid)
	ErrFirewallBlocked                 = errors.New("firewall blocked the connection", ErrLayer, ErrCodeForbidden)
	ErrLicenseBlocked                  = errors.New("license blocked the connection", ErrLayer, ErrCodePayment)
	ErrLicenseNotAuthorized            = errors.New("license does not authorize this service", ErrLayer, ErrCodePayment)
	ErrLicenseHostNotAllowed           = errors.New("license does not allow devices under this host", ErrLayer, ErrCodePayment)
	ErrBillingBlocked                  = errors.New("billing blocked the connection", ErrLayer, ErrCodePayment)
	ErrNotFound                        = errors.New("not found", ErrLayer, ErrCodeNotFound)
	ErrBadRequest                      = errors.New("bad request", ErrLayer, ErrCodeInvalid)
	ErrForbidden                       = errors.New("forbidden", ErrLayer, ErrCodeForbidden)
	ErrUserNotFound                    = errors.New("user not found", ErrLayer, ErrCodeNotFound)
	ErrUserSessionNotFound             = errors.New("user session not found", ErrLayer, ErrCodeNotFound)
	ErrUserSessionCreate               = errors.New("user session could not be stored", ErrLayer, ErrCodeStore)
	ErrUserOwnsNamespace               = errors.New("user still has a owned namespace", ErrLayer, ErrCodeForbidden)
	ErrUserInvalid                     = errors.New("user invalid", ErrLayer, ErrCodeInvalid)
	ErrUserDuplicated                  = errors.New("user duplicated", ErrLayer, ErrCodeDuplicated)
	ErrUserPasswordInvalid             = errors.New("user password invalid", ErrLayer, ErrCodeInvalid)
	ErrUserPasswordNotMatch            = errors.New("user password does not match to the current password", ErrLayer, ErrCodeForbidden)
	ErrFactorLockedOut                 = errors.New("too many wrong attempts", ErrLayer, ErrCodeTooManyRequests)
	ErrFactorCheckUnavailable          = errors.New("unable to check the factor", ErrLayer, ErrCodeInternal)
	ErrSignInCheckUnavailable          = errors.New("unable to check the sign-in lockout", ErrLayer, ErrCodeUnavailable)
	ErrUserNotConfirmed                = errors.New("user not confirmed", ErrLayer, ErrCodeForbidden)
	ErrUserAwaitingApproval            = errors.New("user awaiting approval", ErrLayer, ErrCodeLocked)
	ErrUserUpdate                      = errors.New("user update", ErrLayer, ErrCodeStore)
	ErrUserCreate                      = errors.New("user creation failed", ErrLayer, ErrCodeInvalid)
	ErrUserGetToken                    = errors.New("user failed to get token", ErrLayer, ErrCodeNotFound)
	ErrNamespaceNotFound               = errors.New("namespace not found", ErrLayer, ErrCodeNotFound)
	ErrNamespaceList                   = errors.New("namespace member list", ErrLayer, ErrCodeNotFound)
	ErrNamespaceDuplicated             = errors.New("namespace duplicated", ErrLayer, ErrCodeDuplicated)
	ErrNamespaceMemberNotFound         = errors.New("member not found", ErrLayer, ErrCodeNotFound)
	ErrNamespaceMemberDuplicated       = errors.New("member duplicated", ErrLayer, ErrCodeDuplicated)
	ErrNamespaceCreateStore            = errors.New("namespace create store", ErrLayer, ErrCodeStore)
	ErrNamespaceInstanceProtected      = errors.New("namespace is bound to the instance and cannot be deleted", ErrLayer, ErrCodeConflict)
	ErrNamespaceNotLegacy              = errors.New("namespace is not legacy", ErrLayer, ErrCodeConflict)
	ErrNamespaceLegacy                 = errors.New("namespace is legacy", ErrLayer, ErrCodeForbidden)
	ErrNamespaceSingle                 = errors.New("instance does not support multi-tenancy", ErrLayer, ErrCodeConflict)
	ErrMaxTagReached                   = errors.New("tag limit reached", ErrLayer, ErrCodeLimit)
	ErrDuplicateTagName                = errors.New("tag duplicated", ErrLayer, ErrCodeDuplicated)
	ErrTagNameNotFound                 = errors.New("tag not found", ErrLayer, ErrCodeNotFound)
	ErrNoTags                          = errors.New("no tags has found", ErrLayer, ErrCodeNotFound)
	ErrTagInUse                        = errors.New("tag in use", ErrLayer, ErrCodeConflict)
	ErrTagSystem                       = errors.New("system tag is read-only", ErrLayer, ErrCodeForbidden)
	ErrTagSelectedTwice                = errors.New("tag selected twice", ErrLayer, ErrCodeInvalid)
	ErrDeviceNotFound                  = errors.New("device not found", ErrLayer, ErrCodeNotFound)
	ErrDeviceNotOwned                  = errors.New("device not owned by the member", ErrLayer, ErrCodeInvalid)
	ErrDeviceLoginCodeNotFound         = errors.New("device login code not found", ErrLayer, ErrCodeNotFound)
	ErrDevicePairingCodeNotFound       = errors.New("device pairing code not found", ErrLayer, ErrCodeNotFound)
	ErrSSHApprovalCodeNotFound         = errors.New("ssh approval code not found", ErrLayer, ErrCodeNotFound)
	ErrDeviceInvalid                   = errors.New("device invalid", ErrLayer, ErrCodeInvalid)
	ErrDeviceDuplicated                = errors.New("device duplicated", ErrLayer, ErrCodeDuplicated)
	ErrDeviceLimit                     = errors.New("device limit reached", ErrLayer, ErrCodePayment)
	ErrDeviceBillingBlocked            = errors.New("the namespace's subscription blocks new devices", ErrLayer, ErrCodePayment)
	ErrDeviceLicenseLimit              = errors.New("device license limit reached", ErrLayer, ErrCodePayment)
	ErrDeviceStatusAccepted            = errors.New("device status accepted", ErrLayer, ErrCodeInvalid)
	ErrDeviceNotPending                = errors.New("device is no longer pending", ErrLayer, ErrCodeConflict)
	ErrDeviceMACConnected              = errors.New("another device with this MAC address is connected", ErrLayer, ErrCodeDuplicated)
	ErrDeviceKeyConnected              = errors.New("another device with this device key is connected", ErrLayer, ErrCodeDuplicated)
	ErrDeviceReplaceForbidden          = errors.New("accepting the device replaces an offline device with the same identity, which needs permission to remove devices", ErrLayer, ErrCodeForbidden)
	ErrDeviceReplaceUnconfirmed        = errors.New("accepting the device replaces an offline device with the same identity and deletes its record", ErrLayer, ErrCodeConflict)
	ErrDeviceCreate                    = errors.New("device create", ErrLayer, ErrCodeStore)
	ErrNamespaceTagLimitReached        = errors.New("namespace tag limit reached", ErrLayer, ErrCodeLimit)
	ErrMaxDeviceCountReached           = errors.New("maximum number of accepted devices reached", ErrLayer, ErrCodeLimit)
	ErrPublicKeyDuplicated             = errors.New("public key duplicated", ErrLayer, ErrCodeDuplicated)
	ErrPublicKeyNotFound               = errors.New("public key not found", ErrLayer, ErrCodeNotFound)
	ErrPublicKeyDataInvalid            = errors.New("public key data invalid", ErrLayer, ErrCodeInvalid)
	ErrPublicKeyLimitReached           = errors.New("public key limit reached", ErrLayer, ErrCodeLimit)
	ErrAccessPolicyLimitReached        = errors.New("access policy limit reached", ErrLayer, ErrCodeLimit)
	ErrAccessPolicyNotFound            = errors.New("access policy not found", ErrLayer, ErrCodeNotFound)
	ErrAccessPolicyInvalidField        = errors.New("access policy field is invalid", ErrLayer, ErrCodeInvalid)
	ErrSSHIdentityNotFound             = errors.New("ssh identity not found", ErrLayer, ErrCodeNotFound)
	ErrSSHIdentityDuplicated           = errors.New("ssh identity duplicated", ErrLayer, ErrCodeDuplicated)
	ErrSSHIdentityInvalid              = errors.New("ssh identity public key invalid", ErrLayer, ErrCodeInvalid)
	ErrSSHIdentityLimitReached         = errors.New("ssh identity limit reached", ErrLayer, ErrCodeLimit)
	ErrTokenSigned                     = errors.New("token signed", ErrLayer, ErrCodeInvalid)
	ErrSessionNotFound                 = errors.New("session not found", ErrLayer, ErrCodeNotFound)
	ErrAuthInvalid                     = errors.New("auth invalid", ErrLayer, ErrCodeInvalid)
	ErrAuthUnathorized                 = errors.New("auth unauthorized", ErrLayer, ErrCodeUnauthorized)
	ErrNamespaceLimitReached           = errors.New("namespace limit reached", ErrLayer, ErrCodeLimit)
	ErrNamespaceCreationIsForbidden    = errors.New("namespace creation not permitted for user", ErrLayer, ErrCodeForbidden)
	ErrBillingReportNamespaceDelete    = errors.New("billing report namespace delete", ErrLayer, ErrCodePayment)
	ErrBillingReportFailed             = errors.New("billing report failed", ErrLayer, ErrCodeInternal)
	ErrBillingEvaluate                 = errors.New("billing evaluate", ErrLayer, ErrCodeInternal)
	ErrAPIKeyNotFound                  = errors.New("APIKey not found", ErrLayer, ErrCodeNotFound)
	ErrAPIKeyDuplicated                = errors.New("APIKey duplicated", ErrLayer, ErrCodeDuplicated)
	ErrAPIKeyRenameForbidden           = errors.New("an MCP connection keeps its name", ErrLayer, ErrCodeForbidden)
	ErrInstanceAPIKeyNotFound          = errors.New("InstanceAPIKey not found", ErrLayer, ErrCodeNotFound)
	ErrInstanceAPIKeyDuplicated        = errors.New("InstanceAPIKey duplicated", ErrLayer, ErrCodeDuplicated)
	ErrProvisioningKeyNotFound         = errors.New("ProvisioningKey not found", ErrLayer, ErrCodeNotFound)
	ErrProvisioningKeyDuplicated       = errors.New("ProvisioningKey duplicated", ErrLayer, ErrCodeDuplicated)
	ErrProvisioningKeyForbidden        = errors.New("the legacy provisioning key cannot be modified", ErrLayer, ErrCodeForbidden)
	ErrDeviceSelectorOutOfReach        = errors.New("a rule the caller cannot edit selects devices by this", ErrLayer, ErrCodeForbidden)
	ErrProvisioningKeyInvalidField     = errors.New("provisioning key field is invalid", ErrLayer, ErrCodeInvalid)
	ErrProvisioningKeyExhausted        = errors.New("provisioning key usage limit reached", ErrLayer, ErrCodeLimit)
	ErrAuthForbidden                   = errors.New("user is authenticated but cannot access this resource", ErrLayer, ErrCodeForbidden)
	ErrRoleForbidden                   = errors.New("role is forbidden", ErrLayer, ErrCodeForbidden)
	ErrSetupCompleted                  = errors.New("setup has already been completed", ErrLayer, ErrCodeConflict)
	ErrAuthMethodNotAllowed            = errors.New("auth method not allowed", ErrLayer, ErrCodeNotImplemented)
	ErrAuthDeviceNoIdentityAndHostname = errors.New("device doesn't have identity neither hostname defined", ErrLayer, ErrCodeInvalid)
	ErrAuthNamespaceLegacy             = errors.New("this namespace accepts only TENANT_ID", ErrLayer, ErrCodeForbidden)
	ErrAuthDeviceNoIdentity            = errors.New("device doesn't have identity defined", ErrLayer, ErrCodeInvalid)
	ErrDeviceKeyVerificationRefused    = errors.New("device key verification refused", ErrLayer, ErrCodeForbidden)
)

// NewErrAuthMethodNotAllowed reports that method is not among those the instance accepts.
func NewErrAuthMethodNotAllowed(method string) error {
	return errors.Wrap(ErrAuthMethodNotAllowed, stderrors.New("method"+method+"not allowed"))
}

// NewErrNotFound returns an error with the ErrDataNotFound and wrap an error.
func NewErrNotFound(err error, id string, next error) error {
	return errors.Wrap(errors.WithData(err, ErrDataNotFound{ID: id}), next)
}

// NewErrInvalid returns an error with the ErrDataInvalid and wrap an error.
func NewErrInvalid(err error, data map[string]any, next error) error {
	return errors.Wrap(errors.WithData(err, ErrDataInvalid{Data: data}), next)
}

// NewErrDuplicated returns an error naming the already-taken request field(s), e.g. ["email"], and
// wrap an error.
func NewErrDuplicated(err error, conflicts []string, next error) error {
	fields := make(map[string]string, len(conflicts))
	for _, field := range conflicts {
		fields[field] = "duplicated"
	}

	return errors.Wrap(errors.WithData(err, errors.InvalidFields{Fields: fields}), next)
}

// NewErrLimit returns an error with the ErrDataLimit and wrap an error.
func NewErrLimit(err error, limit int, next error) error {
	return errors.Wrap(errors.WithData(err, ErrDataLimit{Limit: limit}), next)
}

// NewErrStore return an error to be used when the main store function fails.
//
// A service can make n calls to store's function, but each service has your main action; what it was made to do. For
// this case, to use when the main store's function fails, this error was intended to be used.
func NewErrStore(err error, data any, next error) error {
	return errors.Wrap(errors.WithData(err, data), next)
}

// NewErrUnathorized returns a error to be used when the access to a resource is not authorized.
func NewErrUnathorized(err error, next error) error {
	return errors.Wrap(err, next)
}

// NewErrRequest wraps err as a malformed-request failure, with next as its cause.
func NewErrRequest(err error, next error) error {
	return errors.Wrap(err, next)
}

// NewErrForbidden return a error to be used when the access to a resource is forbidden.
func NewErrForbidden(err error, next error) error {
	return errors.Wrap(err, next)
}

// NewErrNamespaceNotFound returns an error when the namespace is not found.
func NewErrNamespaceNotFound(id string, next error) error {
	return NewErrNotFound(ErrNamespaceNotFound, id, next)
}

// NewErrUserSessionNotFound returns an error when the caller has no session with id.
func NewErrUserSessionNotFound(id string, next error) error {
	return NewErrNotFound(ErrUserSessionNotFound, id, next)
}

// NewErrUserSessionCreate returns an error when a sign-in's session could not be stored.
func NewErrUserSessionCreate(userID string, next error) error {
	return NewErrStore(ErrUserSessionCreate, userID, next)
}

// NewErrAPIKeyNotFound returns an error when the APIKey is not found.
func NewErrAPIKeyNotFound(name string, next error) error {
	return NewErrNotFound(ErrAPIKeyNotFound, name, next)
}

// NewErrAPIKeyInvalid reports that the named API key did not authenticate. It deliberately
// yields the same failure as a wrong password, so a caller cannot tell one from the other.
func NewErrAPIKeyInvalid(name string) error {
	return NewErrAuthInvalid(map[string]any{"api-key": name}, nil)
}

// NewErrAPIKeyRenameForbidden returns an error when a request renames an mcp API key.
func NewErrAPIKeyRenameForbidden() error {
	return NewErrForbidden(ErrAPIKeyRenameForbidden, nil)
}

// NewErrAPIKeyDuplicated returns an error when the APIKey name is duplicated.
func NewErrAPIKeyDuplicated(conflicts []string) error {
	return NewErrDuplicated(ErrAPIKeyDuplicated, conflicts, nil)
}

// NewErrInstanceAPIKeyNotFound returns an error when the instance API key is not found.
func NewErrInstanceAPIKeyNotFound(name string, next error) error {
	return NewErrNotFound(ErrInstanceAPIKeyNotFound, name, next)
}

// NewErrInstanceAPIKeyInvalid reports that an instance API key did not authenticate. It carries no
// detail about which check failed, so a caller cannot tell an unknown key from an expired one or
// from one whose creator was demoted.
func NewErrInstanceAPIKeyInvalid(name string) error {
	return NewErrAuthInvalid(map[string]any{"instance-api-key": name}, nil)
}

// NewErrInstanceAPIKeyDuplicated returns an error when the instance API key name is taken.
func NewErrInstanceAPIKeyDuplicated(conflicts []string) error {
	return NewErrDuplicated(ErrInstanceAPIKeyDuplicated, conflicts, nil)
}

// NewErrProvisioningKeyNotFound returns an error when the ProvisioningKey is not found.
func NewErrProvisioningKeyNotFound(name string, next error) error {
	return NewErrNotFound(ErrProvisioningKeyNotFound, name, next)
}

// NewErrProvisioningKeyDuplicated returns an error when the ProvisioningKey name is duplicated.
func NewErrProvisioningKeyDuplicated(conflicts []string) error {
	return NewErrDuplicated(ErrProvisioningKeyDuplicated, conflicts, nil)
}

// NewErrProvisioningKeyForbidden returns an error when a provisioning key cannot be modified: a system-managed
// key, or a revoked (terminal) key that is edited.
func NewErrProvisioningKeyForbidden() error {
	return NewErrForbidden(ErrProvisioningKeyForbidden, nil)
}

// ErrDataLockout carries when a lockout ends, as a Unix timestamp in seconds, or 0 when the attempt
// was refused for running alongside another one rather than for a lockout.
type ErrDataLockout struct {
	Until int64 `json:"until"`
}

// NewErrFactorLockedOut reports [ErrFactorLockedOut] for a password or code refused unchecked, or
// whose wrong guess started a lockout, ending at until.
func NewErrFactorLockedOut(until int64) error {
	return errors.WithData(ErrFactorLockedOut, ErrDataLockout{Until: until})
}

// NewErrFactorCheckUnavailable reports [ErrFactorCheckUnavailable], wrapping the failure that kept
// a password or code from being checked.
func NewErrFactorCheckUnavailable(next error) error {
	return errors.Wrap(ErrFactorCheckUnavailable, next)
}

// NewErrSignInCheckUnavailable reports [ErrSignInCheckUnavailable], wrapping the cache failure that
// kept the sign-in lockout from being read.
func NewErrSignInCheckUnavailable(next error) error {
	return errors.Wrap(ErrSignInCheckUnavailable, next)
}

// NewErrInvalidFields tags an error with the offending request field(s) and why each was rejected,
// so the HTTP error handler can answer with a per-field body.
func NewErrInvalidFields(err error, fields map[string]string) error {
	return errors.WithData(err, errors.InvalidFields{Fields: fields})
}

// NewErrAccessPolicyInvalidField returns a bad-request error tagging access policy field(s) with a
// human-readable reason, retrievable by the route from the error's Data.
func NewErrAccessPolicyInvalidField(fields map[string]string) error {
	return NewErrInvalidFields(ErrAccessPolicyInvalidField, fields)
}

// NewErrProvisioningKeyInvalidField returns a bad-request error tagging provisioning key field(s) with a
// human-readable reason, retrievable by the route from the error's Data.
func NewErrProvisioningKeyInvalidField(fields map[string]string) error {
	return NewErrInvalidFields(ErrProvisioningKeyInvalidField, fields)
}

// NewErrTagEmpty returns an error when the none tag is found.
func NewErrTagEmpty(tenant string, next error) error {
	return NewErrNotFound(ErrNoTags, tenant, next)
}

// NewErrTagNotFound returns an error when the tag is not found.
func NewErrTagNotFound(tag string, next error) error {
	return NewErrNotFound(ErrTagNameNotFound, tag, next)
}

// NewErrTagLimit returns an error when a device already holds limit tags and may take no more.
func NewErrTagLimit(limit int, next error) error {
	return NewErrLimit(ErrMaxTagReached, limit, next)
}

// NewErrTagDuplicated returns an error when the tag is duplicated. conflicts names the request
// field(s) already taken, e.g. ["name"].
func NewErrTagDuplicated(conflicts []string, next error) error {
	return NewErrDuplicated(ErrDuplicateTagName, conflicts, next)
}

// NewErrDeviceSelectorOutOfReach returns the refusal a caller gets for moving a tag on or off a
// device, or renaming a device, when that changes which devices a rule selects and its role may not
// edit the rule, and for renaming a tag that such a rule holds.
func NewErrDeviceSelectorOutOfReach() error {
	return NewErrForbidden(ErrDeviceSelectorOutOfReach, nil)
}

// NewErrTagSystem returns the refusal a caller gets for renaming, deleting, attaching or
// detaching the system tag name, or for naming it in a rule that selects devices.
func NewErrTagSystem(name string) error {
	return NewErrForbidden(ErrTagSystem, errors.New(name, ErrLayer, ErrCodeForbidden))
}

// NewErrTagSelectedTwice returns the refusal a rule that selects devices, or a provisioning key,
// gets for naming the tag name in more than one entry. The tags field carries the name.
func NewErrTagSelectedTwice(name string) error {
	return NewErrInvalidFields(ErrTagSelectedTwice, map[string]string{"tags": name})
}

// NewErrTagInUse returns the conflict a tag delete gets while holders hold the tag, each described
// as `public key "name"`, `access policy "name"`, `provisioning key "name"` or in the form a
// [DeviceSelectorSource] names, such as the enterprise build's `firewall rule "<id>"`. The name field
// carries only that comma-separated list, so the client writes the sentence around it.
func NewErrTagInUse(holders []string) error {
	return NewErrInvalidFields(ErrTagInUse, map[string]string{"name": strings.Join(holders, ", ")})
}

// NewErrUserNotFound returns an error when the user is not found.
func NewErrUserNotFound(id string, next error) error {
	return NewErrNotFound(ErrUserNotFound, id, next)
}

// NewErrUserCreate returns an error when creating a user failed.
func NewErrUserCreate(next error) error {
	return NewErrInvalid(ErrUserCreate, nil, next)
}

// NewErrUserGetToken returns an error when minting a user auth token failed.
func NewErrUserGetToken(id string, next error) error {
	return NewErrNotFound(ErrUserGetToken, id, next)
}

// NewErrUserInvalid returns an error when the user is invalid.
func NewErrUserInvalid(data map[string]any, next error) error {
	return NewErrInvalid(ErrUserInvalid, data, next)
}

// NewErrUserDuplicated returns an error when the user is duplicated.
func NewErrUserDuplicated(values []string, next error) error {
	return NewErrDuplicated(ErrUserDuplicated, values, next)
}

// UserConflict maps a store error from writing a user. When err is [store.ErrDuplicate] it returns
// the taken field, or none when the store could not name one, and [NewErrUserDuplicated] naming
// them. For any other err, nil included, it returns nil and nil.
func UserConflict(err error) ([]string, error) {
	if !stderrors.Is(err, store.ErrDuplicate) {
		return nil, nil
	}

	fields := []string{}
	if field, ok := store.DuplicatedField(err); ok {
		fields = append(fields, field)
	}

	return fields, NewErrUserDuplicated(fields, err)
}

// NewErrUserPasswordInvalid returns an error when the user's password is invalid.
func NewErrUserPasswordInvalid(next error) error {
	return NewErrInvalid(ErrUserPasswordInvalid, nil, next)
}

// NewErrUserPasswordNotMatch returns an error when the user's password doesn't match with the current password.
func NewErrUserPasswordNotMatch(next error) error {
	return NewErrForbidden(ErrUserPasswordNotMatch, next)
}

// NewErrPublicKeyNotFound returns an error when the public key is not found.
func NewErrPublicKeyNotFound(id string, next error) error {
	return NewErrNotFound(ErrPublicKeyNotFound, id, next)
}

// NewErrAccessPolicyNotFound returns an error when the access policy is not found.
func NewErrAccessPolicyNotFound(id string, next error) error {
	return NewErrNotFound(ErrAccessPolicyNotFound, id, next)
}

// NewErrSSHIdentityNotFound returns an error when the SSH identity is not found.
func NewErrSSHIdentityNotFound(id string, next error) error {
	return NewErrNotFound(ErrSSHIdentityNotFound, id, next)
}

// NewErrSSHIdentityDuplicated returns an error when the fingerprint is already
// enrolled to another identity in the namespace.
func NewErrSSHIdentityDuplicated(fingerprint string, next error) error {
	return NewErrDuplicated(ErrSSHIdentityDuplicated, []string{fingerprint}, next)
}

// NewErrSSHIdentityInvalid returns an error when the provided public key cannot
// be parsed.
func NewErrSSHIdentityInvalid(data string, next error) error {
	return NewErrInvalid(ErrSSHIdentityInvalid, map[string]any{"data": data}, next)
}

// NewErrPublicKeyDuplicated returns an error when the public key is duplicated.
func NewErrPublicKeyDuplicated(values []string, next error) error {
	return NewErrDuplicated(ErrPublicKeyDuplicated, values, next)
}

// NewErrAccessPolicyLimitReached returns an error when a namespace already holds limit access
// policies.
func NewErrAccessPolicyLimitReached(limit int, next error) error {
	return NewErrLimit(ErrAccessPolicyLimitReached, limit, next)
}

// NewErrPublicKeyLimitReached returns an error when a namespace already holds limit public keys.
func NewErrPublicKeyLimitReached(limit int, next error) error {
	return NewErrLimit(ErrPublicKeyLimitReached, limit, next)
}

// NewErrPublicKeyDataInvalid returns an error when the public key data is invalid.
func NewErrPublicKeyDataInvalid(value []byte, next error) error {
	return NewErrInvalid(ErrPublicKeyDataInvalid, map[string]any{"Data": value}, next)
}

// NewErrDeviceNotFound returns an error when the device is not found.
func NewErrDeviceNotFound(id models.UID, next error) error {
	return NewErrNotFound(ErrDeviceNotFound, string(id), next)
}

// NewErrDeviceLoginCodeNotFound returns an error when the device login code is not found,
// expired, or the requesting user is not a member of the device's namespace. All three
// cases collapse into the same error to avoid leaking the existence of a code.
func NewErrDeviceLoginCodeNotFound(code string, next error) error {
	return NewErrNotFound(ErrDeviceLoginCodeNotFound, code, next)
}

// NewErrDeviceNotOwned returns an error when a request names a device as the member's own and the
// member does not own it.
func NewErrDeviceNotOwned(next error) error {
	return NewErrInvalid(ErrDeviceNotOwned, nil, next)
}

// NewErrDevicePairingCodeNotFound returns an error when the device pairing code is not
// found, expired, or not claimable. All cases collapse into the same error to avoid
// leaking the existence of a code.
func NewErrDevicePairingCodeNotFound(code string, next error) error {
	return NewErrNotFound(ErrDevicePairingCodeNotFound, code, next)
}

// NewErrSSHApprovalCodeNotFound returns an error when an SSH approval code is not
// found, expired, or no longer pending. All cases collapse into the same error
// to avoid leaking the existence of a code.
func NewErrSSHApprovalCodeNotFound(code string, next error) error {
	return NewErrNotFound(ErrSSHApprovalCodeNotFound, code, next)
}

// NewErrSessionNotFound returns an error when the session is not found.
func NewErrSessionNotFound(id models.UID, next error) error {
	return NewErrNotFound(ErrSessionNotFound, string(id), next)
}

// NewErrNamespaceList return an error to be used when cannot list namespaces.
func NewErrNamespaceList(next error) error {
	return NewErrInvalid(ErrNamespaceList, nil, next)
}

// NewErrNamespaceInstanceProtected returns an error to be used when deleting the namespace bound
// to the instance is refused (single-namespace Community deployments).
func NewErrNamespaceInstanceProtected(next error) error {
	return errors.Wrap(ErrNamespaceInstanceProtected, next)
}

// NewErrNamespaceSingle returns an error to be used when creating a namespace is refused because
// the instance is bound to a single namespace (single-namespace Community deployments).
func NewErrNamespaceSingle(next error) error {
	return errors.Wrap(ErrNamespaceSingle, next)
}

// NewErrNamespaceNotLegacy returns an error when upgrading a namespace that is already new.
func NewErrNamespaceNotLegacy(tenantID string, next error) error {
	return errors.Wrap(errors.WithData(ErrNamespaceNotLegacy, tenantID), next)
}

// NewErrNamespaceLegacy returns an error when a legacy namespace is asked for something only a
// new namespace has: provisioning keys and device pairing.
func NewErrNamespaceLegacy(tenantID string) error {
	return NewErrForbidden(errors.WithData(ErrNamespaceLegacy, tenantID), nil)
}

// NewErrNamespaceDuplicated returns an error to be used when the namespace is duplicated.
func NewErrNamespaceDuplicated(next error) error {
	return NewErrDuplicated(ErrNamespaceDuplicated, nil, next)
}

// NewErrNamespaceCreateStore returns an error to be used when the store function that create a namespace fails.
func NewErrNamespaceCreateStore(next error) error {
	return NewErrStore(ErrNamespaceCreateStore, nil, next)
}

// NewErrNamespaceMemberNotFound returns an error to be used when the namespace member is not found.
func NewErrNamespaceMemberNotFound(id string, next error) error {
	return NewErrNotFound(ErrNamespaceMemberNotFound, id, next)
}

// NewErrNamespaceMemberDuplicated returns an error to be used when the namespace member already exist in the namespace.
func NewErrNamespaceMemberDuplicated(id string, next error) error {
	return NewErrDuplicated(ErrNamespaceMemberDuplicated, []string{id}, next)
}

// NewErrDeviceInvalid returns an error to be used when the device data is invalid.
func NewErrDeviceInvalid(data map[string]any, next error) error {
	return NewErrInvalid(ErrDeviceInvalid, data, next)
}

// NewErrDeviceDuplicated returns an error to be used when the device already exist in the namespace.
func NewErrDeviceDuplicated(name string, next error) error {
	return NewErrDuplicated(ErrDeviceDuplicated, []string{name}, next)
}

// NewErrDeviceLimit returns an error to be used when the device limit is reached.
func NewErrDeviceLimit(limit int, next error) error {
	return NewErrLimit(ErrDeviceLimit, limit, next)
}

// NewErrSSHIdentityLimitReached returns an error when a principal already holds limit live SSH
// identities in a namespace.
func NewErrSSHIdentityLimitReached(limit int, next error) error {
	return NewErrLimit(ErrSSHIdentityLimitReached, limit, next)
}

// NewErrNamespaceTagLimitReached returns an error when a namespace already holds limit tags and may
// take no more.
func NewErrNamespaceTagLimitReached(limit int, next error) error {
	return NewErrLimit(ErrNamespaceTagLimitReached, limit, next)
}

// NewErrDeviceMACConnected returns the error an accept gets when it would merge away an accepted
// device with the same MAC whose agent is still connected. The accept changes nothing. The conflict
// is reported on the "identity.mac" field, a key no device name can take, so a client tells it apart
// from the duplicated-name conflict, which is keyed by the name itself.
func NewErrDeviceMACConnected(next error) error {
	return NewErrDuplicated(ErrDeviceMACConnected, []string{"identity.mac"}, next)
}

// NewErrDeviceKeyConnected returns the error an accept gets when no accepted device reports the same
// MAC and the only accepted device holding the same device key, which the accept would merge away,
// has its agent still connected. When two or more accepted devices hold the key, none is matched and
// this error is not returned. The accept changes nothing. The conflict is reported on the
// "public_key" field, a key no device name can take, so a client tells it apart from the
// duplicated-name and the MAC conflicts.
func NewErrDeviceKeyConnected(next error) error {
	return NewErrDuplicated(ErrDeviceKeyConnected, []string{"public_key"}, next)
}

// NewErrDeviceReplaceForbidden returns the refusal an accept gets when it would replace an offline
// accepted device with the same identity or, when none has it, the same device key, and the accept
// may not: the caller lacks permission to
// remove devices, or the provisioning key does not replace offline devices. The accept changes
// nothing.
func NewErrDeviceReplaceForbidden() error {
	return NewErrForbidden(ErrDeviceReplaceForbidden, nil)
}

// NewErrDeviceReplaceUnconfirmed returns the conflict an accept gets when it would replace the
// offline device named name, matched by identity or by device key, and the request did not confirm
// the replacement. The name is carried on
// the "replace" field, the request field that confirms it.
func NewErrDeviceReplaceUnconfirmed(name string) error {
	return NewErrInvalidFields(ErrDeviceReplaceUnconfirmed, map[string]string{"replace": name})
}

// NewErrDeviceNotPending returns ErrDeviceNotPending, a conflict for a decision that arrives after the
// device left pending.
func NewErrDeviceNotPending() error {
	return errors.Wrap(ErrDeviceNotPending, nil)
}

// NewErrDeviceStatusAccepted returns an error to be used when the device's status is accepted.
func NewErrDeviceStatusAccepted(next error) error {
	return NewErrInvalid(ErrDeviceStatusAccepted, map[string]any{"status": "accepted"}, next)
}

// NewErrTokenSigned returns an error to be used when the token signed fails.
func NewErrTokenSigned(err error) error {
	return NewErrInvalid(ErrTokenSigned, nil, err)
}

// NewErrUserNotConfirmed returns an error to be used when the user is not confirmed.
func NewErrUserNotConfirmed(err error) error {
	return NewErrForbidden(ErrUserNotConfirmed, err)
}

// NewErrUserAwaitingApproval returns an error to be used when a completed account is still
// waiting for an administrator's approval and therefore can't sign in yet.
func NewErrUserAwaitingApproval(err error) error {
	return errors.Wrap(ErrUserAwaitingApproval, err)
}

// NewErrAuthInvalid returns a error to be used when the auth data is invalid.
func NewErrAuthInvalid(data map[string]any, err error) error {
	return NewErrInvalid(ErrAuthInvalid, data, err)
}

// NewErrUserUpdate returns a error to be used when the user update fails.
func NewErrUserUpdate(user *models.User, err error) error {
	return NewErrStore(ErrUserUpdate, user, err)
}

// NewErrDeviceCreate returns a error to be used when the device create fails.
func NewErrDeviceCreate(device models.Device, err error) error {
	return NewErrStore(ErrDeviceCreate, device, err)
}

// NewErrAuthUnathorized returns a error to be used when the auth is unauthorized.
func NewErrAuthUnathorized(err error) error {
	return NewErrUnathorized(ErrAuthUnathorized, err)
}

// NewErrBadRequest returns a error to be used when the auth is unauthorized.
func NewErrBadRequest(err error) error {
	return NewErrRequest(ErrBadRequest, err)
}

// NewErrNamespaceLimitReached a error to be used when the user namespace limit number is reached.
func NewErrNamespaceLimitReached(limit int, err error) error {
	return NewErrLimit(ErrNamespaceLimitReached, limit, err)
}

// NewErrNamespaceCreationIsForbidden a error, since user have no permition to add a new namespace
func NewErrNamespaceCreationIsForbidden(limit int, err error) error {
	return NewErrLimit(ErrNamespaceCreationIsForbidden, limit, err)
}

// NewErrBillingReportNamespaceDelete wraps a failed billing report. It returns
// ErrBillingReportNamespaceDelete (HTTP 402) when billing refused the action, i.e. next is
// ErrPaymentRequired, and ErrBillingReportFailed (HTTP 500) when billing failed to answer, such as
// a payment gateway error or a missing billing provider.
func NewErrBillingReportNamespaceDelete(next error) error {
	if !errors.Is(next, ErrPaymentRequired) {
		return NewErrInvalid(ErrBillingReportFailed, nil, next)
	}

	return NewErrInvalid(ErrBillingReportNamespaceDelete, nil, next)
}

// NewErrBillingEvaluate reports that billing could not be consulted.
func NewErrBillingEvaluate(next error) error {
	return NewErrInvalid(ErrBillingEvaluate, nil, next)
}

// NewErrDeviceMaxDevicesReached reports that the namespace already holds count devices.
func NewErrDeviceMaxDevicesReached(count int) error {
	return NewErrLimit(ErrMaxDeviceCountReached, count, nil)
}

// NewErrAuthForbidden reports that the caller is authenticated but not permitted.
func NewErrAuthForbidden() error {
	return NewErrForbidden(ErrAuthForbidden, nil)
}

// NewErrRoleForbidden reports that the caller's namespace role is too low for the action.
func NewErrRoleForbidden() error {
	return NewErrForbidden(ErrRoleForbidden, nil)
}

// NewErrSetupCompleted reports that the instance is already set up, so setup cannot run again.
// It carries ErrCodeConflict so the echo handler maps it to HTTP 409.
func NewErrSetupCompleted() error {
	return errors.Wrap(ErrSetupCompleted, nil)
}

// NewErrAuthNamespaceLegacy reports that an unknown device offered a provisioning key or a pairing
// to a legacy namespace, which enrolls by tenant alone. It is a 403 rather than a 400 so an agent
// in the field keeps retrying with backoff instead of exiting.
func NewErrAuthNamespaceLegacy() error {
	return NewErrForbidden(ErrAuthNamespaceLegacy, nil)
}

// NewErrAuthDeviceNoIdentityAndHostname reports that a device offered neither a MAC nor a
// hostname, leaving nothing to identify it by.
func NewErrAuthDeviceNoIdentityAndHostname() error {
	return NewErrInvalid(ErrAuthDeviceNoIdentityAndHostname, map[string]any{}, nil)
}

// NewErrAuthDeviceNoIdentity reports that a device offered no MAC address.
func NewErrAuthDeviceNoIdentity() error {
	return NewErrInvalid(ErrAuthDeviceNoIdentity, map[string]any{"identity": true}, nil)
}

// NewErrDeviceKeyVerificationRefused reports a device authentication refused for its device key: a
// signature or challenge that is missing or sent alone, a challenge this server did not issue or
// that is malformed, one outside its window, or a signature that does not verify.
func NewErrDeviceKeyVerificationRefused() error {
	return NewErrForbidden(ErrDeviceKeyVerificationRefused, nil)
}
