//go:build linux

package sandbox

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	scratchDir       = "/tmp"
	scratchSizeLimit = 64 << 20
	devStaging       = scratchDir + "/.shellhub-dev"
	maskFile         = "/dev/.masked"
	passwdFile       = "/etc/passwd"
	passwdHomeField  = 5
	passwdFields     = 7
)

var floorPaths = []string{
	"/etc/shadow",
	"/etc/shadow-",
	"/etc/gshadow",
	"/etc/gshadow-",
	"/etc/ssh/ssh_host_*_key",
	"/root/.ssh",
	"/home/*/.ssh",
	"/proc/sysrq-trigger",
	"/proc/kcore",
	"/proc/sys",
}

// Floor returns the patterns every sandbox hides whatever its profile says, the agent's key
// included. Enter expands them as globs on the device, and adds the .ssh directory of every home
// directory /etc/passwd names.
func Floor() []string {
	paths := append([]string(nil), floorPaths...)
	if agentKeyPath != "" {
		paths = append(paths, agentKeyPath)
	}

	return paths
}

var namespaceKinds = []string{"mnt", "net", "pid", "ipc"}

// NewConfinement is the confinement for p, with the floor, the namespaces the calling process, the
// agent, runs in, and, when p sets limits, a name for the session's cgroup no other session has
// and, on a host without systemd, the cgroup the agent readied for sessions. It returns the error
// of reading a namespace from /proc, and that of reading random bytes for the name.
func NewConfinement(p *Profile) (*Confinement, error) {
	agent, err := ownNamespaceLinks()
	if err != nil {
		return nil, err
	}

	c := &Confinement{Profile: p, Floor: Floor(), Agent: agent}
	if p.Limits != (Limits{}) {
		if c.Name, err = sessionCgroupName(); err != nil {
			return nil, err
		}

		c.Cgroup = unifiedSandboxCgroup()
	}

	return c, nil
}

// AdoptHost makes c belong to where the calling process runs: the namespaces a session must not
// share become the caller's, and, when c's profile sets limits on a host without systemd, the
// cgroup that holds sessions is readied under the caller's cgroup. A launcher that entered the
// host's namespaces from a container calls it, since the agent that built c sees the container's.
// It returns the error of reading a namespace from /proc.
func (c *Confinement) AdoptHost() error {
	agent, err := ownNamespaceLinks()
	if err != nil {
		return err
	}

	c.Agent = agent

	if c.Profile.Limits != (Limits{}) {
		c.Cgroup = unifiedSandboxCgroup()
	}

	return nil
}

func ownNamespaceLinks() (map[string]string, error) {
	agent := make(map[string]string, len(namespaceKinds))

	for _, kind := range namespaceKinds {
		link, err := os.Readlink("/proc/self/ns/" + kind)
		if err != nil {
			return nil, fmt.Errorf("read the agent's %s namespace: %w", kind, err)
		}

		agent[kind] = link
	}

	return agent, nil
}

var namespaceFlags = map[string]uintptr{
	"mnt": unix.CLONE_NEWNS, "net": unix.CLONE_NEWNET, "pid": unix.CLONE_NEWPID, "ipc": unix.CLONE_NEWIPC,
}

func sessionNamespaces(p *Profile) []string {
	if p.Network.Mode == NetworkHost {
		return []string{"mnt", "pid", "ipc"}
	}

	return []string{"mnt", "net", "pid", "ipc"}
}

// CloneFlags are the namespaces a process running under p must be created in: always a mount, a
// PID and an IPC namespace, and a network namespace unless p keeps the device's network.
func CloneFlags(p *Profile) uintptr {
	var flags uintptr
	for _, kind := range sessionNamespaces(p) {
		flags |= namespaceFlags[kind]
	}

	return flags
}

