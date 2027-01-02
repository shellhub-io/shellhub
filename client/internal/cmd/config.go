package cmd

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/spf13/cobra"
)

func quoteConfigPath(path string) string {
	path = filepath.ToSlash(path)
	if strings.ContainsAny(path, " \t") {
		return `"` + path + `"`
	}

	return path
}

func executable() string {
	self, err := os.Executable()
	if err != nil {
		return "shellhub"
	}

	return quoteConfigPath(self)
}

func renderSSHConfig(s *session.Session, keyPath, knownHosts string) string {
	var b strings.Builder

	b.WriteString("Host *" + hostSuffix + "\n")
	b.WriteString("    ProxyCommand " + executable() + " proxy %h\n")
	b.WriteString("    UserKnownHostsFile " + quoteConfigPath(knownHosts) + "\n")

	keyed := make([]string, 0, len(s.Namespaces))
	for _, ns := range s.Namespaces {
		if !ns.Legacy {
			keyed = append(keyed, ns.Name+".*"+hostSuffix)
		}
	}

	if keyPath != "" && len(keyed) > 0 {
		b.WriteString("\nHost " + strings.Join(keyed, " ") + "\n")
		b.WriteString("    IdentityFile " + quoteConfigPath(keyPath) + "\n")
		b.WriteString("    IdentitiesOnly yes\n")
	}

	return b.String()
}

func includeLine(path string) string {
	return "Include " + quoteConfigPath(path)
}

func ensureInclude(sshConfig, included string) error {
	line := includeLine(included)

	current, err := os.ReadFile(sshConfig) //nolint:gosec // the path is the user's own ssh config
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	for existing := range strings.SplitSeq(string(current), "\n") {
		if strings.TrimSpace(existing) == line {
			return nil
		}
	}

	if err := os.MkdirAll(filepath.Dir(sshConfig), 0o700); err != nil {
		return err
	}

	var updated bytes.Buffer
	updated.WriteString(line + "\n\n")
	updated.Write(current)

	return os.WriteFile(sshConfig, updated.Bytes(), 0o600)
}

func sshConfigBlock(s *session.Session) (string, error) {
	knownHosts, err := session.File(knownHostsName)
	if err != nil {
		return "", err
	}

	keyPath, err := machineKeyPath()
	if err != nil {
		return "", err
	}

	return renderSSHConfig(s, keyPath, knownHosts), nil
}

func installSSHConfig(s *session.Session) error {
	block, err := sshConfigBlock(s)
	if err != nil {
		return err
	}

	if err := session.WriteFile(sshConfigName, []byte(block)); err != nil {
		return err
	}

	included, err := session.File(sshConfigName)
	if err != nil {
		return err
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	return ensureInclude(filepath.Join(home, ".ssh", "config"), included)
}

func newConfigCommand() *cobra.Command {
	var printOnly bool

	command := &cobra.Command{
		Use:   "config",
		Short: "Write an ssh config block so ssh, VS Code and Ansible reach your devices",
		Long: "After it, `ssh root@<namespace>.<device>.shellhub` works with any tool that reads ~/.ssh/config. " +
			"The block goes to the CLI's config directory, and one Include line goes at the top of ~/.ssh/config.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := session.Load()
			if err != nil {
				return err
			}

			if printOnly {
				block, err := sshConfigBlock(s)
				if err != nil {
					return err
				}

				_, err = io.WriteString(cmd.OutOrStdout(), block)

				return err
			}

			if err := installSSHConfig(s); err != nil {
				return err
			}

			example := s.Names()[0]
			cmd.Printf("Devices now answer as <namespace>.<device>%s, as in `ssh root@%s.<device>%s`.\n", hostSuffix, example, hostSuffix)

			return nil
		},
	}

	command.Flags().BoolVar(&printOnly, "print", false, "print the block instead of installing it")

	return command
}
