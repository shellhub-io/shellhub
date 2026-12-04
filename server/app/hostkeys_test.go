package app

import (
	"testing"

	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHostKeyFilesPutsTheSingleFileFirst(t *testing.T) {
	cases := map[string]struct {
		values   map[string]string
		expected []string
	}{
		"only the single file": {values: map[string]string{"SSH_HOST_KEY_FILE": "/run/secrets/ssh_private_key"}, expected: []string{"/run/secrets/ssh_private_key"}},
		"only the list":        {values: map[string]string{"SSH_HOST_KEY_FILES": "/a /b"}, expected: []string{"/a", "/b"}},
		"both":                 {values: map[string]string{"SSH_HOST_KEY_FILE": "/rsa", "SSH_HOST_KEY_FILES": " /ed25519  "}, expected: []string{"/rsa", "/ed25519"}},
		"neither":              {values: map[string]string{}, expected: []string{}},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env, err := envs.ParseWithPrefix[sshEnv](envs.Map(tc.values), "SSH_")
			require.NoError(t, err)

			assert.Equal(t, tc.expected, env.hostKeyFiles())
		})
	}
}
