package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTaggableSelects(t *testing.T) {
	lisbon, porto, empty := "lisbon", "porto", ""

	deviceWith := func(tags ...Tag) *Device {
		device := &Device{}
		for _, tag := range tags {
			device.TagIDs = append(device.TagIDs, tag.ID)
			device.Tags = append(device.Tags, tag)
		}

		return device
	}

	tests := []struct {
		description string
		selector    Taggable
		device      *Device
		want        bool
	}{
		{
			description: "a tag without a value selects a device carrying it as a plain label",
			selector:    Taggable{TagIDs: []string{"site"}},
			device:      deviceWith(Tag{ID: "site"}),
			want:        true,
		},
		{
			description: "a tag without a value selects a device holding any value under it",
			selector:    Taggable{TagIDs: []string{"site"}, Tags: []Tag{{ID: "site"}}},
			device:      deviceWith(Tag{ID: "site", Value: &porto}),
			want:        true,
		},
		{
			description: "a tag with a value selects a device holding that value",
			selector:    Taggable{TagIDs: []string{"site"}, Tags: []Tag{{ID: "site", Value: &lisbon}}},
			device:      deviceWith(Tag{ID: "site", Value: &lisbon}),
			want:        true,
		},
		{
			description: "a tag with a value skips a device holding another value",
			selector:    Taggable{TagIDs: []string{"site"}, Tags: []Tag{{ID: "site", Value: &lisbon}}},
			device:      deviceWith(Tag{ID: "site", Value: &porto}),
			want:        false,
		},
		{
			description: "a tag with a value skips a device carrying it as a plain label",
			selector:    Taggable{TagIDs: []string{"site"}, Tags: []Tag{{ID: "site", Value: &lisbon}}},
			device:      deviceWith(Tag{ID: "site"}),
			want:        false,
		},
		{
			description: "an empty value selects only a device holding an empty value",
			selector:    Taggable{TagIDs: []string{"site"}, Tags: []Tag{{ID: "site", Value: &empty}}},
			device:      deviceWith(Tag{ID: "site"}),
			want:        false,
		},
		{
			description: "a system tag selects nothing, even on a device carrying it",
			selector:    Taggable{TagIDs: []string{"serial"}, Tags: []Tag{{ID: "serial", System: true}}},
			device:      deviceWith(Tag{ID: "serial", Value: &lisbon}),
			want:        false,
		},
		{
			description: "a tag with a value skips a device read with tag IDs alone",
			selector:    Taggable{TagIDs: []string{"site"}, Tags: []Tag{{ID: "site", Value: &lisbon}}},
			device:      &Device{TagIDs: []string{"site"}},
			want:        false,
		},
		{
			description: "a value under another tag does not count",
			selector:    Taggable{TagIDs: []string{"site"}, Tags: []Tag{{ID: "site", Value: &lisbon}}},
			device:      deviceWith(Tag{ID: "rack", Value: &lisbon}),
			want:        false,
		},
		{
			description: "any one selected tag is enough",
			selector:    Taggable{TagIDs: []string{"site", "production"}, Tags: []Tag{{ID: "site", Value: &lisbon}, {ID: "production"}}},
			device:      deviceWith(Tag{ID: "production"}),
			want:        true,
		},
		{
			description: "no selected tag selects no device",
			selector:    Taggable{},
			device:      deviceWith(Tag{ID: "site"}),
			want:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.selector.Selects(tt.device))
		})
	}
}

func TestParseTagSelector(t *testing.T) {
	tests := []struct {
		entry string
		name  string
		value *string
	}{
		{entry: "production", name: "production", value: nil},
		{entry: "site=lisbon", name: "site", value: new("lisbon")},
		{entry: "site=", name: "site", value: new("")},
		{entry: "query=a=b", name: "query", value: new("a=b")},
	}

	for _, tt := range tests {
		t.Run(tt.entry, func(t *testing.T) {
			name, value := ParseTagSelector(tt.entry)

			assert.Equal(t, tt.name, name)
			assert.Equal(t, tt.value, value)
			assert.Equal(t, tt.entry, FormatTagSelector(name, value))
		})
	}
}
