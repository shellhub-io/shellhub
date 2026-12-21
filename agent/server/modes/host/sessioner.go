package host

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
	"github.com/shellhub-io/shellhub/agent/server/modes"
	"github.com/shellhub-io/shellhub/agent/server/modes/host/command"
	"github.com/shellhub-io/shellhub/agent/server/utmp"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

var (
	_ modes.Sessioner   = (*Sessioner)(nil)
	_ modes.Subsystemer = (*Sessioner)(nil)
)

var geteuidFn = os.Geteuid

var checkCredentialSwitchFn = command.CheckCredentialSwitch

var commandPipesFn = commandPipes

func refuseIfCredentialSwitchDenied(session gliderssh.Session) error {
	if err := checkCredentialSwitchFn(); err != nil {
		log.WithError(err).Error("refusing session: credential switch impossible")
		_ = session.Exit(1)

		return err
	}

	return nil
}

func ptyStartOptions(uid uint32) []gliderssh.PtyStartOption {
	return append([]gliderssh.PtyStartOption{gliderssh.WithJobControl()}, ptyOwnerOptions(uid)...)
}

func ptyOwnerOptions(uid uint32) []gliderssh.PtyStartOption {
	if geteuidFn() == 0 && uid <= math.MaxInt32 {
		return []gliderssh.PtyStartOption{gliderssh.WithOwner(int(uid))}
	}

	return nil
}

func ptyStartsDetached(session gliderssh.Session) bool {
	return command.StartConfinedPtyDetached && sandbox.From(session.Context()) != nil
}

func sessionPtyStartOptions(session gliderssh.Session, cmd *exec.Cmd, uid uint32) []gliderssh.PtyStartOption {
	if ptyStartsDetached(session) {
		startInOwnSession(cmd)

		return ptyOwnerOptions(uid)
	}

	return ptyStartOptions(uid)
}

// PtyFailureHint returns a diagnostic hint string when err indicates that PTY
// allocation failed because the system does not support pseudo-terminals (ENOTTY
// or "inappropriate ioctl for device"). It returns an empty string for all other
// errors so callers can append it to log messages without extra branching.
func PtyFailureHint(err error) string {
	if errors.Is(err, syscall.ENOTTY) || strings.Contains(err.Error(), "inappropriate ioctl for device") {
		return "the system may not support PTY allocation — ensure /dev/ptmx is accessible and the agent is not in a restricted environment"
	}

	return ""
}

func reapOnDisconnect(session gliderssh.Session, cmd *exec.Cmd, pipes ...io.Closer) (wait func() error, err error) {
	stop, err := armReap(session, cmd, pipes...)
	if err != nil {
		return nil, err
	}

	return func() error {
		err := waitThenStopReap(cmd, stop)
		if releaseErr := command.Release(cmd); releaseErr != nil {
			log.WithError(releaseErr).Warn("failed to remove the sandboxed session's cgroup")
		}

		return err
	}, nil
}

func armReap(session gliderssh.Session, cmd *exec.Cmd, pipes ...io.Closer) (stop func(), err error) {
	serverConn, ok := session.Context().Value(gliderssh.ContextKeyConn).(*gossh.ServerConn)
	if !ok {
		return nil, errors.New("failed to get server connection from session context")
	}

	var (
		mu      sync.Mutex
		stopped bool
	)

	go func() {
		serverConn.Wait() //nolint:errcheck // only the disconnect matters, not how the connection ended

		mu.Lock()
		defer mu.Unlock()

		if !stopped {
			killCommand(cmd)

			for _, pipe := range pipes {
				_ = pipe.Close()
			}
		}
	}()

	return func() {
		mu.Lock()
		stopped = true
		mu.Unlock()
	}, nil
}

// Sessioner implements the Sessioner interface when the server is running in host mode.
type Sessioner struct {
	deviceName        *string
	sftpServerCommand string
}

