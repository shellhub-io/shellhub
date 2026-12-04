package web

import (
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPasswordRoundTripsThroughTheProcessKey(t *testing.T) {
	creds := &Credentials{Password: "secret"}

	require.NoError(t, creds.encryptPassword())
	assert.NotContains(t, creds.Password, hex.EncodeToString([]byte("secret")))

	require.NoError(t, creds.decryptPassword())
	assert.Equal(t, "secret", creds.Password)
}

func TestPasswordDecryptionRefusesAChangedCiphertext(t *testing.T) {
	creds := &Credentials{Password: "secret"}
	require.NoError(t, creds.encryptPassword())

	last := creds.Password[len(creds.Password)-1]
	flipped := byte('0')
	if last == '0' {
		flipped = '1'
	}
	creds.Password = creds.Password[:len(creds.Password)-1] + string(flipped)

	assert.Error(t, creds.decryptPassword())
}
