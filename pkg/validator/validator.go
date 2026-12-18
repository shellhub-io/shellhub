package validator

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-playground/validator/v10"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/pairingcode"
)

// The errors validation returns, distinguishing a whole struct that failed from a single value.
// Both wrap the underlying library's error, so the failing field is still reachable.
var (
	ErrStructureInvalid = errors.New("invalid structure")
	ErrVarInvalid       = errors.New("invalid var")
)

// Rule is a struct that contains a validation rule.
type Rule struct {
	Tag     string
	Handler func(field validator.FieldLevel) bool
	Error   error
}

// Tag is the rule used to validate a variable or a structure's field.
type Tag string

const (
	// RegexpTag indicates that the regexp must be valide.
	RegexpTag = "regexp"
	// AccessPatternTag indicates that the value must be a pattern an access rule may hold, that
	// is, pass [CheckRegexp].
	AccessPatternTag = "access_pattern"
	// NameTag contains the rule to validate the user's name.
	NameTag = "name"
	// UserNameTag contains the rule to validate the user's username.
	UserNameTag = "username"
	// UserPasswordTag contains the rule to validate the user's password.
	UserPasswordTag = "password"
	// DeviceNameTag contains the rule to validate the device's name.
	DeviceNameTag = "device_name"
	// DeviceIdentityTag contains the rule to validate the device's identity.
	DeviceIdentityTag = "device_identity"
	// PrivateKeyPEMTag contains the rule to validate a private key.
	PrivateKeyPEMTag = "privateKeyPEM"
	// CertPEMTag contains the rule to validate a certificate.
	CertPEMTag = "certPEM"
	// APIKeyNameTag contains the rule to validate an API key's name.
	APIKeyNameTag = "api-key_name"
	// APIKeyExpiresAtTag contains the rule to validate an API key's expiration value.
	APIKeyExpiresAtTag = "api-key_expires-at" //nolint:gosec // G101: not a credential, this is a validator tag name
	// InstanceAPIKeyExpiresAtTag contains the rule to validate an instance API key's expiration
	// value. It is the API key rule without -1: an instance key must always expire.
	InstanceAPIKeyExpiresAtTag = "instance-api-key_expires-at"
	// TagNameTag contains the rule a new tag name follows: 1 to 64 ASCII letters, digits, `-`, `_`
	// and `.`, not all of them dots. No `/`, so a user name never takes a reserved prefix such as
	// shellhub.io/.
	TagNameTag = "tag_name"
	// TagRefTag contains the rule a tag name follows where it refers to an existing tag. It accepts
	// names of up to 255 characters, which the rule before [TagNameTag] allowed, and refuses a name
	// of only dots as [TagNameTag] does.
	TagRefTag = "tag_ref"
	// TagSelectorTag contains the rule an entry of a rule that selects devices by tag follows: a
	// name under [TagRefTag], alone or followed by `=` and a value of 1 to [MaxTagValue]
	// characters.
	TagSelectorTag = "tag_selector"
	// DeviceListColumnTag contains the rule a column of the device list follows: one of
	// [DeviceListBuiltinColumns], or `tag:` and a tag name under [TagRefTag], which may start
	// with the reserved prefix shellhub.io/ to name a system tag, or device.shellhub.io/ followed
	// by a [TagNameTag] name to name a label a device reports.
	DeviceListColumnTag = "device_list_column"
	// StorableTextTag contains the rule a string Postgres stores as text follows: valid UTF-8
	// without a NUL character, which Postgres refuses in text.
	StorableTextTag = "storable_text"
	// MemberRoleTag contains the rule to validate a namespace member's role.
	MemberRoleTag = "member_role"
	// DevicePairingCodeTag contains the rule to validate a device pairing code, as a user may type it.
	DevicePairingCodeTag = "device_pairing_code"
	// WebEndpointTTLTag contains the rule to validate a web endpoint's time to live in seconds:
	// -1 for one that never expires, or 1 through [MaxWebEndpointTTL].
	WebEndpointTTLTag = "web-endpoint_ttl"
)

var (
	tagName = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,64}$`)
	tagRef  = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,255}$`)
)

// IsTagName reports whether name follows the [TagNameTag] rule, so a new tag may take it.
func IsTagName(name string) bool {
	return tagName.MatchString(name) && !onlyDots(name)
}

// IsTagRef reports whether name follows the [TagRefTag] rule, so it may name an existing tag.
func IsTagRef(name string) bool {
	return tagRef.MatchString(name) && !onlyDots(name)
}

// DeviceLabelPrefix starts the name of every tag holding a label a device reports about itself.
const DeviceLabelPrefix = "device.shellhub.io/"

// IsDeviceLabelTagName reports whether name is [DeviceLabelPrefix] followed by a key that follows
// the [TagNameTag] rule.
func IsDeviceLabelTagName(name string) bool {
	key, ok := strings.CutPrefix(name, DeviceLabelPrefix)

	return ok && IsTagName(key)
}

