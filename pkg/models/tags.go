package models

import (
	"slices"
	"strings"
	"time"

	"github.com/shellhub-io/shellhub/pkg/validator"
)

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

// Selects reports whether device carries any tag of t that t selects by. t names each tag by its ID
// in TagIDs, and the value it requires in the Tags entry with that ID. A tag without a Value there
// selects a device carrying the tag whatever it holds, and one with a Value selects only a device
// holding that value under it. The device must carry its Tags, values included, for a value to
// match: a device read with TagIDs alone matches only the tags t selects under any value. A tag
// whose Tags entry is System selects nothing, since a device reports some system tags about itself.
// The services refuse such a selector when a rule is saved; this keeps a rule stored by a path that
// skipped them from matching.
func (t Taggable) Selects(device *Device) bool {
	for _, tagID := range t.TagIDs {
		if t.isSystem(tagID) {
			continue
		}

		if device.holds(tagID, t.valueOf(tagID)) {
			return true
		}
	}

	return false
}

// Selectors returns the tags t selects by, each as its ID and the Value it requires, nil for any
// value. It reads Tags when t carries any, and TagIDs, each under any value, otherwise.
func (t Taggable) Selectors() []Tag {
	if len(t.Tags) > 0 {
		selectors := make([]Tag, len(t.Tags))
		for i, tag := range t.Tags {
			selectors[i] = Tag{ID: tag.ID, Value: tag.Value}
		}

		return selectors
	}

	selectors := make([]Tag, len(t.TagIDs))
	for i, tagID := range t.TagIDs {
		selectors[i] = Tag{ID: tagID}
	}

	return selectors
}

func (t Taggable) isSystem(tagID string) bool {
	return slices.ContainsFunc(t.Tags, func(tag Tag) bool { return tag.ID == tagID && tag.System })
}

func (t Taggable) valueOf(tagID string) *string {
	i := slices.IndexFunc(t.Tags, func(tag Tag) bool { return tag.ID == tagID })
	if i < 0 {
		return nil
	}

	return t.Tags[i].Value
}

func (t Taggable) holds(tagID string, value *string) bool {
	if value == nil {
		return slices.Contains(t.TagIDs, tagID)
	}

	return slices.ContainsFunc(t.Tags, func(tag Tag) bool {
		return tag.ID == tagID && tag.Value != nil && *tag.Value == *value
	})
}

// ParseTagSelector splits entry, a tag name alone or a name, `=` and a value, into the name and the
// value a device must hold under it to be selected. The value is nil for a name alone, and the
// first `=` splits, so a value may hold another one.
func ParseTagSelector(entry string) (string, *string) {
	name, value, found := strings.Cut(entry, "=")
	if !found {
		return name, nil
	}

	return name, &value
}

// FormatTagSelector joins name and value into the entry [ParseTagSelector] splits: the name alone
// when value is nil, or the name, `=` and the value.
func FormatTagSelector(name string, value *string) string {
	if value == nil {
		return name
	}

	return name + "=" + *value
}

// Tag is a named label owned by a namespace. Devices reference it by ID, so renaming a tag keeps
// every device that carries it, together with the value it holds on each device.
type Tag struct {
	ID        string    `json:"-"`
	TenantID  string    `json:"tenant_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// System marks a tag ShellHub owns, such as shellhub.io/os. Its value on each device comes from
	// what ShellHub knows about the device, and no user can rename, delete, attach or detach it.
	System bool `json:"system"`
	// Value is what the tag holds on one device, such as a serial number, or, on a rule that selects
	// devices by tag or a provisioning key, the value it selects or stamps. It is nil for a plain
	// label, for a selector that takes any value, and for a tag read through the vocabulary.
	Value *string `json:"value,omitempty"`
}

// TagConflicts names the fields that must be unique within a namespace, and is how a store reports
// which one collided.
type TagConflicts struct {
	Name string
}

// SystemTagPrefix starts the name of every tag ShellHub owns. A user tag name cannot hold a "/", so
// it never takes this prefix.
const SystemTagPrefix = "shellhub.io/"

// The system tags every namespace holds. Each one names a fact ShellHub knows about a device.
const (
	SystemTagOS              = SystemTagPrefix + "os"
	SystemTagOSVersion       = SystemTagPrefix + "os-version"
	SystemTagArch            = SystemTagPrefix + "arch"
	SystemTagPlatform        = SystemTagPrefix + "platform"
	SystemTagAgentVersion    = SystemTagPrefix + "agent-version"
	SystemTagStatus          = SystemTagPrefix + "status"
	SystemTagEphemeral       = SystemTagPrefix + "ephemeral"
	SystemTagProvisioningKey = SystemTagPrefix + "provisioning-key"
	SystemTagOwner           = SystemTagPrefix + "owner"
)

// DeviceLabelPrefix starts the name of every tag holding a label a device reports about itself, such
// as device.shellhub.io/serial. Such a tag is a system tag: the agent alone sets its value, and no
// rule may select devices by it, since a compromised device could report anything.
const DeviceLabelPrefix = validator.DeviceLabelPrefix

// DeviceLabelTag returns [DeviceLabelPrefix] followed by key. It does not check key, so the caller
// must have checked it against the tag name rule first.
func DeviceLabelTag(key string) string {
	return DeviceLabelPrefix + key
}

// IsDeviceLabelTag reports whether name starts with [DeviceLabelPrefix], so it can only be the tag
// of a label a device reports. It does not check the key after the prefix.
func IsDeviceLabelTag(name string) bool {
	return strings.HasPrefix(name, DeviceLabelPrefix) && len(name) > len(DeviceLabelPrefix)
}

// IsSystemTag reports whether name is one of [SystemTags].
func IsSystemTag(name string) bool {
	return slices.Contains(SystemTags(), name)
}

// SystemTags returns the name of every system tag, in the order the console lists them.
func SystemTags() []string {
	return []string{
		SystemTagOS,
		SystemTagOSVersion,
		SystemTagArch,
		SystemTagPlatform,
		SystemTagAgentVersion,
		SystemTagStatus,
		SystemTagEphemeral,
		SystemTagProvisioningKey,
		SystemTagOwner,
	}
}
