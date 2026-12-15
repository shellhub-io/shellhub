package models

import (
	"strings"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/hash"
	"github.com/shellhub-io/shellhub/pkg/validator"
)

// UserStatus is where a user sits in the sign-up flow. It gates authentication, so a user who is
// not confirmed cannot sign in even with the right password.
type UserStatus string

const (
	// UserStatusNotConfirmed applies to cloud-only instances. This status is assigned to a user who has registered
	// but has not yet confirmed their email address.
	UserStatusNotConfirmed UserStatus = "not-confirmed"

	// UserStatusConfirmed indicates that the user has completed the registration process and confirmed their email address.
	// Users in community and enterprise instances will always be created with this status.
	UserStatusConfirmed UserStatus = "confirmed"
)

func (s UserStatus) String() string {
	return string(s)
}

// UserOrigin records how the account came into existence, which decides who owns the password:
// a SAML user has none here, and authenticates against the IdP instead.
type UserOrigin string

const (
	// UserOriginLocal indicates that the user was created through the standard signup process, without
	// using third-party integrations like SSO IdPs.
	UserOriginLocal UserOrigin = "local"

	// UserOriginSAML indicates that the user was created using a SAML method.
	//
	// NOTE: the stored value is lowercase, matching the user_origin enum; callers writing this
	// to the database must lowercase it.
	UserOriginSAML UserOrigin = "SAML"

	// UserOriginExternal indicates that the user was provisioned on first login through an
	// identity provider brokered by the embedded OIDC provider.
	UserOriginExternal UserOrigin = "external"
)

func (o UserOrigin) String() string {
	return string(o)
}

// UserAuthMethod is a way a user may authenticate. A user can hold several at once, so this is a
// set rather than a mode.
type UserAuthMethod string

const (
	// UserAuthMethodLocal indicates that the user can authenticate using an email and password.
	UserAuthMethodLocal UserAuthMethod = "local"

	// UserAuthMethodSAML indicates that the user can authenticate using a third-party SAML application.
	UserAuthMethodSAML UserAuthMethod = "saml"

	// UserAuthMethodExternal indicates that the user authenticates through an identity provider
	// brokered by the embedded OIDC provider.
	UserAuthMethodExternal UserAuthMethod = "external"
)

func (a UserAuthMethod) String() string {
	return string(a)
}

// UserOnboardingSurvey is what a user did with the onboarding survey the console asks on sign-in.
// A user starts pending and, once answered or skipped, never returns to it.
type UserOnboardingSurvey string

const (
	// UserOnboardingSurveyPending means the user has neither answered nor skipped the survey, so
	// the console asks it on every sign-in where it can load it, even after a visit that left it
	// unfinished.
	UserOnboardingSurveyPending UserOnboardingSurvey = "pending"

	// UserOnboardingSurveyAnswered means the user sent their answers.
	UserOnboardingSurveyAnswered UserOnboardingSurvey = "answered"

	// UserOnboardingSurveySkipped means the user chose not to answer.
	UserOnboardingSurveySkipped UserOnboardingSurvey = "skipped"
)

const (
	// DefaultMaxNamespaces is how many namespaces a self-registered user may own. On Cloud every
	// namespace past it is a paid subscription, tracked by incrementing this same column, so the
	// value is the free tier rather than an arbitrary default.
	DefaultMaxNamespaces = 1

	// UnlimitedMaxNamespaces lifts the limit. It is only correct where no billing counts
	// namespaces: the increment and decrement that follow a subscription treat the column as a
	// plain counter, and would walk this sentinel into meaningless values.
	UnlimitedMaxNamespaces = -1
)

