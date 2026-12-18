package cmd

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loggedInWithFiles(t *testing.T) (string, *fakeDevice) {
	t.Helper()

	dir := isolate(t)
	t.Setenv(namespaceEnv, "")

	device := newFakeDevice(t)

	_, err := login(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	return dir, device
}

func TestCpCopiesAFileUpAndBackDown(t *testing.T) {
	dir, _ := loggedInWithFiles(t)

	local := filepath.Join(dir, "app.conf")
	require.NoError(t, os.WriteFile(local, []byte("listen 8080\n"), 0o600))

	_, stderr, err := runSplit(t, "cp", local, "root@web01:/app.conf")
	require.NoError(t, err)
	assert.Contains(t, stderr, "→ acme.web01")

	back := filepath.Join(dir, "back")
	require.NoError(t, os.Mkdir(back, 0o700))

	_, err = run(t, "cp", "root@acme.web01:/app.conf", back)
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(back, "app.conf")) //nolint:gosec // a file this test wrote
	require.NoError(t, err)
	assert.Equal(t, "listen 8080\n", string(data), "a directory destination takes the source's name, as in scp")
}

func TestCpCopiesADirectoryWithR(t *testing.T) {
	dir, _ := loggedInWithFiles(t)

	tree := filepath.Join(dir, "build")
	require.NoError(t, os.MkdirAll(filepath.Join(tree, "assets"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(tree, "index.html"), []byte("<html>"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(tree, "assets", "app.js"), []byte("run()"), 0o600))

	_, err := run(t, "cp", tree, "root@web01:/opt/build")
	require.ErrorContains(t, err, "-r", "a directory needs -r")

	_, err = run(t, "cp", "-r", tree, "root@web01:/opt/build")
	require.NoError(t, err)

	restored := filepath.Join(dir, "restored")

	_, err = run(t, "cp", "-r", "root@web01:/opt/build", restored)
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(restored, "assets", "app.js")) //nolint:gosec // a file this test wrote
	require.NoError(t, err)
	assert.Equal(t, "run()", string(data))
}

func TestCpKeepsTheModificationTimeWithP(t *testing.T) {
	dir, _ := loggedInWithFiles(t)

	local := filepath.Join(dir, "old.log")
	require.NoError(t, os.WriteFile(local, []byte("old"), 0o600))

	then := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	require.NoError(t, os.Chtimes(local, then, then))

	_, err := run(t, "cp", "-p", local, "root@web01:/old.log")
	require.NoError(t, err)

	back := filepath.Join(dir, "old-back.log")

	_, err = run(t, "cp", "-p", "root@web01:/old.log", back)
	require.NoError(t, err)

	info, err := os.Stat(back)
	require.NoError(t, err)
	assert.True(t, info.ModTime().Equal(then), "got %s", info.ModTime())
}

func TestCpNeedsExactlyOneRemoteSide(t *testing.T) {
	dir, _ := loggedInWithFiles(t)

	_, err := run(t, "cp", filepath.Join(dir, "a"), filepath.Join(dir, "b"))
	require.ErrorIs(t, err, errCpOneRemote)

	_, err = run(t, "cp", "web01:/a", "web01:/b")
	require.ErrorIs(t, err, errCpOneRemote)
}

func TestCpSaysWhenTheDeviceServesNoSFTP(t *testing.T) {
	dir, device := loggedInWithFiles(t)
	device.noSFTP = true

	local := filepath.Join(dir, "f")
	require.NoError(t, os.WriteFile(local, []byte("x"), 0o600))

	_, err := run(t, "cp", local, "root@web01:/tmp/f")
	require.ErrorContains(t, err, "acme.web01")
	require.ErrorContains(t, err, "SFTP")
}

func TestADownloadStaysInsideItsDestination(t *testing.T) {
	local := t.TempDir()

	for remote, want := range map[string]string{
		"/opt/app/index.html":   filepath.Join(local, "index.html"),
		"/opt/app/sub/.env":     filepath.Join(local, "sub", ".env"),
		".env":                  "",
		"/opt/app/../../etc/x":  "",
		"/elsewhere/x":          "",
		`/opt/app/a\..\..\evil`: "",
	} {
		root := "/opt/app"
		if remote == ".env" {
			root, want = ".", filepath.Join(local, ".env")
		}

		got, err := localTarget(local, root, remote)
		if want == "" {
			require.ErrorIs(t, err, errEscapes, remote)

			continue
		}

		require.NoError(t, err, remote)
		assert.Equal(t, want, got, "a dotfile keeps its name")
	}
}

func TestAWindowsDriveIsALocalPath(t *testing.T) {
	for _, arg := range []string{`C:\Users\me\f`, "C:/Users/me/f", "C:f", "./web01:/x", "/tmp/a:b"} {
		_, remote := parseRemote(arg)
		assert.False(t, remote, arg)
	}

	parsed, remote := parseRemote("root@edge.gw:/tmp")
	require.True(t, remote)
	assert.Equal(t, remotePath{login: "root", device: "edge.gw", path: "/tmp"}, parsed)
}

func TestCpOverTheSSHPort(t *testing.T) {
	dir := isolate(t)
	t.Setenv(namespaceEnv, "")

	device := newFakeDevice(t)
	server := &fakeServer{device: device, sshAddress: device.gateway(t)} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	local := filepath.Join(dir, "f")
	require.NoError(t, os.WriteFile(local, []byte("over ssh"), 0o600))

	_, err = run(t, "cp", local, "root@web01:/f")
	require.NoError(t, err)

	back := filepath.Join(dir, "back")

	_, err = run(t, "cp", "root@web01:/f", back)
	require.NoError(t, err)

	data, err := os.ReadFile(back) //nolint:gosec // a file this test wrote
	require.NoError(t, err)
	assert.Equal(t, "over ssh", string(data))

	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Empty(t, server.jumps)
}

func TestCpKeepsModesAndDirectoryTimesWithP(t *testing.T) {
	dir, _ := loggedInWithFiles(t)

	then := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)

	tree := filepath.Join(dir, "tree")
	require.NoError(t, os.MkdirAll(filepath.Join(tree, "bin"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(tree, "bin", "run"), []byte("#!/bin/sh"), 0o600))
	require.NoError(t, os.Chmod(filepath.Join(tree, "bin", "run"), 0o751)) //nolint:gosec // a mode past 0600 is what shows it was carried
	require.NoError(t, os.Chmod(filepath.Join(tree, "bin"), 0o711))        //nolint:gosec // a mode past 0600 is what shows it was carried
	require.NoError(t, os.Chtimes(filepath.Join(tree, "bin"), then, then))

	_, err := run(t, "cp", "-r", "-p", tree, "root@web01:/tree")
	require.NoError(t, err)

	back := filepath.Join(dir, "back")

	_, err = run(t, "cp", "-r", "-p", "root@web01:/tree", back)
	require.NoError(t, err)

	file, err := os.Stat(filepath.Join(back, "bin", "run"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o751), file.Mode().Perm(), "the file keeps its mode past the umask")

	sub, err := os.Stat(filepath.Join(back, "bin"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o711), sub.Mode().Perm())
	assert.True(t, sub.ModTime().Equal(then), "a directory keeps its time though its contents were written after it: %s", sub.ModTime())
}

func TestCpRUploadsWhatASymlinkPointsToWithItsMode(t *testing.T) {
	dir, _ := loggedInWithFiles(t)

	tree := filepath.Join(dir, "proj")
	require.NoError(t, os.Mkdir(tree, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "secrets.env"), []byte("TOKEN=1"), 0o600))
	require.NoError(t, os.Symlink(filepath.Join(dir, "secrets.env"), filepath.Join(tree, ".env")))

	_, err := run(t, "cp", "-r", tree, "root@web01:/srv/proj")
	require.NoError(t, err)

	back := filepath.Join(dir, "back")

	_, err = run(t, "cp", "-r", "-p", "root@web01:/srv/proj", back)
	require.NoError(t, err)

	copied, err := os.Lstat(filepath.Join(back, ".env"))
	require.NoError(t, err)
	assert.True(t, copied.Mode().IsRegular())
	assert.Equal(t, os.FileMode(0o600), copied.Mode().Perm(), "the mode is the file's, not the link's 0777")
}

