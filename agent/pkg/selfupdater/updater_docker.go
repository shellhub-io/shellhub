//go:build docker

package selfupdater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Masterminds/semver/v3"
	containertypes "github.com/docker/docker/api/types/container"
	dockerimage "github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/shellhub-io/shellhub/agent/pkg/agentd"
	"github.com/shellhub-io/shellhub/pkg/dockerutils"
)

func uninterrupted() context.Context {
	return context.Background() //nolint:forbidigo // an update cancelled halfway leaves the device without an agent
}

type dockerContainer struct {
	info *containertypes.InspectResponse
}

func (c *dockerContainer) splitImageVersion() (image, version string) {
	reference, _, _ := strings.Cut(c.info.Config.Image, "@")

	colon := strings.LastIndex(reference, ":")
	if colon <= strings.LastIndex(reference, "/") {
		return reference, ""
	}

	return reference[:colon], reference[colon+1:]
}

type dockerUpdater struct {
	api         client.APIClient
	containerID func() (string, error)
}

func (d *dockerUpdater) CurrentVersion() (*semver.Version, error) {
	container, err := d.currentContainer()
	if err != nil {
		return nil, err
	}

	_, version := container.splitImageVersion()

	return semver.NewVersion(version)
}

func (d *dockerUpdater) ApplyUpdate(v *semver.Version) error {
	container, err := d.currentContainer()
	if err != nil {
		return err
	}

	image, _ := container.splitImageVersion()
	err = d.updateContainer(container, fmt.Sprintf("%s:%s", image, v.Original()), "", true)

	return err
}

func (d *dockerUpdater) CompleteUpdate() error {
	container, err := d.currentContainer()
	if err != nil {
		return err
	}

	parent, err := d.parentContainer()
	if err != nil {
		return err
	}

	if parent == nil {
		return nil
	}

	if err := d.stopContainer(parent); err != nil {
		return err
	}

	if err := d.removeContainer(parent); err != nil {
		return err
	}

	_, pv := parent.splitImageVersion()
	v, _ := semver.NewVersion(pv)
	v0_4_0, _ := semver.NewVersion("v0.4.0")

	if v.LessThan(v0_4_0) {
		parent.info.HostConfig.Mounts = []mount.Mount{
			{
				Type:   mount.TypeBind,
				Source: "/dev",
				Target: "/dev",
			},
		}
	}

	v0_5_0, _ := semver.NewVersion("v0.5.0")
	if v.LessThan(v0_5_0) {
		parent.info.HostConfig.Mounts = []mount.Mount{
			{
				Type:   mount.TypeBind,
				Source: "/var/run",
				Target: "/var/run",
			},
			{
				Type:   mount.TypeBind,
				Source: "/var/log",
				Target: "/var/log",
			},
		}
	}

	v0_7_3, _ := semver.NewVersion("v0.7.3")
	if v.LessThan(v0_7_3) {
		parent.info.HostConfig.Mounts = []mount.Mount{
			{
				Type:   mount.TypeBind,
				Source: "/etc/resolv.conf",
				Target: "/etc/resolv.conf",
			},
		}
	}

	parent.info.Config.Env = allowInsecureServerForExistingHTTP(parent.info.Config.Env)

	err = d.updateContainer(parent, container.info.Config.Image, parent.info.Name, false)
	if err != nil {
		return err
	}

	if err := d.removeContainer(container); err != nil {
		return err
	}

	return nil
}

func (d *dockerUpdater) getContainer(id string) (*dockerContainer, error) {
	ctx := context.Background() //nolint:forbidigo // Updater takes no context

	info, err := d.api.ContainerInspect(ctx, id)
	if err != nil {
		return nil, err
	}

	return &dockerContainer{info: &info}, nil
}

func (d *dockerUpdater) currentContainer() (*dockerContainer, error) {
	id, err := d.containerID()
	if err != nil {
		return nil, err
	}

	return d.getContainer(id)
}