// NewLocalUser returns a user who signs in with a password: data with its username and email
// lowercased, password, status, created at now, and the local method as its only way in. The
// caller sets the rest, such as the namespace ceiling and admin flag, before storing it.
func NewLocalUser(data UserData, password UserPassword, status UserStatus, now time.Time) *User {
	data.Username = strings.ToLower(data.Username)
	data.Email = strings.ToLower(data.Email)

	return &User{
		Origin:    UserOriginLocal,
		UserData:  data,
		Password:  password,
		Status:    status,
		CreatedAt: now,
		Preferences: UserPreferences{
			AuthMethods: []UserAuthMethod{UserAuthMethodLocal},
		},
	}
}

// User is an account on the instance. It exists independently of any namespace: membership is
// what ties a user to one, so a user with no memberships is valid and simply sees nothing.
type User struct {
	ID string `json:"id,omitempty"`
	// Origin specifies the the user's signup method.
	Origin UserOrigin `json:"-"`

	// ExternalID represents the user's identifier in an external system. It is always empty when [User.Origin]
	// is [UserOriginLocal].
	ExternalID string `json:"-"`

	Status UserStatus `json:"status"`
	// MaxNamespaces represents the count of namespaces that the user can owns.
	MaxNamespaces  int       `json:"max_namespaces"`
	CreatedAt      time.Time `json:"created_at"`
	LastLogin      time.Time `json:"last_login"`
	EmailMarketing bool      `json:"email_marketing"`
	UserData
	// MFA contains attributes related to a user's MFA settings. Use [UserMFA.Enabled] to
	// check if MFA is active for the user.
	//
	// NOTE: MFA is available as a cloud-only feature and must be ignored in community.
	MFA         UserMFA         `json:"mfa"`
	Preferences UserPreferences `json:"preferences"`
	Password    UserPassword    `json:"-"`
	// Admin indicates whether the user has administrative privileges.
	Admin bool `json:"admin"`
	// AwaitingApproval marks a provisioned account that a namespace admin created but a system
	// admin has not approved yet. While true the account is inert: only an admin can mint its
	// activation link. It is set false when an admin creates the account directly or approves it.
	AwaitingApproval bool `json:"awaiting_approval"`
	TokenVersion     int  `json:"-"`
	// EmailSelfAssigned is true when the user put Email on the account themselves and nothing
	// confirmed it. Holding such an account does not show its holder is the person the address
	// belongs to. It stays false for the address the account was created with and for an address
	// whose owner confirmed it.
	EmailSelfAssigned bool `json:"-"`
}

// UserChanges is a partial update to a user: a nil field is left alone, which is why every field
// is a pointer. An empty RecoveryEmail or ExternalID, and a zero LastLogin, clear the column.
type UserChanges struct {
	Name             *string
	Username         *string
	Email            *string
	RecoveryEmail    *string
	PasswordHash     *string
	Status           *UserStatus
	Admin            *bool
	AwaitingApproval *bool
	MaxNamespaces    *int
	AuthMethods      *[]UserAuthMethod
	ExternalID       *string
	LastLogin        *time.Time
	// EmailSelfAssigned travels with Email and says who answers for the new address: true when the
	// user alone does, false when the address's owner confirmed it (see [User.EmailSelfAssigned]).
	// An Email written without it counts as self-assigned.
	EmailSelfAssigned *bool
}

// UserData is the identifying half of a user, split out because these are the fields the API lets
// a user change and the fields uniqueness is enforced on.
type UserData struct {
	Name     string `json:"name" validate:"required,name"`
	Username string `json:"username" validate:"required,username"`
	Email    string `json:"email" validate:"required,email"`
	// RecoveryEmail is a custom, non-unique email address that a user can use to recover their account
	// when they lose access to all other methods. It must never be equal to [UserData.Email].
	//
	// NOTE: Recovery email is available as a cloud-only feature and must be ignored in community.
	RecoveryEmail string `json:"recovery_email" validate:"omitempty,email"`
}

