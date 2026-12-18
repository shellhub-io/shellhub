//go:build !windows

package cmd

import (
	"os"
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

func TestSSHTakesTheLoginFromL(t *testing.T) {
	dir := isolate(t)
	t.Setenv(namespaceEnv, "")

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubSSH(t, dir)

	_, err = run(t, "ssh", "-l", "admin", "web01", "--", "uptime")
	require.ErrorAs(t, err, new(ExitStatusError))

	args := recordedArgs(t, recorded)
	assert.Equal(t, []string{"admin@acme.web01.shellhub", "--", "uptime"}, args[len(args)-3:])

	_, err = run(t, "ssh", "web01", "--", "-oKnownHostsCommand=touch pwned")
	require.ErrorAs(t, err, new(ExitStatusError))

	args = recordedArgs(t, recorded)
	assert.Equal(t, []string{"--", "-oKnownHostsCommand=touch pwned"}, args[len(args)-2:], "ssh reads options again after the host unless -- ends them")

	_, err = run(t, "ssh", "root@web01", "-N", "-L", "8080:127.0.0.1:80")
	require.ErrorAs(t, err, new(ExitStatusError))

	args = recordedArgs(t, recorded)
	assert.Equal(t, []string{"root@acme.web01.shellhub", "-N", "-L", "8080:127.0.0.1:80"}, args[len(args)-4:], "options after the host stay options, as with ssh")

	_, err = run(t, "ssh", "web01", "-l", "admin")
	require.ErrorAs(t, err, new(ExitStatusError))

	args = recordedArgs(t, recorded)
	assert.Contains(t, args, "admin@acme.web01.shellhub", "-l after the host names the login too")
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
