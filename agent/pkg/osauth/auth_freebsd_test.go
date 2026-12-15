//go:build freebsd

package osauth

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

const testHash = "$6$CMWxpgkq.ZosUW8N$gN/MkheCdS9SsPrFS6oOd/k.TMvY2KHztJE5pDMRdN35zr00dyxQr3pYGM4rtPPduUIrEFCwuB7oVgzDbiMfN."

func masterPasswdLine(username, change, expire string) string {
	return username + ":" + testHash + ":1001:1001::" + change + ":" + expire + ":User:/home/user:/bin/sh\n"
}

func TestAuthUserFromShadowExpiry(t *testing.T) {
	now := time.Unix(1800000000, 0)

	tests := []struct {
		name   string
		change string
		expire string
		want   bool
	}{
		{
			name:   "no change or expire time",
			change: "0",
			expire: "0",
			want:   true,
		},
		{
			name:   "change and expire in the future",
			change: "1800000001",
			expire: "1800000001",
			want:   true,
		},
		{
			name:   "account expired",
			change: "0",
			expire: "1800000000",
			want:   false,
		},
		{
			name:   "password past its change time",
			change: "1800000000",
			expire: "0",
			want:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			masterPasswd := strings.NewReader(masterPasswdLine("user", tt.change, tt.expire))

			assert.Equal(t, tt.want, AuthUserFromShadow("user", "123", masterPasswd, now))
		})
	}
}

func TestAuthUserFromShadowSkipsMalformedLine(t *testing.T) {
	now := time.Unix(1800000000, 0)

	masterPasswd := masterPasswdLine("bad", "0", "never") + masterPasswdLine("good", "0", "0")

	assert.False(t, AuthUserFromShadow("bad", "123", strings.NewReader(masterPasswd), now))
	assert.True(t, AccountExpiredFromShadow("bad", strings.NewReader(masterPasswd), now))
	assert.True(t, AuthUserFromShadow("good", "123", strings.NewReader(masterPasswd), now))
}

func TestAccountExpiredFromShadow(t *testing.T) {
	now := time.Unix(1800000000, 0)

	masterPasswd := masterPasswdLine("expired", "0", "1800000000") +
		masterPasswdLine("changed", "1700000000", "0") +
		masterPasswdLine("active", "0", "1800000001")

	assert.True(t, AccountExpiredFromShadow("expired", strings.NewReader(masterPasswd), now))
	assert.False(t, AccountExpiredFromShadow("changed", strings.NewReader(masterPasswd), now))
	assert.False(t, AccountExpiredFromShadow("active", strings.NewReader(masterPasswd), now))
	assert.False(t, AccountExpiredFromShadow("missing", strings.NewReader(masterPasswd), now))
}

func TestAccountExpiredFromShadowLocked(t *testing.T) {
	now := time.Unix(1800000000, 0)

	masterPasswd := "locked:*LOCKED*" + testHash + ":1001:1001::0:0:User:/home/user:/bin/sh\n" +
		"lockednopassword:*LOCKED**:1002:1002::0:0:User:/home/user:/bin/sh\n" +
		"nopassword:*:1003:1003::0:0:User:/home/user:/bin/sh\n" +
		masterPasswdLine("active", "0", "0")

	assert.True(t, AccountExpiredFromShadow("locked", strings.NewReader(masterPasswd), now))
	assert.True(t, AccountExpiredFromShadow("lockednopassword", strings.NewReader(masterPasswd), now))
	assert.False(t, AccountExpiredFromShadow("nopassword", strings.NewReader(masterPasswd), now))
	assert.False(t, AccountExpiredFromShadow("active", strings.NewReader(masterPasswd), now))

	assert.False(t, AuthUserFromShadow("locked", "123", strings.NewReader(masterPasswd), now))
}

func TestVerifyPasswordHashEmptyHash(t *testing.T) {
	t.Setenv("SHELLHUB_PERMIT_EMPTY_PASSWORDS", "")
	assert.False(t, VerifyPasswordHash("", ""))

	t.Setenv("SHELLHUB_PERMIT_EMPTY_PASSWORDS", "true")
	assert.True(t, VerifyPasswordHash("", ""))
}

func TestVerifyPasswordHashLength(t *testing.T) {
	const (
		longestHash = "$6$CMWxpgkq.ZosUW8N$HyYEbouQ1FM2o/izimcbBLuHv6NgBy7eWdAvF1XMFKvLAl64NmB8ekSTMGLDhoDLUagAJ1FAvqLQapTtjBZuz."
		tooLongHash = "$6$CMWxpgkq.ZosUW8N$PJ6qY604sWj0JhAKJlkx.rsXEX48yLj38PgBqrGnC1nfKgZ7zf692JSc2j3akmvPxOAjgpk4WBwZDPzGhOH9s/"
	)

	assert.True(t, VerifyPasswordHash(longestHash, strings.Repeat("a", maxPasswordLength)))
	assert.False(t, VerifyPasswordHash(tooLongHash, strings.Repeat("a", maxPasswordLength+1)))
}
