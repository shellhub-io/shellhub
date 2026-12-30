package services

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

// ContainerPolicyService owns the rules that say which containers a principal reaches, and what it may
// do with them, on which devices and from which addresses. Access policies have no say in it.
//
// Every method returns [ErrForbidden] for an empty tenant, and a store failure it does not name
// unchanged.
type ContainerPolicyService interface {
	// ContainerPoliciesFor returns the policies that apply to principal on the device from sourceIP. One
	// whose addresses cannot be compared with sourceIP does not.
	// It returns none, and no error, for a user who is not a member or whose role cannot connect to
	// devices and for an API key that is gone or expired. It returns [ErrDeviceNotFound] when the scope
	// holds no such device and [ErrNamespaceNotFound] when the namespace cannot be resolved.
	ContainerPoliciesFor(ctx context.Context, sc scope.Scope, principal models.Principal, deviceUID models.UID, sourceIP string) ([]models.ContainerPolicy, error)

	// ListContainerPolicies returns the namespace's policies, oldest first, and [ErrNamespaceNotFound]
	// when the namespace cannot be resolved.
	ListContainerPolicies(ctx context.Context, tenantID string) ([]models.ContainerPolicy, error)

	// GetContainerPolicy returns one policy. It returns [ErrContainerPolicyNotFound] when the namespace
	// holds no such policy and [ErrNamespaceNotFound] when the namespace cannot be resolved.
	GetContainerPolicy(ctx context.Context, req *requests.ContainerPolicyID) (*models.ContainerPolicy, error)

	// CreateContainerPolicy adds a policy and returns it as stored. It returns [ErrNamespaceNotFound]
	// when the namespace cannot be resolved, [ErrContainerPolicyInvalidField] for a subject that names no
	// one who could connect or hosts that give neither every one nor a tag, or both, [ErrNoTags] when
	// the namespace's tags cannot be listed, [ErrTagNameNotFound] for a tag name it does not hold and
	// [ErrContainerPolicyLimitReached] when the namespace already holds 100 policies; requests made at
	// the same time do not get past that cap together. It returns [ErrContainerPolicyNotFound] when a
	// parallel request deletes the policy before it is read back. Any other store failure is returned
	// unchanged.
	CreateContainerPolicy(ctx context.Context, req *requests.ContainerPolicyCreate) (*models.ContainerPolicy, error)

	// UpdateContainerPolicy replaces a policy and returns it as stored. It returns
	// [ErrContainerPolicyNotFound] when the namespace holds no such policy, also when a parallel request
	// deletes it, and otherwise fails as CreateContainerPolicy does, the limit aside.
	UpdateContainerPolicy(ctx context.Context, req *requests.ContainerPolicyUpdate) (*models.ContainerPolicy, error)

	// DeleteContainerPolicy removes a policy, and returns [ErrContainerPolicyNotFound] when the
	// namespace holds no such policy.
	DeleteContainerPolicy(ctx context.Context, req *requests.ContainerPolicyID) error
}

const maxContainerPoliciesPerNamespace = 100

func (s *service) ContainerPoliciesFor(ctx context.Context, sc scope.Scope, principal models.Principal, deviceUID models.UID, sourceIP string) ([]models.ContainerPolicy, error) {
	device, err := s.GetDevice(ctx, sc, deviceUID)
	if err != nil {
		return nil, err
	}

	named, err := s.containerPoliciesNaming(ctx, sc, principal)
	if err != nil {
		return nil, err
	}

	return containerPoliciesOn(named, device, sourceIP), nil
}

func (s *service) containerPoliciesNaming(ctx context.Context, sc scope.Scope, principal models.Principal) ([]models.ContainerPolicy, error) {
	role, ok, err := s.connectingRole(ctx, sc, principal)
	if err != nil || !ok {
		return nil, err
	}

	policies, err := s.store.ContainerPolicyList(ctx, sc)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(policies, func(policy models.ContainerPolicy) bool {
		return !slices.ContainsFunc(policy.Subject.Each(), func(subject models.PolicySubject) bool {
			return subjectMatches(subject, principal, role)
		})
	}), nil
}

