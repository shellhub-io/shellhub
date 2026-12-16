package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/shellhub-io/shellhub/client/internal/machinekey"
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

func renderSSHConfig(s *session.Session, keyPath, knownHosts string, https bool) string {
	host, port := gatewayHost(s.SSH)

	identity := ""
	if keyPath != "" {
		identity = fmt.Sprintf("    IdentityFile %s\n    IdentitiesOnly yes\n", quoteConfigPath(keyPath))
	}

	known := "    UserKnownHostsFile " + quoteConfigPath(knownHosts) + "\n"

	var b strings.Builder

	if !https {
		for _, ns := range s.Namespaces {
			if ns.Legacy {
				b.WriteString("Host " + ns.Name + ".*" + hostSuffix + "\n    ProxyCommand " + executable() + " proxy %h\n\n")
			}
		}
	}

	b.WriteString("Host *" + hostSuffix + "\n")

	if https {
		b.WriteString("    ProxyCommand " + executable() + " proxy %h\n")
	} else {
		jump := host
		if port != "22" {
			jump = host + ":" + port
		}

		b.WriteString("    ProxyJump " + jumpUser + "@" + jump + "\n")
	}

	b.WriteString(known)

	for _, ns := range s.Namespaces {
		if ns.Legacy || identity == "" {
			continue
		}

		b.WriteString("\nHost " + ns.Name + ".*" + hostSuffix + "\n")
		b.WriteString(identity)
	}

	if !https {
		b.WriteString("\nHost " + host + "\n")

		if port != "22" {
			b.WriteString("    Port " + port + "\n")
		}

		b.WriteString(known)

		if s.AnyKeyed() && identity != "" {
			b.WriteString("\nMatch originalhost " + host + " user *,!*@*\n")
			b.WriteString(identity)
		}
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

func newConfigCommand() *cobra.Command {
	var (
		printOnly bool
		https     bool
	)

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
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

			knownHosts, err := session.File(knownHostsName)
			if err != nil {
				return err
			}

			keyPath := ""
			key, err := machinekey.Load()
			switch {
			case err == nil:
				keyPath = key.Path
			case !errors.Is(err, os.ErrNotExist):
				return err
			}

			block := renderSSHConfig(s, keyPath, knownHosts, https)

			if printOnly {
				_, err := io.WriteString(cmd.OutOrStdout(), block)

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

			if err := ensureInclude(filepath.Join(home, ".ssh", "config"), included); err != nil {
				return err
			}

			example := s.Names()[0]
			cmd.Printf("Devices now answer as <namespace>.<device>%s, as in `ssh root@%s.<device>%s`.\n", hostSuffix, example, hostSuffix)

			return nil
		},
	}

	command.Flags().BoolVar(&printOnly, "print", false, "print the block instead of installing it")
	command.Flags().BoolVar(&https, "https", false, "reach the gateway over HTTPS, for networks that block its SSH port")

	return command
}
