package cmd

import (
	"context"
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
	osuser "os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/spf13/cobra"
)

type serviceTools struct {
	systemctl string
	loginctl  string
	goos      string
}

var servicePrograms = serviceTools{systemctl: "systemctl", loginctl: "loginctl", goos: runtime.GOOS}

var errNoServiceManager = errors.New("nothing was installed; create the service from the definition above")

func serviceName(name string) string {
	var b strings.Builder

	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '.', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}

	return b.String()
}

func unitName(name string) string { return "shellhub-forward-" + serviceName(name) + ".service" }

func unitPath(name string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "systemd", "user", unitName(name)), nil
}

var errServiceNeedsKey = errors.New("a service cannot ask for a password or reach your ssh agent; " +
	"add an unencrypted key the device accepts to ~/.ssh")

func checkService(ctx context.Context, resolved target) error {
	if !resolved.Namespace.Legacy {
		return nil
	}

	withoutAgent := environmentOf(ctx)
	withoutAgent.authSock = ""

	signers, _, closeAgent := personalSigners(withEnvironment(ctx, withoutAgent))
	closeAgent()

	if len(signers) == 0 {
		return errServiceNeedsKey
	}

	return nil
}

func systemdQuote(arg string) string {
	arg = strings.NewReplacer("%", "%%", "$", "$$").Replace(arg)
	if arg != "" && !strings.ContainsAny(arg, " \t\"'\\") {
		return arg
	}

	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(arg) + `"`
}

func renderUnit(device string, command []string) string {
	quoted := make([]string, 0, len(command))
	for _, arg := range command {
		quoted = append(quoted, systemdQuote(arg))
	}

	return "[Unit]\n" +
		"Description=ShellHub forward to " + device + "\n" +
		"Wants=network-online.target\n" +
		"After=network-online.target\n\n" +
		"[Service]\n" +
		"ExecStart=" + strings.Join(quoted, " ") + "\n" +
		"Restart=on-failure\n" +
		"RestartSec=5\n" +
		"RestartPreventExitStatus=" + strconv.Itoa(ExitForwardEnded) + "\n\n" +
		"[Install]\n" +
		"WantedBy=default.target\n"
}

func renderLaunchd(name string, command []string) string {
	var args strings.Builder
	for _, arg := range command {
		args.WriteString("    <string>" + html.EscapeString(arg) + "</string>\n")
	}

	label := "io.shellhub.forward." + serviceName(name)

	return "Save as ~/Library/LaunchAgents/" + label + ".plist, then run `launchctl load -w` on it:\n\n" +
		`<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n" +
		"<plist version=\"1.0\">\n<dict>\n" +
		"  <key>Label</key>\n  <string>" + label + "</string>\n" +
		"  <key>ProgramArguments</key>\n  <array>\n" + args.String() + "  </array>\n" +
		"  <key>KeepAlive</key>\n  <dict>\n    <key>SuccessfulExit</key>\n    <false/>\n  </dict>\n" +
		"  <key>RunAtLoad</key>\n  <true/>\n" +
		"</dict>\n</plist>\n"
}

func renderScheduledTask(name string, command []string) string {
	quoted := make([]string, 0, len(command))
	for _, arg := range command {
		quoted = append(quoted, `\"`+strings.ReplaceAll(arg, `"`, `\\\"`)+`\"`)
	}

	return "Run this to start the forward at every sign-in:\n\n" +
		`schtasks /Create /TN "ShellHub forward ` + serviceName(name) + `" /SC ONLOGON /TR "` + strings.Join(quoted, " ") + "\"\n"
}

func lingering(ctx context.Context) bool {
	current, err := osuser.Current()
	if err != nil {
		return true
	}

	out, err := exec.CommandContext(ctx, servicePrograms.loginctl, "show-user", current.Username, "--property=Linger").Output() //nolint:gosec // the system's loginctl with the current user's name
	if err != nil {
		return true
	}

	return strings.TrimSpace(string(out)) != "Linger=no"
}

