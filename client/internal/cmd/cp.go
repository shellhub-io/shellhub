package cmd

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	krfs "github.com/kr/fs"
	"github.com/pkg/sftp"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var errCpOneRemote = errors.New("exactly one side is a device, written [login@][namespace.]device:path")

type remotePath struct {
	login  string
	device string
	path   string
}

func parseRemote(arg string) (remotePath, bool) {
	host, file, found := strings.Cut(arg, ":")
	if !found || host == "" || strings.ContainsAny(host, `/\`) {
		return remotePath{}, false
	}

	if len(host) == 1 && unicode.IsLetter(rune(host[0])) {
		return remotePath{}, false
	}

	login, device := splitLogin(host)
	if file == "" {
		file = "."
	}

	return remotePath{login: login, device: device, path: file}, true
}

type copier struct {
	client   *sftp.Client
	preserve bool
	progress io.Writer
	dirs     []stampedDir
}

type stampedDir struct {
	path   string
	info   fs.FileInfo
	remote bool
}

const (
	ownerFull   = 0o700
	othersWrite = 0o022
)

func (c *copier) uploadMode(info fs.FileInfo) fs.FileMode {
	if c.preserve {
		return info.Mode().Perm()
	}

	return info.Mode().Perm() &^ othersWrite
}

func (c *copier) remember(path string, info fs.FileInfo, remote bool) {
	if c.preserve {
		c.dirs = append(c.dirs, stampedDir{path: path, info: info, remote: remote})
	}
}

func (c *copier) stampDirs() error {
	for _, dir := range slices.Backward(c.dirs) {
		mode, mtime := dir.info.Mode().Perm(), dir.info.ModTime()

		var err error
		if dir.remote {
			err = errors.Join(c.client.Chmod(dir.path, mode), c.client.Chtimes(dir.path, mtime, mtime))
		} else {
			err = errors.Join(os.Chmod(dir.path, mode), os.Chtimes(dir.path, mtime, mtime))
		}

		if err != nil {
			return fmt.Errorf("%s: %w", dir.path, err)
		}
	}

	c.dirs = nil

	return nil
}

const progressEvery = 200 * time.Millisecond

func (c *copier) show(name string, size int64, started time.Time, end string) {
	elapsed := time.Since(started).Seconds()
	if elapsed <= 0 {
		elapsed = 1
	}

	_, _ = fmt.Fprintf(c.progress, "\r\033[K%s  %d bytes  %.0f B/s%s", Printable(name), size, float64(size)/elapsed, end)
}

func (c *copier) report(name string, size int64, started time.Time) {
	if c.progress != nil {
		c.show(name, size, started, "\n")
	}
}

type progressReader struct {
	io.Reader

	copier  *copier
	name    string
	started time.Time
	shown   time.Time
	read    int64
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.Reader.Read(b)
	p.read += int64(n)

	if p.copier.progress != nil && time.Since(p.shown) >= progressEvery {
		p.shown = time.Now() //nolint:forbidigo // throttles the progress line
		p.copier.show(p.name, p.read, p.started, "")
	}

	return n, err
}

func (c *copier) counting(source io.Reader, name string, started time.Time) io.Reader {
	return &progressReader{Reader: source, copier: c, name: name, started: started, shown: started, read: 0}
}

var errEscapes = errors.New("names a path outside the copy's destination")

func localName(name string) bool {
	return name != "." && filepath.IsLocal(name) && !strings.ContainsAny(name, `/\`)
}

func localTarget(localRoot, remoteRoot, remote string) (string, error) {
	relative := remote
	if remoteRoot != "." {
		trimmed, found := strings.CutPrefix(remote, strings.TrimSuffix(remoteRoot, "/")+"/")
		if !found {
			return "", fmt.Errorf("%q %w", remote, errEscapes)
		}

		relative = trimmed
	}

	if !slices.ContainsFunc(strings.Split(relative, "/"), func(segment string) bool { return !localName(segment) }) {
		return filepath.Join(localRoot, filepath.FromSlash(relative)), nil
	}

	return "", fmt.Errorf("%q %w", remote, errEscapes)
}

func (c *copier) upload(local, remote string, recursive bool) error {
	info, err := os.Stat(local)
	if err != nil {
		return err
	}

	if existing, err := c.client.Stat(remote); err == nil && existing.IsDir() {
		absolute, err := filepath.Abs(local)
		if err != nil {
			return err
		}

		remote = path.Join(remote, filepath.Base(absolute))
	}

	if info.IsDir() {
		if !recursive {
			return fmt.Errorf("%s is a directory; copy it with -r", local)
		}

		return c.uploadTree(local, remote)
	}

	return c.uploadFile(local, remote, info)
}

func (c *copier) uploadTree(local, remote string) error {
	local, err := filepath.EvalSymlinks(local)
	if err != nil {
		return err
	}

	err = filepath.WalkDir(local, func(walked string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		relative, err := filepath.Rel(local, walked)
		if err != nil {
			return err
		}

		target := path.Join(remote, filepath.ToSlash(relative))

		if entry.IsDir() {
			info, err := entry.Info()
			if err != nil {
				return err
			}

			c.remember(target, info, true)

			_, statErr := c.client.Stat(target)
			if err := c.client.MkdirAll(target); err != nil {
				return err
			}

			if statErr == nil && !c.preserve {
				return nil
			}

			return c.client.Chmod(target, c.uploadMode(info)|ownerFull)
		}

		info, err := os.Stat(walked)
		if err != nil {
			return err
		}

		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", walked)
		}

		return c.uploadFile(walked, target, info)
	})
	if err != nil {
		return err
	}

	return c.stampDirs()
}

func (c *copier) uploadFile(local, remote string, info fs.FileInfo) error {
	started := time.Now() //nolint:forbidigo // an elapsed-time measurement for the transfer rate

	source, err := os.Open(local) //nolint:gosec // the person names the file to copy
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()

	_, statErr := c.client.Stat(remote)

	destination, err := c.client.OpenFile(remote, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("%s: %w", remote, err)
	}

	if statErr != nil || c.preserve {
		if err := destination.Chmod(c.uploadMode(info)); err != nil {
			_ = destination.Close()

			return fmt.Errorf("%s: %w", remote, err)
		}
	}

	size, err := io.Copy(destination, c.counting(source, remote, started))
	if closeErr := destination.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		return fmt.Errorf("%s: %w", remote, err)
	}

	if c.preserve {
		if err := c.client.Chtimes(remote, info.ModTime(), info.ModTime()); err != nil {
			return fmt.Errorf("%s: %w", remote, err)
		}
	}

	c.report(remote, size, started)

	return nil
}

func (c *copier) download(remote, local string, recursive bool) error {
	info, err := c.client.Stat(remote)
	if err != nil {
		return fmt.Errorf("%s: %w", remote, err)
	}

	intoExisting := false

	if existing, err := os.Stat(local); err == nil && existing.IsDir() {
		name, err := c.remoteName(remote)
		if err != nil {
			return err
		}

		intoExisting = name == ""
		local = filepath.Join(local, name)
	}

	if info.IsDir() {
		if !recursive {
			return fmt.Errorf("%s is a directory; copy it with -r", remote)
		}

		return c.downloadTree(remote, local, !intoExisting)
	}

	return c.downloadFile(remote, local, info)
}

func (c *copier) downloadTree(remote, local string, stampRoot bool) error {
	remote = path.Clean(remote)
	walker := krfs.WalkFS(remote, rootFollowing{Client: c.client, root: remote})

	for walker.Step() {
		if err := walker.Err(); err != nil {
			return err
		}

		if walker.Path() == remote {
			if stampRoot {
				c.remember(local, walker.Stat(), false)
			}

			if err := os.MkdirAll(local, walker.Stat().Mode().Perm()|ownerFull); err != nil {
				return err
			}

			continue
		}

		target, err := localTarget(local, remote, walker.Path())
		if err != nil {
			return err
		}

		if walker.Stat().IsDir() {
			c.remember(target, walker.Stat(), false)

			if err := os.MkdirAll(target, walker.Stat().Mode().Perm()|ownerFull); err != nil {
				return err
			}

			continue
		}

		info := walker.Stat()
		if info.Mode()&fs.ModeSymlink != 0 {
			if info, err = c.client.Stat(walker.Path()); err != nil {
				return fmt.Errorf("%s: %w", walker.Path(), err)
			}
		}

		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", walker.Path())
		}

		if err := c.downloadFile(walker.Path(), target, info); err != nil {
			return err
		}
	}

	return c.stampDirs()
}

func (c *copier) remoteName(remote string) (string, error) {
	name := path.Base(path.Clean(remote))
	switch name {
	case ".", "/":
		return "", nil
	case "..":
		resolved, err := c.client.RealPath(remote)
		if err != nil {
			return "", fmt.Errorf("%s: %w", remote, err)
		}

		if name = path.Base(resolved); name == "/" || name == "." {
			return "", nil
		}
	}

	if !localName(name) {
		return "", fmt.Errorf("%q %w", remote, errEscapes)
	}

	return name, nil
}

type rootFollowing struct {
	*sftp.Client

	root string
}

func (r rootFollowing) ReadDir(name string) ([]fs.FileInfo, error) {
	entries, err := r.Client.ReadDir(name)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if child := entry.Name(); !localName(child) {
			return nil, fmt.Errorf("%q in %s %w", child, name, errEscapes)
		}
	}

	return entries, nil
}

func (r rootFollowing) Lstat(name string) (fs.FileInfo, error) {
	if name == r.root {
		return r.Stat(name)
	}

	return r.Client.Lstat(name)
}

func (c *copier) downloadFile(remote, local string, info fs.FileInfo) error {
	started := time.Now() //nolint:forbidigo // an elapsed-time measurement for the transfer rate

	source, err := c.client.Open(remote)
	if err != nil {
		return fmt.Errorf("%s: %w", remote, err)
	}
	defer func() { _ = source.Close() }()

	destination, err := os.OpenFile(local, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode().Perm()) //nolint:gosec // the person names the destination; remoteName and localTarget keep every name the device supplies inside it
	if err != nil {
		return err
	}

	size, err := io.Copy(destination, c.counting(source, local, started))
	if closeErr := destination.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		return err
	}

	if c.preserve {
		if err := os.Chmod(local, info.Mode().Perm()); err != nil {
			return err
		}

		if err := os.Chtimes(local, info.ModTime(), info.ModTime()); err != nil {
			return err
		}
	}

	c.report(local, size, started)

	return nil
}

func newCpCommand() *cobra.Command {
	var (
		namespace string
		recursive bool
		preserve  bool
	)

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "cp [flags] source destination",
		Short: "Copy files to or from a device",
		Long: "Copies over the device's SFTP, with scp's syntax: one side is [login@][namespace.]device:path, " +
			"and a relative remote path starts at the login's home.",
		Args: cobra.ExactArgs(2), //nolint:mnd // a source and a destination
		RunE: func(cmd *cobra.Command, args []string) error {
			source, sourceRemote := parseRemote(args[0])
			destination, destinationRemote := parseRemote(args[1])

			if sourceRemote == destinationRemote {
				return errCpOneRemote
			}

			remote := destination
			if sourceRemote {
				remote = source
			}

			client, resolved, done, err := openDevice(cmd, remote.login, remote.device, namespace, true)
			if err != nil {
				return err
			}
			defer done()

			files, err := sftp.NewClient(client.Client)
			if err != nil {
				return fmt.Errorf("%s does not serve SFTP, so cp cannot reach its files: %w", resolved.Name(), err)
			}
			defer func() { _ = files.Close() }()

			c := &copier{client: files, preserve: preserve, progress: nil}
			if stderr, ok := cmd.ErrOrStderr().(*os.File); ok && term.IsTerminal(int(stderr.Fd())) {
				c.progress = stderr
			}

			if sourceRemote {
				return c.download(source.path, args[1], recursive)
			}

			return c.upload(args[0], destination.path, recursive)
		},
	}

	command.Flags().StringVarP(&namespace, "namespace", "n", "", "the namespace of a bare device name")
	command.Flags().BoolVarP(&recursive, "recursive", "r", false, "copy directories")
	command.Flags().BoolVarP(&preserve, "preserve", "p", false, "keep modification times and modes")

	return command
}