func TestCpRRefusesASymlinkToADirectoryOnTheWayUp(t *testing.T) {
	dir, _ := loggedInWithFiles(t)

	tree := filepath.Join(dir, "app")
	require.NoError(t, os.MkdirAll(filepath.Join(tree, "releases", "v2"), 0o700))
	require.NoError(t, os.Symlink(filepath.Join(tree, "releases", "v2"), filepath.Join(tree, "current")))

	_, err := run(t, "cp", "-r", tree, "root@web01:/opt/app")
	require.ErrorContains(t, err, "not a regular file")
}

func TestCpRDownloadsWhatARemoteSymlinkPointsTo(t *testing.T) {
	dir, device := loggedInWithFiles(t)

	tree := filepath.Join(dir, "opt")
	require.NoError(t, os.MkdirAll(filepath.Join(tree, "releases"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(tree, "secrets.env"), []byte("TOKEN=1"), 0o600))

	_, err := run(t, "cp", "-r", tree, "root@web01:/opt")
	require.NoError(t, err)

	link := sftp.NewRequest("Symlink", "/opt/secrets.env")
	link.Target = "/opt/.env"
	require.NoError(t, device.files.FileCmd.Filecmd(link))

	back := filepath.Join(dir, "back")

	_, err = run(t, "cp", "-r", "-p", "root@web01:/opt", back)
	require.NoError(t, err)

	copied, err := os.Lstat(filepath.Join(back, ".env"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), copied.Mode().Perm(), "the mode is the file's, not the link's")

	data, err := os.ReadFile(filepath.Join(back, ".env")) //nolint:gosec // a file this test wrote
	require.NoError(t, err)
	assert.Equal(t, "TOKEN=1", string(data))

	directory := sftp.NewRequest("Symlink", "/opt/releases")
	directory.Target = "/opt/current"
	require.NoError(t, device.files.FileCmd.Filecmd(directory))

	_, err = run(t, "cp", "-r", "root@web01:/opt", filepath.Join(dir, "again"))
	require.ErrorContains(t, err, "not a regular file")
}

func TestCpRFollowsARemoteRootThatIsASymlink(t *testing.T) {
	dir, device := loggedInWithFiles(t)

	tree := filepath.Join(dir, "releases")
	require.NoError(t, os.MkdirAll(filepath.Join(tree, "v42"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(tree, "v42", "index.html"), []byte("<html>"), 0o600))

	_, err := run(t, "cp", "-r", tree, "root@web01:/srv")
	require.NoError(t, err)

	link := sftp.NewRequest("Symlink", "/srv/v42")
	link.Target = "/srv/current"
	require.NoError(t, device.files.FileCmd.Filecmd(link))

	back := filepath.Join(dir, "www")

	_, err = run(t, "cp", "-r", "root@web01:/srv/current", back)
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(back, "index.html")) //nolint:gosec // a file this test wrote
	require.NoError(t, err)
	assert.Equal(t, "<html>", string(data))
}

func TestCpOfADotDotSourceStaysInsideTheDestination(t *testing.T) {
	dir, _ := loggedInWithFiles(t)

	tree := filepath.Join(dir, "srv", "app")
	require.NoError(t, os.MkdirAll(tree, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "srv", "site.conf"), []byte("listen 80"), 0o600))

	_, err := run(t, "cp", "-r", filepath.Join(dir, "srv"), "root@web01:/srv")
	require.NoError(t, err)

	destination := filepath.Join(dir, "work", "dst")
	require.NoError(t, os.MkdirAll(destination, 0o700))

	_, err = run(t, "cp", "-r", "root@web01:/srv/app/..", destination)
	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(dir, "work", "site.conf"))
	require.ErrorIs(t, err, os.ErrNotExist, "nothing lands beside the destination")

	_, err = os.Stat(filepath.Join(destination, "srv", "site.conf"))
	require.NoError(t, err, "the source lands under the destination by its cleaned name")

	_, err = run(t, "cp", "-r", filepath.Join(tree, ".."), "root@web01:/opt/app")
	require.NoError(t, err)
	_, err = run(t, "cp", "-r", filepath.Join(tree, ".."), "root@web01:/opt/app")
	require.NoError(t, err)

	_, err = run(t, "cp", "root@web01:/opt/app/srv/site.conf", filepath.Join(dir, "up.conf"))
	require.NoError(t, err, "an upload into an existing directory lands under it by the cleaned name")
}