// PendingMFASignIn is what a first factor leaves for the second to finish the sign-in with: the
// user, the token version the first factor was checked against, and the method the sign-in counts
// as, empty for a password check. Finishing it after that version advanced must fail.
type PendingMFASignIn struct {
	UserID       string
	TokenVersion int
	Method       UserAuthMethod
}

// UserMFA represents the attributes related to MFA for a user.
type UserMFA struct {
	// Enabled reports whether MFA is enabled for the user.
	Enabled bool `json:"enabled"`
	// Secret is the key used for authenticating with the OTP server.
	Secret string `json:"-"`
	// RecoveryCodes are recovery tokens that the user can use to regain account access if they lose their MFA device.
	RecoveryCodes []string `json:"-"`
}

// UserPreferences is per-user state that changes how the console behaves for them, and carries no
// authorization weight: nothing here decides what the user may do.
type UserPreferences struct {
	// PreferredNamespace represents the namespace the user most recently authenticated with.
	PreferredNamespace string `json:"-"`

	// AuthMethods indicates the authentication methods that the user can use to authenticate.
	AuthMethods []UserAuthMethod `json:"auth_methods"`

	OnboardingSurvey UserOnboardingSurvey `json:"-"`
}

// UserPassword holds a password in both forms. Plain is populated on the way in from a request and
// never persisted or serialized; Hash is what the store keeps. Build one with HashUserPassword
// rather than setting Hash yourself.
type UserPassword struct {
	// Plain contains the plain text password.
	Plain string `json:"password" validate:"required,password"`
	// Hash contains the hashed pasword from plain text.
	Hash string `json:"-"`
}

// HashUserPassword receives a plain password and hash it, returning
// a [UserPassword].
func HashUserPassword(plain string) (UserPassword, error) {
	p := UserPassword{
		Plain: plain,
	}

	var err error
	p.Hash, err = hash.Do(p.Plain)

	return p, err
}

// Compare reports whether a plain password matches with hash.
//
// For compatibility purposes, it can compare using both SHA256 and bcrypt algorithms.
// Hashes starting with "$" are assumed to be a bcrypt hash; otherwise, they are treated as
// SHA256 hashes.
func (p *UserPassword) Compare(plain string) bool {
	return hash.CompareWith(plain, p.Hash)
}

// UserAuthIdentifier is an username or email used to authenticate.
type UserAuthIdentifier string

// IsEmail checks if the identifier is an email.
func (i *UserAuthIdentifier) IsEmail() bool {
	if err := validator.New().Var(i, "required,email"); err != nil {
		return false
	}

	return true
}

// UserAuthResponse is what a successful login returns: the token the client authenticates with
// from then on, plus enough of the user and their current namespace for the console to render
// without a second round trip. Tenant and Role are nil together when the user holds no
// membership, which is every user between confirming their account and joining a namespace.
type UserAuthResponse struct {
	Token         string           `json:"token"`
	User          string           `json:"user"`
	Origin        string           `json:"origin"`
	AuthMethods   []UserAuthMethod `json:"auth_methods"`
	Name          string           `json:"name"`
	ID            string           `json:"id"`
	Tenant        *string          `json:"tenant"`
	Email         string           `json:"email"`
	RecoveryEmail string           `json:"recovery_email"`
	Role          *authorizer.Role `json:"role"`
	MFA           bool             `json:"mfa"`
	MaxNamespaces int              `json:"max_namespaces"`
	Admin         bool             `json:"admin"`

	OnboardingSurvey UserOnboardingSurvey `json:"onboarding_survey"`
	// Impersonated is true when an instance administrator signed in as the user.
	Impersonated bool `json:"impersonated"`
}

// UserInfo is the namespaces a user can reach, split by whether they own them. A namespace appears
// in exactly one of the two lists.
type UserInfo struct {
	// OwnedNamespaces are the namespaces where the user is the owner.
	OwnedNamespaces []Namespace
	// AssociatedNamespaces are the namespaces where the user is a member.
	AssociatedNamespaces []Namespace
}
