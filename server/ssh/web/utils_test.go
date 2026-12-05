package web

import (
	"testing"

	"github.com/shellhub-io/shellhub/server/ssh/pkg/magickey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPasswordRoundTripsThroughTheProcessKey(t *testing.T) {
	creds := &Credentials{Password: "secret"} //nolint:exhaustruct // only the password is encrypted

	require.NoError(t, creds.encryptPassword(magickey.AEAD()))
	assert.NotContains(t, creds.Password, "secret")

	require.NoError(t, creds.decryptPassword(magickey.AEAD()))
	assert.Equal(t, "secret", creds.Password)
}

func TestPasswordEncryptionUsesAFreshNonceEachTime(t *testing.T) {
	first := &Credentials{Password: "secret"}  //nolint:exhaustruct // only the password is encrypted
	second := &Credentials{Password: "secret"} //nolint:exhaustruct // only the password is encrypted

	require.NoError(t, first.encryptPassword(magickey.AEAD()))
	require.NoError(t, second.encryptPassword(magickey.AEAD()))

	assert.NotEqual(t, first.Password, second.Password)
}

func TestPasswordDecryptionRefusesAChangedCiphertext(t *testing.T) {
	creds := &Credentials{Password: "secret"} //nolint:exhaustruct // only the password is encrypted
	require.NoError(t, creds.encryptPassword(magickey.AEAD()))

	last := creds.Password[len(creds.Password)-1]
	flipped := byte('0')
	if last == '0' {
		flipped = '1'
	}
	creds.Password = creds.Password[:len(creds.Password)-1] + string(flipped)

	assert.Error(t, creds.decryptPassword(magickey.AEAD()))
}