// NewSessioner creates a new instance of Sessioner for the host mode.
// The device name is a pointer to a string because when the server is created, we don't know the device name yet, that
// is set later.
//
// sftpServerCommand is the command line a session's login shell runs to serve SFTP, as sshd's
// Subsystem names sftp-server. When empty, [command.SFTPSubsystem] names the agent's own
// binary; a program embedding the agent names one that serves SFTP on its standard input and
// output.
func NewSessioner(deviceName *string, sftpServerCommand string) *Sessioner {
	return &Sessioner{
		deviceName:        deviceName,
		sftpServerCommand: sftpServerCommand,
	}
}

func loginShell(u *osauth.User) string {
	if u.Shell == "" {
		return "/bin/sh"
	}

	return u.Shell
}

func (s *Sessioner) sftpSubsystem() (string, []*os.File, error) {
	if s.sftpServerCommand != "" {
		return s.sftpServerCommand, nil, nil
	}

	return command.SFTPSubsystem()
}

func closeFiles(files []*os.File) {
	for _, file := range files {
		_ = file.Close()
	}
}

// Shell manages the SSH shell session of the server when operating in host mode.
func (s *Sessioner) Shell(session gliderssh.Session) error {
	if err := refuseIfCredentialSwitchDenied(session); err != nil {
		return err
	}

	sspty, _, isPty := session.Pty()

	scmd := generateShellCmd(*s.deviceName, session, sspty.Term)
	if scmd == nil {
		return errors.New("failed to generate shell command")
	}

	u, err := osauth.LookupUser(session.User())
	if err != nil {
		return err
	}

	if err := sspty.Start(scmd, sessionPtyStartOptions(session, scmd, u.UID)...); err != nil {
		entry := log.WithError(err)
		if hint := PtyFailureHint(err); hint != "" {
			entry = entry.WithField("hint", hint)
		}

		entry.Error("failed to start the shell on its pty")
		_ = session.Exit(1)

		return fmt.Errorf("failed to start pty: %w", err)
	}

	pts := sspty
	remoteAddr := session.RemoteAddr()

	log.WithFields(log.Fields{
		"user":       session.User(),
		"pty":        pts.Name(),
		"ispty":      isPty,
		"remoteaddr": remoteAddr,
		"localaddr":  session.LocalAddr(),
	}).Info("Session started")

	ut := utmp.UtmpStartSession(
		pts.Name(),
		session.User(),
		remoteAddr.String(),
	)

	waitCommand, err := reapOnDisconnect(session, scmd)
	if err != nil {
		return err
	}

	stopSignals := forwardSignals(session, foregroundGroup(sspty, scmd, ptyStartsDetached(session)))

	if err := waitCommand(); err != nil {
		log.Warn(err)
	}

	stopSignals()

	log.WithFields(log.Fields{
		"user":       session.User(),
		"pty":        pts.Name(),
		"remoteaddr": remoteAddr,
		"localaddr":  session.LocalAddr(),
	}).Info("Session ended")

	utmp.UtmpEndSession(ut)

	code := 1
	if scmd.ProcessState != nil {
		code = scmd.ProcessState.ExitCode()
	}

	if err := session.Exit(code); err != nil {
		log.Warn(err)
	}

	return nil
}

func copyFailed(err error) bool {
	return err != nil && !errors.Is(err, os.ErrClosed)
}

func commandPipes(cmd *exec.Cmd) (stdin io.WriteCloser, stdout, stderr io.ReadCloser, err error) {
	stdin, err = cmd.StdinPipe()
	if err != nil {
		return nil, nil, nil, err
	}

	stdout, err = cmd.StdoutPipe()
	if err != nil {
		closePipe(stdin, cmd.Stdin)

		return nil, nil, nil, err
	}

	stderr, err = cmd.StderrPipe()
	if err != nil {
		closePipe(stdin, cmd.Stdin)
		closePipe(stdout, cmd.Stdout)

		return nil, nil, nil, err
	}

	return stdin, stdout, stderr, nil
}

