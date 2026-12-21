//go:build linux

package sandbox

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

const (
	cgroupRoot          = "/sys/fs/cgroup"
	sandboxCgroup       = "shellhub.sandbox"
	agentCgroup         = "shellhub.agent"
	cpuPeriodMicros     = 100000
	cpuQuotaPerCent     = cpuPeriodMicros / 100
	systemdQuotaUnit    = 10000
	scopeJoinTimeout    = 2 * time.Second
	scopeJoinInterval   = 10 * time.Millisecond
	systemdRuntimeDir   = "/run/systemd/system"
	cgroupFileFields    = 3
	sessionNameBytes    = 8
	sessionCgroupPrefix = "session-"
	releaseTimeout      = 2 * time.Second
	releaseInterval     = 10 * time.Millisecond
)

func sessionCgroupName() (string, error) {
	raw := make([]byte, sessionNameBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("name the session's cgroup: %w", err)
	}

	return sessionCgroupPrefix + hex.EncodeToString(raw), nil
}

var limitControllers = []string{"cpu", "memory", "pids"}

var errNoCgroups = errors.New("sandbox: no cgroup to apply the limits in")

func systemdRuns() bool {
	info, err := os.Stat(systemdRuntimeDir)

	return err == nil && info.IsDir()
}

var preparedCgroup = sync.OnceValues(prepareUnifiedCgroup)

func unifiedSandboxCgroup() string {
	if systemdRuns() {
		return ""
	}

	parent, err := preparedCgroup()
	if err != nil {
		return ""
	}

	return parent
}

func prepareUnifiedCgroup() (string, error) {
	if _, err := os.Stat(filepath.Join(cgroupRoot, "cgroup.controllers")); err != nil {
		return "", errNoCgroups
	}

	own, err := ownCgroup("")
	if err != nil {
		return "", err
	}

	if filepath.Base(own) == agentCgroup {
		own = filepath.Dir(own)
	}

	dir := filepath.Join(cgroupRoot, own)

	if _, err := os.Stat(filepath.Join(dir, "cgroup.type")); err == nil {
		if err := moveProcessesInto(dir, filepath.Join(dir, agentCgroup)); err != nil {
			return "", err
		}
	}

	if err := enableControllers(dir); err != nil {
		return "", err
	}

	parent := filepath.Join(dir, sandboxCgroup)
	if err := os.MkdirAll(parent, 0o755); err != nil { //nolint:gosec // cgroup directories are world-readable
		return "", fmt.Errorf("create %s: %w", parent, err)
	}

	if err := enableControllers(parent); err != nil {
		return "", err
	}

	return parent, nil
}

func ownCgroup(controller string) (string, error) {
	file, err := os.Open("/proc/self/cgroup")
	if err != nil {
		return "", fmt.Errorf("read the agent's cgroup: %w", err)
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.SplitN(scanner.Text(), ":", cgroupFileFields)
		if len(fields) != cgroupFileFields {
			continue
		}

		if controller == "" && fields[0] == "0" && fields[1] == "" {
			return fields[2], nil
		}

		if controller != "" && containsField(fields[1], controller) {
			return fields[2], nil
		}
	}

	if err := scanner.Err(); err != nil {
		return "", err
	}

	return "", errNoCgroups
}

func containsField(list, field string) bool {
	return slices.Contains(strings.Split(list, ","), field)
}

func moveProcessesInto(from, leaf string) error {
	if err := os.MkdirAll(leaf, 0o755); err != nil { //nolint:gosec // cgroup directories are world-readable
		return fmt.Errorf("create %s: %w", leaf, err)
	}

	raw, err := os.ReadFile(filepath.Join(from, "cgroup.procs")) //nolint:gosec // a cgroup interface file
	if err != nil {
		return fmt.Errorf("list the processes in %s: %w", from, err)
	}

	for pid := range strings.FieldsSeq(string(raw)) {
		if err := writeFile(leaf, "cgroup.procs", pid); err != nil && !errors.Is(err, unix.ESRCH) {
			return err
		}
	}

	return nil
}

func writeFile(dir, name, value string) error {
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(value), 0); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}

func enableControllers(dir string) error {
	available, err := os.ReadFile(filepath.Join(dir, "cgroup.controllers")) //nolint:gosec // a cgroup interface file
	if err != nil {
		return fmt.Errorf("list the controllers of %s: %w", dir, err)
	}

	enabled := 0

	for _, controller := range limitControllers {
		if !containsField(strings.ReplaceAll(strings.TrimSpace(string(available)), " ", ","), controller) {
			continue
		}

		if err := writeFile(dir, "cgroup.subtree_control", "+"+controller); err != nil {
			return err
		}

		enabled++
	}

	if enabled == 0 {
		return errNoCgroups
	}

	return nil
}

