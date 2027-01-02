package requests

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/query"
)

// ReportedContainer is one container in a [ContainerReport].
type ReportedContainer struct {
	ID         string            `json:"id" validate:"required,max=64,hexadecimal"`
	Name       string            `json:"name" validate:"max=255"`
	Image      string            `json:"image" validate:"max=512"`
	State      string            `json:"state" validate:"required,max=32"`
	Labels     map[string]string `json:"labels" validate:"max=256,dive,keys,max=255,endkeys,max=255"`
	HostHold   string            `json:"host_hold" validate:"max=512"`
	ExitCode   int               `json:"exit_code" validate:"min=-2147483648,max=2147483647"`
	StartedAt  *time.Time        `json:"started_at"`
	FinishedAt *time.Time        `json:"finished_at"`
}

// ReportedEngine is the engine a [ContainerReport] comes from.
type ReportedEngine struct {
	Name          string `json:"name" validate:"required,max=64"`
	Version       string `json:"version" validate:"max=64"`
	APIVersion    string `json:"api_version" validate:"max=16"`
	OS            string `json:"os" validate:"max=256"`
	Kernel        string `json:"kernel" validate:"max=128"`
	Arch          string `json:"arch" validate:"max=32"`
	StorageDriver string `json:"storage_driver" validate:"max=64"`
	CPUs          int    `json:"cpus" validate:"min=0,max=65536"`
	Memory        int64  `json:"memory" validate:"min=0,max=1125899906842624"`
	Images        int    `json:"images" validate:"min=0,max=2147483647"`
}

// ContainerReport is a device's engine and every container it has. It replaces the one before.
type ContainerReport struct {
	Engine     ReportedEngine      `json:"engine" validate:"required"`
	Containers []ReportedContainer `json:"containers" validate:"required,max=1000,dive"`
}

// ContainerList pages through the containers of a namespace. Search matches a part of the name, the
// image or the Compose project.
type ContainerList struct {
	query.Paginator
	DeviceUID string `json:"-" query:"device_uid" validate:"max=64"`
	State     string `json:"-" query:"state" validate:"omitempty,oneof=running stopped"`
	Search    string `json:"-" query:"search" validate:"max=255"`
}
