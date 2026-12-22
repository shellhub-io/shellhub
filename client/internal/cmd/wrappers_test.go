//go:build !windows

package cmd

import (
	"os"
	osuser "os/user"
	"path/filepath"
	"slices"
	"testing"

	"github.com/shellhub-io/shellhub/client/internal/machinekey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func stubSCP(t *testing.T, dir string) string {
	t.Helper()

	recorded := filepath.Join(dir, "scp-args")
	stub := filepath.Join(dir, "scp")
	require.NoError(t, os.WriteFile(stub, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > "+recorded+"\nexit 0\n"), 0o700)) //nolint:gosec // the stub must be executable

	previous := scpProgram
	scpProgram = stub
	t.Cleanup(func() { scpProgram = previous })

	return recorded
}

func before(args []string, value, anchor string) bool {
	i, j := slices.Index(args, value), slices.Index(args, anchor)

	return i >= 0 && j >= 0 && i < j
}

func TestSSHPassesItsFlagsToTheSystemSSH(t *testing.T) {
	dir := isolate(t)
	t.Setenv(namespaceEnv, "")

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubSSH(t, dir)

	_, err = run(t, "ssh", "-N", "-L", "8080:127.0.0.1:80", "-p", "22", "-P", "prod", "root@web01")
	require.ErrorAs(t, err, new(ExitStatusError))

	args := recordedArgs(t, recorded)
	assert.Equal(t, "root@acme.web01.shellhub", args[len(args)-1], "the flags' values are not taken for the device")
	assert.True(t, before(args, "-L", "root@acme.web01.shellhub"))
	assert.True(t, before(args, "8080:127.0.0.1:80", "root@acme.web01.shellhub"))
	assert.True(t, before(args, "-N", "root@acme.web01.shellhub"))
}

func TestSSHEndsItsOptionsBeforeTheDestination(t *testing.T) {
	dir := isolate(t)
	t.Setenv(namespaceEnv, "")

	previous := currentUser
	currentUser = func() (*osuser.User, error) { return &osuser.User{Username: "alice"}, nil } //nolint:exhaustruct // only the name is read
	t.Cleanup(func() { currentUser = previous })

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubSSH(t, dir)

	for name, tc := range map[string]struct {
		typed []string
		tail  []string
	}{
		"a command after the person's --": {
			typed: []string{"root@web01", "--", "-oKnownHostsCommand=touch pwned"},
			tail:  []string{"--", "root@acme.web01.shellhub", "-oKnownHostsCommand=touch pwned"},
		},
		"options after the host stay options": {
			typed: []string{"root@web01", "-N", "-L", "8080:127.0.0.1:80"},
			tail:  []string{"-N", "-L", "8080:127.0.0.1:80", "--", "root@acme.web01.shellhub"},
		},
		"an option after the host, behind the person's --": {
			typed: []string{"--", "root@web01", "-oKnownHostsCommand=id"},
			tail:  []string{"-l", "root", "--", "root@acme.web01.shellhub", "-oKnownHostsCommand=id"},
		},
		"a flag after the host, behind the person's --": {
			typed: []string{"--", "root@web01", "-v"},
			tail:  []string{"-l", "root", "--", "root@acme.web01.shellhub", "-v"},
		},
		"a login flag after the host, behind the person's --": {
			typed: []string{"--", "web01", "-l", "admin"},
			tail:  []string{"-l", "alice", "--", "alice@acme.web01.shellhub", "-l", "admin"},
		},
		"a value flag with no value, behind the person's --": {
			typed: []string{"--", "-oKnownHostsCommand=touch /tmp/p@web01", "-i"},
			tail:  []string{"--", "-oKnownHostsCommand=touch /tmp/p@acme.web01.shellhub", "-i"},
		},
		"a second -- belongs to the command": {
			typed: []string{"--", "root@web01", "--", "id"},
			tail:  []string{"-l", "root", "--", "root@acme.web01.shellhub", "--", "id"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := run(t, append([]string{"ssh"}, tc.typed...)...)
			require.ErrorAs(t, err, new(ExitStatusError))

			args := recordedArgs(t, recorded)
			assert.Equal(t, tc.tail, args[len(args)-len(tc.tail):])
		})
	}
}

func TestSSHChoosesTheLogin(t *testing.T) {
	dir := isolate(t)
	t.Setenv(namespaceEnv, "")

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubSSH(t, dir)

	for name, tc := range map[string]struct {
		typed []string
		login string
	}{
		"-l before the host":                  {typed: []string{"-l", "admin", "web01", "--", "uptime"}, login: "admin"},
		"-l after the host":                   {typed: []string{"web01", "-l", "admin"}, login: "admin"},
		"-l grouped with another flag":        {typed: []string{"-Nl", "admin", "web01"}, login: "admin"},
		"-o User=":                            {typed: []string{"-o", "User=admin", "web01"}, login: "admin"},
		"-o User with a space after the host": {typed: []string{"web01", "-o", "user admin"}, login: "admin"},
		"-o User in double quotes":            {typed: []string{"-o", `User="admin"`, "web01"}, login: "admin"},
		"-o User in single quotes":            {typed: []string{"-o", "User 'admin'", "web01"}, login: "admin"},
		"@ over a later -l":                   {typed: []string{"root@web01", "-l", "admin"}, login: "root"},
		"@ over an earlier -l":                {typed: []string{"-l", "admin", "root@web01"}, login: "root"},
		"@ over -o User":                      {typed: []string{"-oUser=admin", "root@web01"}, login: "root"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := run(t, append([]string{"ssh"}, tc.typed...)...)
			require.ErrorAs(t, err, new(ExitStatusError))

			args := recordedArgs(t, recorded)
			assert.Equal(t, tc.login, firstLogin(t, args), "ssh uses the first login it reads")
			assert.Contains(t, args, tc.login+"@acme.web01.shellhub")
		})
	}
}

func TestSCPRewritesTheDeviceSideAndRunsTheSystemSCP(t *testing.T) {
	dir := isolate(t)
	t.Setenv(namespaceEnv, "")

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubSCP(t, dir)

	_, err = run(t, "scp", "-r", "./build", "root@web01:/opt/app")
	require.NoError(t, err)

	args := recordedArgs(t, recorded)
	assert.Equal(t, []string{"-r", "--", "./build", "root@acme.web01.shellhub:/opt/app"}, args[len(args)-4:])

	_, err = run(t, "scp", "--", "-notes.txt", "root@web01:")
	require.NoError(t, err)

	args = recordedArgs(t, recorded)
	assert.Equal(t, []string{"--", "-notes.txt", "root@acme.web01.shellhub:."}, args[len(args)-3:], "a name after the person's -- stays a name")

	key, err := machinekey.Load()
	require.NoError(t, err)
	assert.Contains(t, args, key.Path)
}

func TestTheWrappersNameTheVerbThatNeedsNoOpenSSH(t *testing.T) {
	dir := isolate(t)

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	previousSSH, previousSCP := sshProgram, scpProgram
	sshProgram, scpProgram = filepath.Join(dir, "missing-ssh"), filepath.Join(dir, "missing-scp")
	t.Cleanup(func() { sshProgram, scpProgram = previousSSH, previousSCP })

	_, err = run(t, "ssh", "root@web01")
	require.ErrorContains(t, err, "shellhub terminal")

	_, err = run(t, "ssh", "root@web01", "uptime")
	require.ErrorContains(t, err, "shellhub exec", "a command runs through exec, which terminal refuses")

	_, err = run(t, "ssh", "root@web01", "-p", "2222")
	require.ErrorContains(t, err, "shellhub terminal", "options after the host are no command")

	_, err = run(t, "scp", "f", "root@web01:/tmp/")
	require.ErrorContains(t, err, "shellhub cp")
}

func firstLogin(t *testing.T, args []string) string {
	t.Helper()

	i := slices.Index(args, "-l")
	require.GreaterOrEqual(t, i, 0)
	require.Less(t, i+1, len(args))

	return args[i+1]
}

func TestSSHRefusesAFlagWithNoValue(t *testing.T) {
	dir := isolate(t)

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubSSH(t, dir)

	for _, typed := range [][]string{
		{"web01", "-p"},
		{"-Nl"},
		{"-i", "--", "root@web01", "-oKnownHostsCommand=id"},
		{"-Ni", "--", "-oKnownHostsCommand=id@web01"},
		{"root@web01", "-i", "--", "-oKnownHostsCommand=id"},
	} {
		_, err = run(t, append([]string{"ssh"}, typed...)...)
		require.ErrorContains(t, err, "needs a value", "%v: a flag with no value would take the -- ahead of the destination", typed)
	}

	_, err = os.Stat(recorded)
	require.ErrorIs(t, err, os.ErrNotExist, "ssh never ran")
}

func TestSCPRefusesAFlagWithNoValue(t *testing.T) {
	dir := isolate(t)

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubSCP(t, dir)

	for _, typed := range [][]string{
		{"-i", "--", "-oKnownHostsCommand=id", "f", "root@web01:"},
		{"-M", "--", "-oKnownHostsCommand=id", "f", "root@web01:"},
	} {
		_, err = run(t, append([]string{"scp"}, typed...)...)
		require.ErrorContains(t, err, "needs a value", "%v: a flag with no value would take the -- ahead of the files", typed)
	}

	_, err = os.Stat(recorded)
	require.ErrorIs(t, err, os.ErrNotExist, "scp never ran")
}
