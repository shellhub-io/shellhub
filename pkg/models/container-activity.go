package models

import "time"

// ContainerActivity is one thing a principal did to a device's containers, or tried to. The device and
// the container are copied into it, so it outlives both.
type ContainerActivity struct {
	ID       string `json:"id"`
	TenantID string `json:"-"`

	StartedAt time.Time `json:"started_at"`
	// EndedAt is nil while the activity runs, for an exec that was created and never started, and
	// for one nobody saw end: it was started detached, its client left first, or the server
	// stopped.
	EndedAt *time.Time `json:"ended_at"`

	Principal  Principal `json:"principal"`
	IPAddress  string    `json:"ip_address"`
	DeviceUID  string    `json:"device_uid"`
	DeviceName string    `json:"device_name"`

	// ContainerID and ContainerName are empty for an activity on no single container, such as an
	// image pull, and for a refused call that names none.
	ContainerID   string `json:"container_id"`
	ContainerName string `json:"container_name"`
	// Operation is the permission the activity needed, empty for a call that no permission allows.
	Operation ContainerOperation `json:"operation"`
	// Action says what was done, such as "container exec" or "image pull".
	Action string `json:"action"`
	// Target is what else the activity names: the image of a pull or of a created container, the
	// network, the volume, or a container's new name.
	Target string `json:"target"`
	// Command is the command line of an exec or of a created container, up to 4 KiB of it. CommandCut reports whether it was
	// longer.
	Command    string `json:"command"`
	CommandCut bool   `json:"command_cut"`
	// ExecID is the engine's ID of the exec, which ties its creation to its start.
	ExecID  string                   `json:"-"`
	Outcome ContainerActivityOutcome `json:"outcome"`
	// Refusal is why the activity was not let through, and empty when it was.
	Refusal string `json:"refusal"`
}

// ContainerActivityOutcome is how the server and the engine answered an activity.
type ContainerActivityOutcome string

// The outcomes. An allowed activity is one the engine took on; what an exec's command returned is not
// kept.
const (
	ContainerActivityAllowed ContainerActivityOutcome = "allowed"
	ContainerActivityRefused ContainerActivityOutcome = "refused"
	ContainerActivityFailed  ContainerActivityOutcome = "failed"
)

// ContainerActivityCreated is what the engine answered to an activity that creates an exec or a
// container. An empty field says nothing.
type ContainerActivityCreated struct {
	ExecID        string
	ContainerID   string
	ContainerName string
}