func closePipe(ours io.Closer, child any) {
	_ = ours.Close()

	if closer, ok := child.(io.Closer); ok {
		_ = closer.Close()
	}
}

func relayOutput(wg *sync.WaitGroup, session gliderssh.Session, stdout, stderr io.Reader) {
	wg.Add(2)

	go func() {
		defer wg.Done()

		if _, err := io.Copy(session, stdout); copyFailed(err) {
			fmt.Println(err) //nolint:forbidigo
		}
	}()

	go func() {
		defer wg.Done()

		if _, err := io.Copy(session.Stderr(), stderr); copyFailed(err) {
			fmt.Println(err) //nolint:forbidigo
		}
	}()
}

// Heredoc handles the server's SSH heredoc session when server is running in host mode.
//
// heredoc is special block of code that contains multi-line strings that will be redirected to a stdin of a shell. It
// request a shell, but doesn't allocate a pty.
func (s *Sessioner) Heredoc(session gliderssh.Session) error {
	if err := refuseIfCredentialSwitchDenied(session); err != nil {
		return err
	}

	_, _, isPty := session.Pty()

	cmd := generateShellCmd(*s.deviceName, session, "")
	if cmd == nil {
		return errors.New("failed to generate heredoc command")
	}

	stdin, stdout, stderr, err := commandPipesFn(cmd)
	if err != nil {
		log.WithError(err).Error("failed to open the pipes to the shell")
		_ = session.Exit(1)

		return fmt.Errorf("failed to open the pipes to the shell: %w", err)
	}

	log.WithFields(log.Fields{
		"user":        session.User(),
		"ispty":       isPty,
		"remoteaddr":  session.RemoteAddr(),
		"localaddr":   session.LocalAddr(),
		"Raw command": session.RawCommand(),
	}).Info("Command started")

	startInOwnSession(cmd)

	if err := cmd.Start(); err != nil {
		log.Warn(err)
		_ = session.Exit(1)

		return err
	}

	waitCommand, err := reapOnDisconnect(session, cmd, stdin, stdout, stderr)
	if err != nil {
		return err
	}

	stopSignals := forwardSignals(session, processGroup(cmd))

	go func() {
		if _, err := io.Copy(stdin, session); copyFailed(err) {
			fmt.Println(err) //nolint:forbidigo
		}

		_ = stdin.Close()
	}()

	wg := &sync.WaitGroup{}
	relayOutput(wg, session, stdout, stderr)

	wg.Wait()

	if err := waitCommand(); err != nil {
		log.Warn(err)
	}

	stopSignals()

	_ = session.Exit(cmd.ProcessState.ExitCode())

	log.WithFields(log.Fields{
		"user":        session.User(),
		"remoteaddr":  session.RemoteAddr(),
		"localaddr":   session.LocalAddr(),
		"Raw command": session.RawCommand(),
	}).Info("Command ended")

	return nil
}

