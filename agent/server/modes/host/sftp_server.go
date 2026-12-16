package host

import (
	"errors"
	"io"
	"os"

	"github.com/pkg/sftp"
)

type pipe struct {
	in  *os.File
	out *os.File
}

func (p *pipe) Read(data []byte) (int, error) {
	return p.in.Read(data)
}

func (p *pipe) Write(data []byte) (int, error) {
	return p.out.Write(data)
}

func (p *pipe) Close() error {
	return nil
}

// ServeSFTP serves the SFTP protocol on the process's standard input and output, as the user and
// from the directory the process was started with, until the client closes the connection.
// Sessioner.SFTP starts it, as the agent's sftp subcommand, through the session's login shell, as
// sshd runs sftp-server, once the session's user and home are in place: the session helper sets
// them in the native build, setpriv, nsenter and the host's /bin/sh in the Docker build. It
// returns nil when the client closes the connection, and otherwise the error that stopped the
// server: one creating it, or one that ended the session.
func ServeSFTP() error {
	server, err := sftp.NewServer(&pipe{os.Stdin, os.Stdout}, []sftp.ServerOption{}...)
	if err != nil {
		return err
	}

	defer server.Close() //nolint:errcheck // the pipe's Close does nothing

	if err := server.Serve(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}

	return nil
}
