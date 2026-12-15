package exec

import (
	"errors"
	"fmt"
	"io"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/server/ssh/pkg/banner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func TestCappedBufferKeepsTheLimitAndReportsAFullWrite(t *testing.T) {
	buffer := &cappedBuffer{limit: 4}

	n, err := buffer.Write([]byte("abcd"))
	require.NoError(t, err)
	assert.Equal(t, 4, n)
	assert.False(t, buffer.truncated, "output that exactly fills the cap lost nothing")

	n, err = buffer.Write([]byte("ef"))

	require.NoError(t, err)
	assert.Equal(t, 2, n, "a short write would abort the stream copy, so the writer is told it all landed")
	assert.Equal(t, "abcd", buffer.String())
	assert.True(t, buffer.truncated, "dropped bytes are reported, so the caller knows the output was cut")

	n, err = buffer.Write([]byte("ghi"))

	require.NoError(t, err)
	assert.Equal(t, 3, n)
	assert.Equal(t, "abcd", buffer.String(), "writes past the limit are dropped, not appended")
}

func TestExitCodeSeparatesAFailedCommandFromAFailedRun(t *testing.T) {
	code, err := exitCode(nil)
	require.NoError(t, err)
	assert.Equal(t, 0, code)

	code, err = exitCode(assertAnError{})
	require.ErrorIs(t, err, ErrSession, "a command that ended without an exit status lost its session")
	assert.Equal(t, 0, code)
}

func TestSignalNumberMapsWhatAShellWouldReport(t *testing.T) {
	assert.Equal(t, 9, signalNumber(string(gossh.SIGKILL)))
	assert.Equal(t, 15, signalNumber(string(gossh.SIGTERM)))
	assert.Equal(t, 0, signalNumber("NOPE"), "an unknown signal reports nothing rather than a wrong number")
}

func TestEphemeralSignerIsFreshEveryRun(t *testing.T) {
	first, err := ephemeralSigner()
	require.NoError(t, err)

	second, err := ephemeralSigner()
	require.NoError(t, err)

	assert.NotEqual(t,
		gossh.FingerprintSHA256(first.PublicKey()),
		gossh.FingerprintSHA256(second.PublicKey()),
		"a reused key would be a standing credential, which is what this design avoids")
}

type assertAnError struct{}

func (assertAnError) Error() string { return "the connection dropped" }

func TestErrorForBannerNamesTheGateThatRefused(t *testing.T) {
	authFailed := errors.New("ssh: handshake failed: ssh: unable to authenticate, attempted methods [none publickey], no supported methods remain")

	require.ErrorIs(t, errorForBanner(banner.KindAccessDenied, authFailed), ErrNoPolicy)
	require.ErrorIs(t, errorForBanner(banner.KindReauthRequired, authFailed), ErrReauthRequired)
	require.ErrorIs(t, errorForBanner(banner.KindConnectionFailed, authFailed), ErrUnreachable)
	require.ErrorIs(t, errorForBanner(banner.KindNone, authFailed), ErrDeviceRefused,
		"an authorized login refused with no banner was refused by the device itself")
	require.ErrorIs(t, errorForBanner(banner.KindNone, io.EOF), ErrUnreachable,
		"a handshake that broke off refused nothing, so it is not blamed on the device's users")
	require.ErrorIs(t, errorForBanner(banner.KindNone, &net.OpError{Op: "dial", Err: errors.New("connection refused")}), ErrUnreachable,
		"a gateway that could not be dialled refused nothing either")
}

func TestRequestBoundsMatchTheLimitsTheHandlersEnforce(t *testing.T) {
	cases := []struct {
		request any
		field   string
		bound   string
	}{
		{openRequest{}, "Intent", fmt.Sprintf("max=%d", MaxIntent)},
		{execRequest{}, "Command", fmt.Sprintf("max=%d", MaxCommand)},
		{execRequest{}, "TimeoutSeconds", fmt.Sprintf("max=%d", int(MaxTimeout/time.Second))},
	}

	for _, tc := range cases {
		t.Run(tc.field, func(t *testing.T) {
			field, ok := reflect.TypeOf(tc.request).FieldByName(tc.field)
			require.True(t, ok)
			assert.Contains(t, strings.Split(field.Tag.Get("validate"), ","), tc.bound)
		})
	}
}
