package cmd

import (
	"context"
	"errors"
	"os"

	"github.com/spf13/cobra"
	gossh "golang.org/x/crypto/ssh"
	"golang.org/x/term"
)

const (
	defaultTerm = "xterm-256color"
	defaultCols = 80
	defaultRows = 24
)

func streamFile(stream any) *os.File {
	file, _ := stream.(*os.File)

	return file
}

func terminalSize(out *os.File) (int, int) {
	if out == nil {
		return defaultCols, defaultRows
	}

	cols, rows, err := term.GetSize(int(out.Fd()))
	if err != nil || cols <= 0 || rows <= 0 {
		return defaultCols, defaultRows
	}

	return cols, rows
}

func attachTerminal(ctx context.Context, remote *gossh.Session) (func(), error) {
	name := environmentOf(ctx).term
	if name == "" {
		name = defaultTerm
	}

	out := streamFile(remote.Stdout)
	cols, rows := terminalSize(out)

	if err := remote.RequestPty(name, rows, cols, gossh.TerminalModes{gossh.ECHO: 1}); err != nil {
		return nil, err
	}

	in := streamFile(remote.Stdin)
	if in == nil || !term.IsTerminal(int(in.Fd())) {
		return func() {}, nil
	}

	previous, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return nil, err
	}

	stop := watchResize(ctx, out, func() {
		cols, rows := terminalSize(out)
		_ = remote.WindowChange(rows, cols)
	})

	return func() {
		stop()
		_ = term.Restore(int(in.Fd()), previous)
	}, nil
}

var errTerminalTakesNoCommand = errors.New("terminal opens a shell; run a command with `shellhub exec <device> -- <command>`")

func newTerminalCommand() *cobra.Command {
	var namespace string

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "terminal [flags] [login@]device",
		Short: "Open an interactive shell on a device",
		Args: func(cmd *cobra.Command, args []string) error {
			if cmd.ArgsLenAtDash() >= 0 {
				return errTerminalTakesNoCommand
			}

			return cobra.ExactArgs(1)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			login, device := splitLogin(args[0])

			client, _, done, err := openDevice(cmd, login, device, namespace, false)
			if err != nil {
				return err
			}
			defer done()

			remote, err := client.NewSession()
			if err != nil {
				return err
			}
			defer func() { _ = remote.Close() }()

			remote.Stdin, remote.Stdout, remote.Stderr = cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr()

			restore, err := attachTerminal(cmd.Context(), remote)
			if err != nil {
				return err
			}
			defer restore()

			if err := remote.Shell(); err != nil {
				return err
			}

			return interrupted(cmd.Context(), remoteStatus(remote.Wait()))
		},
	}

	command.Flags().StringVarP(&namespace, "namespace", "n", "", "the namespace of a bare device name")

	return command
}
