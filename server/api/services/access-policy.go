package services

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/origin"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

// AccessPolicyService answers whether a principal may connect to a device. The namespace's
// Access Policies decide which devices and logins, and the member's role decides whether they
// connect at all.
type AccessPolicyService interface {
	// Authorize decides whether the user may reach the device as the given login,
	// connecting from sourceIP, under the namespace's Access Policies. It is
	// default-deny and fail-closed: access is granted iff at least one policy
	// grants it, and any store failure denies. It is the authorization model of
	// a new namespace; the gateway calls it at the
	// ephemeral-key mint point.
	//
	// A login decided while its member leaves the namespace is judged either by the policies
	// that named the member or as a non-member, never as a member under only the policies
	// the leave left behind.
	//
	// A member whose role lacks [authorizer.DeviceConnect] is refused with
	// [models.ReasonRoleCannotConnect] before any policy is evaluated, since no policy could
	// grant what the role withholds.
	//
	// An API key principal holds no membership, so there is no namespace role to read
	// and it goes straight to the policies. The role the key carries gates its HTTP
	// routes, not SSH. It is refused with [models.ReasonKeyExpired] when the key itself
	// is no longer valid, and never has re-authentication demanded of it: there is no
	// browser to run one in.
	//
	// origin is who opened the session; an API key of the MCP type makes it an AI session whatever
	// the caller says. A policy covering only AI sessions applies to those alone, and a policy
	// covering only AI sessions or naming a sandbox grants nothing unless a [SandboxEvaluator] is
	// set, so Community never honours one. When the allowing policies name sandboxes, the
	// decision carries their combination; a named sandbox that cannot be read, or a combination
	// past what an agent builds as [models.SandboxSettings.Validate] judges it, refuses with
	// [models.ReasonSandboxUnusable].
	//
	// It returns [ErrForbidden] for an empty tenant, [ErrDeviceNotFound] when the device
	// cannot be resolved, [ErrNamespaceNotFound] when the namespace cannot, and the store's
	// error when the policies or the API key cannot be read.
	Authorize(ctx context.Context, tenantID string, principal models.Principal, deviceUID, login, sourceIP string, origin models.SessionOrigin) (*models.Decision, error)

	ListAccessPolicies(ctx context.Context, tenantID string) ([]models.AccessPolicy, error)

	// NamespaceHasAccessPolicies reports whether the namespace has any access
	// policy. The gateway uses it to refuse a new namespace's login before minting
	// an approval when no policy could ever grant access (default-deny), so the
	// user is not asked to approve a login that is certain to be denied. It returns [ErrForbidden]
	// for an empty tenant and the store's error when the policies cannot be counted.
	NamespaceHasAccessPolicies(ctx context.Context, tenantID string) (bool, error)

	GetAccessPolicy(ctx context.Context, req *requests.AccessPolicyGet) (*models.AccessPolicy, error)

	// CreateAccessPolicy creates an access policy in the namespace and returns it as stored.
	//
	// It returns [ErrForbidden] for an empty tenant, [ErrNamespaceNotFound] when the namespace
	// cannot be resolved, [ErrAccessPolicyInvalidField] for a subject that names no one who could
	// connect, a filter that gives neither every device nor a tag, or both, an origin other than
	// any or a sandbox in Community, a sandbox on a deny policy, an allow policy covering only AI
	// sessions with no sandbox, or a sandbox the namespace does not hold, [ErrTagEmpty] when the
	// namespace's tags cannot be listed, [ErrTagNotFound] for a tag name it does not hold and
	// [ErrAccessPolicyLimitReached] when the namespace already holds 100 policies; requests made at
	// the same time do not get past that cap together. Any other store failure is returned unchanged.
	CreateAccessPolicy(ctx context.Context, req *requests.AccessPolicyCreate) (*models.AccessPolicy, error)

	// UpdateAccessPolicy replaces an access policy in the namespace and returns it as stored. It
	// returns [ErrAccessPolicyNotFound] when the policy does not exist, also when a parallel request
	// deletes it before the update or before it is read back, and otherwise fails as
	// [AccessPolicyService.CreateAccessPolicy] does.
	UpdateAccessPolicy(ctx context.Context, req *requests.AccessPolicyUpdate) (*models.AccessPolicy, error)

	// DeleteAccessPolicy removes an access policy from the namespace. It returns [ErrForbidden] for an
	// empty tenant, [ErrAccessPolicyNotFound] when the policy cannot be resolved, whatever the store's
	// error, also when a parallel request deletes it first, and the store's error otherwise. A ctx
	// cancelled or past its deadline fails the step it reaches with that step's error.
	DeleteAccessPolicy(ctx context.Context, req *requests.AccessPolicyDelete) error
}

