package jwttoken

import (
	"crypto/rsa"
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/uuid"
)

type (
	claimKind string

	userClaims struct {
		Kind claimKind `json:"claims"`
		authorizer.UserClaims
		jwt.RegisteredClaims
	}

	deviceClaims struct {
		Kind claimKind `json:"claims"`
		authorizer.DeviceClaims
		jwt.RegisteredClaims
	}

	enrollmentDecisionClaims struct {
		Kind claimKind `json:"claims"`
		EnrollmentDecisionClaims
		jwt.RegisteredClaims
	}

	oauthAccessClaims struct {
		Kind claimKind `json:"claims"`
		authorizer.OAuthAccessClaims
		jwt.RegisteredClaims
	}
)

// EnrollmentDecisionClaims scopes a deferred-decision callback token to exactly one enrolling device,
// so a webhook integrator can accept/reject it later without any standing credential.
type EnrollmentDecisionClaims struct {
	DeviceUID         string `json:"device_uid"`
	TenantID          string `json:"tenant_id"`
	ProvisioningKeyID string `json:"provisioning_key_id"`
}

const (
	kindUserClaims               claimKind = "user"
	kindDeviceClaims             claimKind = "device"
	kindEnrollmentDecisionClaims claimKind = "enroll_decision"
	kindOAuthAccessClaims        claimKind = "oauth_access"
	kindUnknownClaims            claimKind = "unknown"
)

func claimKindFromString(str string) claimKind {
	switch str {
	case "user":
		return kindUserClaims
	case "device":
		return kindDeviceClaims
	case "oauth_access":
		return kindOAuthAccessClaims
	default:
		return kindUnknownClaims
	}
}

// UserTokenTTL is how long a user token is valid from the moment it is issued.
const UserTokenTTL = 72 * time.Hour

// EncodeUserClaims encodes the provided user claims into a signed JWT token. It returns
// the encoded token and an error, if any.
//
// The token is issued at now and valid for [UserTokenTTL] from it; tenantID is optional. issuer
// names the instance signing the token and is written to the iss claim verbatim.
func EncodeUserClaims(claims authorizer.UserClaims, issuer string, privateKey *rsa.PrivateKey, now time.Time) (string, error) {
	jwtClaims := userClaims{
		Kind:       kindUserClaims,
		UserClaims: claims,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.Generate(),
			Issuer:    issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(UserTokenTTL)),
		},
	}

	token, err := encodeClaims(jwtClaims, privateKey)
	if err != nil {
		return "", err
	}

	return token, nil
}

// EncodeDeviceClaims encodes the provided device claims into a signed JWT token. It returns
// the encoded token and an error, if any.
//
// The token is issued at now. issuer names the instance signing the token and is written to the
// iss claim verbatim.
func EncodeDeviceClaims(claims authorizer.DeviceClaims, issuer string, privateKey *rsa.PrivateKey, now time.Time) (string, error) {
	jwtClaims := deviceClaims{
		Kind:         kindDeviceClaims,
		DeviceClaims: claims,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.Generate(),
			Issuer:    issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
		},
	}

	token, err := encodeClaims(jwtClaims, privateKey)
	if err != nil {
		return "", err
	}

	return token, nil
}

// EncodeEnrollmentDecisionClaims signs a deferred enrollment-decision callback token, issued at now
// and valid for ttl from it.
//
// issuer names the instance signing the token and is written to the iss claim verbatim.
func EncodeEnrollmentDecisionClaims(claims EnrollmentDecisionClaims, ttl time.Duration, issuer string, privateKey *rsa.PrivateKey, now time.Time) (string, error) {
	jwtClaims := enrollmentDecisionClaims{
		Kind:                     kindEnrollmentDecisionClaims,
		EnrollmentDecisionClaims: claims,
		ID:                       uuid.Generate(),
		Issuer:                   issuer,
		IssuedAt:                 jwt.NewNumericDate(now),
		NotBefore:                jwt.NewNumericDate(now),
		ExpiresAt:                jwt.NewNumericDate(now.Add(ttl)),
	}

	return encodeClaims(jwtClaims, privateKey)
}

