package hosthold

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type machine struct {
	all        []Container
	containers map[string]Container
	inspected  int
}

func (m *machine) Container(_ context.Context, name string) (Container, bool, error) {
	m.inspected++
	found, ok := m.containers[name]

	return found, ok, nil
}

func (m *machine) Containers(context.Context) ([]Container, error) { return m.all, nil }

func (m *machine) VolumeOptions(context.Context, string) (map[string]string, error) { return nil, nil }

func joining(name string) Container {
	return Container{Host: HostConfig{NetworkMode: "container:" + name}}
}

func TestOfFollowsTheContainersANamespaceIsSharedWith(t *testing.T) {
	chain := map[string]Container{"last": {}}
	for i := range 20 {
		chain[strconv.Itoa(i)] = joining(strconv.Itoa(i + 1))
	}

	for name, tc := range map[string]struct {
		containers map[string]Container
		joins      string
		held       string
		inspected  int
	}{
		"a harmless one":              {map[string]Container{"a": {}}, "a", "", 1},
		"a privileged one":            {map[string]Container{"a": {Host: HostConfig{Privileged: true}}}, "a", "a namespace shared with a container that reaches the host", 1},
		"a privileged one further on": {map[string]Container{"a": joining("b"), "b": {Host: HostConfig{Privileged: true}}}, "a", "a namespace shared with a container that reaches the host", 2},
		"each other":                  {map[string]Container{"a": joining("b"), "b": joining("a")}, "a", "", 2},
		"itself":                      {map[string]Container{"a": joining("a")}, "a", "", 1},
		"one that is gone":            {nil, "a", "a namespace of a container that is gone", 1},
		"an endless line":             {chain, "0", "namespaces shared with too many containers to check", maxFollowed},
	} {
		t.Run(name, func(t *testing.T) {
			engine := &machine{containers: tc.containers}

			held, err := Of(t.Context(), engine, joining(tc.joins))
			require.NoError(t, err)
			assert.Equal(t, tc.held, held)
			assert.Equal(t, tc.inspected, engine.inspected)
		})
	}
}

func TestOfHoldsAContainerByTheVolumesItMounts(t *testing.T) {
	for name, tc := range map[string]struct {
		mount Mount
		held  string
	}{
		"a plain volume":         {Mount{Type: "volume", Name: "data", Driver: "local"}, ""},
		"a volume from a plugin": {Mount{Type: "volume", Name: "data", Driver: "other"}, `a mount of the volume "data", whose driver is "other"`},
		"a host path":            {Mount{Type: "bind", Source: "/etc"}, `the host path "/etc" mounted`},
		"memory":                 {Mount{Type: "tmpfs"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			held, err := Of(t.Context(), new(machine), Container{Mounts: []Mount{tc.mount}})
			require.NoError(t, err)
			assert.Equal(t, tc.held, held)
		})
	}
}

func TestOfCountsTheHoldOfAContainerThatSharesItsProcesses(t *testing.T) {
	const shared = "its processes shared with a container that reaches the host"

	sharing := func(id, pid string, mounts ...Mount) Container {
		return Container{ID: id, Name: "/" + id + "-name", Host: HostConfig{PidMode: pid}, Mounts: mounts}
	}
	root := Mount{Type: "bind", Source: "/"}

	for name, tc := range map[string]struct {
		others []Container
		held   string
	}{
		"alone":                           {nil, ""},
		"a harmless one joins it":         {[]Container{sharing("p", "container:web")}, ""},
		"one with a host path joins it":   {[]Container{sharing("p", "container:web", root)}, shared},
		"one joins it by name":            {[]Container{sharing("p", "container:web-name", root)}, shared},
		"one joins it through another":    {[]Container{sharing("q", "container:p", root), sharing("p", "container:web")}, shared},
		"one with a host path stays away": {[]Container{sharing("p", "container:other", root), sharing("other", "")}, ""},
		"one shares only its network":     {[]Container{{ID: "p", Host: HostConfig{NetworkMode: "container:web"}, Mounts: []Mount{root}}}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			web := sharing("web", "")

			held, err := Of(t.Context(), &machine{all: append(tc.others, web)}, web)
			require.NoError(t, err)
			assert.Equal(t, tc.held, held)
		})
	}

	t.Run("one with a host path joins the one it joins", func(t *testing.T) {
		web, base := sharing("web", "container:base"), sharing("base", "")

		held, err := Of(t.Context(), &machine{
			containers: map[string]Container{"base": base},
			all:        []Container{web, base, sharing("p", "container:base", root)},
		}, web)
		require.NoError(t, err)
		assert.Equal(t, shared, held)
	})
}