func (s *service) Authorize(ctx context.Context, tenantID string, principal models.Principal, deviceUID, login, sourceIP string, origin models.SessionOrigin) (*models.Decision, error) {
	sc, err := BoundTo(tenantID)
	if err != nil {
		return nil, err
	}

	dev, err := s.store.DeviceResolve(ctx, sc, store.DeviceUIDResolver, deviceUID)
	if err != nil {
		return nil, NewErrDeviceNotFound(models.UID(deviceUID), err)
	}

	policies, _, err := s.store.AccessPolicyList(ctx, sc)
	if err != nil {
		return nil, err
	}

	namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
	if err != nil {
		return nil, NewErrNamespaceNotFound(tenantID, err)
	}

	var role authorizer.Role

	switch principal.Kind {
	case models.PrincipalAPIKey:
		apiKey, err := s.store.APIKeyResolve(ctx, sc, store.APIKeyUUIDResolver, principal.ID)
		if err != nil && !errors.Is(err, store.ErrNoDocuments) {
			return nil, err
		}

		if apiKey == nil || !apiKey.IsValid(s.clock.Now()) {
			return &models.Decision{Allowed: false, Reason: models.ReasonKeyExpired}, nil
		}

		if apiKey.Type == models.APIKeyTypeMCP {
			origin = models.SessionOriginAI
		}
	case models.PrincipalUser:
		member, ok := namespace.FindMember(principal.ID)
		if !ok {
			return &models.Decision{Allowed: false, Reason: models.ReasonNotAMember}, nil
		}

		if !member.Role.HasPermission(authorizer.DeviceConnect) {
			return &models.Decision{Allowed: false, Reason: models.ReasonRoleCannotConnect}, nil
		}

		role = member.Role
	default:
		return &models.Decision{Allowed: false, Reason: models.ReasonNotAMember}, nil
	}

	for _, policy := range policies {
		if policy.Action != models.PolicyActionDeny {
			continue
		}

		matched, err := policyApplies(policy, dev, principal, role, login, sourceIP, origin)
		if err != nil {
			log.WithError(err).WithField("access_policy", policy.ID).
				Warn("deny access policy failed to evaluate; denying")

			return &models.Decision{Allowed: false, Reason: models.ReasonPolicyUnevaluable, PolicyName: policy.Name}, nil
		}

		if matched {
			return &models.Decision{Allowed: false, Reason: models.ReasonDeniedByPolicy, PolicyName: policy.Name}, nil
		}
	}

	allowed := false
	requireReauth := false

	var reauthPeriod *int

	var sandboxIDs []string

	for _, policy := range policies {
		if policy.Action == models.PolicyActionDeny {
			continue
		}

		if (policy.Origin == models.PolicyOriginAI || policy.SandboxID != "") && s.sandboxEvaluator == nil {
			continue
		}

		matched, err := policyApplies(policy, dev, principal, role, login, sourceIP, origin)
		if err != nil {
			log.WithError(err).WithField("access_policy", policy.ID).
				Warn("access policy failed to evaluate; treating as non-match")

			continue
		}

		if !matched {
			continue
		}

		allowed = true

		if policy.SandboxID != "" && !slices.Contains(sandboxIDs, policy.SandboxID) {
			sandboxIDs = append(sandboxIDs, policy.SandboxID)
		}

		if policy.RequireReauth {
			if requireReauth {
				reauthPeriod = stricterReauthPeriod(reauthPeriod, policy.ReauthPeriod)
			} else {
				reauthPeriod = policy.ReauthPeriod
			}

			requireReauth = true
		}
	}

	if !allowed {
		return &models.Decision{Allowed: false, Reason: models.ReasonNoGrant, Login: login}, nil
	}

	if principal.Kind != models.PrincipalUser {
		requireReauth = false
		reauthPeriod = nil
	}

	grant, err := s.sandboxGrant(ctx, sc, sandboxIDs)
	if err != nil {
		log.WithError(err).WithField("tenant", tenantID).Warn("the sandbox the allowing access policies grant cannot be applied; denying")

		return &models.Decision{Allowed: false, Reason: models.ReasonSandboxUnusable}, nil
	}

	return &models.Decision{Allowed: true, RequireReauth: requireReauth, ReauthPeriod: reauthPeriod, Sandbox: grant}, nil
}

