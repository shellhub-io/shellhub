package agentd

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	log "github.com/sirupsen/logrus"
)

// ErrPairingExpired is returned by [AwaitPairing] when the pairing code expires before the device
// is accepted.
var ErrPairingExpired = errors.New("the pairing code expired before the device was accepted")

// AwaitPairing calls status every interval until it reports the device accepted, and returns the
// tenant it was accepted into. The code expires expiresIn seconds after clk's current time, and
// each pending status that reports the seconds it has left moves that deadline, so the wait lasts
// as long as the server renews the code. A status from a server that reports none, or a failed
// status call, which is logged, leaves the deadline where it was.
//
// Every status call receives ctx, so a call blocked on an unreachable server ends when ctx does.
// It returns [ErrPairingExpired] once clk passes the deadline, and ctx's error when ctx ends first.
// A status call that fails because ctx ended is not logged, and one that reports the device
// accepted as ctx ends still returns the tenant, so an acceptance is never lost to a stop.
func AwaitPairing(ctx context.Context, clk clock.Clock, interval time.Duration, expiresIn int, status func(context.Context) (*models.DevicePairingStatus, error)) (string, error) {
	deadline := clk.Now().Add(time.Duration(expiresIn) * time.Second)

	for clk.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(interval):
		}

		current, err := status(ctx)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", ctxErr
			}

			log.WithError(err).Warn("Failed to get the pairing status")

			continue
		}

		if current.Status == models.DeviceStatusAccepted && current.TenantID != "" {
			return current.TenantID, nil
		}

		if current.ExpiresIn > 0 {
			deadline = clk.Now().Add(time.Duration(current.ExpiresIn) * time.Second)
		}
	}

	return "", ErrPairingExpired
}

// PairingWaitNote says how long a pairing code stays valid, for the line printed while waiting. It
// asks status once: a pending status that reports the seconds left comes from a server that renews
// the code while the agent polls, and the note says so without naming a deadline, since how long
// the server keeps renewing is the server's to decide and [AwaitPairing] reports when it stops. A
// status without them, or a failed call, gets the minutes from expiresIn, the seconds the server
// gave at creation. The status call receives ctx, and a call that ctx ends counts as a failed one.
func PairingWaitNote(ctx context.Context, expiresIn int, status func(context.Context) (*models.DevicePairingStatus, error)) string {
	if current, err := status(ctx); err == nil && current.ExpiresIn > 0 {
		return "the server renews the code while this waits"
	}

	return fmt.Sprintf("code expires in %d minutes", expiresIn/60)
}

// AwaitAcceptanceAfterExpiry waits for a device whose own pairing code expired, every interval,
// until it learns its tenant, and returns it. It takes the tenant readTenant finds on disk, which
// an interactive `pair` persists, or else asks pairing for the device's pairing again: the server
// answers with the code another `pair` minted for the same key while it is pending, and with the
// tenant once someone accepted it, so a code handed to a program with `pair -o json` still reaches
// the running agent. A failed pairing request is logged and retried. It returns ctx's error when
// ctx ends first.
func AwaitAcceptanceAfterExpiry(ctx context.Context, interval time.Duration, readTenant func() (string, error), pairing func(context.Context) (*models.DevicePairing, error)) (string, error) {
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(interval):
		}

		if tenant, err := readTenant(); err == nil && tenant != "" {
			return tenant, nil
		}

		current, err := pairing(ctx)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", ctxErr
			}

			log.WithError(err).Warn("Failed to ask for the pairing again")

			continue
		}

		if current.Status == models.DeviceStatusAccepted && current.TenantID != "" {
			return current.TenantID, nil
		}
	}
}
