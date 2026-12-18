package storetest

import (
	"context"
	"slices"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAccessPolicyTagValueRoundTrip verifies a policy keeps the value each tag selects, through a
// create and an update that changes and clears it.
func (s *Suite) TestAccessPolicyTagValueRoundTrip(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	sc := scope.MustBounded(tenantID)
	site := s.CreateTag(t, WithTagTenant(tenantID), WithTagName("site"))
	production := s.CreateTag(t, WithTagTenant(tenantID), WithTagName("production"))

	policy := &models.AccessPolicy{
		TenantID: tenantID,
		Name:     "lisbon",
		Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
		Filter: models.AccessPolicyFilter{Taggable: models.Taggable{
			TagIDs: []string{site, production},
			Tags:   []models.Tag{{ID: site, Value: new("lisbon")}, {ID: production}},
		}},
		Logins:   []string{"root"},
		SourceIP: []string{},
		Action:   models.PolicyActionAllow,
	}

	id, err := st.AccessPolicyCreate(ctx, policy)
	require.NoError(t, err)

	stored, err := st.AccessPolicyResolve(ctx, sc, store.AccessPolicyIDResolver, id)
	require.NoError(t, err)
	assert.Equal(t, map[string]*string{"site": new("lisbon"), "production": nil}, selectorValues(stored.Filter.Taggable))

	policy.ID = id
	policy.Filter = models.AccessPolicyFilter{
		TagIDs: []string{site, production},
		Tags:   []models.Tag{{ID: site}, {ID: production, Value: new("")}},
	}
	require.NoError(t, st.AccessPolicyUpdate(ctx, policy))

	policies, _, err := st.AccessPolicyList(ctx, sc)
	require.NoError(t, err)

	i := slices.IndexFunc(policies, func(p models.AccessPolicy) bool { return p.ID == id })
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, map[string]*string{"site": nil, "production": new("")}, selectorValues(policies[i].Filter.Taggable))
}

// TestPublicKeyTagValueRoundTrip verifies a public key keeps the value each tag selects, through a
// create and an update that changes it.
func (s *Suite) TestPublicKeyTagValueRoundTrip(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	sc := scope.MustBounded(tenantID)
	site := s.CreateTag(t, WithTagTenant(tenantID), WithTagName("site"))

	fingerprint := s.CreatePublicKey(t, WithPublicKeyTenant(tenantID), func(key *models.PublicKey) {
		key.Filter = models.PublicKeyFilter{
			TagIDs: []string{site},
			Tags:   []models.Tag{{ID: site, Value: new("lisbon")}},
		}
	})

	key, err := st.PublicKeyResolve(ctx, sc, store.PublicKeyFingerprintResolver, fingerprint)
	require.NoError(t, err)
	assert.Equal(t, map[string]*string{"site": new("lisbon")}, selectorValues(key.Filter.Taggable))

	key.Filter.Taggable = models.Taggable{TagIDs: []string{site}, Tags: []models.Tag{{ID: site, Value: new("porto")}}}
	require.NoError(t, st.PublicKeyUpdate(ctx, key))

	keys, _, err := st.PublicKeyList(ctx, sc)
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, map[string]*string{"site": new("porto")}, selectorValues(keys[0].Filter.Taggable))
}

func selectorValues(taggable models.Taggable) map[string]*string {
	values := map[string]*string{}
	for _, tag := range taggable.Tags {
		values[tag.Name] = tag.Value
	}

	return values
}