// ApplyLimits puts the calling process, and everything it later starts, under c's profile's CPU,
// memory and task limits. Where systemd runs it asks systemd over D-Bus for a transient scope
// named after c.Name, which systemd removes once the session ends; otherwise it creates a cgroup
// named c.Name under the unified cgroup the agent readied, or under the agent's cgroup on each v1
// controller, which ReleaseLimits removes. It creates and joins that cgroup holding a lock on its
// parent, and first removes the empty session cgroups left there, such as one whose launcher the
// agent killed on a disconnect before it could remove it. It must run as root, before the file
// systems turn read-only and with the host's /proc still mounted. It returns false when the
// profile sets no limit, and false with the first error otherwise: systemd's when systemd runs,
// with no fallback to the cgroup file system, or the cgroup file system's. On cgroup v1 the
// process may by then be held to the limits of the controllers it joined before the failure.
func ApplyLimits(c *Confinement) (bool, error) {
	limits := c.Profile.Limits
	if limits == (Limits{}) {
		return false, nil
	}

	if systemdRuns() {
		if err := startScope(c.Name, limits); err != nil {
			return false, fmt.Errorf("ask systemd for a scope: %w", err)
		}

		return true, nil
	}

	if c.Cgroup != "" {
		if err := unifiedSession(filepath.Join(c.Cgroup, c.Name), limits); err != nil {
			return false, err
		}

		return true, nil
	}

	if err := v1Session(c.Name, limits); err != nil {
		return false, err
	}

	return true, nil
}

// ReleaseLimits removes the cgroups ApplyLimits created for c's session, once every process in
// them has ended; the caller runs where the agent runs, in the cgroup the session helper started
// in, after the helper has exited. Where systemd runs there is nothing to remove. It returns nil
// when c's profile sets no limit or the cgroups do not exist, and the error of the last removal
// that failed: the kernel's EBUSY when a cgroup still holds a process after a short wait, or its
// error at once when it refuses a removal for any other reason.
func ReleaseLimits(c *Confinement) error {
	if c.Name == "" || systemdRuns() {
		return nil
	}

	if c.Cgroup != "" {
		return removeCgroup(filepath.Join(c.Cgroup, c.Name))
	}

	var last error

	for _, controller := range limitControllers {
		own, err := ownCgroup(controller)
		if err != nil {
			continue
		}

		if err := removeCgroup(filepath.Join(cgroupRoot, controller, own, sandboxCgroup, c.Name)); err != nil {
			last = err
		}
	}

	return last
}

func removeCgroup(dir string) error {
	deadline := time.Now().Add(releaseTimeout) //nolint:forbidigo // a deadline for the kernel to empty the cgroup

	for {
		err := unix.Rmdir(dir)
		if err == nil || errors.Is(err, unix.ENOENT) {
			return nil
		}

		if !errors.Is(err, unix.EBUSY) || time.Now().After(deadline) { //nolint:forbidigo // a deadline for the kernel to empty the cgroup
			return fmt.Errorf("remove %s: %w", dir, err)
		}

		time.Sleep(releaseInterval)
	}
}

func sessionCgroup(dir string) (func(), error) {
	parent := filepath.Dir(dir)

	lock, err := unix.Open(parent, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", parent, err)
	}

	unlock := func() { _ = unix.Close(lock) }

	if err := unix.Flock(lock, unix.LOCK_EX); err != nil {
		unlock()

		return nil, fmt.Errorf("lock %s: %w", parent, err)
	}

	if entries, err := os.ReadDir(parent); err == nil {
		for _, entry := range entries {
			if entry.IsDir() && strings.HasPrefix(entry.Name(), sessionCgroupPrefix) {
				_ = unix.Rmdir(filepath.Join(parent, entry.Name()))
			}
		}
	}

	if err := os.Mkdir(dir, 0o755); err != nil { //nolint:gosec // cgroup directories are world-readable
		unlock()

		return nil, fmt.Errorf("create the session's cgroup: %w", err)
	}

	return unlock, nil
}

func unifiedSession(dir string, limits Limits) error {
	unlock, err := sessionCgroup(dir)
	if err != nil {
		return err
	}
	defer unlock()

	if limits.CPUPercent > 0 {
		if err := writeFile(dir, "cpu.max", fmt.Sprintf("%d %d", limits.CPUPercent*cpuQuotaPerCent, cpuPeriodMicros)); err != nil {
			return err
		}
	}

	if limits.MemoryBytes > 0 {
		if err := writeFile(dir, "memory.max", strconv.FormatInt(limits.MemoryBytes, 10)); err != nil {
			return err
		}

		if _, err := os.Stat(filepath.Join(dir, "memory.swap.max")); err == nil {
			if err := writeFile(dir, "memory.swap.max", "0"); err != nil {
				return err
			}
		}
	}

	if limits.Tasks > 0 {
		if err := writeFile(dir, "pids.max", strconv.Itoa(limits.Tasks)); err != nil {
			return err
		}
	}

	return writeFile(dir, "cgroup.procs", "0")
}