func (s *service) sandboxGrant(ctx context.Context, sc scope.Scope, ids []string) (*models.SandboxGrant, error) {
	if len(ids) == 0 {
		return nil, nil //nolint:nilnil // no sandbox is a decision, not a failure
	}

	grant := &models.SandboxGrant{Names: make([]string, 0, len(ids))}
	sandboxes := make([]models.Sandbox, 0, len(ids))

	for _, id := range ids {
		sandbox, err := s.store.SandboxResolve(ctx, sc, store.SandboxIDResolver, id)
		if err != nil {
			return nil, err
		}

		grant.Names = append(grant.Names, sandbox.Name)
		sandboxes = append(sandboxes, *sandbox)
	}

	grant.Settings = models.CombineSandboxes(sandboxes)
	if err := grant.Settings.Validate(); err != nil {
		return nil, err
	}

	return grant, nil
}

func policyApplies(policy models.AccessPolicy, dev *models.Device, principal models.Principal, role authorizer.Role, login, sourceIP string, origin models.SessionOrigin) (bool, error) {
	if !policy.Origin.Covers(origin) || !subjectMatches(policy.Subject, principal, role) {
		return false, nil
	}

	if !policy.Filter.Matches(dev) || !loginMatches(policy.Logins, login) {
		return false, nil
	}

	return sourceIPMatches(policy.SourceIP, sourceIP)
}

func normalizeSourceIPs(entries []string) []string {
	out := make([]string, 0, len(entries))

	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		if !strings.Contains(entry, "/") {
			if addr, err := netip.ParseAddr(entry); err == nil {
				entry = netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()).String()
			}
		} else if prefix, err := netip.ParsePrefix(entry); err == nil {
			if unmapped := origin.UnmapPrefix(prefix); unmapped != prefix {
				entry = unmapped.String()
			}
		}

		out = append(out, entry)
	}

	return out
}

func sourceIPMatches(cidrs []string, clientIP string) (bool, error) {
	if len(cidrs) == 0 {
		return true, nil
	}

	addr, err := netip.ParseAddr(clientIP)
	if err != nil {
		return false, fmt.Errorf("invalid client ip %q: %w", clientIP, err)
	}

	addr = addr.Unmap()

	for _, cidr := range cidrs {
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil {
			return false, fmt.Errorf("invalid source cidr %q: %w", cidr, err)
		}

		if origin.UnmapPrefix(prefix).Contains(addr) {
			return true, nil
		}
	}

	return false, nil
}

