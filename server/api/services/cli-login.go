package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/errors"
	"github.com/shellhub-io/shellhub/pkg/models"
)

const (
	cliLoginCodeTTL     = 60 * time.Second
	cliLoginCodeLength  = 43
	cliLoginCodePrefix  = "cli-login/"
	cliLoginClaimPrefix = "cli-login-claim/"
	cliLoginClaimed     = "1"
)

var (
	// ErrCLICodeNotFound is returned when a command line login code is unknown, has expired, or
	// was already exchanged.
	ErrCLICodeNotFound = errors.New("cli login code not found", ErrLayer, ErrCodeNotFound)
	// ErrCLIVerifierMismatch is returned when the verifier presented with a command line login
	// code does not hash to the challenge the code was created with.
	ErrCLIVerifierMismatch = errors.New("cli login verifier does not match", ErrLayer, ErrCodeUnauthorized)
)

type cliLoginCode struct {
	UserID    string `json:"user_id"`
	TenantID  string `json:"tenant_id"`
	Challenge string `json:"challenge"`
}

// CLILoginService runs the command line client's browser login: the loopback authorization
// code flow with PKCE of RFC 8252. The console asks for a code on behalf of the signed-in user,
// hands it to the client's loopback callback, and the client trades it, with the verifier only
// it holds, for the same token the console holds.
type CLILoginService interface {
	// CreateCLILoginCode issues a one-time code bound to userID, tenantID and challenge, the
	// base64url SHA-256 of the client's verifier. The code lives 60 seconds.
	CreateCLILoginCode(ctx context.Context, userID, tenantID, challenge string) (string, error)

	// ExchangeCLILoginCode consumes code and returns a user token for the user and namespace the
	// code was created for. It returns ErrCLICodeNotFound for a code that is unknown, expired or
	// already exchanged, ErrCLIVerifierMismatch when verifier does not hash to the code's
	// challenge, in which case the code is consumed all the same, and any error minting the
	// token returns.
	ExchangeCLILoginCode(ctx context.Context, code, verifier string) (*models.UserAuthResponse, error)
}

func newCLILoginCode() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func (s *service) CreateCLILoginCode(ctx context.Context, userID, tenantID, challenge string) (string, error) {
	code, err := newCLILoginCode()
	if err != nil {
		return "", err
	}

	if err := s.cache.Set(ctx, cliLoginCodePrefix+code, &cliLoginCode{UserID: userID, TenantID: tenantID, Challenge: challenge}, cliLoginCodeTTL); err != nil {
		return "", err
	}

	if _, err := s.cache.SetNX(ctx, cliLoginClaimPrefix+code, cliLoginClaimed, cliLoginCodeTTL); err != nil {
		return "", err
	}

	return code, nil
}

func (s *service) ExchangeCLILoginCode(ctx context.Context, code, verifier string) (*models.UserAuthResponse, error) {
	claimed, err := s.cache.CompareAndDelete(ctx, cliLoginClaimPrefix+code, cliLoginClaimed)
	if err != nil {
		return nil, err
	}

	if !claimed {
		return nil, ErrCLICodeNotFound
	}

	stored := new(cliLoginCode)
	if err := s.cache.Get(ctx, cliLoginCodePrefix+code, stored); err != nil {
		return nil, err
	}

	_ = s.cache.Delete(ctx, cliLoginCodePrefix+code)

	if stored.UserID == "" {
		return nil, ErrCLICodeNotFound
	}

	sum := sha256.Sum256([]byte(verifier))
	if subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(stored.Challenge)) != 1 {
		return nil, ErrCLIVerifierMismatch
	}

	return s.RenewUserToken(ctx, &requests.RenewUserToken{UserID: stored.UserID, TenantID: stored.TenantID}) //nolint:exhaustruct // a fresh token carries the user's current version and is never impersonated
}
