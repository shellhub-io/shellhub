package models

import "time"

// Container is a container of a device as its agent last reported it. The report describes, and never
// authorizes: what a principal does to a container is checked against the engine itself.
type Container struct {
	ID        string `json:"id"`
	TenantID  string `json:"-"`
	DeviceUID string `json:"device_uid"`
	Name      string `json:"name"`
	Image     string `json:"image"`
	// State is the engine's word for it, such as running or exited.
	State string `json:"state"`
	// Project and Service are the Compose project and service it belongs to, empty when it belongs to
	// none.
	Project string `json:"project"`
	Service string `json:"service"`
	// Labels are its Docker labels. The agent leaves out the ones no container policy could name, over
	// 255 characters.
	Labels map[string]string `json:"labels"`
	// HostHold is what makes running a command in it amount to root on the device, empty when nothing
	// does.
	HostHold string `json:"host_hold"`
	// ExitCode is what it ended with, meaningful only once it has.
	ExitCode   int        `json:"exit_code"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// ContainerEngine is what a device's container engine says of itself and of the machine under it.
type ContainerEngine struct {
	DeviceUID string `json:"-"`
	// Name is the engine, Docker or Podman.
	Name       string `json:"name"`
	Version    string `json:"version"`
	APIVersion string `json:"api_version"`
	// OS is the operating system by its full name, as the engine sees it.
	OS            string `json:"os"`
	Kernel        string `json:"kernel"`
	Arch          string `json:"arch"`
	StorageDriver string `json:"storage_driver"`
	CPUs          int    `json:"cpus"`
	// Memory is the machine's memory in bytes.
	Memory int64 `json:"memory"`
	Images int   `json:"images"`
}

// ContainerHost is a device whose agent reaches a Docker Engine, as one principal may use it.
type ContainerHost struct {
	DeviceUID  string    `json:"device_uid"`
	DeviceName string    `json:"device_name"`
	Online     bool      `json:"online"`
	LastSeen   time.Time `json:"last_seen"`
	// Tags are the names of the device's tags, which container policies select hosts by.
	Tags []string `json:"tags"`
	// CanConnect is whether a container policy lets the principal use any container of it.
	CanConnect bool `json:"can_connect"`
	// Running and Total count all its containers.
	Running int `json:"running"`
	Total   int `json:"total"`
	// Engine is nil until the agent reports it.
	Engine *ContainerEngine `json:"engine"`
	// Policies are the container policies that apply to the principal on it.
	Policies []ContainerPolicy `json:"-"`
}

// ContainerCount is how many containers a device has.
type ContainerCount struct {
	DeviceUID string
	Running   int
	Total     int
}