func (s *service) NamespaceHasAccessPolicies(ctx context.Context, tenantID string) (bool, error) {
	sc, err := BoundTo(tenantID)
	if err != nil {
		return false, err
	}

	one := s.store.Options().Paginate(&query.Paginator{Page: 1, PerPage: 1})

	_, count, err := s.store.AccessPolicyList(ctx, sc, one)
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

func validateAccessPolicySubject(namespace *models.Namespace, apiKeys []models.APIKey, subject requests.AccessPolicySubject) error {
	switch models.PolicySubjectType(subject.Type) {
	case models.PolicySubjectUser:
		if _, ok := namespace.FindMember(subject.Value); !ok {
			return NewErrAccessPolicyInvalidField(map[string]string{
				"subject.value": "must be a member of this namespace",
			})
		}
	case models.PolicySubjectRole:
		role := authorizer.RoleFromString(subject.Value)
		if role == authorizer.RoleInvalid {
			return NewErrAccessPolicyInvalidField(map[string]string{
				"subject.value": "must be a role this namespace defines",
			})
		}

		if !role.HasPermission(authorizer.DeviceConnect) {
			return NewErrAccessPolicyInvalidField(map[string]string{
				"subject.value": "must be a role that can connect to a device",
			})
		}
	case models.PolicySubjectAPIKey:
		if !apiKeyExists(apiKeys, subject.Value) {
			return NewErrAccessPolicyInvalidField(map[string]string{
				"subject.value": "must be an API key of this namespace",
			})
		}
	case models.PolicySubjectAllMembers:
		if subject.Value != "" {
			return NewErrAccessPolicyInvalidField(map[string]string{
				"subject.value": "must be empty when the subject is every member",
			})
		}
	}

	return nil
}

func apiKeyExists(apiKeys []models.APIKey, id string) bool {
	for _, key := range apiKeys {
		if key.ID == id {
			return true
		}
	}

	return false
}

func subjectMatches(subject models.PolicySubject, principal models.Principal, role authorizer.Role) bool {
	switch subject.Type {
	case models.PolicySubjectAllMembers:
		return principal.Kind == models.PrincipalUser
	case models.PolicySubjectRole:
		return principal.Kind == models.PrincipalUser && subject.Value == role.String()
	case models.PolicySubjectUser:
		return principal.Kind == models.PrincipalUser && subject.Value == principal.ID
	case models.PolicySubjectAPIKey:
		return principal.Kind == models.PrincipalAPIKey && subject.Value == principal.ID
	default:
		return false
	}
}

func loginMatches(logins []string, login string) bool {
	for _, l := range logins {
		if l == "*" || l == login {
			return true
		}
	}

	return false
}

func defaultAction(action string) models.PolicyAction {
	if action == "" {
		return models.PolicyActionAllow
	}

	return models.PolicyAction(action)
}

func normalizeReauthPeriod(period *int) *int {
	if period != nil && *period == 0 {
		return nil
	}

	return period
}

func stricterReauthPeriod(a, b *int) *int {
	if a == nil || b == nil {
		return nil
	}

	if *b < *a {
		return b
	}

	return a
}

func (s *service) ListAccessPolicies(ctx context.Context, tenantID string) ([]models.AccessPolicy, error) {
	sc, err := BoundTo(tenantID)
	if err != nil {
		return nil, err
	}

	namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
	if err != nil {
		return nil, NewErrNamespaceNotFound(tenantID, err)
	}

	apiKeys, _, err := s.store.APIKeyList(ctx, sc)
	if err != nil {
		return nil, err
	}

	policies, _, err := s.store.AccessPolicyList(ctx, sc)
	if err != nil {
		return nil, err
	}

	for i := range policies {
		policies[i].SubjectMatches = subjectMatchesAnyPrincipal(namespace, apiKeys, policies[i].Subject, s.clock.Now())
	}

	return policies, nil
}

func subjectMatchesAnyPrincipal(namespace *models.Namespace, apiKeys []models.APIKey, subject models.PolicySubject, now time.Time) bool {
	for _, member := range namespace.Members {
		if !member.Role.HasPermission(authorizer.DeviceConnect) {
			continue
		}

		principal := models.Principal{Kind: models.PrincipalUser, ID: member.ID}
		if subjectMatches(subject, principal, member.Role) {
			return true
		}
	}

	for _, key := range apiKeys {
		if !key.IsValid(now) {
			continue
		}

		principal := models.Principal{Kind: models.PrincipalAPIKey, ID: key.ID}
		if subjectMatches(subject, principal, key.Role) {
			return true
		}
	}

	return false
}

func (s *service) GetAccessPolicy(ctx context.Context, req *requests.AccessPolicyGet) (*models.AccessPolicy, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return nil, err
	}

	policy, err := s.store.AccessPolicyResolve(ctx, sc, store.AccessPolicyIDResolver, req.ID)
	if err != nil {
		return nil, NewErrAccessPolicyNotFound(req.ID, err)
	}

	namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID)
	if err != nil {
		return nil, NewErrNamespaceNotFound(req.TenantID, err)
	}

	apiKeys, _, err := s.store.APIKeyList(ctx, sc)
	if err != nil {
		return nil, err
	}

	policy.SubjectMatches = subjectMatchesAnyPrincipal(namespace, apiKeys, policy.Subject, s.clock.Now())

	return policy, nil
}

const maxAccessPoliciesPerNamespace = 100

