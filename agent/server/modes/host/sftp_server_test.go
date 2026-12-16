package host

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/pkg/sftp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "sftp" {
		if err := ServeSFTP(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		os.Exit(0)
	}

	os.Exit(m.Run())
}

func TestServeSFTP_FailsOnAStreamThatIsNotSFTP(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0], "sftp") //nolint:gosec // re-executes the test binary as the SFTP server
	cmd.Stdin = bytes.NewReader([]byte{0xff, 0xff, 0xff, 0xff, 1})

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	var exitErr *exec.ExitError
	require.ErrorAs(t, cmd.Run(), &exitErr, "a server stopped by an error exits non-zero, as sftp-server does")

	assert.Equal(t, 1, exitErr.ExitCode())
	assert.NotEmpty(t, stderr.String())
}

func TestServeSFTP_ServesOnItsStandardStreams(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	cmd := exec.CommandContext(t.Context(), os.Args[0], "sftp") //nolint:gosec // re-executes the test binary as the SFTP server
	cmd.Dir = dir

	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())

	client, err := sftp.NewClientPipe(stdout, stdin)
	require.NoError(t, err)

	wd, err := client.Getwd()
	require.NoError(t, err)
	assert.Equal(t, dir, wd, "the server serves from the directory it was started in")

	require.NoError(t, client.Close())
	require.NoError(t, cmd.Wait(), "the server exits 0 once the client closes the connection")
}