func (d *dockerUpdater) parentContainer() (*dockerContainer, error) {
	id := os.Getenv("PARENT_CONTAINER")
	if id == "" {
		return nil, nil
	}

	return d.getContainer(id)
}

func (d *dockerUpdater) stopContainer(container *dockerContainer) error {
	ctx := uninterrupted()

	timeout := 60 // seconds
	if err := d.api.ContainerStop(ctx, container.info.ID, containertypes.StopOptions{Timeout: &timeout}); err != nil {
		return err
	}

	return nil
}

func (d *dockerUpdater) removeContainer(container *dockerContainer) error {
	ctx := uninterrupted()

	opts := containertypes.RemoveOptions{Force: true, RemoveVolumes: true}

	return d.api.ContainerRemove(ctx, container.info.ID, opts)
}

func (d *dockerUpdater) updateContainer(container *dockerContainer, image, name string, parent bool) error {
	ctx := uninterrupted()

	config := container.info.Config
	config.Image = image

	if parent {
		config.Env = replaceOrAppendEnvValues(config.Env, []string{"PARENT_CONTAINER=" + container.info.ID})
	}

	netConfig := &network.NetworkingConfig{EndpointsConfig: container.info.NetworkSettings.Networks}

	rd, err := d.api.ImagePull(ctx, image, dockerimage.PullOptions{})
	if err != nil {
		return err
	}
	defer rd.Close() //nolint:errcheck // the body was only read, and io.Copy reports a failed read

	_, err = io.Copy(io.Discard, rd)
	if err != nil {
		return err
	}

	clone, err := d.api.ContainerCreate(ctx, config, container.info.HostConfig, netConfig, nil, name)
	if err != nil {
		return err
	}

	return d.api.ContainerStart(ctx, clone.ID, containertypes.StartOptions{})
}

// NewUpdater returns the [Updater] matching how the agent was installed: outside a container
// the binary is replaced in place, inside one the container itself is. ctx bounds only the
// negotiation of the Docker API version, whose failure keeps the client on its default version and
// is not reported. It returns the Docker client's error when the environment configures it wrongly.
func NewUpdater(ctx context.Context, version string) (Updater, error) {
	if _, err := os.Stat("/.dockerenv"); os.IsNotExist(err) {
		return &nativeUpdater{version}, nil
	}

	api, err := client.NewClientWithOpts(client.FromEnv)
	if err != nil {
		return nil, err
	}

	api.NegotiateAPIVersion(ctx)

	return &dockerUpdater{api: api, containerID: dockerutils.CurrentContainerID}, nil
}

func allowInsecureServerForExistingHTTP(env []string) []string {
	values := make(map[string]string, len(env))
	for _, e := range env {
		key, value, _ := strings.Cut(e, "=")
		values[key] = value
	}

	if allow := values[agentd.AllowInsecureServerEnv]; strings.EqualFold(allow, "true") || strings.EqualFold(allow, "false") {
		return env
	}

	address, ok := values["SHELLHUB_SERVER_ADDRESS"]
	if !ok {
		address = values["SERVER_ADDRESS"]
	}

	if !errors.Is(agentd.ValidateServerAddress(address, false), agentd.ErrPlaintextServerAddress) {
		return env
	}

	return replaceOrAppendEnvValues(env, []string{agentd.AllowInsecureServerEnv + "=true"})
}

func replaceOrAppendEnvValues(defaults, overrides []string) []string {
	cache := make(map[string]int, len(defaults))
	for i, e := range defaults {
		before, _, _ := strings.Cut(e, "=")
		cache[before] = i
	}

	for _, value := range overrides {
		before, _, ok := strings.Cut(value, "=")
		if !ok {
			if i, exists := cache[value]; exists {
				defaults[i] = "" // Used to indicate it should be removed
			}

			continue
		}

		if i, exists := cache[before]; exists {
			defaults[i] = value
		} else {
			defaults = append(defaults, value)
		}
	}

	for i := 0; i < len(defaults); i++ {
		if defaults[i] == "" {
			defaults = append(defaults[:i], defaults[i+1:]...)
			i--
		}
	}

	return defaults
}
