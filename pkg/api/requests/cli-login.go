package requests

// CLILoginCodeCreate asks for a one-time code that the console hands to the command line
// client's loopback callback. Challenge is the base64url SHA-256 of the client's PKCE verifier,
// which is always 43 characters.
type CLILoginCodeCreate struct {
	Challenge string `json:"challenge" validate:"required,len=43"`
}

// CLILoginCodeExchange trades a code for a user token. Code is the 43 characters
// CreateCLILoginCode issued, and Verifier is the PKCE verifier, 43 to 128 characters by
// RFC 7636.
type CLILoginCodeExchange struct {
	Code     string `json:"code" validate:"required,len=43"`
	Verifier string `json:"verifier" validate:"required,min=43,max=128"`
}
