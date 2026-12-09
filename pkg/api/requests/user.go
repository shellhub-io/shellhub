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
	CurrentPassword string `json:"current_password"`
	// MFACode is an authenticator or recovery code, required to change the password, the email or
	// the recovery email of an account with MFA enabled where the instance enforces MFA.
	MFACode string `json:"mfa_code"`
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
	Identifier models.UserAuthIdentifier `json:"username" validate:"required"`
	Password   string                    `json:"password" validate:"required"`
}