func v1Session(name string, limits Limits) error {
	values := map[string]map[string]string{"cpu": {}, "memory": {}, "pids": {}}

	if limits.CPUPercent > 0 {
		values["cpu"]["cpu.cfs_period_us"] = strconv.Itoa(cpuPeriodMicros)
		values["cpu"]["cpu.cfs_quota_us"] = strconv.Itoa(limits.CPUPercent * cpuQuotaPerCent)
	}

	if limits.MemoryBytes > 0 {
		values["memory"]["memory.limit_in_bytes"] = strconv.FormatInt(limits.MemoryBytes, 10)
	}

	if limits.Tasks > 0 {
		values["pids"]["pids.max"] = strconv.Itoa(limits.Tasks)
	}

	self := strconv.Itoa(os.Getpid())
	applied := 0

	for _, controller := range limitControllers {
		if len(values[controller]) == 0 {
			continue
		}

		own, err := ownCgroup(controller)
		if err != nil {
			continue
		}

		parent := filepath.Join(cgroupRoot, controller, own, sandboxCgroup)
		if err := os.MkdirAll(parent, 0o755); err != nil { //nolint:gosec // cgroup directories are world-readable
			return fmt.Errorf("create %s: %w", parent, err)
		}

		if err := v1Controller(filepath.Join(parent, name), values[controller], self); err != nil {
			return err
		}

		applied++
	}

	if applied == 0 {
		return errNoCgroups
	}

	return nil
}

func v1Controller(dir string, values map[string]string, self string) error {
	unlock, err := sessionCgroup(dir)
	if err != nil {
		return err
	}
	defer unlock()

	for name, value := range values {
		if err := writeFile(dir, name, value); err != nil {
			return err
		}
	}

	return writeFile(dir, "cgroup.procs", self)
}

type unitProperty struct {
	Name  string
	Value dbus.Variant
}

type auxUnit struct {
	Name       string
	Properties []unitProperty
}

func startScope(session string, limits Limits) error {
	self, err := os.Readlink("/proc/self")
	if err != nil {
		return fmt.Errorf("read the process ID the host sees: %w", err)
	}

	pid, err := strconv.ParseUint(self, 10, 32)
	if err != nil {
		return fmt.Errorf("read the process ID the host sees: %w", err)
	}

	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("connect to the system bus: %w", err)
	}
	defer func() { _ = conn.Close() }()

	name := "shellhub-sandbox-" + session + ".scope"
	properties := []unitProperty{
		{Name: "Description", Value: dbus.MakeVariant("ShellHub sandboxed session")},
		{Name: "PIDs", Value: dbus.MakeVariant([]uint32{uint32(pid)})},
		{Name: "CollectMode", Value: dbus.MakeVariant("inactive-or-failed")},
	}

	if limits.CPUPercent > 0 {
		properties = append(properties, unitProperty{Name: "CPUQuotaPerSecUSec", Value: dbus.MakeVariant(uint64(limits.CPUPercent) * systemdQuotaUnit)})
	}

	if limits.MemoryBytes > 0 {
		properties = append(properties,
			unitProperty{Name: "MemoryMax", Value: dbus.MakeVariant(uint64(limits.MemoryBytes))},
			unitProperty{Name: "MemorySwapMax", Value: dbus.MakeVariant(uint64(0))},
		)
	}

	if limits.Tasks > 0 {
		properties = append(properties, unitProperty{Name: "TasksMax", Value: dbus.MakeVariant(uint64(limits.Tasks))})
	}

	systemd := conn.Object("org.freedesktop.systemd1", "/org/freedesktop/systemd1")

	var job dbus.ObjectPath
	if err := systemd.Call("org.freedesktop.systemd1.Manager.StartTransientUnit", 0, name, "fail", properties, []auxUnit{}).Store(&job); err != nil {
		return fmt.Errorf("start %s: %w", name, err)
	}

	for deadline := time.Now().Add(scopeJoinTimeout); time.Now().Before(deadline); time.Sleep(scopeJoinInterval) { //nolint:forbidigo // a deadline for systemd to move the process
		cgroup, err := os.ReadFile("/proc/self/cgroup")
		if err == nil && strings.Contains(string(cgroup), name) {
			return nil
		}
	}

	return fmt.Errorf("the process never joined %s", name)
}