func TestCpRRefusesAListingThatNamesItsOwnDirectory(t *testing.T) {
	dir, device := loggedInWithFiles(t)

	tree := filepath.Join(dir, "data")
	require.NoError(t, os.Mkdir(tree, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(tree, "a"), []byte("a"), 0o600))

	_, err := run(t, "cp", "-r", tree, "root@web01:/data")
	require.NoError(t, err)

	device.timed.mu.Lock()
	device.timed.selfIn = "/data"
	device.timed.mu.Unlock()

	done := make(chan error, 1)
	go func() {
		_, err := run(t, "cp", "-r", "root@web01:/data", filepath.Join(dir, "out"))
		done <- err
	}()

	select {
	case err := <-done:
		require.ErrorIs(t, err, errEscapes)
	case <-time.After(10 * time.Second):
		t.Fatal("a listing naming its own directory sent the walk around forever")
	}
}

func TestCpRUploadsADirectoryReachedThroughASymlink(t *testing.T) {
	dir, _ := loggedInWithFiles(t)

	tree := filepath.Join(dir, "proj")
	require.NoError(t, os.Mkdir(tree, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(tree, "main.go"), []byte("package main"), 0o600))
	require.NoError(t, os.Symlink(tree, filepath.Join(dir, "proj-link")))

	_, err := run(t, "cp", "-r", filepath.Join(dir, "proj-link"), "root@web01:/srv")
	require.NoError(t, err)

	_, err = run(t, "cp", "root@web01:/srv/main.go", filepath.Join(dir, "back.go"))
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(dir, "back.go")) //nolint:gosec // a file this test wrote
	require.NoError(t, err)
	assert.Equal(t, "package main", string(data))
}

