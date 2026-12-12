package requests_test

import (
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/validator"
	"github.com/stretchr/testify/assert"
)

func TestPublicKeyFilterSelectsDevices(t *testing.T) {
	cases := []struct {
		description string
		filter      requests.PublicKeyFilter
		valid       bool
	}{
		{"accepts a hostname pattern", requests.PublicKeyFilter{Hostname: ".*"}, true},
		{"accepts a tag list", requests.PublicKeyFilter{Tags: []string{"production"}}, true},
		{"refuses a filter with neither hostname nor tags", requests.PublicKeyFilter{}, false},
		{"refuses an empty tag list without a hostname", requests.PublicKeyFilter{Tags: []string{}}, false},
		{"refuses a hostname together with tags", requests.PublicKeyFilter{Hostname: ".*", Tags: []string{"production"}}, false},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			t.Run("on create", func(t *testing.T) {
				valid := validator.New().Struct(&requests.PublicKeyCreate{
					Data:     []byte("ssh-ed25519 AAAA"),
					Filter:   tc.filter,
					Name:     "deploy",
					Username: ".*",
				}) == nil
				assert.Equal(t, tc.valid, valid)
			})

			t.Run("on update", func(t *testing.T) {
				valid := validator.New().Struct(&requests.PublicKeyUpdate{
					Fingerprint: "8e:b3:e2:ce:3c:6c:27:ff:51:c9:5d:77:af:92:2f:d8",
					Filter:      tc.filter,
					Name:        "deploy",
					Username:    ".*",
				}) == nil
				assert.Equal(t, tc.valid, valid)
			})
		})
	}
}
