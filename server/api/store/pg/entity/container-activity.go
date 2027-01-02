package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/uptrace/bun"
)

// ContainerActivity is the container_activities row.
type ContainerActivity struct {
	bun.BaseModel `bun:"table:container_activities,alias:container_activity"`

	ID            string     `bun:"id,pk"`
	NamespaceID   string     `bun:"namespace_id"`
	StartedAt     time.Time  `bun:"started_at"`
	EndedAt       *time.Time `bun:"ended_at"`
	PrincipalKind string     `bun:"principal_kind"`
	PrincipalID   string     `bun:"principal_id"`
	IPAddress     string     `bun:"ip_address"`
	DeviceUID     string     `bun:"device_uid"`
	DeviceName    string     `bun:"device_name"`
	ContainerID   string     `bun:"container_id"`
	ContainerName string     `bun:"container_name"`
	Operation     string     `bun:"operation"`
	Action        string     `bun:"action"`
	Target        string     `bun:"target"`
	Outcome       string     `bun:"outcome"`
	Command       string     `bun:"command"`
	CommandCut    bool       `bun:"command_cut"`
	ExecID        string     `bun:"exec_id,nullzero"`
	Refusal       string     `bun:"refusal"`
}

// ContainerActivityFromModel projects an activity into its row form.
func ContainerActivityFromModel(model *models.ContainerActivity) *ContainerActivity {
	return &ContainerActivity{
		ID: model.ID, NamespaceID: model.TenantID, StartedAt: model.StartedAt, EndedAt: model.EndedAt,
		PrincipalKind: string(model.Principal.Kind), PrincipalID: model.Principal.ID,
		IPAddress: model.IPAddress, DeviceUID: model.DeviceUID, DeviceName: model.DeviceName,
		ContainerID: model.ContainerID, ContainerName: model.ContainerName, Operation: string(model.Operation), Action: model.Action,
		Command: model.Command, CommandCut: model.CommandCut, ExecID: model.ExecID, Refusal: model.Refusal,
		Target: model.Target, Outcome: string(model.Outcome),
	}
}

// ContainerActivityToModel rebuilds an activity from its row.
func ContainerActivityToModel(entity *ContainerActivity) *models.ContainerActivity {
	return &models.ContainerActivity{
		ID: entity.ID, TenantID: entity.NamespaceID, StartedAt: entity.StartedAt, EndedAt: entity.EndedAt,
		Principal: models.Principal{Kind: models.PrincipalKind(entity.PrincipalKind), ID: entity.PrincipalID},
		IPAddress: entity.IPAddress, DeviceUID: entity.DeviceUID, DeviceName: entity.DeviceName,
		ContainerID: entity.ContainerID, ContainerName: entity.ContainerName, Operation: models.ContainerOperation(entity.Operation), Action: entity.Action,
		Command: entity.Command, CommandCut: entity.CommandCut, ExecID: entity.ExecID, Refusal: entity.Refusal,
		Target: entity.Target, Outcome: models.ContainerActivityOutcome(entity.Outcome),
	}
}
