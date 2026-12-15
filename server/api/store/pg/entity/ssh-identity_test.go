package entity

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestSSHIdentityToModelLastReauthAt(t *testing.T) {
	reauthAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		entity   *SSHIdentity
		expected *time.Time
	}{
		{
			name: "counts at the owner's token version",
			entity: &SSHIdentity{
				UserID:                 "user-1",
				LastReauthAt:           &reauthAt,
				LastReauthTokenVersion: new(2),
				User:                   &User{ID: "user-1", TokenVersion: 2},
			},
			expected: &reauthAt,
		},
		{
			name: "does not count once the owner's tokens were revoked",
			entity: &SSHIdentity{
				UserID:                 "user-1",
				LastReauthAt:           &reauthAt,
				LastReauthTokenVersion: new(2),
				User:                   &User{ID: "user-1", TokenVersion: 3},
			},
			expected: nil,
		},
		{
			name: "does not count when no token version was recorded with it",
			entity: &SSHIdentity{
				UserID:       "user-1",
				LastReauthAt: &reauthAt,
				User:         &User{ID: "user-1"},
			},
			expected: nil,
		},
		{
			name: "does not count without the owner's row",
			entity: &SSHIdentity{
				UserID:                 "user-1",
				LastReauthAt:           &reauthAt,
				LastReauthTokenVersion: new(0),
			},
			expected: nil,
		},
		{
			name: "stays nil for an identity that never re-authenticated",
			entity: &SSHIdentity{
				UserID: "user-1",
				User:   &User{ID: "user-1"},
			},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, SSHIdentityToModel(tt.entity).LastReauthAt)
		})
	}
}