func containerPoliciesOn(policies []models.ContainerPolicy, device *models.Device, sourceIP string) []models.ContainerPolicy {
	matched := make([]models.ContainerPolicy, 0, len(policies))

	for _, policy := range policies {
		if !policy.Filter.Matches(device) {
			continue
		}

		reached, err := sourceIPMatches(policy.SourceIP, sourceIP)
		if err != nil {
			log.WithError(err).WithField("container_policy", policy.ID).
				Warn("container policy failed to evaluate; treating as non-match")
		}

		if reached {
			matched = append(matched, policy)
		}
	}

	return matched
}

func (s *service) connectingRole(ctx context.Context, sc scope.Scope, principal models.Principal) (role authorizer.Role, ok bool, err error) {
	switch principal.Kind {
	case models.PrincipalAPIKey:
		key, err := s.store.APIKeyResolve(ctx, sc, store.APIKeyUUIDResolver, principal.ID)
		if errors.Is(err, store.ErrNoDocuments) {
			return authorizer.RoleInvalid, false, nil
		}

		return authorizer.RoleInvalid, err == nil && key.IsValid(s.clock.Now()), err
	case models.PrincipalUser:
		namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, sc.TenantID())
		if err != nil {
			return authorizer.RoleInvalid, false, NewErrNamespaceNotFound(sc.TenantID(), err)
		}

		member, found := namespace.FindMember(principal.ID)
		if !found {
			return authorizer.RoleInvalid, false, nil
		}

		return member.Role, member.Role.HasPermission(authorizer.DeviceConnect), nil
	default:
		return authorizer.RoleInvalid, false, nil
	}
}

func (s *service) ListContainerPolicies(ctx context.Context, tenantID string) ([]models.ContainerPolicy, error) {
	sc, err := BoundTo(tenantID)
	if err != nil {
		return nil, err
	}

	namespace, apiKeys, err := s.policySubjects(ctx, sc)
	if err != nil {
		return nil, err
	}

	policies, err := s.store.ContainerPolicyList(ctx, sc)
	if err != nil {
		return nil, err
	}

	for i := range policies {
		policies[i].SubjectMatches = namesAnyPrincipal(namespace, apiKeys, policies[i].Subject, s.clock.Now())
	}

	return policies, nil
}

func (s *service) policySubjects(ctx context.Context, sc scope.Scope) (*models.Namespace, []models.APIKey, error) {
	namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, sc.TenantID())
	if err != nil {
		return nil, nil, NewErrNamespaceNotFound(sc.TenantID(), err)
	}

	apiKeys, _, err := s.store.APIKeyList(ctx, sc)
	if err != nil {
		return nil, nil, err
	}

	return namespace, apiKeys, nil
}

func (s *service) GetContainerPolicy(ctx context.Context, req *requests.ContainerPolicyID) (*models.ContainerPolicy, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return nil, err
	}

	policy, err := s.store.ContainerPolicyGet(ctx, sc, req.ID)
	if err != nil {
		return nil, containerPolicyStoreError(req.ID, err)
	}

	namespace, apiKeys, err := s.policySubjects(ctx, sc)
	if err != nil {
		return nil, err
	}

	policy.SubjectMatches = namesAnyPrincipal(namespace, apiKeys, policy.Subject, s.clock.Now())

	return policy, nil
}

func (s *service) CreateContainerPolicy(ctx context.Context, req *requests.ContainerPolicyCreate) (*models.ContainerPolicy, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return nil, err
	}

	policy, err := s.containerPolicy(ctx, sc, &req.ContainerPolicyRule)
	if err != nil {
		return nil, err
	}

	var id string
	if err := s.store.WithTransaction(ctx, func(ctx context.Context) error {
		held, err := s.store.ContainerPolicyLockNamespace(ctx, sc)
		if err != nil {
			return err
		}

		if held >= maxContainerPoliciesPerNamespace {
			return NewErrLimit(ErrContainerPolicyLimitReached, maxContainerPoliciesPerNamespace, nil)
		}

		id, err = s.store.ContainerPolicyCreate(ctx, sc, policy)

		return err
	}); err != nil {
		return nil, err
	}

	return s.GetContainerPolicy(ctx, &requests.ContainerPolicyID{ID: id, TenantID: req.TenantID})
}