// DecodeEnrollmentDecisionClaims verifies the signature and expiry of a callback token and returns its
// claims together with the token's unique id (jti), which the caller records to keep the token
// single-use. It errors on an invalid/expired token or one that is not an enrollment-decision token.
func DecodeEnrollmentDecisionClaims(publicKey *rsa.PublicKey, raw string) (*EnrollmentDecisionClaims, string, error) {
	claims := new(enrollmentDecisionClaims)
	if err := decodeClaims(publicKey, raw, claims); err != nil {
		return nil, "", err
	}

	if claims.Kind != kindEnrollmentDecisionClaims {
		return nil, "", errors.New("invalid JWT's kind")
	}

	return &claims.EnrollmentDecisionClaims, claims.ID, nil
}

// OAuthAccessTokenTTL is how long an OAuth access token stays valid after it is issued.
const OAuthAccessTokenTTL = time.Hour

// EncodeOAuthAccessClaims signs an OAuth access token, issued at now and valid for
// [OAuthAccessTokenTTL] from it, with resource as its audience. issuer names the instance signing the
// token and is written to the iss claim verbatim. It returns the signer's error when privateKey
// cannot sign.
func EncodeOAuthAccessClaims(claims authorizer.OAuthAccessClaims, resource, issuer string, privateKey *rsa.PrivateKey, now time.Time) (string, error) {
	jwtClaims := oauthAccessClaims{
		Kind:              kindOAuthAccessClaims,
		OAuthAccessClaims: claims,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.Generate(),
			Issuer:    issuer,
			Subject:   claims.UserID,
			Audience:  jwt.ClaimStrings{resource},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(OAuthAccessTokenTTL)),
		},
	}

	return encodeClaims(jwtClaims, privateKey)
}

// ClaimsFromBearerToken verifies bearerToken, any "Bearer " prefix removed, against publicKey and
// decodes it into a *[github.com/shellhub-io/shellhub/pkg/api/authorizer.UserClaims],
// *[github.com/shellhub-io/shellhub/pkg/api/authorizer.DeviceClaims] or
// *[github.com/shellhub-io/shellhub/pkg/api/authorizer.OAuthAccessClaims]. It returns the jwt library's
// error when the token does not parse, is not RS256-signed by publicKey, or is expired or not yet
// valid, and an error when its kind is none of the three. It does not check the audience: an
// OAuthAccessClaims carries it in Audience for the caller to check.
func ClaimsFromBearerToken(publicKey *rsa.PublicKey, bearerToken string) (any, error) {
	raw := strings.ReplaceAll(bearerToken, "Bearer ", "")

	return unmarshalBearerToken(publicKey, raw)
}

// ClaimsFromBearerTokenAt is ClaimsFromBearerToken with the expiry and not-before time checked at
// now instead of the wall clock. It returns the jwt library's error when the token does not parse,
// is not RS256-signed by publicKey, or is expired or not yet valid at now, and an error when its
// kind is none of user, device or OAuth access. It does not check the audience.
func ClaimsFromBearerTokenAt(publicKey *rsa.PublicKey, bearerToken string, now time.Time) (any, error) {
	raw := strings.ReplaceAll(bearerToken, "Bearer ", "")

	return unmarshalBearerToken(publicKey, raw, jwt.WithTimeFunc(func() time.Time { return now }))
}

func unmarshalBearerToken(publicKey *rsa.PublicKey, raw string, options ...jwt.ParserOption) (any, error) {
	kindAux := struct {
		Kind string `json:"claims"`
		jwt.RegisteredClaims
	}{}

	if _, err := jwt.ParseWithClaims(raw, &kindAux, evalClaims(publicKey), options...); err != nil {
		return nil, err
	}

	switch claimKindFromString(kindAux.Kind) {
	case kindUserClaims:
		claims := new(userClaims)
		if err := decodeClaims(publicKey, raw, claims, options...); err != nil {
			return nil, err
		}

		return &claims.UserClaims, nil
	case kindDeviceClaims:
		claims := new(deviceClaims)
		if err := decodeClaims(publicKey, raw, claims, options...); err != nil {
			return nil, err
		}

		if issuedAt := claims.RegisteredClaims.IssuedAt; issuedAt != nil {
			claims.DeviceClaims.IssuedAt = issuedAt.Time
		}

		return &claims.DeviceClaims, nil
	case kindOAuthAccessClaims:
		claims := new(oauthAccessClaims)
		if err := decodeClaims(publicKey, raw, claims, options...); err != nil {
			return nil, err
		}

		claims.OAuthAccessClaims.Audience = claims.RegisteredClaims.Audience

		return &claims.OAuthAccessClaims, nil
	default:
		return nil, errors.New("invalid JWT's kind")
	}
}
