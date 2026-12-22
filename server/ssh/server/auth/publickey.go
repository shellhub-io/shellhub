package auth

import (
	"errors"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

func resolveKeyAuth(ctx gliderssh.Context, sess *session.Session, publicKey gliderssh.PublicKey) (session.Auth, error) {
	if sess.IsLegacy() {
		return session.AuthPublicKey(publicKey), nil
	}

	return sess.ResolveKeyAuth(ctx, publicKey)
}

// PublicKeyOffer decides whether a public key is acceptable.
//
// The SSH protocol lets a client ask about a key without signing anything, and
// x/crypto runs this for that query, so it decides by reading: no approval is parked
// and no session is registered. An accepted key the gateway knows starts the login to
// the device early, and no client reaches it before [PublicKeyVerified].
//
// An unenrolled key is acceptable in a new namespace — enrolling it is the point
// of the flow — so a miss is not refused here.
func PublicKeyOffer(ctx gliderssh.Context, publicKey gliderssh.PublicKey) bool {
	logger := log.WithFields(
		log.Fields{
			"uid":   ctx.SessionID(),
			"sshid": ctx.User(),
			"key":   gossh.MarshalAuthorizedKey(publicKey),
		})

	logger.Trace("trying to use public key authentication")

	sess, ok := session.AuthenticableSessionOrDrop(ctx)
	if !ok {
		return false
	}

	auth, err := resolveKeyAuth(ctx, sess, publicKey)
	if err != nil {
		logger.WithError(err).Warn("failed to resolve the identity for the public key")

		return false
	}

	if err := auth.Offer(ctx, sess); err != nil {
		logger.WithError(err).Warn("refused the offered public key")

		return false
	}

	return true
}

// PublicKeyVerified authenticates once the client has proven it holds the key.
//
// x/crypto calls it only after the signature checks out and only when the offer
// was accepted, so this is where the session is registered and where it takes the
// login to the agent, which the offer may have started. The offer is decided again here, against the key, its rule
// and the device as they stand when the signature arrives, before anything else
// happens. Failing here is an ordinary authentication failure and counts against
// MaxAuthTries.
//
// It returns [session.ErrApprovalRequired] when the key is good but a person has
// to decide, and the caller then asks the client over keyboard-interactive
// rather than holding the connection open. A key the offer refuses returns
// what the offer does: [session.ErrEvaluatePublicKey] when the key's rule no
// longer admits the login, [session.ErrInvalidVersion] or
// [session.ErrUnsuportedPublicKeyAuth] for an agent that cannot take a key, and
// the error from reading the key. A key the offer admits returns what
// [session.Session.Auth] does. signatureAlgorithm is the algorithm of the
// client's signature, which the log lines carry.
func PublicKeyVerified(ctx gliderssh.Context, publicKey gliderssh.PublicKey, signatureAlgorithm string) error {
	logger := log.WithFields(
		log.Fields{
			"uid":       ctx.SessionID(),
			"sshid":     ctx.User(),
			"key":       gossh.MarshalAuthorizedKey(publicKey),
			"algorithm": signatureAlgorithm,
		})

	sess, ok := session.AuthenticableSessionOrDrop(ctx)
	if !ok {
		return session.ErrAccessDenied
	}

	auth, err := resolveKeyAuth(ctx, sess, publicKey)
	if err != nil {
		logger.WithError(err).Warn("failed to resolve the identity for the public key")

		return err
	}

	if err := auth.Offer(ctx, sess); err != nil {
		logger.WithError(err).Warn("refused the verified public key")

		return err
	}

	if err := sess.Auth(ctx, auth); err != nil {
		if errors.Is(err, session.ErrApprovalRequired) {
			logger.Info("the presented key needs an approval before it can log in")

			return err
		}

		logger.WithError(err).Warn("failed to authenticate on device using public key")

		return err
	}

	logger.Info("succeeded to use public key authentication.")

	return nil
}

// PublicKeyOfferCallback adapts [PublicKeyOffer] to the shape x/crypto's
// ServerAuthCallbacks holds, so a refused approval can hand publickey back to a
// client that still has keys to try.
func PublicKeyOfferCallback(ctx gliderssh.Context) func(gossh.ConnMetadata, gossh.PublicKey) (*gossh.Permissions, error) {
	return func(_ gossh.ConnMetadata, key gossh.PublicKey) (*gossh.Permissions, error) {
		if ok := PublicKeyOffer(ctx, key); !ok {
			return nil, session.ErrAccessDenied
		}

		return ctx.Permissions().Permissions, nil
	}
}
