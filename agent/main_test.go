package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrintPairingInstructionsKeepsTheCodeOffTheBrowserCommandLine(t *testing.T) {
	dir := t.TempDir()
	opened := filepath.Join(dir, "opened")

	xdgOpen := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$XDG_OPEN_ARGS\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "xdg-open"), []byte(xdgOpen), 0o700)) //nolint:gosec // the stub must be executable
	t.Setenv("XDG_OPEN_ARGS", opened)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	out := new(bytes.Buffer)
	cmd := &cobra.Command{Use: "login"}
	cmd.SetOut(out)

	printPairingInstructions(cmd, "https://shellhub.example.com/", "Y9BD55MV")

	args, err := os.ReadFile(opened) //nolint:gosec // the path comes from t.TempDir
	require.NoError(t, err)
	assert.Equal(t, "https://shellhub.example.com/accept-device\n", string(args))

	assert.Contains(t, out.String(), "Y9BD-55MV")
	assert.Contains(t, out.String(), "https://shellhub.example.com/accept-device?code=Y9BD55MV")
}