// IsStorableText reports whether text follows the [StorableTextTag] rule.
func IsStorableText(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsRune(text, 0)
}

// MaxTagValue is how many characters a value a tag holds on a device may have.
const MaxTagValue = 256

// IsTagSelector reports whether entry follows the [TagSelectorTag] rule.
func IsTagSelector(entry string) bool {
	name, value, hasValue := strings.Cut(entry, "=")
	if hasValue && value == "" {
		return false
	}

	return IsTagRef(name) && utf8.RuneCountInString(value) <= MaxTagValue
}

func onlyDots(name string) bool {
	return strings.Trim(name, ".") == ""
}

// DeviceListBuiltinColumns are the device list's columns a user may hide, by the IDs the console
// gives them.
var DeviceListBuiltinColumns = []string{"sshid", "os", "tags", "last_seen"}

// IsDeviceListColumn reports whether key follows the [DeviceListColumnTag] rule.
func IsDeviceListColumn(key string) bool {
	if slices.Contains(DeviceListBuiltinColumns, key) {
		return true
	}

	name, ok := strings.CutPrefix(key, "tag:")
	if !ok {
		return false
	}

	if strings.HasPrefix(name, DeviceLabelPrefix) {
		return IsDeviceLabelTagName(name)
	}

	return IsTagRef(strings.TrimPrefix(name, "shellhub.io/"))
}

// MaxWebEndpointTTL is the largest web endpoint time to live, in seconds, that the database
// stores.
const MaxWebEndpointTTL = math.MaxInt32

// Rules is a slice that contains all validation rules.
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
		Tag: NameTag,
		Handler: func(field validator.FieldLevel) bool {
			return regexp.MustCompile(`^(.){1,64}$`).MatchString(field.Field().String())
		},
		Error: errors.New("the name must be between 1 and 64 characters"),
	},
	{
		Tag: UserNameTag,
		Handler: func(field validator.FieldLevel) bool {
			return regexp.MustCompile(`^([a-z0-9-_.@]){3,32}$`).MatchString(field.Field().String())
		},
		Error: errors.New("the username must be between 3 and 32 characters, and can only contain letters, numbers, and the following characters: -_.@"),
	},
	{
		Tag: UserPasswordTag,
		Handler: func(field validator.FieldLevel) bool {
			return regexp.MustCompile(`^(.){5,32}$`).MatchString(field.Field().String())
		},
		Error: errors.New("the password cannot be empty and must be between 5 and 32 characters"),
	},
	{
		Tag: DeviceNameTag,
		Handler: func(field validator.FieldLevel) bool {
			return regexp.MustCompile(`^([a-zA-Z0-9_-]){1,64}$`).MatchString(field.Field().String())
		},
		Error: errors.New("the device name can only contain `_`, `-` and alpha numeric characters"),
	},
	{
		Tag: DeviceIdentityTag,
		Handler: func(field validator.FieldLevel) bool {
			return regexp.MustCompile(`^([a-zA-Z0-9:_.-]){1,64}$`).MatchString(field.Field().String())
		},
		Error: errors.New("the device identity can only contain `:`, `.`, `_`, `-` and alpha numeric characters"),
	},
	{
		Tag: TagNameTag,
		Handler: func(field validator.FieldLevel) bool {
			return IsTagName(field.Field().String())
		},
		Error: errors.New("the tag name must be between 1 and 64 characters, can only contain letters, numbers, `-`, `_` and `.`, and cannot be only dots"),
	},
	{
		Tag: TagRefTag,
		Handler: func(field validator.FieldLevel) bool {
			return IsTagRef(field.Field().String())
		},
		Error: errors.New("the tag name must be between 1 and 255 characters, can only contain letters, numbers, `-`, `_` and `.`, and cannot be only dots"),
	},
	{
		Tag: TagSelectorTag,
		Handler: func(field validator.FieldLevel) bool {
			return IsTagSelector(field.Field().String())
		},
		Error: fmt.Errorf("the tag must be a tag name, or a tag name followed by `=` and a value of 1 to %d characters", MaxTagValue),
	},
	{
		Tag: DeviceListColumnTag,
		Handler: func(field validator.FieldLevel) bool {
			return IsDeviceListColumn(field.Field().String())
		},
		Error: errors.New("the column must be a built-in column ID, or `tag:` followed by a tag name"),
	},
	{
		Tag: StorableTextTag,
		Handler: func(field validator.FieldLevel) bool {
			return IsStorableText(field.Field().String())
		},
		Error: errors.New("the text must be valid UTF-8 without a NUL character"),
	},
	{
		Tag: APIKeyNameTag,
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

// Validator is the ShellHub validator.
// It uses the go-playground/validator package internally and add custom validation rules for ShellHub types.
type Validator struct {
	Validate *validator.Validate
}

// New creates a new ShellHub validator.
//
// The ShellHub validator contains custom validation rules for ShellHub types.
func New() *Validator {
	validate := validator.New()

	for _, rule := range Rules {
		validate.RegisterValidation(rule.Tag, rule.Handler) //nolint:errcheck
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