// Exec handles the SSH's server exec session when server is running in host mode.
func (s *Sessioner) Exec(session gliderssh.Session) error {
	if err := refuseIfCredentialSwitchDenied(session); err != nil {
		return err
	}

	if len(session.Command()) == 0 {
		log.WithFields(log.Fields{
			"user":      session.User(),
			"localaddr": session.LocalAddr(),
		}).Error("None command was received")

		log.Info("Session ended")
		_ = session.Exit(1)

		return nil
	}

	user, err := osauth.LookupUser(session.User())
	if err != nil {
		return err
	}

	sPty, _, sIsPty := session.Pty()

	shell := loginShell(user)

	term := sPty.Term
	if sIsPty && term == "" {
		term = "xterm"
	}

	cmd := command.NewCmd(user, shell, term, *s.deviceName, sessionEnv(session.Environ()), shell, "-c", session.RawCommand())
	confine(cmd, session, user)

	var pipes []io.Closer

	wg := &sync.WaitGroup{}
	if !sIsPty {
		stdin, stdout, stderr, err := commandPipesFn(cmd)
		if err != nil {
			log.WithError(err).Error("failed to open the pipes to the command")
			_ = session.Exit(1)

			return fmt.Errorf("failed to open the pipes to the command: %w", err)
		}

		pipes = []io.Closer{stdin, stdout, stderr}

		go func() {
			if _, err := io.Copy(stdin, session); copyFailed(err) {
				fmt.Println(err) //nolint:forbidigo
			}

			_ = stdin.Close()
		}()

		relayOutput(wg, session, stdout, stderr)
	}

	log.WithFields(log.Fields{
		"user":        session.User(),
		"ispty":       sIsPty,
		"remoteaddr":  session.RemoteAddr(),
		"localaddr":   session.LocalAddr(),
		"Raw command": session.RawCommand(),
	}).Info("Command started")

	if sIsPty {
		if err := sPty.Start(cmd, sessionPtyStartOptions(session, cmd, user.UID)...); err != nil {
			entry := log.WithError(err)
			if hint := PtyFailureHint(err); hint != "" {
				entry = entry.WithField("hint", hint)
			}

			entry.Error("failed to start the command on its pty")
			_ = session.Exit(1)

			return fmt.Errorf("failed to init pty: %w", err)
		}
	} else {
		startInOwnSession(cmd)

		if err := cmd.Start(); err != nil {
			_ = session.Exit(1)

			return err
		}
	}

	waitCommand, err := reapOnDisconnect(session, cmd, pipes...)
	if err != nil {
		return err
	}

	group := processGroup(cmd)
	if sIsPty {
		group = foregroundGroup(sPty, cmd, ptyStartsDetached(session))
	}

	stopSignals := forwardSignals(session, group)

	if !sIsPty {
		wg.Wait()
	}

	if err := waitCommand(); err != nil {
		log.Warn(err)
	}

	stopSignals()

	log.WithFields(log.Fields{
		"user":        session.User(),
		"ispty":       sIsPty,
		"remoteaddr":  session.RemoteAddr(),
		"localaddr":   session.LocalAddr(),
		"Raw command": session.RawCommand(),
	}).Info("Command ended")

	code := 1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}

	if err := session.Exit(code); err != nil {
		log.Warn(err)
	}

	return nil
}