func (s *service) CreateAccessPolicy(ctx context.Context, req *requests.AccessPolicyCreate) (*models.AccessPolicy, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return nil, err
	}

	namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID)
	if err != nil {
		return nil, NewErrNamespaceNotFound(req.TenantID, err)
	}

	apiKeys, _, err := s.store.APIKeyList(ctx, sc)
	if err != nil {
		return nil, err
	}

	if err := validateAccessPolicySubject(namespace, apiKeys, req.Subject); err != nil {
		return nil, err
	}

	filter, err := s.resolveAccessPolicyFilter(ctx, sc, req.Filter)
	if err != nil {
		return nil, err
	}

	if err := s.validateAccessPolicySandbox(ctx, sc, defaultAction(req.Action), req.Origin, req.SandboxID); err != nil {
		return nil, err
	}

	policy := &models.AccessPolicy{
		TenantID:      req.TenantID,
		Name:          req.Name,
		Subject:       models.PolicySubject{Type: models.PolicySubjectType(req.Subject.Type), Value: req.Subject.Value},
		Filter:        filter,
		Logins:        req.Logins,
		SourceIP:      normalizeSourceIPs(req.SourceIP),
		Action:        defaultAction(req.Action),
		RequireReauth: req.RequireReauth,
		ReauthPeriod:  normalizeReauthPeriod(req.ReauthPeriod),
		Origin:        defaultOrigin(req.Origin),
		SandboxID:     req.SandboxID,
	}

	var id string
	if err := s.store.WithTransaction(ctx, func(ctx context.Context) error {
		held, err := s.store.AccessPolicyLockNamespace(ctx, sc)
		if err != nil {
			return err
		}

		if held >= maxAccessPoliciesPerNamespace {
			return NewErrAccessPolicyLimitReached(maxAccessPoliciesPerNamespace, nil)
		}

		id, err = s.store.AccessPolicyCreate(ctx, policy)

		return err
	}); err != nil {
		return nil, err
	}

	created, err := s.store.AccessPolicyResolve(ctx, sc, store.AccessPolicyIDResolver, id)
	if err != nil {
		return nil, err
	}

	created.SubjectMatches = subjectMatchesAnyPrincipal(namespace, apiKeys, created.Subject, s.clock.Now())

	return created, nil
}

func (s *service) UpdateAccessPolicy(ctx context.Context, req *requests.AccessPolicyUpdate) (*models.AccessPolicy, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return nil, err
	}

	if _, err := s.store.AccessPolicyResolve(ctx, sc, store.AccessPolicyIDResolver, req.ID); err != nil {
		return nil, NewErrAccessPolicyNotFound(req.ID, err)
	}

	namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID)
	if err != nil {
		return nil, NewErrNamespaceNotFound(req.TenantID, err)
	}

	apiKeys, _, err := s.store.APIKeyList(ctx, sc)
	if err != nil {
		return nil, err
	}

	if err := validateAccessPolicySubject(namespace, apiKeys, req.Subject); err != nil {
		return nil, err
	}

	filter, err := s.resolveAccessPolicyFilter(ctx, sc, req.Filter)
	if err != nil {
		return nil, err
	}

	if err := s.validateAccessPolicySandbox(ctx, sc, defaultAction(req.Action), req.Origin, req.SandboxID); err != nil {
		return nil, err
	}

	policy := &models.AccessPolicy{
		ID:            req.ID,
		TenantID:      req.TenantID,
		Name:          req.Name,
		Subject:       models.PolicySubject{Type: models.PolicySubjectType(req.Subject.Type), Value: req.Subject.Value},
		Filter:        filter,
		Logins:        req.Logins,
		SourceIP:      normalizeSourceIPs(req.SourceIP),
		Action:        defaultAction(req.Action),
		RequireReauth: req.RequireReauth,
		ReauthPeriod:  normalizeReauthPeriod(req.ReauthPeriod),
		Origin:        defaultOrigin(req.Origin),
		SandboxID:     req.SandboxID,
	}

	if err := s.store.AccessPolicyUpdate(ctx, policy); err != nil {
		return nil, accessPolicyStoreError(req.ID, err)
	}

	updated, err := s.store.AccessPolicyResolve(ctx, sc, store.AccessPolicyIDResolver, req.ID)
	if err != nil {
		return nil, accessPolicyStoreError(req.ID, err)
	}

	updated.SubjectMatches = subjectMatchesAnyPrincipal(namespace, apiKeys, updated.Subject, s.clock.Now())

	return updated, nil
}

