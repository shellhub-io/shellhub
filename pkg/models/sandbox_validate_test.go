package models

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSandboxSettingsValidate(t *testing.T) {
	valid := SandboxSettings{
		Writable: []string{"/srv/app"},
		Masked:   []string{"/etc/app/secrets", "/"},
		Network:  SandboxNetwork{Mode: SandboxNetworkLoopback, Ports: []int{8080, 65535}},
		Limits:   SandboxLimits{CPUPercent: 400, MemoryBytes: 16 << 30, Tasks: 4096},
	}

	require.NoError(t, valid.Validate())
	require.NoError(t, (SandboxSettings{Network: SandboxNetwork{Mode: SandboxNetworkNone, Ports: []int{}}}).Validate())

	manyPaths := make([]string, SandboxMaxPaths+1)
	for i := range manyPaths {
		manyPaths[i] = "/p" + strings.Repeat("a", i)
	}

	cases := []struct {
		description string
		change      func(s *SandboxSettings)
		field       string
	}{
		{"more writable paths than the agent takes", func(s *SandboxSettings) { s.Writable = manyPaths }, "writable"},
		{"more masked paths than the agent takes", func(s *SandboxSettings) { s.Masked = manyPaths }, "masked"},
		{"a path over the byte length, which a rune count would let through", func(s *SandboxSettings) {
			s.Writable = []string{"/" + strings.Repeat("é", 255)}
		}, "writable"},
		{"a path with a NUL byte", func(s *SandboxSettings) { s.Masked = []string{"/etc/\x00shadow"} }, "masked"},
		{"a relative path", func(s *SandboxSettings) { s.Writable = []string{"srv/app"} }, "writable"},
		{"a path not in its shortest form", func(s *SandboxSettings) { s.Masked = []string{"/etc/../etc/shadow"} }, "masked"},
		{"the root as writable", func(s *SandboxSettings) { s.Writable = []string{"/"} }, "writable"},
		{"a loopback network with no port", func(s *SandboxSettings) { s.Network = SandboxNetwork{Mode: SandboxNetworkLoopback, Ports: []int{}} }, "ports"},
		{"a port that is not one", func(s *SandboxSettings) { s.Network.Ports = []int{0} }, "ports"},
		{"a port listed twice", func(s *SandboxSettings) { s.Network.Ports = []int{8080, 8080} }, "ports"},
		{"ports with the host network", func(s *SandboxSettings) { s.Network = SandboxNetwork{Mode: SandboxNetworkHost, Ports: []int{80}} }, "ports"},
		{"a network mode the agent does not know", func(s *SandboxSettings) { s.Network = SandboxNetwork{Mode: "bridge"} }, "mode"},
		{"a CPU share above four CPUs", func(s *SandboxSettings) { s.Limits.CPUPercent = 401 }, "cpu_percent"},
		{"a negative memory limit", func(s *SandboxSettings) { s.Limits.MemoryBytes = -1 }, "memory_bytes"},
		{"more tasks than the agent takes", func(s *SandboxSettings) { s.Limits.Tasks = 4097 }, "tasks"},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			settings := valid
			settings.Network.Ports = append([]int{}, valid.Network.Ports...)
			tc.change(&settings)

			err := settings.Validate()

			var serr *SandboxSettingsError
			require.ErrorAs(t, err, &serr)
			assert.Equal(t, tc.field, serr.Field)
		})
	}
}
