package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHostKeyFilesPutsTheSingleFileFirst(t *testing.T) {
	cases := map[string]struct {
		env      sshEnv
		expected []string
	}{
		"only the single file": {env: sshEnv{HostKeyFile: "/run/secrets/ssh_private_key"}, expected: []string{"/run/secrets/ssh_private_key"}}, //nolint:exhaustruct // only the host key settings matter
		"only the list":        {env: sshEnv{HostKeyFiles: "/a /b"}, expected: []string{"/a", "/b"}},                                           //nolint:exhaustruct // only the host key settings matter
		"both":                 {env: sshEnv{HostKeyFile: "/rsa", HostKeyFiles: " /ed25519  "}, expected: []string{"/rsa", "/ed25519"}},        //nolint:exhaustruct // only the host key settings matter
		"neither":              {env: sshEnv{}, expected: []string{}},                                                                          //nolint:exhaustruct // only the host key settings matter
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.env.hostKeyFiles())
		})
	}
}
