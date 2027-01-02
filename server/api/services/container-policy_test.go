package services

import (
	"context"
	"slices"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const containerPolicyTenant = "00000000-0000-4000-0000-000000000000"

func containerPolicyNamespace() *models.Namespace {
	return &models.Namespace{TenantID: containerPolicyTenant, Members: []models.Member{
		{ID: "ana", Role: authorizer.RoleOwner},
		{ID: "bruno", Role: authorizer.RoleOperator},
		{ID: "olga", Role: authorizer.RoleObserver},
	}}
}

func TestContainerPoliciesFor(t *testing.T) {
	subject := func(name string, kind models.PolicySubjectType, values ...string) models.ContainerPolicy {
		return models.ContainerPolicy{Name: name, Subject: models.ContainerPolicySubject{Type: kind, Values: values}, Filter: models.AccessPolicyFilter{All: true}}
	}

	policies := []models.ContainerPolicy{
		subject("ana", models.PolicySubjectUser, "ana"),
		subject("operators", models.PolicySubjectRole, "administrator", "operator"),
		subject("everyone", models.PolicySubjectAllMembers),
		subject("robot", models.PolicySubjectAPIKey, "key-1"),
	}

	user := func(id string) models.Principal { return models.Principal{Kind: models.PrincipalUser, ID: id} }

	for _, tc := range []struct {
		description string
		principal   models.Principal
		key         *models.APIKey
		keyErr      error
		want        []string
	}{
		{"a member gets the policies naming them and everyone", user("ana"), nil, nil, []string{"ana", "everyone"}},
		{"a member gets the policies naming their role", user("bruno"), nil, nil, []string{"operators", "everyone"}},
		{"a role that cannot connect gets none", user("olga"), nil, nil, nil},
		{"someone outside the namespace gets none", user("eve"), nil, nil, nil},
		{"an API key gets only its own", models.Principal{Kind: models.PrincipalAPIKey, ID: "key-1"}, &models.APIKey{ID: "key-1", ExpiresIn: -1}, nil, []string{"robot"}},
		{"a deleted API key gets none", models.Principal{Kind: models.PrincipalAPIKey, ID: "key-1"}, nil, store.ErrNoDocuments, nil},
		{"no principal gets none", models.Principal{}, nil, nil, nil},
	} {
		t.Run(tc.description, func(t *testing.T) {
			st := storemock.NewMockStore(t)
			st.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, containerPolicyTenant).Return(containerPolicyNamespace(), nil).Maybe()
			st.On("APIKeyResolve", mock.Anything, mock.Anything, store.APIKeyUUIDResolver, "key-1").Return(tc.key, tc.keyErr).Maybe()
			st.On("ContainerPolicyList", mock.Anything, mock.Anything).Return(slices.Clone(policies), nil).Maybe()
			st.On("DeviceResolve", mock.Anything, mock.Anything, store.DeviceUIDResolver, "device").Return(&models.Device{UID: "device"}, nil)

			got, err := NewService(st, privateKey, publicKey, storecache.NewNullCache()).
				ContainerPoliciesFor(t.Context(), scope.MustBounded(containerPolicyTenant), tc.principal, "device", "10.0.0.1")
			require.NoError(t, err)

			var names []string
			for _, policy := range got {
				names = append(names, policy.Name)
			}

			assert.Equal(t, tc.want, names)
		})
	}
}

func TestContainerPoliciesKeepToTheirHostsAndAddresses(t *testing.T) {
	policy := func(name string, filter models.AccessPolicyFilter, from ...string) models.ContainerPolicy {
		return models.ContainerPolicy{Name: name, Filter: filter, SourceIP: from}
	}

	all := models.AccessPolicyFilter{All: true}
	tagged := func(id string) models.AccessPolicyFilter {
		return models.AccessPolicyFilter{TagIDs: []string{id}}
	}

	policies := []models.ContainerPolicy{
		policy("anywhere", all),
		policy("this tag", tagged("shop")),
		policy("another tag", tagged("bank")),
		policy("this network", all, "10.0.0.0/8"),
		policy("another network", all, "192.0.2.0/24"),
	}
	device := &models.Device{TagIDs: []string{"shop"}}

	names := func(ip string) []string {
		var found []string
		for _, policy := range containerPoliciesOn(policies, device, ip) {
			found = append(found, policy.Name)
		}

		return found
	}

	assert.Equal(t, []string{"anywhere", "this tag", "this network"}, names("10.0.0.1"))
	assert.Equal(t, []string{"anywhere", "this tag", "another network"}, names("192.0.2.7"))
	assert.Equal(t, []string{"anywhere", "this tag"}, names("not an address"), "one that cannot be judged grants nothing")
}

