package services

import (
	"context"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/pairingcode"
	"github.com/shellhub-io/shellhub/server/api/store"
)

// WebReauthService re-checks a logged-in user's identity before a sensitive action, so that a
// stolen session alone is not enough to perform one.
type WebReauthService interface {
	// WebReauthVerify validates the step-up factor for the logged-in user and, on
	// success, releases the parked login the request names. The re-auth freshness
	// marker is not stamped then: [SSHApprovalService.RedeemSSHReauth] stamps it
	// once that login answers with the confirmation code. A request that names no
	// login stamps it at once. Community verifies the account password through
	// [VerifySignedInPassword], after the key, so it returns that function's
	// errors besides [VerifyWebReauth]'s; the enterprise overlay adds TOTP for MFA
	// users. WebReauthVerify returns the confirmation code the person carries
	// back to the terminal, empty when the request released no parked login.
	WebReauthVerify(ctx context.Context, req *requests.WebReauthVerify) (string, error)
}

func (s *service) WebReauthVerify(ctx context.Context, req *requests.WebReauthVerify) (string, error) {
	return VerifyWebReauth(ctx, s.store, req, s.clock.Now(), func(user *models.User) error {
		return VerifySignedInPassword(ctx, s.cache, user, req.Password)
	})
}

// VerifyWebReauth runs a step-up whose factor verify checks: it resolves the user, confirms the key
// is one of the user's identities, and only then calls verify, so a request naming a key the user
// does not own learns nothing about the factor. When verify accepts, it records the step-up as
// [StampWebReauth] does. On a step-up that names no login, the stamp goes on the identity that was
// confirmed before verify was called, not on whichever identity holds the key afterwards, at the
// token version of the user record handed to verify: a factor that ceased to be the account's
// while it was being checked then proves nothing. On one that names a login, it releases that
// login, keeping the same token version, and stamps nothing. Exported so the enterprise overlay,
// which checks TOTP for MFA users, keeps the same order.
//
// It returns [ErrUserNotFound] when the user cannot be resolved, [ErrSSHIdentityNotFound] when the
// key is not one of the user's identities or, on a step-up that names no login, that identity was
// deleted while verify was running, verify's error as is, and otherwise what [StampWebReauth]
// returns.
func VerifyWebReauth(ctx context.Context, st store.Store, req *requests.WebReauthVerify, now time.Time, verify func(*models.User) error) (string, error) {
	user, err := st.UserResolve(ctx, store.UserIDResolver, req.UserID)
	if err != nil {
		return "", NewErrUserNotFound(req.UserID, err)
	}

	identity, err := requireOwnSSHIdentity(ctx, st, req.TenantID, req.UserID, req.Fingerprint)
	if err != nil {
		return "", err
	}

	if err := verify(user); err != nil {
		return "", err
	}

	return stampWebReauth(ctx, st, req, identity, user.TokenVersion, now)
}

