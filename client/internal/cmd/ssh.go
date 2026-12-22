package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	osuser "os/user"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/shellhub-io/shellhub/client/internal/machinekey"
	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/spf13/cobra"
)

var currentUser = osuser.Current

func localUsername() string {
	current, err := currentUser()
	if err != nil {
		return "root"
	}

	name := current.Username
	if _, after, found := strings.Cut(name, `\`); found {
		name = after
	}

	name, _, _ = strings.Cut(name, "@")

	return name
}

type valueFlags string

const (
	sshValueFlags valueFlags = "BbcDEeFIiJLlmOoPpQRSWw"
	scpValueFlags valueFlags = "cDFiJlMoPSX"
)

type splitArgs struct {
	flags []string
	rest  []string
	ended bool
}

func splitFlags(args []string, takesValue valueFlags) (splitArgs, error) {
	flags := make([]string, 0, len(args))
	ended := false

	i := 0
	for i < len(args) {
		arg := args[i]
		if arg == "--" {
			ended = true
			i++

			break
		}

		if !strings.HasPrefix(arg, "-") || arg == "-" {
			break
		}

		value := flagValue(args, i, takesValue)
		if value.missing {
			return splitArgs{}, fmt.Errorf("%s needs a value", arg)
		}

		flags = append(flags, args[i:i+1+value.consumed]...)
		i += 1 + value.consumed
	}

	return splitArgs{flags: flags, rest: args[i:], ended: ended}, nil
}

type sshLine struct {
	flags       []string
	destination string
	command     []string
}

func parseSSHLine(args []string) (sshLine, error) {
	before, err := splitFlags(args, sshValueFlags)
	if err != nil {
		return sshLine{}, err
	}

	if len(before.rest) == 0 {
		return sshLine{}, errors.New("name the device, as in `shellhub ssh root@web01`")
	}

	line := sshLine{flags: before.flags, destination: before.rest[0], command: before.rest[1:]}
	if before.ended {
		return line, nil
	}

	after, err := splitFlags(line.command, sshValueFlags)
	if err != nil {
		return sshLine{}, err
	}

	line.flags = append(line.flags, after.flags...)
	line.command = after.rest

	return line, nil
}

func loginFlag(flags []string) string {
	for i := 0; i < len(flags); i++ {
		value := flagValue(flags, i, sshValueFlags)
		i += value.consumed

		switch value.letter {
		case 'l':
			return value.text
		case 'o':
			if login, ok := userOption(value.text); ok {
				return login
			}
		}
	}

	return ""
}

type optionValue struct {
	letter   rune
	text     string
	consumed int
	missing  bool
}

func flagValue(flags []string, i int, takesValue valueFlags) optionValue {
	flag := flags[i]
	if !strings.HasPrefix(flag, "-") {
		return optionValue{letter: 0, text: "", consumed: 0, missing: false}
	}

	for j, letter := range flag[1:] {
		if !strings.ContainsRune(string(takesValue), letter) {
			continue
		}

		if inline := flag[j+2:]; inline != "" {
			return optionValue{letter: letter, text: inline, consumed: 0, missing: false}
		}

		if i+1 < len(flags) && flags[i+1] != "--" {
			return optionValue{letter: letter, text: flags[i+1], consumed: 1, missing: false}
		}

		return optionValue{letter: letter, text: "", consumed: 0, missing: true}
	}

	return optionValue{letter: 0, text: "", consumed: 0, missing: false}
}

func userOption(option string) (string, bool) {
	option = strings.TrimSpace(option)

	end := strings.IndexAny(option, "= \t")
	if end < 0 || !strings.EqualFold(option[:end], "User") {
		return "", false
	}

	value := strings.TrimLeft(option[end:], "= \t")
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		value = value[1 : len(value)-1]
	}

	return value, true
}

func gatewayOptions(knownHosts, keyPath string, only bool) []string {
	args := []string{
		"-o", "ProxyCommand=" + executable() + " proxy %h",
		"-o", "UserKnownHostsFile=" + quoteConfigPath(knownHosts),
	}

	if keyPath == "" {
		return args
	}

	if only {
		args = append(args, "-o", "IdentitiesOnly=yes")
	}

	return append(args, "-i", keyPath)
}

func gatewayArguments(keyed, legacy bool) ([]string, error) {
	knownHosts, err := session.File(knownHostsName)
	if err != nil {
		return nil, err
	}

	keyPath := ""
	if keyed {
		if keyPath, err = machineKeyPath(); err != nil {
			return nil, err
		}
	}

	return gatewayOptions(knownHosts, keyPath, !legacy), nil
}

func machineKeyPath() (string, error) {
	key, err := machinekey.Load()
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", err
	}

	return key.Path, nil
}

func lookOpenSSH(program, verb string) error {
	if _, err := exec.LookPath(program); err != nil {
		return fmt.Errorf("%s is not installed; use `shellhub %s`, which needs no OpenSSH, or install OpenSSH", filepath.Base(program), verb)
	}

	return nil
}

func runOpenSSH(cmd *cobra.Command, program string, args []string) error {
	child := exec.CommandContext(cmd.Context(), program, args...) //nolint:gosec // the user's own ssh or scp, with arguments the user typed
	child.Stdin, child.Stdout, child.Stderr = os.Stdin, cmd.OutOrStdout(), cmd.ErrOrStderr()

	if err := child.Run(); err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			return ExitStatusError(exit.ExitCode())
		}

		return err
	}

	return nil
}

var (
	sshProgram = "ssh"
	scpProgram = "scp"
)

// ExitStatusError is the status for main to exit with: a device command's own status, or 128 plus
// the signal's number when a signal killed it (128 for a signal without a number); 130 when Ctrl-C
// or SIGTERM ended a terminal or exec here before the device's command did; or the system ssh's or
// scp's status, -1 when a signal killed it.
type ExitStatusError int

func (e ExitStatusError) Error() string { return "exited with status " + strconv.Itoa(int(e)) }

func wantsHelp(args []string) bool {
	return len(args) == 0 || args[0] == "--help" || args[0] == "-h"
}

func newSSHCommand() *cobra.Command {
	return &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "ssh [ssh flags] [login@]device [-- command...]",
		Short: "Run the system ssh on a device, with every ssh flag passed through",
		Long: "Runs the system ssh through the gateway. Every flag before the device goes to ssh unchanged, so -L, -D, " +
			"-N and the rest work. The device is namespace.device, or a bare name that " + namespaceEnv +
			", `shellhub namespace use` or the login's only namespace completes; the login is the one before @, else -l or -o User, " +
			"else your local username.",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if wantsHelp(args) {
				return cmd.Help()
			}

			line, err := parseSSHLine(args)
			if err != nil {
				return err
			}

			verb := "terminal"
			if len(line.command) > 0 {
				verb = "exec"
			}

			if err := lookOpenSSH(sshProgram, verb); err != nil {
				return err
			}

			s, err := session.Load()
			if err != nil {
				return err
			}

			login, device := splitLogin(line.destination)
			if named := loginFlag(line.flags); !strings.Contains(line.destination, "@") && named != "" {
				login = named
			}

			resolved, err := resolveTarget(cmd.Context(), s, device, "")
			if err != nil {
				return err
			}

			gateway, err := gatewayArguments(!resolved.Namespace.Legacy, resolved.Namespace.Legacy)
			if err != nil {
				return err
			}

			gateway = append(gateway, "-l", login)
			gateway = append(gateway, line.flags...)
			gateway = append(gateway, "--", login+"@"+resolved.Name()+hostSuffix)

			return runOpenSSH(cmd, sshProgram, append(gateway, line.command...))
		},
	}
}

func newSCPCommand() *cobra.Command {
	return &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "scp [scp flags] source... destination",
		Short: "Run the system scp on a device, with every scp flag passed through",
		Long: "Runs the system scp through the gateway. A device side is written [login@][namespace.]device:path; " +
			"every flag before the files goes to scp unchanged.",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if wantsHelp(args) {
				return cmd.Help()
			}

			split, err := splitFlags(args, scpValueFlags)
			if err != nil {
				return err
			}

			if len(split.rest) < 2 { //nolint:mnd // a source and a destination
				return errors.New("name a source and a destination, one of them a device, as in `shellhub scp app.tar root@web01:/tmp/`")
			}

			if err := lookOpenSSH(scpProgram, "cp"); err != nil {
				return err
			}

			s, err := session.Load()
			if err != nil {
				return err
			}

			keyed, legacy := false, false
			rewritten := make([]string, 0, len(split.rest))

			for _, operand := range split.rest {
				remote, ok := parseRemote(operand)
				if !ok {
					rewritten = append(rewritten, operand)

					continue
				}

				resolved, err := resolveTarget(cmd.Context(), s, remote.device, "")
				if err != nil {
					return err
				}

				keyed, legacy = keyed || !resolved.Namespace.Legacy, legacy || resolved.Namespace.Legacy
				rewritten = append(rewritten, remote.login+"@"+resolved.Name()+hostSuffix+":"+remote.path)
			}

			gateway, err := gatewayArguments(keyed, legacy)
			if err != nil {
				return err
			}

			gateway = append(append(gateway, split.flags...), "--")

			return runOpenSSH(cmd, scpProgram, append(gateway, rewritten...))
		},
	}
}
