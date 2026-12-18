package models

import "time"

// Taggable is an embeddable struct that adds tagging capability to other models.
//
// Example usage:
//
//	type Device struct {
//	    Taggable    // Embed the Taggable struct
//	    Name string // Other device fields
//	}
type Taggable struct {
	// TagIDs contains the IDs of associated tags. It is used only for database storage
	// and relationship management. The field is not exposed in JSON responses to keep
	// the API focused on meaningful tag data rather than internal identifiers.
	TagIDs []string `json:"-"`

	// Tags contains the complete Tag objects associated with this resource. This field
	// is populated from TagIDs when retrieving data from the database, but is not
	// stored directly. It is used only for JSON serialization to provide clients
	// with full tag information.
	Tags []Tag `json:"tags"`
}

// Tag is a named label owned by a namespace. Devices reference it by ID, so renaming a tag keeps
// every device that carries it, together with the value it holds on each device.
type Tag struct {
	ID        string    `json:"-"`
	TenantID  string    `json:"tenant_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// Value is what the tag holds on one device, such as a serial number. It is nil for a plain
	// label and for a tag read anywhere but through a device.
	Value *string `json:"value,omitempty"`
}

// TagConflicts names the fields that must be unique within a namespace, and is how a store reports
// which one collided.
type TagConflicts struct {
	Name string
}