func systemctl(ctx context.Context, args ...string) error {
	out, err := exec.CommandContext(ctx, servicePrograms.systemctl, append([]string{"--user"}, args...)...).CombinedOutput() //nolint:gosec // the system's systemctl with the unit this command wrote
	if err != nil {
		return fmt.Errorf("systemctl --user %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}

	return nil
}

func userManagerRunning(ctx context.Context) bool {
	if _, err := exec.LookPath(servicePrograms.systemctl); err != nil {
		return false
	}

	return systemctl(ctx, "show-environment") == nil
}

func installUnit(cmd *cobra.Command, name, device string, argv []string) error {
	path, err := unitPath(name)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	_, statErr := os.Stat(path)
	replacing := statErr == nil

	if err := os.WriteFile(path, []byte(renderUnit(device, argv)), 0o600); err != nil {
		return err
	}

	if err := systemctl(cmd.Context(), "daemon-reload"); err != nil {
		return err
	}

	if err := systemctl(cmd.Context(), "enable", "--now", unitName(name)); err != nil {
		return err
	}

	if replacing {
		if err := systemctl(cmd.Context(), "restart", unitName(name)); err != nil {
			return err
		}
	}

	cmd.Printf("Installed %s and started it; see `systemctl --user status %s`.\n", path, unitName(name))

	if !lingering(cmd.Context()) {
		cmd.Println("It starts when you log in. To keep it up without a login, as on a server, run `loginctl enable-linger`.")
	}

	return nil
}

func newForwardInstallCommand() *cobra.Command {
	var (
		namespace string
		address   string
		name      string
	)

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "install [flags] [login@]device spec...",
		Short: "Keep a forward running as a systemd user service, across logouts and reboots",
		Args:  cobra.MinimumNArgs(2), //nolint:mnd // a device and at least one spec
		RunE: func(cmd *cobra.Command, args []string) error {
			for _, arg := range args[1:] {
				if _, err := parseForwardSpec(arg); err != nil {
					return err
				}
			}

			s, err := session.Load()
			if err != nil {
				return err
			}

			login, device := splitLogin(args[0])

			resolved, err := resolveTarget(cmd.Context(), s, device, namespace)
			if err != nil {
				return err
			}

			if name == "" {
				name = resolved.Name()
			}

			if err := checkService(cmd.Context(), resolved); err != nil {
				return err
			}

			self, err := os.Executable()
			if err != nil {
				return err
			}

			argv := append([]string{self}, forwardOptions{address: address, service: true}.childArgs("", login, resolved, args[1:])...) //nolint:exhaustruct // a service forward takes only its address

			switch servicePrograms.goos {
			case "darwin":
				cmd.Print(renderLaunchd(name, argv))

				return errNoServiceManager
			case "windows":
				cmd.Print(renderScheduledTask(name, argv))

				return errNoServiceManager
			}

			if !userManagerRunning(cmd.Context()) {
				cmd.Print(renderUnit(resolved.Name(), argv))

				return errNoServiceManager
			}

			return installUnit(cmd, name, resolved.Name(), argv)
		},
	}

	command.Flags().StringVarP(&namespace, "namespace", "n", "", "the namespace of a bare device name")
	command.Flags().StringVar(&address, "address", defaultHost, "the local address to bind")
	command.Flags().StringVar(&name, "name", "", "the service's name; defaults to namespace.device")

	return command
}

func newForwardUninstallCommand() *cobra.Command {
	return &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "uninstall <name>",
		Short: "Stop and remove a forward installed as a systemd user service",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := unitPath(args[0])
			if err != nil {
				return err
			}

			if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("no forward service called %s; installed ones live in %s", args[0], filepath.Dir(path))
			}

			if err := systemctl(cmd.Context(), "disable", "--now", unitName(args[0])); err != nil {
				return err
			}

			if err := os.Remove(path); err != nil {
				return err
			}

			if err := systemctl(cmd.Context(), "daemon-reload"); err != nil {
				return err
			}

			cmd.Printf("Stopped and removed %s.\n", unitName(args[0]))

			return nil
		},
	}
}
