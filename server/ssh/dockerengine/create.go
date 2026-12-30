package dockerengine

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/hosthold"
	"github.com/shellhub-io/shellhub/pkg/models"
)

var freeContainerFields = []string{
	"Hostname", "Domainname", "User", "AttachStdin", "AttachStdout", "AttachStderr", "ExposedPorts", "Tty",
	"OpenStdin", "StdinOnce", "Env", "Cmd", "Healthcheck", "ArgsEscaped", "Image", "WorkingDir",
	"Entrypoint", "NetworkDisabled", "Labels", "StopSignal", "StopTimeout", "Shell",
}

var freeHostFields = []string{
	"RestartPolicy", "PortBindings", "PublishAllPorts", "AutoRemove", "CapDrop", "Dns", "DnsOptions", "DnsSearch",
	"ExtraHosts", "Memory", "MemorySwap", "MemoryReservation", "MemorySwappiness", "CpuShares", "CpuPeriod",
	"CpuQuota", "CpusetCpus", "CpusetMems", "NanoCpus", "PidsLimit", "BlkioWeight", "ShmSize", "Tmpfs",
	"ReadonlyRootfs", "Init", "Ulimits", "ConsoleSize",
}

var heldHostFields = []string{
	"Privileged", "Devices", "DeviceRequests", "DeviceCgroupRules", "UTSMode", "UsernsMode", "CgroupParent",
	"Sysctls", "GroupAdd", "OomScoreAdj", "StorageOpt",
}

var freeLogOptions = []string{
	"max-size", "max-file", "max-buffer-size", "compress", "mode", "labels", "labels-regex", "env", "env-regex", "tag",
}

var freeNetworkOptions = []string{
	"mtu", "com.docker.network.driver.mtu", "com.docker.network.enable_ipv4", "com.docker.network.enable_ipv6",
	"com.docker.network.bridge.enable_icc", "com.docker.network.bridge.enable_ip_masquerade",
}

type creation struct {
	proxy *Proxy
	ctx   context.Context
	holds []string
	pins  map[string]string
}

func (c *creation) hold(format string, args ...any) {
	c.holds = append(c.holds, fmt.Sprintf(format, args...))
}

func (c *creation) authorize(what string, body object, inherited map[string]string) error {
	own, err := labelsOf(body)
	if err != nil {
		return err
	}

	policy := c.proxy.policy
	effective := maps.Clone(inherited)

	if effective == nil {
		effective = map[string]string{}
	}

	maps.Copy(effective, own)

	if !policy.Allows(models.ContainerManage, effective) {
		added, ok := policy.onlyManagedLabels()
		if !ok || sharesKey(effective, added) {
			return c.proxy.refuseCreate(what)
		}

		maps.Copy(effective, added)
	}

	body["Labels"] = effective

	if !policy.Allows(models.ContainerManage, effective) {
		return c.proxy.refuseCreate(what)
	}

	if len(c.holds) > 0 && !policy.AllowsOnHost(models.ContainerManage, effective) {
		return forbid("%s gives the %s a hold on the device and needs a container policy with host access", c.holds[0], what)
	}

	return nil
}

func sharesKey(a, b map[string]string) bool {
	for key := range b {
		if _, ok := a[key]; ok {
			return true
		}
	}

	return false
}

func predatesCgroupNamespaces(version string) bool {
	minor, ok := strings.CutPrefix(version, "/v1.")
	if !ok {
		return version != ""
	}

	number, err := strconv.Atoi(minor)

	return err != nil || number < 41
}

func (p *Proxy) checkContainerCreate(ctx context.Context, r *http.Request, call *Call) error {
	if version, _ := splitVersion(r.URL.Path); predatesCgroupNamespaces(version) {
		return forbid("creating a container needs version 1.41 or later of the Docker API")
	}

	body, err := readObject(r)
	if err != nil {
		return err
	}

	call.Target, _ = body["Image"].(string)
	call.Command = strings.TrimSpace(commandLine(body["Entrypoint"]) + " " + commandLine(body["Cmd"]))

	c := &creation{proxy: p, ctx: ctx, pins: map[string]string{}}

	err = checkFields("", body, map[string]fieldCheck{
		"HostConfig":       c.checkHostConfig,
		"NetworkingConfig": c.checkNetworking,
		"Volumes":          checkVolumePaths,
	}, freeContainerFields...)
	if isMissing(err) {
		return forbid("%s; it must exist before a container uses it", err)
	}

	if err != nil {
		return err
	}

	if err := dropValuelessEnv(body); err != nil {
		return err
	}

	host, _ := body["HostConfig"].(object)
	if host == nil {
		host = object{}
		body["HostConfig"] = host
	}

	if isZero(host["CgroupnsMode"]) {
		host["CgroupnsMode"] = "private"
	}

	image, _ := body["Image"].(string)

	found, err := p.engine.inspect(ctx, kindImage, image)
	if err != nil {
		return err
	}

	if err := c.authorize("container", body, found.labels); err != nil {
		return err
	}

	return replaceBody(r, body)
}

