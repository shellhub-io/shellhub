package magickey

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenReadsWhatSealSealed(t *testing.T) {
	opened, err := Open(Seal([]byte("secret")))
	require.NoError(t, err)
	assert.Equal(t, "secret", string(opened))
}

func TestSealUsesAFreshNonceEachTime(t *testing.T) {
	first := Seal([]byte("secret"))
	second := Seal([]byte("secret"))

	assert.NotEqual(t, first, second)
}

func TestOpenRefusesAChangedValue(t *testing.T) {
	sealed := Seal([]byte("secret"))
	sealed[len(sealed)-1] ^= 1

	_, err := Open(sealed)
	assert.Error(t, err)
}
