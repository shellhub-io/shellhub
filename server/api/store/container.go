package store

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// ContainerStore keeps the containers each device last reported. Every method returns
// [ErrInvalidScope] for a scope that is not bounded, ctx's error when it is cancelled or its deadline passes,
// and [ErrInternal] for any other failure it does not name.
type ContainerStore interface {
	// ContainerReplace makes engine and containers all that the scope's device has, and marks the device as
	// one with Docker. It returns [ErrNoDocuments] when the scope holds no such device and
	// [ErrDeviceNotAccepted] when it is not accepted, and changes nothing then.
	ContainerReplace(ctx context.Context, sc scope.Scope, deviceUID string, engine models.ContainerEngine, containers []models.Container) error
	// ContainerList returns the page of the containers on devices that req asks for, by project, name and
	// device, and how many match in all.
	ContainerList(ctx context.Context, sc scope.Scope, devices []string, req *requests.ContainerList) ([]models.Container, int64, error)
	// ContainerCount counts the containers of each of devices that has any.
	ContainerCount(ctx context.Context, sc scope.Scope, devices []string) ([]models.ContainerCount, error)
	// ContainerEngineList returns the engines of the scope's devices that reported one.
	ContainerEngineList(ctx context.Context, sc scope.Scope) ([]models.ContainerEngine, error)
}