func TestCreateContainerPolicyRefuses(t *testing.T) {
	rule := func(change func(*requests.ContainerPolicyRule)) requests.ContainerPolicyRule {
		r := requests.ContainerPolicyRule{
			Name: "shop", Subject: requests.ContainerPolicySubject{Type: "user", Values: []string{"bruno"}}, Filter: requests.AccessPolicyFilter{All: true}, Operations: []string{"view"},
		}
		change(&r)

		return r
	}

	for _, tc := range []struct {
		description string
		rule        requests.ContainerPolicyRule
		held        int64
		want        error
	}{
		{"a subject outside the namespace", rule(func(r *requests.ContainerPolicyRule) { r.Subject.Values = []string{"eve"} }), 0, ErrContainerPolicyInvalidField},
		{"two users", rule(func(r *requests.ContainerPolicyRule) { r.Subject.Values = []string{"ana", "bruno"} }), 0, ErrContainerPolicyInvalidField},
		{"no role", rule(func(r *requests.ContainerPolicyRule) { r.Subject = requests.ContainerPolicySubject{Type: "role"} }), 0, ErrContainerPolicyInvalidField},
		{"a role that cannot connect", rule(func(r *requests.ContainerPolicyRule) {
			r.Subject = requests.ContainerPolicySubject{Type: "role", Values: []string{"owner", "observer"}}
		}), 0, ErrContainerPolicyInvalidField},
		{"every member and a name", rule(func(r *requests.ContainerPolicyRule) { r.Subject.Type = "all-members" }), 0, ErrContainerPolicyInvalidField},
		{"no host", rule(func(r *requests.ContainerPolicyRule) { r.Filter = requests.AccessPolicyFilter{} }), 0, ErrContainerPolicyInvalidField},
		{"every host and a tag", rule(func(r *requests.ContainerPolicyRule) { r.Filter.Tags = []string{"shop"} }), 0, ErrContainerPolicyInvalidField},
		{"one past the limit", rule(func(*requests.ContainerPolicyRule) {}), 100, ErrContainerPolicyLimitReached},
	} {
		t.Run(tc.description, func(t *testing.T) {
			st := storemock.NewMockStore(t)
			st.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, containerPolicyTenant).Return(containerPolicyNamespace(), nil)
			st.On("APIKeyList", mock.Anything, mock.Anything).Return([]models.APIKey{}, int64(0), nil)
			st.On("WithTransaction", mock.Anything, mock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Maybe()
			st.On("ContainerPolicyLockNamespace", mock.Anything, mock.Anything).Return(tc.held, nil).Maybe()

			_, err := NewService(st, privateKey, publicKey, storecache.NewNullCache()).
				CreateContainerPolicy(t.Context(), &requests.ContainerPolicyCreate{TenantID: containerPolicyTenant, ContainerPolicyRule: tc.rule})
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestContainerPolicyWritesAnswerNotFoundForARowThatIsGone(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"

	st := storemock.NewMockStore(t)
	st.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, containerPolicyTenant).Return(containerPolicyNamespace(), nil)
	st.On("APIKeyList", mock.Anything, mock.Anything).Return([]models.APIKey{}, int64(0), nil)
	st.On("ContainerPolicyUpdate", mock.Anything, mock.Anything, mock.Anything).Return(store.ErrNoDocuments).Once()
	st.On("ContainerPolicyDelete", mock.Anything, mock.Anything, id).Return(store.ErrNoDocuments).Once()

	service := NewService(st, privateKey, publicKey, storecache.NewNullCache())

	_, err := service.UpdateContainerPolicy(t.Context(), &requests.ContainerPolicyUpdate{
		ID: id, TenantID: containerPolicyTenant,
		Name: "shop", Subject: requests.ContainerPolicySubject{Type: "all-members"}, Filter: requests.AccessPolicyFilter{All: true}, Operations: []string{"view"},
	})
	require.ErrorIs(t, err, ErrContainerPolicyNotFound)

	err = service.DeleteContainerPolicy(t.Context(), &requests.ContainerPolicyID{ID: id, TenantID: containerPolicyTenant})
	require.ErrorIs(t, err, ErrContainerPolicyNotFound)
}
