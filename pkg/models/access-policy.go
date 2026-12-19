package models

import (
	"fmt"
	"slices"
	"time"
)

// PolicySubjectType enumerates who an Access Policy grants access to.
type PolicySubjectType string

const (
	// PolicySubjectUser grants a single user, identified by user id in Value.
	PolicySubjectUser PolicySubjectType = "user"
	// PolicySubjectRole grants every member holding a role, named in Value.
	PolicySubjectRole PolicySubjectType = "role"
	// PolicySubjectAPIKey grants a single API key, identified by its id in Value. An
	// automation is not a member, so all-members and role never reach one.
	PolicySubjectAPIKey PolicySubjectType = "api-key"
	// PolicySubjectAllMembers grants every member of the namespace; Value is empty.
	PolicySubjectAllMembers PolicySubjectType = "all-members"
)

// PolicySubject identifies who an Access Policy grants access to.
type PolicySubject struct {
	Type  PolicySubjectType `json:"type"`
	Value string            `json:"value"`
}

// PolicyAction is whether an Access Policy grants access (allow) or blocks it
// (deny).
type PolicyAction string

const (
	// PolicyActionAllow grants access to the subject; the default.
	PolicyActionAllow PolicyAction = "allow"
	// PolicyActionDeny blocks access. Deny is evaluated before allow and wins
	// over any allow, however specific: it is a subtractive blocklist carved out
	// of the broad grants, not a base layer (default-deny already blocks the rest).
	PolicyActionDeny PolicyAction = "deny"
)

// PolicyOrigin is which sessions an Access Policy covers: every session, or only the sessions an AI
// client opens, through the embedded exec tools or with an MCP connection's key.
type PolicyOrigin string

const (
	// PolicyOriginAny covers every session; the default.
	PolicyOriginAny PolicyOrigin = "any"
	// PolicyOriginAI covers only the sessions an AI client opens. Enterprise and Cloud write it;
	// Authorize treats an allow carrying it as matching nothing where no sandbox evaluator is set.
	PolicyOriginAI PolicyOrigin = "ai"
)

// AccessPolicyFilter selects the devices an Access Policy applies to: every device when All is
// set, or the devices carrying any of the tags. A filter with neither selects no device, so an
// emptied tag list never widens a policy to every device.
type AccessPolicyFilter struct {
	All      bool `json:"all"`
	Taggable `json:",inline"`
}

// Matches reports whether the filter selects device. The device must already carry its tag ids
// (Taggable.TagIDs); callers resolving a device from an agent-sent payload must populate them
// first, since the agent does not send tag ids.
func (f AccessPolicyFilter) Matches(device *Device) bool {
	if f.All {
		return true
	}

	for _, tagID := range f.TagIDs {
		if slices.Contains(device.TagIDs, tagID) {
			return true
		}
	}

	return false
}

