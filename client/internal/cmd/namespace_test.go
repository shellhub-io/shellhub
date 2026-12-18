package cmd

import (
	"os"
	"testing"

	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func twoNamespaces() *session.Session {
	return &session.Session{ //nolint:exhaustruct // only the namespaces are read
		Namespaces: []session.Namespace{{Tenant: acmeTenant, Name: "acme"}, {Tenant: betaTenant, Name: "beta"}},
	}
}

func TestATargetResolvesItsNamespaceInOrder(t *testing.T) {
	for name, tc := range map[string]struct {
		session *session.Session
		device  string
		flag    string
		env     string
		target  string
		source  namespaceSource
		err     string
		unknown string
	}{
		"a qualified name": {
			session: twoNamespaces(), device: "beta.db01", env: "acme",
			target: "beta.db01",
		},
		"a qualified name with the suffix": {
			session: twoNamespaces(), device: "beta.db01.shellhub",
			target: "beta.db01",
		},
		"the flag before everything else": {
			session: func() *session.Session {
				s := twoNamespaces()
				s.DefaultNamespace = "acme"

				return s
			}(),
			device: "db01", flag: "beta", env: "acme",
			target: "beta.db01", source: sourceFlag,
		},
		"the environment before the saved default": {
			session: func() *session.Session {
				s := twoNamespaces()
				s.DefaultNamespace = "acme"

				return s
			}(),
			device: "db01", env: "beta",
			target: "beta.db01", source: sourceEnv,
		},
		"the saved default": {
			session: func() *session.Session {
				s := twoNamespaces()
				s.DefaultNamespace = "beta"

				return s
			}(),
			device: "db01",
			target: "beta.db01", source: sourceSaved,
		},
		"a saved default the login no longer holds": {
			session: func() *session.Session {
				s := twoNamespaces()
				s.DefaultNamespace = "gone"

				return s
			}(),
			device: "db01",
			err:    "acme, beta",
		},
		"the only namespace": {
			session: &session.Session{Namespaces: []session.Namespace{{Tenant: acmeTenant, Name: "acme"}}}, //nolint:exhaustruct // only the namespaces are read
			device:  "web01",
			target:  "acme.web01", source: sourceOnly,
		},
		"nothing names one": {
			session: twoNamespaces(), device: "web01",
			err: "acme, beta",
		},
		"a qualified name the flag contradicts": {
			session: twoNamespaces(), device: "acme.web01", flag: "beta",
			err: "acme.web01",
		},
		"a flag naming a namespace the login lacks": {
			session: twoNamespaces(), device: "web01", flag: "gone",
			unknown: "gone",
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := withEnvironment(t.Context(), environment{namespace: tc.env, authSock: "", term: ""})

			target, err := resolveTarget(ctx, tc.session, tc.device, tc.flag)
			if tc.unknown != "" {
				var unknown *session.UnknownNamespaceError
				require.ErrorAs(t, err, &unknown)
				assert.Equal(t, tc.unknown, unknown.Name)

				return
			}

			if tc.err != "" {
				require.ErrorContains(t, err, tc.err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.target, target.Name())
			assert.Equal(t, tc.source, target.Source)
		})
	}
}

func TestNamespaceUseSavesTheDefaultAndCurrentReportsIt(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	_, err := login(t, &fakeServer{tenants: []string{acmeTenant, betaTenant}}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	_, err = run(t, "namespace", "current")
	require.ErrorContains(t, err, "acme, beta", "two namespaces and no default name none")

	_, err = run(t, "namespace", "use", "gone")

	var unknown *session.UnknownNamespaceError
	require.ErrorAs(t, err, &unknown)
	assert.Equal(t, "gone", unknown.Name)

	_, err = run(t, "namespace", "use", "beta")
	require.NoError(t, err)

	out, err := run(t, "namespace", "current")
	require.NoError(t, err)
	assert.Equal(t, "beta (saved)\n", out)

	out, err = run(t, "namespace", "current", "--short")
	require.NoError(t, err)
	assert.Equal(t, "beta\n", out)

	t.Setenv(namespaceEnv, "acme")

	out, err = run(t, "namespace", "current")
	require.NoError(t, err)
	assert.Equal(t, "acme (env "+namespaceEnv+")\n", out)

	out, err = run(t, "namespace", "ls")
	require.NoError(t, err)
	assert.Equal(t, "* acme\n  beta\n", out)

	_, err = run(t, "namespace", "use", "--unset")
	require.NoError(t, err)

	stored, err := session.Load()
	require.NoError(t, err)
	assert.Empty(t, stored.DefaultNamespace)
}

func TestLoginKeepsADefaultTheGrantStillTicks(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server := &fakeServer{tenants: []string{acmeTenant, betaTenant}} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = run(t, "namespace", "use", "beta")
	require.NoError(t, err)

	stored, err := session.Load()
	require.NoError(t, err)

	browserThatSignsIn(t, server)

	_, err = run(t, "login", stored.Server)
	require.NoError(t, err)

	stored, err = session.Load()
	require.NoError(t, err)
	assert.Equal(t, "beta", stored.DefaultNamespace, "a namespace still ticked stays the default")

	server.mu.Lock()
	server.tenants = []string{acmeTenant}
	server.mu.Unlock()

	_, err = run(t, "login", stored.Server)
	require.NoError(t, err)

	stored, err = session.Load()
	require.NoError(t, err)
	assert.Empty(t, stored.DefaultNamespace, "an unticked namespace stops being the default")
}

func TestSSHTakesTheSavedDefaultForABareName(t *testing.T) {
	dir := isolate(t)
	t.Setenv(namespaceEnv, "")

	_, err := login(t, &fakeServer{tenants: []string{acmeTenant, betaTenant}}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	_, err = run(t, "namespace", "use", "beta")
	require.NoError(t, err)

	recorded := stubSSH(t, dir)

	_, err = run(t, "ssh", "root@db01")
	require.ErrorAs(t, err, new(ExitStatusError))
	assert.Contains(t, recordedArgs(t, recorded), "root@beta.db01.shellhub")
}

func TestWhatACommandPrintsGoesToStdout(t *testing.T) {
	root := NewRootCommand("test")

	assert.Equal(t, os.Stdout, root.OutOrStderr(), "cobra's Print goes to stderr unless Out is set, and a script reads stdout")
}
