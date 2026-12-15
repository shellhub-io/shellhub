//go:build !docker

package main

// AgentVersion store the version to be embed inside the binary. This is
// injected using `-ldflags` build option.
//
//	go build -ldflags "-X main.AgentVersion=1.2.3"
//
// If set to `latest`, the auto-updating mechanism is disabled. This is intended
// to be used during development only.
var AgentVersion string

// AgentPlatform stores what platform the agent is running on. A packaging build injects it using the `-ldflags`
// build option, and it defaults to `native` when nothing is injected.
//
//	go build -ldflags "-X main.AgentPlatform=snap"
var AgentPlatform string

func init() {
	if AgentPlatform == "" {
		AgentPlatform = "native"
	}
}
