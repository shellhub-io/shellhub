// Package requests defines structures to represent requests' bodies from API.
package requests

import "github.com/shellhub-io/shellhub/pkg/models"

// UpdateUser is the structure to represent the request body of the update user data endpoint.
type UpdateUser struct {
	UserID        string `identity:"id" json:"-" validate:"required"`
	Name          string `json:"name" validate:"omitempty,name"`
	Username      string `json:"username" validate:"omitempty,username"`
	Email         string `json:"email" validate:"omitempty,email,max=254"`
	RecoveryEmail string `json:"recovery_email" validate:"omitempty,email,max=254"`
	// Password is the new password. If not empty, [UserDataUpdate.CurrentPassword] must be the current user's password.
	Password        string `json:"password" validate:"omitempty,password"`
	CurrentPassword string `json:"current_password" validate:"max=128"`
	// MFACode is an authenticator or recovery code, required to change the password, the email or
	// the recovery email of an account with MFA enabled where the instance enforces MFA.
	MFACode string `json:"mfa_code" validate:"max=32"`
}

// RevokeUserTokens is the request of the endpoint that revokes every token the caller holds.
type RevokeUserTokens struct {
	UserID string `identity:"id" json:"-" validate:"required"`
}

// RecordOnboardingSurvey is the request of the endpoint that records what the caller did with the
// onboarding survey.
type RecordOnboardingSurvey struct {
	UserID  string                      `identity:"id" json:"-" validate:"required"`
	Outcome models.UserOnboardingSurvey `json:"outcome" validate:"required,oneof=answered skipped"`
}

// AuthLocalUser is the structure to represent the request body for the user auth endpoint.
type AuthLocalUser struct {
	// Identifier represents an username or email.
	//
	// TODO: change json tag from username to identifier and update the OpenAPI.
	Identifier models.UserAuthIdentifier `json:"username" validate:"required,max=254"`
	Password   string                    `json:"password" validate:"required,max=128"`
}

// UserSessionList is the request of the endpoint that lists the caller's live sign-in sessions.
type UserSessionList struct {
	UserID string `identity:"id" json:"-" validate:"required"`
}

// UserSessionDelete is the request of the endpoint that ends one of the caller's sign-in sessions.
type UserSessionDelete struct {
	UserID string `identity:"id" json:"-" validate:"required"`
	ID     string `param:"id" json:"-" validate:"required,uuid"`
}

// UserSessionDeleteOthers is the request of the endpoint that ends every sign-in session of the
// caller but the one it calls with.
type UserSessionDeleteOthers struct {
	UserID string `identity:"id" json:"-" validate:"required"`
}