// SFTP serves an SSH sftp subsystem request as sshd's default Subsystem does: the session's
// login shell, /bin/sh when the account has none, runs the SFTP server with -c as the session's
// user, so a shell that refuses commands refuses SFTP too. The SFTP server is the agent's own sftp
// subcommand, or the command line given to [NewSessioner]. Once the shell has started, the session
// ends with its exit status, which is the server's when the shell runs it: 0 when the client
// closes the connection, 1 when an error stops the server. A non-zero status also makes the error
// non-nil. Before the shell starts, the session ends with exit status 1 and an error when the
// credential switch is impossible, the account cannot be looked up, the agent cannot name its own
// binary, the pipes cannot be opened or Start fails, which in the native build covers a shell that
// does not exist; in the Docker build the host's /bin/sh reports a missing shell, with status 127.
// It returns an error without an exit status when the session carries no SSH connection to watch.
func (s *Sessioner) SFTP(session gliderssh.Session) error {
	log.WithFields(log.Fields{
		"user": session.Context().User(),
	}).Info("SFTP session started")
	defer session.Close() //nolint:errcheck

	if err := refuseIfCredentialSwitchDenied(session); err != nil {
		return err
	}

	looked, err := osauth.LookupUser(session.User())
	if err != nil {
		log.WithError(err).WithFields(log.Fields{
			"user": session.Context().User(),
		}).Error("Failed to lookup user")
		_ = session.Exit(1)

		return errors.New("failed to lookup user")
	}

	shell := loginShell(looked)

	subsystem, files, err := s.sftpSubsystem()
	if err != nil {
		log.WithError(err).WithFields(log.Fields{
			"user": session.Context().User(),
		}).Error("failed to name the SFTP server for the session's shell")
		_ = session.Exit(1)

		return fmt.Errorf("failed to name the SFTP server for the session's shell: %w", err)
	}

	cmd := command.NewCmd(looked, shell, "", *s.deviceName, sessionEnv(session.Environ()), shell, "-c", subsystem)
	cmd.ExtraFiles = files
	confine(cmd, session, looked)

	input, output, erro, err := commandPipesFn(cmd)
	if err != nil {
		closeFiles(files)
		log.WithError(err).WithFields(log.Fields{
			"user": session.Context().User(),
		}).Error("failed to open the pipes to the SFTP server")
		_ = session.Exit(1)

		return fmt.Errorf("failed to open the pipes to the SFTP server: %w", err)
	}

	startInOwnSession(cmd)

	err = cmd.Start()
	closeFiles(files)

	if err != nil {
		log.WithError(err).WithFields(log.Fields{
			"user": session.Context().User(),
		}).Error("Failed to start command")
		_ = session.Exit(1)

		return errors.New("failed to start command")
	}

	waitCommand, err := reapOnDisconnect(session, cmd)
	if err != nil {
		return err
	}

	go func() {
		log.WithFields(log.Fields{
			"user": session.Context().User(),
		}).Trace("copying input to session")

		if _, err := io.Copy(input, session); err != nil && !errors.Is(err, io.EOF) {
			log.WithError(err).WithFields(log.Fields{
				"user": session.Context().User(),
			}).Error("Failed to copy stdin to command")

			return
		}

		log.WithFields(log.Fields{
			"user": session.Context().User(),
		}).Trace("closing input to session ends")

		_ = input.Close()
	}()

	go func() {
		log.WithFields(log.Fields{
			"user": session.Context().User(),
		}).Trace("copying output to session")

		if _, err := io.Copy(session, output); err != nil {
			log.WithError(err).WithFields(log.Fields{
				"user": session.Context().User(),
			}).Error("Failed to copy stdout to session")

			return
		}

		log.WithFields(log.Fields{
			"user": session.Context().User(),
		}).Trace("closing output to session ends")
	}()

	go func() {
		log.WithFields(log.Fields{
			"user": session.Context().User(),
		}).Trace("copying error to session")

		msgs := bufio.NewScanner(erro)
		msgs.Split(bufio.ScanLines)
		for msgs.Scan() {
			if err := msgs.Err(); err != nil {
				log.WithError(err).WithFields(log.Fields{
					"user": session.Context().User(),
				}).Error("failed when reading the error output from sftp process")

				return
			}

			log.WithFields(log.Fields{
				"user": session.Context().User(),
			}).Error(msgs.Text())
		}

		log.WithFields(log.Fields{
			"user": session.Context().User(),
		}).Trace("closing error to session ends")
	}()

	waitErr := waitCommand()

	if waitErr != nil {
		log.WithError(waitErr).WithFields(log.Fields{
			"user": session.Context().User(),
		}).Error("Failed to wait command")
	}

	code := 1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}

	if err := session.Exit(code); err != nil {
		log.WithError(err).WithFields(log.Fields{
			"user": session.Context().User(),
		}).Warn("Failed to send the exit status")
	}

	if waitErr != nil {
		return errors.New("failed to wait command")
	}

	log.WithFields(log.Fields{
		"user": session.Context().User(),
	}).Info("SFTP session closed")

	return nil
}

func confine(cmd *exec.Cmd, session gliderssh.Session, user *osauth.User) {
	if profile := sandbox.From(session.Context()); profile != nil {
		command.Confine(cmd, profile, user)
	}
}
