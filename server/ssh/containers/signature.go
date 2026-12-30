package containers

import (
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

// SignatureHeader carries the proof that a request comes from a browser holding one of the caller's
// enrolled SSH keys: the key's fingerprint, the time in Unix milliseconds, a UUID of the request's own
// and the base64 Ed25519 signature of [SignedText], separated by spaces.
const SignatureHeader = "X-ShellHub-Signature"

const (
	signedPrefix = "shellhub-request-v1"

	signatureWindow = 5 * time.Minute
	maxSignature    = 256
)

// SignedText is what a browser signs for one request. target is the path and query exactly as sent.
// nonce tells apart two requests that are otherwise the same.
func SignedText(method, target, unixMilli, nonce string) []byte {
	return []byte(strings.Join([]string{signedPrefix, method, target, unixMilli, nonce}, "\n"))
}

type signatures struct {
	clock clock.Timers
	spent sync.Map
}

func (s *signatures) spend(signature string, life time.Duration) bool {
	if _, used := s.spent.LoadOrStore(signature, struct{}{}); used {
		return false
	}

	s.clock.AfterFunc(life, func() { s.spent.Delete(signature) })

	return true
}

func errKeyRequired() error {
	return echo.NewHTTPError(http.StatusPreconditionRequired, "register this browser's SSH key to use containers here")
}

func errBadSignature() error {
	return echo.NewHTTPError(http.StatusForbidden, "this browser's signature on the request is not valid")
}

func (h *Handler) verifyKey(ctx context.Context, req *http.Request, tenant, person string) error {
	header := req.Header.Get(SignatureHeader)
	if header == "" {
		return errKeyRequired()
	}

	parts := strings.Split(header, " ")
	if len(header) > maxSignature || len(parts) != 4 {
		return errBadSignature()
	}

	fingerprint, sentAt, nonce, encoded := parts[0], parts[1], parts[2], parts[3]

	identity, found, err := h.service.ResolveSSHIdentity(ctx, tenant, fingerprint)
	if err != nil {
		return err
	}

	if !found || identity.SingleUse || identity.PrincipalType != models.PrincipalUser || identity.PrincipalID != person {
		return errKeyRequired()
	}

	now := h.signatures.clock.Now()
	if !identity.Active(now) {
		return echo.NewHTTPError(http.StatusForbidden, "this browser's SSH key expired; remove it in SSH Identities and register the browser again")
	}

	key, _, _, _, err := gossh.ParseAuthorizedKey(identity.Data)
	if err != nil {
		return err
	}

	signature, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || key.Type() != gossh.KeyAlgoED25519 {
		return errBadSignature()
	}

	text := SignedText(req.Method, req.URL.RequestURI(), sentAt, nonce)
	if key.Verify(text, &gossh.Signature{Format: key.Type(), Blob: signature}) != nil {
		return errBadSignature()
	}

	milli, err := strconv.ParseInt(sentAt, 10, 64)
	if err != nil {
		return errBadSignature()
	}

	age := now.Sub(time.UnixMilli(milli))
	if age.Abs() > signatureWindow {
		return echo.NewHTTPError(http.StatusForbidden, "this browser's clock is more than five minutes off; set it right and try again")
	}

	if !h.signatures.spend(encoded, signatureWindow-age+time.Second) {
		return echo.NewHTTPError(http.StatusForbidden, "this request was already used; try again")
	}

	if err := h.service.TouchSSHIdentity(ctx, tenant, fingerprint); err != nil {
		log.WithError(err).WithField("fingerprint", fingerprint).
			Warn("failed to stamp ssh identity last-used; the request proceeds")
	}

	return nil
}