func TestCpRefusesADotDotSourceTheDeviceResolvesOutsideTheDestination(t *testing.T) {
	dir, device := loggedInWithFiles(t)

	tree := filepath.Join(dir, "srv", "app")
	require.NoError(t, os.MkdirAll(tree, 0o700))

	_, err := run(t, "cp", "-r", filepath.Join(dir, "srv"), "root@web01:/srv")
	require.NoError(t, err)

	device.timed.mu.Lock()
	device.timed.real[".."] = `/..\..\Startup`
	device.timed.mu.Unlock()

	destination := filepath.Join(dir, "dst")
	require.NoError(t, os.Mkdir(destination, 0o700))

	_, err = run(t, "cp", "-r", "root@web01:..", destination)
	require.ErrorIs(t, err, errEscapes)
}

func TestCpSetsAFilesModeBeforeWritingItsContents(t *testing.T) {
	dir, device := loggedInWithFiles(t)

	key := filepath.Join(dir, "id_ed25519")
	require.NoError(t, os.WriteFile(key, []byte("PRIVATE"), 0o600))

	_, err := run(t, "cp", key, "root@web01:/id_ed25519")
	require.NoError(t, err)

	device.timed.mu.Lock()
	defer device.timed.mu.Unlock()
	assert.Equal(t, os.FileMode(0o600), device.timed.writtenAt["/id_ed25519"], "no other account reads the key while it is written")
}

func TestCpRCarriesDirectoryModesWithoutP(t *testing.T) {
	dir, _ := loggedInWithFiles(t)

	tree := filepath.Join(dir, ".ssh")
	require.NoError(t, os.Mkdir(tree, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(tree, "config"), []byte("Host *"), 0o600))

	_, err := run(t, "cp", "-r", tree, "root@web01:/root/.ssh")
	require.NoError(t, err)

	back := filepath.Join(dir, "back")

	_, err = run(t, "cp", "-r", "root@web01:/root/.ssh", back)
	require.NoError(t, err)

	info, err := os.Stat(back)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm(), "a private directory stays private both ways")
}

func TestCpWithoutPLeavesNothingWritableByOthersOnTheDevice(t *testing.T) {
	dir, _ := loggedInWithFiles(t)

	tree := filepath.Join(dir, "site")
	require.NoError(t, os.Mkdir(tree, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(tree, "app.conf"), []byte("listen 80"), 0o600))
	require.NoError(t, os.Chmod(filepath.Join(tree, "app.conf"), 0o666)) //nolint:gosec // the mode Windows reports for any file that is not read-only
	require.NoError(t, os.Chmod(tree, 0o777))                            //nolint:gosec // the mode Windows reports for any directory

	_, err := run(t, "cp", "-r", tree, "root@web01:/srv/site")
	require.NoError(t, err)

	back := filepath.Join(dir, "back")

	_, err = run(t, "cp", "-r", "-p", "root@web01:/srv/site", back)
	require.NoError(t, err)

	file, err := os.Stat(filepath.Join(back, "app.conf"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), file.Mode().Perm())

	sub, err := os.Stat(back)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), sub.Mode().Perm())
}