// AccessPolicy is a namespace-scoped authorization rule of a new namespace: for
// a subject (user, role, or all members) reaching the
// devices selected by Filter as the unix logins listed in Logins, it either
// grants (Effect allow) or blocks (Effect deny) access. Evaluation is
// default-deny and deny-first: a matching deny wins over any allow, and access
// is authorized iff some allow grants it and no deny blocks it.
type AccessPolicy struct {
	ID       string             `json:"id"`
	TenantID string             `json:"-"`
	Name     string             `json:"name"`
	Subject  PolicySubject      `json:"subject"`
	Filter   AccessPolicyFilter `json:"filter"`
	// Logins are the unix logins this policy covers: exact names, or ["*"] for
	// any login.
	Logins []string `json:"logins"`
	// SourceIP restricts the policy to connections from these CIDRs (a client IP
	// in any of them matches). Empty matches any IP. A single host is a /32 (or
	// /128 for IPv6). An IPv4-mapped IPv6 prefix of /96 or longer is the IPv4
	// range it describes; a shorter one matches no IPv4 client.
	SourceIP []string `json:"source_ip"`
	// Action is whether this policy grants (allow) or blocks (deny) the covered
	// access. Defaults to allow.
	Action PolicyAction `json:"action"`
	// RequireReauth gates access granted by this policy on a fresh
	// re-authentication (an out-of-band confirmation), even when the connecting
	// key is already an identity. Off by default; the identity alone is the norm.
	RequireReauth bool `json:"require_reauth"`
	// ReauthPeriod is the freshness window for RequireReauth, in seconds: a
	// re-authentication is only demanded when the identity has not re-authed
	// within it. The freshness belongs to the identity, not to a connection, so
	// within the window every login with that key goes straight through. nil or 0
	// means "always", the only setting that is genuinely per login. Only
	// meaningful when RequireReauth is set.
	ReauthPeriod *int `json:"reauth_period"`
	// Origin is which sessions the policy covers. Any when empty.
	Origin PolicyOrigin `json:"origin"`
	// SandboxID names the sandbox of the same namespace the sessions this policy grants run in,
	// or is empty for no sandbox. Only an allow policy names one.
	SandboxID string `json:"sandbox_id"`
	// SubjectMatches reports whether anything Subject names could reach a device. A policy for
	// which nothing can is inert: an allow grants nothing and a deny blocks nothing. A subject
	// may name nobody at all, or name only principals Authorize refuses before it reads a
	// policy: a member whose role lacks authorizer.DeviceConnect, or an expired API key.
	// Computed when a policy is read, never stored, so it follows membership and expiry
	// without a write.
	SubjectMatches bool `json:"subject_matches"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NewOwnerAccessPolicy is the starter policy of a new namespace: it
// grants the namespace owner every login on every device. Seeded at
// namespace creation, and by UpgradeNamespace when a legacy namespace
// has no policies yet, so default-deny never locks the owner out while
// every other member starts with no access.
func NewOwnerAccessPolicy(tenantID, ownerID string) *AccessPolicy {
	return &AccessPolicy{
		TenantID: tenantID,
		Name:     "Owner access",
		Subject:  PolicySubject{Type: PolicySubjectUser, Value: ownerID},
		Filter:   AccessPolicyFilter{All: true},
		Logins:   []string{"*"},
		SourceIP: []string{},
		Action:   PolicyActionAllow,
	}
}

// DenialReason is the cause of a denied Decision, as a stable value operators can
// count and filter on. The human sentence is derived from it (see
// Decision.Message), never the other way round, so rewording never breaks a query.
type DenialReason string

const (
	// ReasonNotAMember refuses because the user does not belong to the device's
	// namespace, so no policy in it could ever apply to them.
	ReasonNotAMember DenialReason = "not_a_member"
	// ReasonDeniedByPolicy refuses because a deny policy matched. Carries PolicyName.
	ReasonDeniedByPolicy DenialReason = "denied_by_policy"
	// ReasonPolicyUnevaluable refuses because a deny policy could not be evaluated,
	// and evaluation fails closed. Carries PolicyName.
	ReasonPolicyUnevaluable DenialReason = "policy_unevaluable"
	// ReasonSandboxUnusable refuses because the sandbox the allowing policies grant cannot be
	// applied: one of the sandboxes they name cannot be read, or their combination goes past what
	// an agent builds. Evaluation fails closed. Carries no PolicyName, since the sandbox is the
	// policies' together.
	ReasonSandboxUnusable DenialReason = "sandbox_unusable"
	// ReasonNoGrant refuses because no allow policy grants the requested login on
	// the device, leaving default-deny to stand. Carries Login.
	ReasonNoGrant DenialReason = "no_grant"
	// ReasonRoleCannotConnect refuses because the member's namespace role does not hold
	// authorizer.DeviceConnect, which no policy can grant. An API key never reaches it:
	// it holds no membership, so Authorize skips the role check and goes straight to
	// the policies.
	ReasonRoleCannotConnect DenialReason = "role_cannot_connect"
	// ReasonKeyExpired refuses because the API key the connection acts as has expired.
	// Deleting a key removes the identities it enrolled; expiry does not, so the key's
	// own validity has to be asked at connect time.
	ReasonKeyExpired DenialReason = "key_expired"
)

// Decision is the outcome of an Access Policy authorization check.
type Decision struct {
	Allowed bool
	// RequireReauth is set when access is allowed by a policy that carries the
	// re-auth flag; the gateway must run a fresh re-authentication before
	// proceeding, subject to ReauthPeriod.
	RequireReauth bool
	// ReauthPeriod is the matched policy's freshness window in seconds (nil/0 =
	// always). The gateway skips the re-auth when the identity re-authed within
	// it. Only meaningful when RequireReauth is set.
	ReauthPeriod *int

	// Reason is the cause of the refusal, empty when Allowed.
	Reason DenialReason
	// PolicyName is the policy that produced the refusal. Set for
	// ReasonDeniedByPolicy and ReasonPolicyUnevaluable only.
	PolicyName string
	// Login is the login the request asked for. Set for ReasonNoGrant only.
	Login string

	// Sandbox is what the allowing policies that name a sandbox put the session under, combined.
	// Nil when none of them names one.
	Sandbox *SandboxGrant
}

// ReauthDemand is what an allowing decision asks of a sign-in before a session opens.
type ReauthDemand int

const (
	// ReauthNone is a decision that asks nothing of the sign-in.
	ReauthNone ReauthDemand = iota
	// ReauthWithinPeriod is a decision satisfied by a sign-in younger than its period.
	ReauthWithinPeriod
	// ReauthEveryLogin is a decision satisfied only by a proof of a sign-in made for this login.
	ReauthEveryLogin
)

// Reauth returns what d asks of a sign-in: nothing when d does not demand re-authentication,
// a sign-in within ReauthPeriod when it names one, and a fresh sign-in for every login when its
// period is nil or zero.
func (d Decision) Reauth() ReauthDemand {
	switch {
	case !d.RequireReauth:
		return ReauthNone
	case d.ReauthPeriod == nil || *d.ReauthPeriod == 0:
		return ReauthEveryLogin
	default:
		return ReauthWithinPeriod
	}
}

// SignedInRecently reports whether a sign-in at signedInAt is younger at now than d's
// re-authentication period. It is false for a zero signedInAt, and for a decision without a period.
func (d Decision) SignedInRecently(now, signedInAt time.Time) bool {
	if signedInAt.IsZero() || d.ReauthPeriod == nil || *d.ReauthPeriod == 0 {
		return false
	}

	return now.Sub(signedInAt) < time.Duration(*d.ReauthPeriod)*time.Second
}

// Message renders a refusal as an operator-facing sentence for the log. It is
// presentation: the reason code and its fields are the record, and callers must
// branch on Reason rather than parse this.
func (d Decision) Message() string {
	if d.Allowed {
		return ""
	}

	switch d.Reason {
	case ReasonNotAMember:
		return "user is not a member of the namespace"
	case ReasonDeniedByPolicy:
		return fmt.Sprintf("denied by policy %q", d.PolicyName)
	case ReasonPolicyUnevaluable:
		return fmt.Sprintf("denied: policy %q could not be evaluated", d.PolicyName)
	case ReasonSandboxUnusable:
		return "denied: the sandbox the policies grant cannot be applied"
	case ReasonNoGrant:
		return fmt.Sprintf("no policy grants %q on this device", d.Login)
	case ReasonRoleCannotConnect:
		return "the member's namespace role has no permission to connect to devices"
	default:
		return "denied by the access policies"
	}
}
