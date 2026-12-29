package validator

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"math"
	"regexp"

	"github.com/go-playground/validator/v10"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/pairingcode"
)

// Use [Validator.StructWithFields] to identify the fields that failed validation.
var (
	ErrStructureInvalid = errors.New("invalid structure")
	ErrVarInvalid       = errors.New("invalid var")
)

// Rule associates a tag with a handler that returns true for valid values. MaxLength is the most
// characters the handler accepts, or zero when it sets no length.
type Rule struct {
	Tag       string
	Handler   func(field validator.FieldLevel) bool
	MaxLength int
	Error     error
}

// MaxLength returns the most characters the rule named tag accepts. It returns false for a rule that
// sets no length and for a tag outside [Rules].
func MaxLength(tag string) (int, bool) {
	for _, rule := range Rules {
		if rule.Tag == tag && rule.MaxLength > 0 {
			return rule.MaxLength, true
		}
	}

	return 0, false
}

// Tag can combine multiple rules in a comma-separated list.
type Tag string

// Use these names in a field's "validate" tag or with [Validator.Var].
const (
	RegexpTag = "regexp"
	// AccessPatternTag also enforces the limits in [CheckRegexp].
	AccessPatternTag  = "access_pattern"
	NameTag           = "name"
	UserNameTag       = "username"
	UserPasswordTag   = "password"
	DeviceNameTag     = "device_name"
	DeviceIdentityTag = "device_identity"
	// PrivateKeyPEMTag requires a PKCS #8 private key.
	PrivateKeyPEMTag = "privateKeyPEM"
	// CertPEMTag requires an X.509 certificate.
	CertPEMTag         = "certPEM"
	APIKeyNameTag      = "api-key_name"
	APIKeyExpiresAtTag = "api-key_expires-at" //nolint:gosec // G101: not a credential, this is a validator tag name
	// InstanceAPIKeyExpiresAtTag excludes -1 because instance keys must expire.
	InstanceAPIKeyExpiresAtTag = "instance-api-key_expires-at"
	MemberRoleTag              = "member_role"
	// DevicePairingCodeTag ignores case, spaces and hyphens.
	DevicePairingCodeTag = "device_pairing_code"
	// WebEndpointTTLTag accepts 1 through [MaxWebEndpointTTL] seconds or -1 for no expiry.
	WebEndpointTTLTag = "web-endpoint_ttl"
)

// MaxWebEndpointTTL is the largest web endpoint time to live, in seconds, that the database
// stores.
const MaxWebEndpointTTL = math.MaxInt32