func TestCpRLeavesTheModeOfADirectoryThatWasThere(t *testing.T) {
	dir, _ := loggedInWithFiles(t)

	shared := filepath.Join(dir, "shared")
	require.NoError(t, os.MkdirAll(filepath.Join(shared, "srv"), 0o700))
	require.NoError(t, os.Chmod(filepath.Join(shared, "srv"), 0o755)) //nolint:gosec // a mode past 0600 is what shows it was kept

	_, err := run(t, "cp", "-r", filepath.Join(shared, "srv"), "root@web01:/srv")
	require.NoError(t, err)

	private := filepath.Join(dir, "private", "srv")
	require.NoError(t, os.MkdirAll(private, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(private, "a"), []byte("a"), 0o600))

	_, err = run(t, "cp", "-r", private, "root@web01:/")
	require.NoError(t, err)

	back := filepath.Join(dir, "back")

	_, err = run(t, "cp", "-r", "-p", "root@web01:/srv", back)
	require.NoError(t, err)

	info, err := os.Stat(back)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), info.Mode().Perm(), "without -p a copy into a directory that exists does not change its mode")
}

func TestCpWithoutPLeavesTheModeOfAFileThatWasThere(t *testing.T) {
	dir, _ := loggedInWithFiles(t)

	secret := filepath.Join(dir, ".env")
	require.NoError(t, os.WriteFile(secret, []byte("TOKEN=1"), 0o600))

	_, err := run(t, "cp", secret, "root@web01:/app.env")
	require.NoError(t, err)

	require.NoError(t, os.Chmod(secret, 0o644)) //nolint:gosec // a local copy more open than the device's

	_, err = run(t, "cp", secret, "root@web01:/app.env")
	require.NoError(t, err)

	back := filepath.Join(dir, "back.env")

	_, err = run(t, "cp", "-p", "root@web01:/app.env", back)
	require.NoError(t, err)

	info, err := os.Stat(back)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "as with scp, only -p changes the mode of a file the device had")
}

func TestCpRPDoesNotLetTheDeviceChangeTheDestinationItCopiesInto(t *testing.T) {
	dir, device := loggedInWithFiles(t)

	device.timed.mu.Lock()
	device.timed.modes["/"] = 0o777
	device.timed.modes["."] = 0o777
	device.timed.mu.Unlock()

	home := filepath.Join(dir, "home")
	require.NoError(t, os.Mkdir(home, 0o700))

	_, err := run(t, "cp", "-r", "-p", "root@web01:.", home)
	require.NoError(t, err)

	info, err := os.Stat(home)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm(), "the device names no directory here, so it sets no directory's mode")
}

func TestCpRCopiesADotDotThatResolvesToTheRootIntoTheDestination(t *testing.T) {
	dir, device := loggedInWithFiles(t)

	device.timed.mu.Lock()
	device.timed.real[".."] = "/"
	device.timed.mu.Unlock()

	seed := filepath.Join(dir, "site.conf")
	require.NoError(t, os.WriteFile(seed, []byte("listen 80"), 0o600))

	_, err := run(t, "cp", seed, "root@web01:/site.conf")
	require.NoError(t, err)

	work := filepath.Join(dir, "work")
	backup := filepath.Join(work, "backup")
	require.NoError(t, os.MkdirAll(backup, 0o700))

	_, err = run(t, "cp", "-r", "root@web01:..", backup)
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(backup, "site.conf")) //nolint:gosec // a file this test wrote
	require.NoError(t, err, "as with root@web01:/, the root lands in the destination itself")
	assert.Equal(t, "listen 80", string(data))

	_, err = os.Stat(filepath.Join(work, "site.conf"))
	require.ErrorIs(t, err, os.ErrNotExist, "nothing lands beside the destination")

	entries, err := os.ReadDir(backup)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestPrintableReplacesControlCharactersAndLocalTargetRefusesEscapes(t *testing.T) {
	assert.Equal(t, "a?]0;pwned??[2J", Printable("a\x1b]0;pwned\x07\x1b[2J"))

	_, err := localTarget(t.TempDir(), "/opt", "/opt/../\x1b[2Jx")
	require.ErrorIs(t, err, errEscapes)
	assert.NotContains(t, err.Error(), "\x1b", "the name in the error is quoted, not written raw")
}