func (s *service) DeleteAccessPolicy(ctx context.Context, req *requests.AccessPolicyDelete) error {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return err
	}

	if _, err := s.store.AccessPolicyResolve(ctx, sc, store.AccessPolicyIDResolver, req.ID); err != nil {
		return NewErrAccessPolicyNotFound(req.ID, err)
	}

	if err := s.store.AccessPolicyDelete(ctx, &models.AccessPolicy{ID: req.ID, TenantID: req.TenantID}); err != nil {
		return accessPolicyStoreError(req.ID, err)
	}

	return nil
}

func defaultOrigin(origin string) models.PolicyOrigin {
	if origin == "" {
		return models.PolicyOriginAny
	}

	return models.PolicyOrigin(origin)
}

func (s *service) validateAccessPolicySandbox(ctx context.Context, sc scope.Scope, action models.PolicyAction, origin, sandboxID string) error {
	aiOnly := defaultOrigin(origin) == models.PolicyOriginAI

	if s.sandboxEvaluator == nil {
		if aiOnly {
			return NewErrAccessPolicyInvalidField(map[string]string{"origin": "covering only AI sessions is an Enterprise and Cloud feature"})
		}

		if sandboxID != "" {
			return NewErrAccessPolicyInvalidField(map[string]string{"sandbox_id": "sandboxes are an Enterprise and Cloud feature"})
		}

		return nil
	}

	if action == models.PolicyActionDeny && sandboxID != "" {
		return NewErrAccessPolicyInvalidField(map[string]string{"sandbox_id": "a deny policy runs no session, so it takes no sandbox"})
	}

	if action == models.PolicyActionAllow && aiOnly && sandboxID == "" {
		return NewErrAccessPolicyInvalidField(map[string]string{"sandbox_id": "a policy covering only AI sessions must name the sandbox they run in"})
	}

	if sandboxID == "" {
		return nil
	}

	if _, err := s.store.SandboxResolve(ctx, sc, store.SandboxIDResolver, sandboxID); err != nil {
		if errors.Is(err, store.ErrNoDocuments) {
			return NewErrAccessPolicyInvalidField(map[string]string{"sandbox_id": "must be a sandbox of this namespace"})
		}

		return err
	}

	return nil
}

func accessPolicyStoreError(id string, err error) error {
	if errors.Is(err, store.ErrNoDocuments) {
		return NewErrAccessPolicyNotFound(id, err)
	}

	return err
}

func (s *service) resolveAccessPolicyFilter(ctx context.Context, sc scope.Scope, reqFilter requests.AccessPolicyFilter) (models.AccessPolicyFilter, error) {
	filter := models.AccessPolicyFilter{All: reqFilter.All}

	if reqFilter.All != (len(reqFilter.Tags) == 0) {
		return filter, NewErrAccessPolicyInvalidField(map[string]string{
			"filter": "must select every device or name at least one tag, not both",
		})
	}

	if reqFilter.All {
		return filter, nil
	}

	tags, _, err := s.store.TagList(ctx, sc)
	if err != nil {
		return filter, NewErrTagEmpty(sc.TenantID(), err)
	}

	tagIDs := make([]string, 0, len(reqFilter.Tags))
	for _, tagName := range reqFilter.Tags {
		found := false
		for _, tag := range tags {
			if tagName == tag.Name {
				tagIDs = append(tagIDs, tag.ID)
				found = true

				break
			}
		}

		if !found {
			return filter, NewErrTagNotFound(tagName, nil)
		}
	}

	filter.TagIDs = tagIDs

	return filter, nil
}

func (s *service) seedAccessPolicy(ctx context.Context, tenantID, ownerID string) error {
	has, err := s.NamespaceHasAccessPolicies(ctx, tenantID)
	if err != nil {
		return err
	}

	if has {
		return nil
	}

	if _, err := s.store.AccessPolicyCreate(ctx, models.NewOwnerAccessPolicy(tenantID, ownerID)); err != nil {
		return err
	}

	return nil
}