func (c *creation) checkHostConfig(value any) error {
	host, err := optionalObject("HostConfig", value)
	if err != nil {
		return err
	}

	checks := map[string]fieldCheck{
		"Binds":         c.checkBinds,
		"Mounts":        c.checkMounts,
		"VolumesFrom":   c.checkVolumesFrom,
		"NetworkMode":   c.checkNetworkMode,
		"PidMode":       c.sharedNamespace("PidMode"),
		"IpcMode":       c.sharedNamespace("IpcMode", "private", "shareable", "none"),
		"CgroupnsMode":  c.heldUnless("HostConfig.CgroupnsMode", "", "private"),
		"Runtime":       c.heldUnless("HostConfig.Runtime", "", "runc"),
		"SecurityOpt":   c.checkSecurityOpt,
		"LogConfig":     c.checkLogConfig,
		"CapAdd":        c.checkCapAdd,
		"MaskedPaths":   c.heldUnlessAbsent("HostConfig.MaskedPaths"),
		"ReadonlyPaths": c.heldUnlessAbsent("HostConfig.ReadonlyPaths"),
	}

	for _, field := range heldHostFields {
		if _, ok := checks[field]; !ok {
			checks[field] = c.heldUnlessZero("HostConfig." + field)
		}
	}

	if err := checkFields("HostConfig.", host, checks, freeHostFields...); err != nil {
		return err
	}

	for _, field := range []string{"NetworkMode", "PidMode", "IpcMode"} {
		mode, _ := host[field].(string)
		if pinned, ok := c.pins[mode]; ok {
			host[field] = pinned
		}
	}

	return nil
}

func looksLikeAnID(name string) bool {
	return name != "" && strings.Trim(name, "0123456789abcdef") == ""
}

func isFullID(name string) bool { return len(name) == 64 && looksLikeAnID(name) }

func (c *creation) heldUnlessZero(field string) fieldCheck {
	return func(value any) error {
		if !isEmpty(value) {
			c.hold("%s", field)
		}

		return nil
	}
}

func (c *creation) heldUnlessAbsent(field string) fieldCheck {
	return func(value any) error {
		if value != nil {
			c.hold("%s", field)
		}

		return nil
	}
}

func (c *creation) heldUnless(field string, harmless ...string) fieldCheck {
	return func(value any) error {
		if err := oneOf(field, harmless...)(value); err != nil {
			c.hold("%s", field)
		}

		return nil
	}
}

func (c *creation) checkCapAdd(value any) error {
	added, err := stringsIn("HostConfig.CapAdd", value)
	if err != nil {
		return err
	}

	if name, ok := hosthold.StrongCapability(added); ok {
		c.hold("the capability %s", name)
	}

	return nil
}

func (c *creation) checkSecurityOpt(value any) error {
	options, err := stringsIn("HostConfig.SecurityOpt", value)
	if err != nil {
		return err
	}

	if option, ok := hosthold.LooseSecurity(options); ok {
		c.hold("the security option %q", option)
	}

	return nil
}

func (c *creation) checkLogConfig(value any) error {
	config, err := optionalObject("HostConfig.LogConfig", value)
	if err != nil {
		return err
	}

	return checkFields("HostConfig.LogConfig.", config, map[string]fieldCheck{
		"Type":   c.heldUnless("the log driver", "", "json-file", "local", "none"),
		"Config": c.checkLogOptions,
	})
}

