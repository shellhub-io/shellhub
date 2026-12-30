package routes

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	gomock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestContainerPolicyFieldBounds(t *testing.T) {
	labels := func(count, key, value int) map[string]string {
		set := make(map[string]string, count)
		for i := range count {
			set[fmt.Sprintf("%0*d", key, i)] = strings.Repeat("v", value)
		}

		return set
	}

	cases := []struct {
		description string
		id          string
		fields      map[string]any
		accepted    bool
	}{
		{"accepts 64 labels at the length limits", "", map[string]any{"labels": labels(64, 255, 255)}, true},
		{"accepts no labels", "", map[string]any{"labels": map[string]string{}}, true},
		{"rejects 65 labels", "", map[string]any{"labels": labels(65, 3, 1)}, false},
		{"rejects an empty label key", "", map[string]any{"labels": map[string]string{"": "v"}}, false},
		{"rejects a label key over 255 characters", "", map[string]any{"labels": labels(1, 256, 1)}, false},
		{"rejects a label value over 255 characters", "", map[string]any{"labels": labels(1, 1, 256)}, false},
		{"accepts 100 source addresses", "", map[string]any{"source_ip": slices.Repeat([]string{"10.0.0.0/8"}, 100)}, true},
		{"rejects 101 source addresses", "", map[string]any{"source_ip": slices.Repeat([]string{"10.0.0.0/8"}, 101)}, false},
		{"rejects a source address that is none", "", map[string]any{"source_ip": []string{"office"}}, false},
		{"rejects four tags", "", map[string]any{"filter": map[string]any{"tags": []string{"a", "b", "c", "d"}}}, false},
		{"accepts no operations", "", map[string]any{"operations": []string{}}, true},
		{"rejects a repeated operation", "", map[string]any{"operations": []string{"exec", "exec"}}, false},
		{"rejects an unknown operation", "", map[string]any{"operations": []string{"exec", "root"}}, false},
		{"rejects view, which every policy grants", "", map[string]any{"operations": []string{"view"}}, false},
		{"rejects an ID that is not a UUID", "shop", nil, false},
	}

	for _, method := range []string{http.MethodPost, http.MethodPut} {
		for _, tc := range cases {
			url, serviceMethod := "/api/container-policies", "CreateContainerPolicy"

			if method == http.MethodPut {
				serviceMethod = "UpdateContainerPolicy"
				url += "/" + "11111111-1111-4111-8111-111111111111"

				if tc.id != "" {
					url = "/api/container-policies/" + tc.id
				}
			} else if tc.id != "" {
				continue
			}

			t.Run(serviceMethod+" "+tc.description, func(t *testing.T) {
				service := mocks.NewMockService(t)
				if tc.accepted {
					service.On(serviceMethod, gomock.Anything, gomock.Anything).Return(&models.ContainerPolicy{}, nil).Once()
				}

				body := map[string]any{"name": "shop", "subject": map[string]any{"type": "all-members"}, "operations": []string{"exec"}}
				maps.Copy(body, tc.fields)

				data, err := json.Marshal(body)
				require.NoError(t, err)

				req := httptest.NewRequestWithContext(t.Context(), method, url, strings.NewReader(string(data)))
				req.Header.Set("Content-Type", "application/json")
				req = identitytest.As(req, identity.Identity{TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner, ID: "000000000000000000000000"})

				rec := httptest.NewRecorder()
				newTestRouter(t, service).ServeHTTP(rec, req)

				want := http.StatusBadRequest
				if tc.accepted {
					want = http.StatusOK
				}

				require.Equal(t, want, rec.Code, rec.Body.String())
			})
		}
	}
}
