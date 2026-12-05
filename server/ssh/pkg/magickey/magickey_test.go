package magickey

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAEADIsOneKeyForTheProcess(t *testing.T) {
	sealed := AEAD().Seal(nil, nil, []byte("secret"), nil) //nolint:gosec // G407: NewGCMWithRandomNonce draws the nonce itself and requires a nil one

	opened, err := AEAD().Open(nil, nil, sealed, nil)
	require.NoError(t, err)
	assert.Equal(t, "secret", string(opened))
}

func TestAEADSealsWithAFreshNonce(t *testing.T) {
	first := AEAD().Seal(nil, nil, []byte("secret"), nil)  //nolint:gosec // G407: NewGCMWithRandomNonce draws the nonce itself and requires a nil one
	second := AEAD().Seal(nil, nil, []byte("secret"), nil) //nolint:gosec // G407: NewGCMWithRandomNonce draws the nonce itself and requires a nil one

	assert.NotEqual(t, first, second)
}