func (c *creation) checkLogOptions(value any) error {
	options, err := optionalObject("HostConfig.LogConfig.Config", value)
	if err != nil {
		return err
	}

	for name := range options {
		if !slices.Contains(freeLogOptions, name) {
			c.hold("the log option %q", name)
		}
	}

	return nil
}

func checkVolumePaths(value any) error {
	paths, err := optionalObject("Volumes", value)
	if err != nil {
		return err
	}

	for path := range paths {
		if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, ":,\"\r\n") {
			return forbid("the volume path %q is not allowed", path)
		}
	}

	return nil
}

func dropValuelessEnv(body object) error {
	variables, err := stringsIn("Env", body["Env"])
	if err != nil || variables == nil {
		return err
	}

	body["Env"] = slices.DeleteFunc(variables, func(variable string) bool { return !strings.Contains(variable, "=") })

	return nil
}

func splitsMount(value any) bool {
	switch v := value.(type) {
	case string:
		return strings.ContainsAny(v, ",\"\r\n")
	case object:
		for key, inner := range v {
			if splitsMount(key) || splitsMount(inner) {
				return true
			}
		}
	}

	return false
}

func (c *creation) checkVolumesFrom(value any) error {
	names, err := stringsIn("HostConfig.VolumesFrom", value)
	if err != nil {
		return err
	}

	pinned, _ := value.([]any)

	for i, reference := range names {
		name, mode, hasMode := strings.Cut(reference, ":")

		container, err := c.proxy.reach(c.ctx, models.ContainerManage, kindContainer, name)
		if err != nil {
			return err
		}

		pinned[i] = container.id
		if hasMode {
			pinned[i] = container.id + ":" + mode
		}

		held, err := c.proxy.engine.holdOnHost(c.ctx, container)
		if err != nil {
			return err
		}

		if held != "" {
			c.hold("taking the volumes of %q, which has %s,", name, held)
		}
	}

	return nil
}

func (c *creation) checkBinds(value any) error {
	binds, err := stringsIn("HostConfig.Binds", value)
	if err != nil {
		return err
	}

	for _, bind := range binds {
		source, _, found := strings.Cut(bind, ":")
		if !found || source == "" {
			return forbid("the bind %q is not allowed", bind)
		}

		if err := c.checkMountSource(source); err != nil {
			return err
		}
	}

	return nil
}

func (c *creation) checkMounts(value any) error {
	mounts, err := objects("HostConfig.Mounts", value)
	if err != nil {
		return err
	}

	for _, mount := range mounts {
		if splitsMount(mount) {
			return forbid("a mount with a comma, a quote or a line break is not allowed")
		}

		source, _ := mount["Source"].(string)

		switch mount["Type"] {
		case "tmpfs":
		case "bind":
			c.holdHostPath(source)
		case "volume":
			if source == "" {
				break
			}

			if err := c.checkMountSource(source); err != nil {
				return err
			}
		default:
			return forbid("the mount type %v is not allowed", mount["Type"])
		}

		err := checkFields("HostConfig.Mounts.", mount, map[string]fieldCheck{
			"VolumeOptions": c.checkVolumeOptions,
			"TmpfsOptions":  checkTmpfsOptions,
			"BindOptions":   checkBindOptions,
		}, "Type", "Source", "Target", "ReadOnly", "Consistency")
		if err != nil {
			return err
		}
	}

	return nil
}

func (c *creation) checkVolumeOptions(value any) error {
	options, err := optionalObject("VolumeOptions", value)
	if err != nil {
		return err
	}

	return checkFields("VolumeOptions.", options, map[string]fieldCheck{
		"DriverConfig": c.heldUnlessZero("a volume driver"),
	}, "NoCopy", "Labels", "Subpath")
}

func checkTmpfsOptions(value any) error {
	options, err := optionalObject("TmpfsOptions", value)
	if err != nil {
		return err
	}

	return checkFields("TmpfsOptions.", options, nil, "SizeBytes", "Mode")
}

func checkBindOptions(value any) error {
	options, err := optionalObject("BindOptions", value)
	if err != nil {
		return err
	}

	return checkFields("BindOptions.", options, nil, "Propagation", "NonRecursive", "CreateMountpoint", "ReadOnlyNonRecursive", "ReadOnlyForceRecursive")
}

func (c *creation) holdHostPath(source string) {
	c.hold("mounting the host path %q, where a named volume would not,", source)
}