// Enter builds the view of the file systems c's profile p describes for the calling process, which
// must run as root in the namespaces CloneFlags created. Every mount becomes read-only except a
// size-limited scratch directory on /tmp and p's writable paths; a writable path that does not
// exist, sits under a file, or that a symbolic link leads to, stays read-only, and Enter drops it
// from p.Writable; /dev is replaced by one holding only null, zero, full, random, urandom, tty and
// a pseudo-terminal file system of its own; /proc is replaced by one showing only the session's
// processes; p's masked paths, taken literally, and c's floor patterns, expanded as globs, are
// covered so they cannot be read. A symbolic link among them is followed when root owns it and it
// has no other name, or when another user owns both it and its target; any other link, one of
// root's with a second name included, stays as it is, so a user cannot point a floor path at /usr.
// A path created after Enter is not covered. It returns an error, and the caller must not run the
// session, when the process shares with the agent a namespace CloneFlags should have given it a
// new one of, or any step fails.
func Enter(c *Confinement) error {
	p := c.Profile

	if err := ownNamespaces(c); err != nil {
		return err
	}

	floorPaths, err := expandFloor(c.Floor)
	if err != nil {
		return err
	}

	if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
		return fmt.Errorf("make mounts private: %w", err)
	}

	if err := mountScratch(p); err != nil {
		return err
	}

	writable, err := bindWritable(p.Writable)
	if err != nil {
		return err
	}

	p.Writable = make([]string, 0, len(writable))
	for _, mount := range writable {
		p.Writable = append(p.Writable, mount.path)
	}

	if err := replaceDev(); err != nil {
		return err
	}

	if err := unix.Mount("proc", "/proc", "proc", unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, ""); err != nil {
		return fmt.Errorf("mount a /proc of its own: %w", err)
	}

	if err := remountAllReadOnly(); err != nil {
		return err
	}

	for _, mount := range writable {
		err := remount(mount.target(), false)
		_ = unix.Close(mount.fd)

		if err != nil {
			return fmt.Errorf("make %s writable: %w", mount.path, err)
		}
	}

	for _, path := range append(p.Masked, floorPaths...) {
		if err := mask(path); err != nil {
			return fmt.Errorf("hide %s: %w", path, err)
		}
	}

	if p.Network.Mode == NetworkLoopback && c.Relay > 0 {
		return handOverLoopback(p, c.Relay)
	}

	return nil
}

func ownNamespaces(c *Confinement) error {
	for _, kind := range sessionNamespaces(c.Profile) {
		self, err := os.Readlink("/proc/self/ns/" + kind)
		if err != nil {
			return fmt.Errorf("read the %s namespace: %w", kind, err)
		}

		if agent, ok := c.Agent[kind]; !ok || self == agent {
			return fmt.Errorf("the session shares the agent's %s namespace", kind)
		}
	}

	return nil
}

func expandFloor(patterns []string) ([]string, error) {
	var paths []string

	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, fmt.Errorf("expand %s: %w", pattern, err)
		}

		paths = append(paths, matches...)
	}

	homes, err := passwdHomes()
	if err != nil {
		return nil, err
	}

	for _, home := range homes {
		paths = append(paths, filepath.Join(home, ".ssh"))
	}

	return paths, nil
}

func passwdHomes() ([]string, error) {
	file, err := os.Open(passwdFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read %s: %w", passwdFile, err)
	}
	defer func() { _ = file.Close() }()

	var homes []string

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), ":")
		if len(fields) == passwdFields && filepath.IsAbs(fields[passwdHomeField]) {
			homes = append(homes, filepath.Clean(fields[passwdHomeField]))
		}
	}

	return homes, scanner.Err()
}

func mountScratch(p *Profile) error {
	size := int64(scratchSizeLimit)
	if p.Limits.MemoryBytes > 0 && p.Limits.MemoryBytes < size {
		size = p.Limits.MemoryBytes
	}

	if err := unix.Mount("tmpfs", scratchDir, "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, "mode=1777,size="+strconv.FormatInt(size, 10)); err != nil {
		return fmt.Errorf("mount the scratch directory: %w", err)
	}

	return nil
}

type writableMount struct {
	path string
	fd   int
}

func (m writableMount) target() string {
	return "/proc/self/fd/" + strconv.Itoa(m.fd)
}

func openWithoutSymlinks(path string) (int, error) {
	fd, err := unix.Openat2(unix.AT_FDCWD, path, &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_MAGICLINKS,
	})
	if !errors.Is(err, unix.ENOSYS) {
		return fd, err
	}

	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return -1, err
	}

	if resolved != path {
		return -1, unix.ELOOP
	}

	return unix.Open(path, unix.O_PATH|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
}

