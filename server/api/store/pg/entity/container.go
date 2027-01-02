package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/uptrace/bun"
)

// Container is a row of containers.
type Container struct {
	bun.BaseModel `bun:"table:containers,alias:container"`

	DeviceID    string            `bun:"device_id,pk"`
	ID          string            `bun:"id,pk"`
	NamespaceID string            `bun:"namespace_id"`
	Name        string            `bun:"name"`
	Image       string            `bun:"image"`
	State       string            `bun:"state"`
	Project     string            `bun:"project"`
	Service     string            `bun:"service"`
	Labels      map[string]string `bun:"labels,type:jsonb"`
	HostHold    string            `bun:"host_hold"`
	ExitCode    int               `bun:"exit_code"`
	StartedAt   *time.Time        `bun:"started_at"`
	FinishedAt  *time.Time        `bun:"finished_at"`
}

// ContainerFromModel projects a container into its row form.
func ContainerFromModel(model *models.Container) *Container {
	return &Container{
		DeviceID: model.DeviceUID, ID: model.ID, NamespaceID: model.TenantID,
		Name: model.Name, Image: model.Image, State: model.State, Project: model.Project, Service: model.Service,
		Labels: model.Labels, HostHold: model.HostHold, ExitCode: model.ExitCode,
		StartedAt: model.StartedAt, FinishedAt: model.FinishedAt,
	}
}

// ContainerToModel rebuilds a container from its row.
func ContainerToModel(entity *Container) *models.Container {
	return &models.Container{
		DeviceUID: entity.DeviceID, ID: entity.ID, TenantID: entity.NamespaceID,
		Name: entity.Name, Image: entity.Image, State: entity.State, Project: entity.Project, Service: entity.Service,
		Labels: entity.Labels, HostHold: entity.HostHold, ExitCode: entity.ExitCode,
		StartedAt: entity.StartedAt, FinishedAt: entity.FinishedAt,
	}
}

// ContainerEngine is a row of container_engines.
type ContainerEngine struct {
	bun.BaseModel `bun:"table:container_engines,alias:container_engine"`

	DeviceID      string `bun:"device_id,pk"`
	NamespaceID   string `bun:"namespace_id"`
	Name          string `bun:"name"`
	Version       string `bun:"version"`
	APIVersion    string `bun:"api_version"`
	OS            string `bun:"os"`
	Kernel        string `bun:"kernel"`
	Arch          string `bun:"arch"`
	StorageDriver string `bun:"storage_driver"`
	CPUs          int    `bun:"cpus"`
	Memory        int64  `bun:"memory"`
	Images        int    `bun:"images"`
}

// ContainerEngineFromModel projects an engine into its row form.
func ContainerEngineFromModel(model *models.ContainerEngine) *ContainerEngine {
	return &ContainerEngine{
		DeviceID: model.DeviceUID, Name: model.Name, Version: model.Version, APIVersion: model.APIVersion,
		OS: model.OS, Kernel: model.Kernel, Arch: model.Arch, StorageDriver: model.StorageDriver,
		CPUs: model.CPUs, Memory: model.Memory, Images: model.Images,
	}
}

// ContainerEngineToModel rebuilds an engine from its row.
func ContainerEngineToModel(entity *ContainerEngine) *models.ContainerEngine {
	return &models.ContainerEngine{
		DeviceUID: entity.DeviceID, Name: entity.Name, Version: entity.Version, APIVersion: entity.APIVersion,
		OS: entity.OS, Kernel: entity.Kernel, Arch: entity.Arch, StorageDriver: entity.StorageDriver,
		CPUs: entity.CPUs, Memory: entity.Memory, Images: entity.Images,
	}
}
