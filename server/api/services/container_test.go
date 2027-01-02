package services

import (
	"testing"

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

func TestReportContainers(t *testing.T) {
	const uid = "device"

	for name, tc := range map[string]struct {
		stored, want error
	}{
		"kept":                         {nil, nil},
		"of a device that is gone":     {store.ErrNoDocuments, NewErrDeviceNotFound(models.UID(uid), store.ErrNoDocuments)},
		"of a device not yet accepted": {store.ErrDeviceNotAccepted, ErrDeviceNotAccepted},
		"the store could not keep":     {assert.AnError, assert.AnError},
	} {
		t.Run(name, func(t *testing.T) {
			sc := scope.MustBounded(containerPolicyTenant)

			st := storemock.NewMockStore(t)
			st.EXPECT().ContainerReplace(mock.Anything, sc, uid, mock.Anything, mock.MatchedBy(func(kept []models.Container) bool {
				return len(kept) == 1 && kept[0].Project == "shop" && kept[0].Image == "\uFFFDabc"
			})).Return(tc.stored).Once()

			err := NewService(st, privateKey, publicKey, storecache.NewNullCache()).ReportContainers(t.Context(), sc, uid, &requests.ContainerReport{
				Containers: []requests.ReportedContainer{{ID: "aa", Image: "\xffabc\x00", Labels: map[string]string{composeProject: "shop"}}, {ID: "aa"}},
			})

			if tc.want == nil {
				require.NoError(t, err)
			} else {
				require.Equal(t, tc.want, err)
			}
		})
	}
}