func bindWritable(paths []string) ([]writableMount, error) {
	bound := make([]writableMount, 0, len(paths))

	for _, path := range paths {
		fd, err := openWithoutSymlinks(path)
		if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP) {
			continue
		}

		if err != nil {
			return nil, fmt.Errorf("open %s: %w", path, err)
		}

		source := writableMount{path: path, fd: fd}
		err = unix.Mount(source.target(), source.target(), "", unix.MS_BIND|unix.MS_REC, "")
		_ = unix.Close(fd)

		if err != nil {
			return nil, fmt.Errorf("bind %s: %w", path, err)
		}

		mounted, err := openWithoutSymlinks(path)
		if err != nil {
			return nil, fmt.Errorf("open %s once bound: %w", path, err)
		}

		bound = append(bound, writableMount{path: path, fd: mounted})
	}

	return bound, nil
}

var devices = []string{"null", "zero", "full", "random", "urandom", "tty"}

var devLinks = map[string]string{
	"fd":     "/proc/self/fd",
	"stdin":  "/proc/self/fd/0",
	"stdout": "/proc/self/fd/1",
	"stderr": "/proc/self/fd/2",
	"ptmx":   "pts/ptmx",
}

func replaceDev() error {
	if err := os.Mkdir(devStaging, 0o755); err != nil { //nolint:gosec // /dev is world-readable
		return fmt.Errorf("stage /dev: %w", err)
	}

	if err := unix.Mount("tmpfs", devStaging, "tmpfs", unix.MS_NOSUID|unix.MS_NOEXEC, "mode=755,size=65536"); err != nil {
		return fmt.Errorf("mount the new /dev: %w", err)
	}

	for _, name := range devices {
		if err := bindDevice(name); err != nil {
			return fmt.Errorf("provide /dev/%s: %w", name, err)
		}
	}

	for name, target := range devLinks {
		if err := os.Symlink(target, filepath.Join(devStaging, name)); err != nil {
			return fmt.Errorf("link /dev/%s: %w", name, err)
		}
	}

	pts := filepath.Join(devStaging, "pts")
	if err := os.Mkdir(pts, 0o755); err != nil { //nolint:gosec // the mount point of the pseudo-terminal file system
		return fmt.Errorf("create /dev/pts: %w", err)
	}

	if err := unix.Mount("devpts", pts, "devpts", unix.MS_NOSUID|unix.MS_NOEXEC, "newinstance,ptmxmode=0666,mode=0620"); err != nil {
		return fmt.Errorf("mount a /dev/pts of its own: %w", err)
	}

	empty, err := os.OpenFile(filepath.Join(devStaging, filepath.Base(maskFile)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("create the mask: %w", err)
	}

	if err := empty.Close(); err != nil {
		return fmt.Errorf("create the mask: %w", err)
	}

	if err := unix.Mount(devStaging, "/dev", "", unix.MS_MOVE, ""); err != nil {
		return fmt.Errorf("move the new /dev in place: %w", err)
	}

	if err := os.Remove(devStaging); err != nil {
		return fmt.Errorf("clean the /dev staging: %w", err)
	}

	return nil
}

func bindDevice(name string) error {
	host := filepath.Join("/dev", name)
	if _, err := os.Stat(host); errors.Is(err, os.ErrNotExist) {
		return nil
	}

	path := filepath.Join(devStaging, name)

	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666) //nolint:gosec // a mount point inside the new /dev
	if err != nil {
		return err
	}

	if err := file.Close(); err != nil {
		return err
	}

	return unix.Mount(host, path, "", unix.MS_BIND, "")
}

var keptFlags = map[int64]uintptr{
	unix.ST_NOSUID:     unix.MS_NOSUID,
	unix.ST_NODEV:      unix.MS_NODEV,
	unix.ST_NOEXEC:     unix.MS_NOEXEC,
	unix.ST_NOATIME:    unix.MS_NOATIME,
	unix.ST_NODIRATIME: unix.MS_NODIRATIME,
	unix.ST_RELATIME:   unix.MS_RELATIME,
}

func remount(path string, readOnly bool) error {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return err
	}

	flags := uintptr(unix.MS_REMOUNT | unix.MS_BIND)
	for st_, ms := range keptFlags {
		if int64(st.Flags)&st_ != 0 { //nolint:unconvert // Statfs_t.Flags is an int32 on 32-bit architectures
			flags |= ms
		}
	}

	if readOnly {
		flags |= unix.MS_RDONLY
	}

	return unix.Mount("", path, "", flags, "")
}

