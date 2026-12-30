// Package containers tells the server which containers the device has, and again each time that changes.
package containers

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/hosthold"
	log "github.com/sirupsen/logrus"
)

const (
	maxContainers = 1000
	maxLabels     = 256
	maxLabel      = 255
	maxName       = 255
	maxText       = 512
	maxState      = 32
	maxVersion    = 64
	maxAPIVersion = 16
	maxOS         = 256
	maxKernel     = 128
	maxArch       = 32
	maxDriver     = 64
	maxReport     = 900 << 10
	maxAnswer     = 32 << 20
)

var errGone = errors.New("the engine has no such thing")

type engine struct{ http *http.Client }

type snapshot struct {
	*engine
	all []hosthold.Container
	err error
}

var _ hosthold.Engine = snapshot{}

func (s snapshot) Containers(context.Context) ([]hosthold.Container, error) { return s.all, s.err }

func newEngine(dial func(context.Context) (net.Conn, error)) *engine {
	return &engine{&http.Client{Transport: &http.Transport{
		DialContext:     func(ctx context.Context, _, _ string) (net.Conn, error) { return dial(ctx) },
		IdleConnTimeout: 10 * time.Second,
	}}}
}

func (e *engine) open(ctx context.Context, path string, query url.Values) (io.ReadCloser, error) {
	target := url.URL{Scheme: "http", Host: "docker", Path: path, RawQuery: query.Encode()}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), http.NoBody)
	if err != nil {
		return nil, err
	}

	resp, err := e.http.Do(req)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode == http.StatusOK {
		return resp.Body, nil
	}

	_ = resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, errGone
	}

	return nil, fmt.Errorf("the engine answered %d to %s", resp.StatusCode, path)
}

func (e *engine) get(ctx context.Context, path string, query url.Values, answer any) error {
	body, err := e.open(ctx, path, query)
	if err != nil {
		return err
	}
	defer body.Close() //nolint:errcheck // the answer was read

	return json.NewDecoder(io.LimitReader(body, maxAnswer)).Decode(answer)
}

type inspected struct {
	ID    string `json:"Id"`
	Name  string
	State struct {
		Status     string
		ExitCode   int
		StartedAt  time.Time
		FinishedAt time.Time
	}
	Config struct {
		Image  string
		Labels map[string]string
	}
	HostConfig hosthold.HostConfig
	Mounts     []hosthold.Mount
}

func (e *engine) inspect(ctx context.Context, name string) (*inspected, error) {
	found := new(inspected)

	return found, e.get(ctx, "/containers/"+name+"/json", nil, found)
}

func (i *inspected) holds() hosthold.Container {
	return hosthold.Container{ID: i.ID, Name: i.Name, Host: i.HostConfig, Mounts: i.Mounts}
}

func (e *engine) Container(ctx context.Context, name string) (hosthold.Container, bool, error) {
	found, err := e.inspect(ctx, name)
	if errors.Is(err, errGone) {
		return hosthold.Container{}, false, nil
	}

	return found.holds(), err == nil, err
}

func (e *engine) VolumeOptions(ctx context.Context, name string) (map[string]string, error) {
	var volume struct{ Options map[string]string }

	err := e.get(ctx, "/volumes/"+name, nil, &volume)

	return volume.Options, err
}

func (e *engine) itself(ctx context.Context) (*requests.ReportedEngine, error) {
	var version struct {
		Version, APIVersion string
		Components          []struct{ Name string }
	}

	if err := e.get(ctx, "/version", nil, &version); err != nil {
		return nil, err
	}

	var info struct {
		OperatingSystem, KernelVersion, Architecture, Driver string

		NCPU, Images int
		MemTotal     int64
	}

	if err := e.get(ctx, "/info", nil, &info); err != nil {
		return nil, err
	}

	name := "Docker"

	for _, component := range version.Components {
		if strings.Contains(component.Name, "Podman") {
			name = "Podman"
		}
	}

	return &requests.ReportedEngine{
		Name: name, Version: cut(version.Version, maxVersion), APIVersion: cut(version.APIVersion, maxAPIVersion),
		OS: cut(info.OperatingSystem, maxOS), Kernel: cut(info.KernelVersion, maxKernel), Arch: cut(info.Architecture, maxArch),
		StorageDriver: cut(info.Driver, maxDriver), CPUs: max(info.NCPU, 0), Memory: max(info.MemTotal, 0), Images: max(info.Images, 0),
	}, nil
}

