package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/uptrace/bun"
)

// UserSession is the database row for one console sign-in.
type UserSession struct {
	bun.BaseModel `bun:"table:user_sessions"`

	ID             string    `bun:"id,pk,type:uuid"`
	UserID         string    `bun:"user_id,type:uuid"`
	TokenVersion   int       `bun:"token_version"`
	UserAgent      string    `bun:"user_agent"`
	RemoteIP       string    `bun:"remote_ip"`
	Impersonated   bool      `bun:"impersonated"`
	ImpersonatedBy string    `bun:"impersonated_by"`
	CreatedAt      time.Time `bun:"created_at"`
	LastSeenAt     time.Time `bun:"last_seen_at"`
	ExpiresAt      time.Time `bun:"expires_at"`
}

// UserSessionFromModel builds the row to write from the model a caller handed over.
func UserSessionFromModel(m *models.UserSession) *UserSession {
	return &UserSession{
		ID:             m.ID,
		UserID:         m.UserID,
		TokenVersion:   m.TokenVersion,
		UserAgent:      m.UserAgent,
		RemoteIP:       m.RemoteIP,
		Impersonated:   m.Impersonated,
		ImpersonatedBy: m.ImpersonatedBy,
		CreatedAt:      m.CreatedAt,
		LastSeenAt:     m.LastSeenAt,
		ExpiresAt:      m.ExpiresAt,
	}
}

// UserSessionToModel builds the model a caller sees from the row that was read.
func UserSessionToModel(e *UserSession) *models.UserSession {
	return &models.UserSession{
		ID:             e.ID,
		UserID:         e.UserID,
		TokenVersion:   e.TokenVersion,
		UserAgent:      e.UserAgent,
		RemoteIP:       e.RemoteIP,
		Impersonated:   e.Impersonated,
		ImpersonatedBy: e.ImpersonatedBy,
		CreatedAt:      e.CreatedAt,
		LastSeenAt:     e.LastSeenAt,
		ExpiresAt:      e.ExpiresAt,
	}
}