func (c *creation) checkMountSource(source string) error {
	if isHostPath(source) {
		c.holdHostPath(source)

		return nil
	}

	volume, err := c.proxy.reach(c.ctx, models.ContainerManage, kindVolume, source)
	if err != nil {
		return err
	}

	if held := hosthold.Volume(source, volume.driver, volume.options); held != "" {
		c.hold("%s,", held)
	}

	return nil
}

func (c *creation) checkNetworkMode(value any) error {
	mode, ok := value.(string)
	if !ok && value != nil {
		return forbid("HostConfig.NetworkMode must be a string")
	}

	return c.checkNetworkName(mode)
}

func (c *creation) checkNetworkName(name string) error {
	switch name {
	case "", "default", "bridge", "none":
		return nil
	case "host":
		c.hold("the host network")

		return nil
	case "pasta", "slirp4netns", "private":
		return forbid("the network mode %q is not allowed", name)
	}

	if container, ok := strings.CutPrefix(name, "container:"); ok {
		return c.join(container)
	}

	if strings.Contains(name, ":") {
		return forbid("the network mode %q is not allowed", name)
	}

	network, err := c.proxy.reach(c.ctx, models.ContainerManage, kindNetwork, name)
	if err != nil {
		return err
	}

	if looksLikeAnID(name) {
		c.pins[name] = network.id
	}

	c.joinNetwork(name, network)

	return nil
}

func (c *creation) joinNetwork(name string, network resource) {
	if network.driver == "bridge" && network.name == "bridge" && network.options["com.docker.network.bridge.default_bridge"] == "true" {
		return
	}

	if network.driver != "bridge" {
		c.hold("the network %q, whose driver is %q,", name, network.driver)
	}

	for option := range network.options {
		c.checkNetworkOption(option)
	}
}

func (c *creation) checkNetworkOption(option string) {
	if !slices.Contains(freeNetworkOptions, option) {
		c.hold("the network option %q", option)
	}
}

func (c *creation) checkNetworkOptions(value any) error {
	options, err := optionalObject("Options", value)
	if err != nil {
		return err
	}

	for option := range options {
		c.checkNetworkOption(option)
	}

	return nil
}

func (c *creation) join(name string) error {
	container, err := c.proxy.reach(c.ctx, models.ContainerExec, kindContainer, name)
	if err != nil {
		return err
	}

	c.pins["container:"+name] = "container:" + container.id

	held, err := c.proxy.engine.holdOnHost(c.ctx, container)
	if err != nil {
		return err
	}

	if held != "" {
		c.hold("joining %q, which has %s,", name, held)
	}

	return nil
}

func (c *creation) sharedNamespace(field string, harmless ...string) fieldCheck {
	return func(value any) error {
		mode, _ := value.(string)
		if container, ok := strings.CutPrefix(mode, "container:"); ok {
			return c.join(container)
		}

		return c.heldUnless("HostConfig."+field, append(harmless, "")...)(value)
	}
}

func (c *creation) checkNetworking(value any) error {
	config, err := optionalObject("NetworkingConfig", value)
	if err != nil {
		return err
	}

	return checkFields("NetworkingConfig.", config, map[string]fieldCheck{
		"EndpointsConfig": c.checkEndpoints,
	})
}

func (c *creation) checkEndpoints(value any) error {
	endpoints, err := optionalObject("EndpointsConfig", value)
	if err != nil {
		return err
	}

	for _, name := range slices.Collect(maps.Keys(endpoints)) {
		if name == "" {
			return forbid("a network endpoint must name its network")
		}

		if err := c.checkNetworkName(name); err != nil {
			return err
		}

		if err := c.checkEndpoint(endpoints[name]); err != nil {
			return err
		}

		if pinned, ok := c.pins[name]; ok && pinned != name {
			endpoints[pinned] = endpoints[name]
			delete(endpoints, name)
		}
	}

	return nil
}

func (c *creation) checkEndpoint(value any) error {
	endpoint, err := optionalObject("the network endpoint", value)
	if err != nil {
		return err
	}

	return checkFields("the endpoint field ", endpoint, map[string]fieldCheck{"IPAMConfig": c.checkAddress},
		"Aliases", "MacAddress", "GwPriority")
}

func (c *creation) checkAddress(value any) error {
	if !isZero(value) {
		c.hold("an address of your choice")
	}

	return nil
}