func (e *engine) report(ctx context.Context) (*requests.ContainerReport, error) {
	engine, err := e.itself(ctx)
	if err != nil {
		return nil, err
	}

	var listed []listedContainer

	if err := e.get(ctx, "/containers/json", url.Values{"all": {"1"}}, &listed); err != nil {
		return nil, err
	}

	report := &requests.ContainerReport{Engine: *engine, Containers: make([]requests.ReportedContainer, 0, len(listed))}
	size := 0

	read, all, err := e.readAll(ctx, listed)
	if err != nil {
		return nil, err
	}

	for i, one := range listed {
		if errors.Is(read[i].err, errGone) {
			continue
		}

		container := all.describe(ctx, one, read[i])
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		if len(container.Labels) > maxLabels {
			log.WithField("container", container.Name).Warnf("not reporting a container with more than %d labels", maxLabels)

			continue
		}

		raw, err := json.Marshal(container)
		if err != nil {
			return nil, err
		}

		if size += len(raw) + 1; size > maxReport || len(report.Containers) == maxContainers {
			log.WithField("containers", len(listed)).Warn("the device has more containers than one report holds; the console lists only part of them")

			break
		}

		report.Containers = append(report.Containers, *container)
	}

	slices.SortFunc(report.Containers, func(a, b requests.ReportedContainer) int { return cmp.Compare(a.ID, b.ID) })

	return report, nil
}

type listedContainer struct {
	ID     string `json:"Id"`
	Names  []string
	Image  string
	State  string
	Labels map[string]string
}

const holdUnknown = "settings the engine did not tell"

type attempt struct {
	found *inspected
	err   error
}

func (e *engine) readAll(ctx context.Context, listed []listedContainer) ([]attempt, snapshot, error) {
	read := make([]attempt, len(listed))
	whole := snapshot{engine: e}

	for i, one := range listed {
		found, err := e.inspect(ctx, one.ID)
		if ctx.Err() != nil {
			return nil, whole, ctx.Err()
		}

		read[i] = attempt{found, err}

		switch {
		case err == nil:
			whole.all = append(whole.all, found.holds())
		case !errors.Is(err, errGone) && !hosthold.Idle(one.State):
			whole.err = err
		}
	}

	return read, whole, nil
}

func (s snapshot) describe(ctx context.Context, listed listedContainer, read attempt) *requests.ReportedContainer {
	if read.err != nil {
		log.WithError(read.err).WithField("container", listed.ID).Debug("reporting a container the engine does not describe")

		return &requests.ReportedContainer{
			ID: listed.ID, Name: cut(strings.TrimPrefix(strings.Join(listed.Names[:min(1, len(listed.Names))], ""), "/"), maxName),
			Image: cut(listed.Image, maxText), State: stateOf(listed.State), Labels: namable(listed.Labels), HostHold: holdUnknown,
		}
	}

	found := read.found

	held, err := hosthold.Of(ctx, s, found.holds())
	if err != nil {
		held = holdUnknown
	}

	return &requests.ReportedContainer{
		ID: found.ID, Name: cut(strings.TrimPrefix(found.Name, "/"), maxName), Image: cut(found.Config.Image, maxText),
		State: stateOf(found.State.Status), Labels: namable(found.Config.Labels), HostHold: cut(held, maxText), ExitCode: found.State.ExitCode,
		StartedAt: moment(found.State.StartedAt), FinishedAt: moment(found.State.FinishedAt),
	}
}

func stateOf(told string) string { return cmp.Or(cut(told, maxState), "unknown") }

func namable(all map[string]string) map[string]string {
	labels := make(map[string]string, len(all))

	for key, value := range all {
		if key != "" && utf8.RuneCountInString(key) <= maxLabel && utf8.RuneCountInString(value) <= maxLabel {
			labels[key] = value
		}
	}

	return labels
}

func cut(text string, limit int) string {
	return strings.ToValidUTF8(text[:min(len(text), limit)], "")
}

func moment(at time.Time) *time.Time {
	if at.Year() <= 1 {
		return nil
	}

	return &at
}

func (e *engine) changes(ctx context.Context) (io.ReadCloser, error) {
	return e.open(ctx, "/events", url.Values{"filters": {
		`{"type":["container"],"event":["create","start","die","destroy","rename","pause","unpause","update"]}`,
	}})
}