func (s *service) UpdateContainerPolicy(ctx context.Context, req *requests.ContainerPolicyUpdate) (*models.ContainerPolicy, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return nil, err
	}

	policy, err := s.containerPolicy(ctx, sc, &req.ContainerPolicyRule)
	if err != nil {
		return nil, err
	}

	policy.ID = req.ID

	if err := s.store.ContainerPolicyUpdate(ctx, sc, policy); err != nil {
		return nil, containerPolicyStoreError(req.ID, err)
	}

	return s.GetContainerPolicy(ctx, &req.ContainerPolicyID)
}

func (s *service) DeleteContainerPolicy(ctx context.Context, req *requests.ContainerPolicyID) error {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return err
	}

	return containerPolicyStoreError(req.ID, s.store.ContainerPolicyDelete(ctx, sc, req.ID))
}

func (s *service) containerPolicy(ctx context.Context, sc scope.Scope, rule *requests.ContainerPolicyRule) (*models.ContainerPolicy, error) {
	namespace, apiKeys, err := s.policySubjects(ctx, sc)
	if err != nil {
		return nil, err
	}

	subject := models.ContainerPolicySubject{Type: models.PolicySubjectType(rule.Subject.Type), Values: append([]string{}, rule.Subject.Values...)}
	if problem := containerSubjectProblem(namespace, apiKeys, subject); problem != "" {
		return nil, NewErrInvalidFields(ErrContainerPolicyInvalidField, map[string]string{"subject.values": problem})
	}

	filter, err := s.resolvePolicyFilter(ctx, sc, rule.Filter, ErrContainerPolicyInvalidField)
	if err != nil {
		return nil, err
	}

	policy := &models.ContainerPolicy{
		TenantID:   sc.TenantID(),
		Name:       rule.Name,
		Subject:    subject,
		Filter:     filter,
		SourceIP:   normalizeSourceIPs(rule.SourceIP),
		Labels:     rule.Labels,
		Operations: make([]models.ContainerOperation, len(rule.Operations)),
		HostAccess: rule.HostAccess,
	}

	for i, op := range rule.Operations {
		policy.Operations[i] = models.ContainerOperation(op)
	}

	return policy, nil
}

func namesAnyPrincipal(namespace *models.Namespace, apiKeys []models.APIKey, subject models.ContainerPolicySubject, now time.Time) bool {
	return slices.ContainsFunc(subject.Each(), func(one models.PolicySubject) bool {
		return subjectMatchesAnyPrincipal(namespace, apiKeys, one, now)
	})
}

func containerSubjectProblem(namespace *models.Namespace, apiKeys []models.APIKey, subject models.ContainerPolicySubject) string {
	switch named := len(subject.Values); {
	case subject.Type == models.PolicySubjectAllMembers && named > 0:
		return "must be empty when the subject is every member"
	case subject.Type == models.PolicySubjectRole && named == 0:
		return "must name at least one role"
	case (subject.Type == models.PolicySubjectUser || subject.Type == models.PolicySubjectAPIKey) && named != 1:
		return "must name one"
	}

	for _, one := range subject.Each() {
		if problem := subjectProblem(namespace, apiKeys, requests.AccessPolicySubject{Type: string(one.Type), Value: one.Value}); problem != "" {
			return problem
		}
	}

	return ""
}

func containerPolicyStoreError(id string, err error) error {
	if errors.Is(err, store.ErrNoDocuments) {
		return NewErrNotFound(ErrContainerPolicyNotFound, id, err)
	}

	return err
}