// StampWebReauth records a successful step-up on the identity that presented the
// key, or releases the login waiting on it. Exported so the enterprise overlay's
// SAML step-up, which proves the factor through the identity provider, gets the
// same behaviour instead of duplicating it.
//
// When the step-up releases a login, the identity's re-auth window is left as
// it was. The confirmation code returned is the proof that whoever stepped up
// sits at the terminal that waits, so [SSHApprovalService.RedeemSSHReauth]
// refreshes the window only when that code is typed there.
//
// Owning the identity is the authorization: the caller proved a factor and the
// key resolves to their own account, which is stricter than the membership the
// approval routes check. So no separate permission gate is needed here. The
// waiting login is found by the key's fingerprint, so when the key moves to another
// account while the login waits, a step-up by that account marks the approval, and
// the login is still refused because the identity it parked on is gone.
//
// The caller's token version, read at the time of the call, is recorded with
// the stamp, and the stamp is honoured only as long as the caller still has
// that version. Revoking the caller's tokens, which a password change does,
// therefore ends the step-up together with the sessions. The released approval
// keeps the same version, so a revocation before the confirmation code is typed
// at the terminal also voids the release.
//
// It returns [ErrUserNotFound] when the caller cannot be resolved,
// [ErrSSHIdentityNotFound] when the key is not one of the caller's identities or,
// on a step-up that names no login, that identity is deleted before the stamp, [ErrSSHApprovalCodeNotFound] when the
// approval code is not a pending re-auth approval for that key in the caller's
// tenant, and the store's error otherwise. None of the first three is a
// forbidden error, so a 403 from the step-up only ever means a failed factor. now is the instant
// the approval's expiry is checked against.
func StampWebReauth(ctx context.Context, st store.Store, req *requests.WebReauthVerify, now time.Time) (string, error) {
	user, err := st.UserResolve(ctx, store.UserIDResolver, req.UserID)
	if err != nil {
		return "", NewErrUserNotFound(req.UserID, err)
	}

	identity, err := requireOwnSSHIdentity(ctx, st, req.TenantID, req.UserID, req.Fingerprint)
	if err != nil {
		return "", err
	}

	return stampWebReauth(ctx, st, req, identity, user.TokenVersion, now)
}

func requireOwnSSHIdentity(ctx context.Context, st store.Store, tenantID, userID, fingerprint string) (*models.SSHIdentity, error) {
	sc, err := scope.NewBounded(tenantID)
	if err != nil {
		return nil, NewErrSSHIdentityNotFound(fingerprint, err)
	}

	identity, err := st.SSHIdentityResolve(ctx, sc, store.SSHIdentityFingerprintResolver, fingerprint)
	if err != nil || identity.PrincipalID != userID {
		return nil, NewErrSSHIdentityNotFound(fingerprint, err)
	}

	return identity, nil
}

func stampWebReauth(ctx context.Context, st store.Store, req *requests.WebReauthVerify, identity *models.SSHIdentity, tokenVersion int, now time.Time) (string, error) {
	var confirmationCode string

	err := st.WithTransaction(ctx, func(ctx context.Context) error {
		if req.ApprovalCode == "" {
			if err := st.SSHIdentityTouchReauth(ctx, req.TenantID, identity.ID, tokenVersion); err != nil {
				return sshIdentityStoreError(req.Fingerprint, err)
			}

			return nil
		}

		code, err := releaseSSHApproval(ctx, st, req, tokenVersion, now)
		if err != nil {
			return err
		}

		confirmationCode = code

		return nil
	})
	if err != nil {
		return "", err
	}

	return confirmationCode, nil
}

func releaseSSHApproval(ctx context.Context, st store.Store, req *requests.WebReauthVerify, tokenVersion int, now time.Time) (string, error) {
	approval, err := st.SSHApprovalGet(ctx, pairingcode.Normalize(req.ApprovalCode), now)
	if err != nil {
		return "", NewErrSSHApprovalCodeNotFound(req.ApprovalCode, err)
	}

	mismatched := approval.Kind != models.SSHApprovalReauth ||
		approval.TenantID != req.TenantID ||
		approval.Fingerprint != req.Fingerprint
	if mismatched {
		return "", NewErrSSHApprovalCodeNotFound(req.ApprovalCode, nil)
	}

	confirmationCode := pairingcode.New(pairingcode.DeviceCodeLength)

	claimed, err := st.SSHApprovalDecide(ctx, approval.Code, models.SSHApprovalDecision{
		State:               models.SSHApprovalConfirmed,
		DecidedBy:           req.UserID,
		DecidedTokenVersion: &tokenVersion,
		ConfirmationCode:    confirmationCode,
		IdentityExpiresIn:   nil,
	}, now)
	if err != nil {
		return "", err
	}

	if !claimed {
		return "", NewErrSSHApprovalCodeNotFound(req.ApprovalCode, nil)
	}

	return confirmationCode, nil
}
