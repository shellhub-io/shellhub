package app

import (
	"testing"

	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHostKeyFilesSplitsTheListInOrder(t *testing.T) {
	cases := map[string]struct {
		values   map[string]string
		expected []string
	}{
		"one file":      {values: map[string]string{"SSH_HOST_KEY_FILE": "/run/secrets/ssh_private_key"}, expected: []string{"/run/secrets/ssh_private_key"}},
		"two files":     {values: map[string]string{"SSH_HOST_KEY_FILE": "/rsa:/ed25519"}, expected: []string{"/rsa", "/ed25519"}},
		"empty entries": {values: map[string]string{"SSH_HOST_KEY_FILE": ":/rsa::/ed25519:"}, expected: []string{"/rsa", "/ed25519"}},
		"unset":         {values: map[string]string{}, expected: []string{}},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env, err := envs.ParseWithPrefix[sshEnv](envs.Map(tc.values), "SSH_")
			require.NoError(t, err)

			assert.Equal(t, tc.expected, env.hostKeyFiles())
		})
	}
}