// Rules maps each custom tag to its handler and error message.
var Rules = []Rule{
	{
		Tag: RegexpTag,
		Handler: func(field validator.FieldLevel) bool {
			_, err := regexp.Compile(field.Field().String())

			return err == nil
		},
		Error: errors.New("the regexp is invalid"),
	},
	{
		Tag: AccessPatternTag,
		Handler: func(field validator.FieldLevel) bool {
			return CheckRegexp(field.Field().String()) == nil
		},
		Error: errors.New("the pattern is invalid or too large"),
	},
	{
		Tag:       NameTag,
		MaxLength: 64,
		Handler: func(field validator.FieldLevel) bool {
			return regexp.MustCompile(`^(.){1,64}$`).MatchString(field.Field().String())
		},
		Error: errors.New("the name must be between 1 and 64 characters"),
	},
	{
		Tag:       UserNameTag,
		MaxLength: 32,
		Handler: func(field validator.FieldLevel) bool {
			return regexp.MustCompile(`^([a-z0-9-_.@]){3,32}$`).MatchString(field.Field().String())
		},
		Error: errors.New("the username must be between 3 and 32 characters, and can only contain letters, numbers, and the following characters: -_.@"),
	},
	{
		Tag:       UserPasswordTag,
		MaxLength: 32,
		Handler: func(field validator.FieldLevel) bool {
			return regexp.MustCompile(`^(.){5,32}$`).MatchString(field.Field().String())
		},
		Error: errors.New("the password cannot be empty and must be between 5 and 32 characters"),
	},
	{
		Tag:       DeviceNameTag,
		MaxLength: 64,
		Handler: func(field validator.FieldLevel) bool {
			return regexp.MustCompile(`^([a-zA-Z0-9_-]){1,64}$`).MatchString(field.Field().String())
		},
		Error: errors.New("the device name can only contain `_`, `-` and alpha numeric characters"),
	},
	{
		Tag:       DeviceIdentityTag,
		MaxLength: 64,
		Handler: func(field validator.FieldLevel) bool {
			return regexp.MustCompile(`^([a-zA-Z0-9:_.-]){1,64}$`).MatchString(field.Field().String())
		},
		Error: errors.New("the device identity can only contain `:`, `.`, `_`, `-` and alpha numeric characters"),
	},
	{
		Tag:       APIKeyNameTag,
		MaxLength: 20,
		Handler: func(field validator.FieldLevel) bool {
			return regexp.MustCompile(`^[a-zA-Z0-9_-]{3,20}$`).MatchString(field.Field().String())
		},
		Error: errors.New("name must be between 3 and 20 characters and can only contain letters, numbers, `-` and `_`"),
	},
	{
		Tag: APIKeyExpiresAtTag,
		Handler: func(field validator.FieldLevel) bool {
			if !field.Field().CanInt() {
				return false
			}

			expiresAt := field.Field().Int()

			return expiresAt == -1 || expiresAt == 30 || expiresAt == 60 || expiresAt == 90 || expiresAt == 365
		},
		Error: errors.New("expires_at must be in [ -1 30 60 90 365 ]"),
	},
	{
		Tag: InstanceAPIKeyExpiresAtTag,
		Handler: func(field validator.FieldLevel) bool {
			if !field.Field().CanInt() {
				return false
			}

			expiresAt := field.Field().Int()

			return expiresAt == 30 || expiresAt == 60 || expiresAt == 90 || expiresAt == 365
		},
		Error: errors.New("expires_at must be in [ 30 60 90 365 ]"),
	},
	{
		Tag: WebEndpointTTLTag,
		Handler: func(field validator.FieldLevel) bool {
			if !field.Field().CanInt() {
				return false
			}

			ttl := field.Field().Int()

			return ttl == -1 || (ttl >= 1 && ttl <= MaxWebEndpointTTL)
		},
		Error: fmt.Errorf("ttl must be -1 or between 1 and %d", MaxWebEndpointTTL),
	},
	{
		Tag: MemberRoleTag,
		Handler: func(field validator.FieldLevel) bool {
			return authorizer.RoleFromString(field.Field().String()).Assignable()
		},
		Error: errors.New("role must be \"owner\", \"administrator\", \"operator\" or \"observer\""),
	},
	{
		Tag: DevicePairingCodeTag,
		Handler: func(field validator.FieldLevel) bool {
			return pairingcode.IsValid(pairingcode.Normalize(field.Field().String()), pairingcode.DeviceCodeLength)
		},
		Error: errors.New("the device code must be an 8-character pairing code"),
	},
	{
		Tag: PrivateKeyPEMTag,
		Handler: func(field validator.FieldLevel) bool {
			block, _ := pem.Decode([]byte(field.Field().String()))
			if block == nil {
				return false
			}

			key, err := x509.ParsePKCS8PrivateKey(block.Bytes)

			return err == nil && key != nil
		},
		Error: errors.New("the private key is invalid"),
	},
	{
		Tag: CertPEMTag,
		Handler: func(field validator.FieldLevel) bool {
			block, _ := pem.Decode([]byte(field.Field().String()))
			if block == nil {
				return false
			}

			cert, err := x509.ParseCertificate(block.Bytes)

			return err == nil && cert != nil
		},
		Error: errors.New("the cert is invalid"),
	},
}

// Validator extends go-playground/validator with ShellHub's validation rules.
type Validator struct {
	Validate *validator.Validate
}

// New registers [Rules] on a fresh validator.
func New() *Validator {
	validate := validator.New()

	for _, rule := range Rules {
		validate.RegisterValidation(rule.Tag, rule.Handler) //nolint:errcheck // it fails only on an empty tag or a nil handler
	}

	return &Validator{
		Validate: validate,
	}
}

// Var validates value against tag, returning ErrVarInvalid when it fails.
func (v *Validator) Var(value any, tag Tag) error {
	if err := v.Validate.Var(value, string(tag)); err != nil {
		return ErrVarInvalid
	}

	return nil
}

// Struct validates structure against its fields' tags, returning ErrStructureInvalid when any
// fails.
func (v *Validator) Struct(structure any) error {
	if err := v.Validate.Struct(structure); err != nil {
		return ErrStructureInvalid
	}

	return nil
}

// StructWithFields validates structure as [Validator.Struct] does, and also returns each failing
// field mapped to the tag it failed.
func (v *Validator) StructWithFields(structure any) (map[string]any, error) {
	if err := v.Validate.Struct(structure); err != nil {
		fields := make(map[string]any, 0)

		if errs, ok := errors.AsType[validator.ValidationErrors](err); ok {
			for _, e := range errs {
				fields[e.Field()] = e.Tag()
			}
		}

		return fields, ErrStructureInvalid
	}

	return nil, nil
}