func (p *Proxy) checkNetworkCreate(ctx context.Context, r *http.Request, call *Call) error {
	body, err := readObject(r)
	if err != nil {
		return err
	}

	call.Target, _ = body["Name"].(string)

	if isFullID(call.Target) {
		return forbid("a network cannot have a name that reads as an ID")
	}

	c := &creation{proxy: p, ctx: ctx, pins: map[string]string{}}

	err = checkFields("the network field ", body, map[string]fieldCheck{
		"Driver":  c.heldUnless("the network driver", "", "bridge"),
		"Scope":   oneOf("the network scope", "", "local"),
		"Options": c.checkNetworkOptions,
		"IPAM":    c.checkIPAM,
	}, "Name", "Labels", "EnableIPv4", "EnableIPv6", "Internal", "Attachable", "CheckDuplicate")
	if err != nil {
		return err
	}

	if err := c.authorize("network", body, nil); err != nil {
		return err
	}

	return replaceBody(r, body)
}

func (c *creation) checkIPAM(value any) error {
	ipam, err := optionalObject("IPAM", value)
	if err != nil {
		return err
	}

	return checkFields("IPAM.", ipam, map[string]fieldCheck{
		"Driver": oneOf("the IPAM driver", "", "default"),
		"Config": c.heldUnlessZero("a subnet of your choice"),
	})
}

func (p *Proxy) checkVolumeCreate(ctx context.Context, r *http.Request, call *Call) error {
	body, err := readObject(r)
	if err != nil {
		return err
	}

	call.Target, _ = body["Name"].(string)

	c := &creation{proxy: p, ctx: ctx, pins: map[string]string{}}

	err = checkFields("the volume field ", body, map[string]fieldCheck{
		"Driver":     c.heldUnless("the volume driver", "", "local"),
		"DriverOpts": c.heldUnlessZero("a volume with driver options"),
	}, "Name", "Labels")
	if err != nil {
		return err
	}

	if err := c.authorize("volume", body, nil); err != nil {
		return err
	}

	if name, _ := body["Name"].(string); name != "" {
		existing, err := p.engine.inspect(ctx, kindVolume, name)
		if err != nil && !isMissing(err) {
			return err
		}

		if err == nil && !p.policy.Allows(models.ContainerManage, existing.labels) {
			return forbid("the volume name %q is not available", name)
		}
	}

	return replaceBody(r, body)
}

func (p *Proxy) checkMembership(ctx context.Context, r *http.Request, network resource, leaves bool, call *Call) error {
	body, err := readObject(r)
	if err != nil {
		return err
	}

	call.Name, _ = body["Container"].(string)

	c := &creation{proxy: p, ctx: ctx}
	c.joinNetwork(network.name, network)

	if err := checkFields("the field ", body, map[string]fieldCheck{"EndpointConfig": c.checkEndpoint}, "Container", "Force"); err != nil {
		return err
	}

	container, err := p.reach(ctx, models.ContainerManage, kindContainer, call.Name)
	if err != nil {
		if container.id != "" {
			call.on(container)
		}

		return err
	}

	call.on(container)

	if !leaves && len(c.holds) > 0 && !p.policy.AllowsOnHost(models.ContainerManage, container.labels) {
		return forbid("%s gives the container a hold on the device and needs a container policy with host access", c.holds[0])
	}

	body["Container"] = container.id

	return replaceBody(r, body)
}

func commandLine(value any) string {
	if text, ok := value.(string); ok {
		return text
	}

	argv, _ := value.([]any)

	words := make([]string, 0, len(argv))
	for _, word := range argv {
		text, _ := word.(string)
		words = append(words, text)
	}

	return strings.Join(words, " ")
}

func checkExecCreate(r *http.Request) (string, error) {
	body, err := readObject(r)
	if err != nil {
		return "", err
	}

	command := commandLine(body["Cmd"])

	delete(body, "Container")

	err = checkFields("the exec field ", body, nil,
		"AttachStdin", "AttachStdout", "AttachStderr", "Cmd", "Env", "User", "WorkingDir", "Tty", "DetachKeys", "ConsoleSize", "Detach")
	if err != nil {
		return command, err
	}

	if err := dropValuelessEnv(body); err != nil {
		return command, err
	}

	return command, replaceBody(r, body)
}