func remountAllReadOnly() error {
	points, err := mountPoints()
	if err != nil {
		return err
	}

	for _, point := range points {
		if point == scratchDir || strings.HasPrefix(point, scratchDir+"/") {
			continue
		}

		err := remount(point, true)
		if err == nil || errors.Is(err, unix.ENOENT) || errors.Is(err, unix.EINVAL) && !isMountRoot(point) {
			continue
		}

		return fmt.Errorf("make %s read-only: %w", point, err)
	}

	return nil
}

func isMountRoot(path string) bool {
	var stx unix.Statx_t
	if err := unix.Statx(unix.AT_FDCWD, path, unix.AT_SYMLINK_NOFOLLOW, unix.STATX_BASIC_STATS, &stx); err != nil {
		return true
	}

	if stx.Attributes_mask&unix.STATX_ATTR_MOUNT_ROOT != 0 {
		return stx.Attributes&unix.STATX_ATTR_MOUNT_ROOT != 0
	}

	var self, parent unix.Stat_t
	if unix.Lstat(path, &self) != nil || unix.Lstat(filepath.Dir(path), &parent) != nil {
		return true
	}

	return self.Dev != parent.Dev
}

func mountPoints() ([]string, error) {
	file, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil, fmt.Errorf("list the mounts: %w", err)
	}
	defer func() { _ = file.Close() }()

	var points []string

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 5 {
			continue
		}

		points = append(points, unescapeMountPath(fields[4]))
	}

	return points, scanner.Err()
}

func unescapeMountPath(field string) string {
	if !strings.Contains(field, `\`) {
		return field
	}

	var b strings.Builder

	for i := 0; i < len(field); i++ {
		if field[i] == '\\' && i+3 < len(field) {
			if n, err := strconv.ParseUint(field[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3

				continue
			}
		}

		b.WriteByte(field[i])
	}

	return b.String()
}

var errForeignLinkTarget = errors.New("the link's target belongs to another user")

func openMaskTarget(path string) (int, error) {
	link, err := os.Lstat(path)
	if err != nil {
		return -1, err
	}

	if link.Mode()&os.ModeSymlink == 0 {
		return unix.Open(path, unix.O_PATH|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	}

	fd, err := unix.Open(path, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}

	owner, ok := link.Sys().(*syscall.Stat_t)
	if !ok {
		_ = unix.Close(fd)

		return -1, errForeignLinkTarget
	}

	if owner.Uid == 0 && owner.Nlink == 1 {
		return fd, nil
	}

	if owner.Uid == 0 {
		_ = unix.Close(fd)

		return -1, errForeignLinkTarget
	}

	var target unix.Stat_t
	if err := unix.Fstat(fd, &target); err != nil {
		_ = unix.Close(fd)

		return -1, err
	}

	if owner.Uid != target.Uid {
		_ = unix.Close(fd)

		return -1, errForeignLinkTarget
	}

	return fd, nil
}

func nothingToMask(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP) ||
		errors.Is(err, errForeignLinkTarget)
}

func mask(path string) error {
	fd, err := openMaskTarget(path)
	if nothingToMask(err) {
		return nil
	}

	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(fd) }()

	var info unix.Stat_t
	if err := unix.Fstat(fd, &info); err != nil {
		return err
	}

	target := "/proc/self/fd/" + strconv.Itoa(fd)

	if info.Mode&unix.S_IFMT == unix.S_IFDIR {
		return unix.Mount("tmpfs", target, "tmpfs", unix.MS_RDONLY|unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, "mode=000,size=4096")
	}

	if err := unix.Mount(maskFile, target, "", unix.MS_BIND, ""); err != nil {
		return err
	}

	return remountMask(path)
}

func remountMask(path string) error {
	mounted, err := unix.Open(path, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(mounted) }()

	var got, want unix.Stat_t
	if err := unix.Fstat(mounted, &got); err != nil {
		return err
	}

	if err := unix.Stat(maskFile, &want); err != nil {
		return err
	}

	if got.Dev != want.Dev || got.Ino != want.Ino {
		return fmt.Errorf("the mask over %s moved before it turned read-only", path)
	}

	return remount("/proc/self/fd/"+strconv.Itoa(mounted), true)
}
