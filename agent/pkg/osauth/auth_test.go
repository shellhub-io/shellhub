//go:build !freebsd

package osauth

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerifyPasswordHash(t *testing.T) {
	tests := []struct {
		name     string
		hash     string
		password string
		want     bool
	}{
		{
			name:     "sha512 correct",
			hash:     "$6$CMWxpgkq.ZosUW8N$gN/MkheCdS9SsPrFS6oOd/k.TMvY2KHztJE5pDMRdN35zr00dyxQr3pYGM4rtPPduUIrEFCwuB7oVgzDbiMfN.",
			password: "123",
			want:     true,
		},
		{
			name:     "sha512 incorrect",
			hash:     "$6$CMWxpgkq.ZosUW8N$gN/MkheCdS9SsPrFS6oOd/k.TMvY2KHztJE5pDMRdN35zr00dyxQr3pYGM4rtPPduUIrEFCwuB7oVgzDbiMfN.",
			password: "test",
			want:     false,
		},
		{
			name:     "sha512 longest password",
			hash:     "$6$CMWxpgkq.ZosUW8N$HyYEbouQ1FM2o/izimcbBLuHv6NgBy7eWdAvF1XMFKvLAl64NmB8ekSTMGLDhoDLUagAJ1FAvqLQapTtjBZuz.",
			password: strings.Repeat("a", maxPasswordLength),
			want:     true,
		},
		{
			name:     "sha512 password too long",
			hash:     "$6$CMWxpgkq.ZosUW8N$PJ6qY604sWj0JhAKJlkx.rsXEX48yLj38PgBqrGnC1nfKgZ7zf692JSc2j3akmvPxOAjgpk4WBwZDPzGhOH9s/",
			password: strings.Repeat("a", maxPasswordLength+1),
			want:     false,
		},
		{
			name:     "md5 correct",
			hash:     "$1$YW4a91HG$31CtH9bzW/oyJ1VOD.H/d/",
			password: "test",
			want:     true,
		},
		{
			name:     "yescrypt correct",
			hash:     "$y$j9T$AAt9R641xPvCI9nXw1HHW/$nCv3bckjDEC9Q5ahIEpyXVNGZhySye/ZdjxNxTY5ttB",
			password: "password",
			want:     true,
		},
		{
			name:     "yescrypt incorrect",
			hash:     "$y$j9T$AAt9R641xPvCI9nXw1HHW/$nCv3bckjDEC9Q5ahIEpyXVNGZhySye/ZdjxNxTY5ttB",
			password: "wrong-password",
			want:     false,
		},
		{
			name:     "empty hash",
			hash:     "",
			password: "any",
			want:     false,
		},
		{
			name:     "special marker bang",
			hash:     "!",
			password: "pass",
			want:     false,
		},
		{
			name:     "special marker star",
			hash:     "*",
			password: "pass",
			want:     false,
		},
		{
			name:     "locked prefix",
			hash:     "!$6$blah",
			password: "pass",
			want:     false,
		},
		{
			name:     "unsupported algo",
			hash:     "$z$invalid$hash",
			password: "pass",
			want:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := VerifyPasswordHash(tt.hash, tt.password)
			assert.Equal(t, tt.want, got)
		})
	}
}

//nolint:gosec // a passwd file with no password in it
const passwd = `root:x:0:0:root:/root:/bin/bash
daemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin
bin:x:2:2:bin:/bin:/usr/sbin/nologin
sys:x:3:3:sys:/dev:/usr/sbin/nologin
sync:x:4:65534:sync:/bin:/bin/sync
nobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin
user1:x:1000:1000:User One:/home/user1:/bin/bash
user2:x:1001:1001:User Two:/home/user2:/bin/sh`

func TestPasswdReader(t *testing.T) {
	reader := strings.NewReader(passwd)

	users, err := parsePasswdReader(reader)
	require.NoError(t, err)
	assert.Len(t, users, 8)

	tests := []struct {
		name     string
		username string
		want     struct {
			Password string
			UID      uint32
			GID      uint32
			Shell    string
		}
	}{
		{
			name:     "root user",
			username: "root",
			want: struct {
				Password string
				UID      uint32
				GID      uint32
				Shell    string
			}{
				Password: "x",
				UID:      0,
				GID:      0,
				Shell:    "/bin/bash",
			},
		},
		{
			name:     "user1",
			username: "user1",
			want: struct {
				Password string
				UID      uint32
				GID      uint32
				Shell    string
			}{
				Password: "x",
				UID:      1000,
				GID:      1000,
				Shell:    "/bin/bash",
			},
		},
		{
			name:     "user2",
			username: "user2",
			want: struct {
				Password string
				UID      uint32
				GID      uint32
				Shell    string
			}{
				Password: "x",
				UID:      1001,
				GID:      1001,
				Shell:    "/bin/sh",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user, ok := users[tt.username]
			assert.True(t, ok)
			assert.Equal(t, tt.want.Password, user.Password)
			assert.Equal(t, tt.want.UID, user.UID)
			assert.Equal(t, tt.want.GID, user.GID)
			assert.Equal(t, tt.want.Shell, user.Shell)
		})
	}
}

const testHash = "$6$CMWxpgkq.ZosUW8N$gN/MkheCdS9SsPrFS6oOd/k.TMvY2KHztJE5pDMRdN35zr00dyxQr3pYGM4rtPPduUIrEFCwuB7oVgzDbiMfN."

func today(days int64) time.Time {
	return time.Unix(days*secondsPerDay+12*60*60, 0).UTC()
}

func TestAuthUserFromShadowAging(t *testing.T) {
	now := today(20000)

	tests := []struct {
		name     string
		aging    string
		password string
		want     bool
	}{
		{
			name:     "aging disabled",
			aging:    "::::::",
			password: "123",
			want:     true,
		},
		{
			name:     "aging fields blank with spaces",
			aging:    " : : : : : : ",
			password: "123",
			want:     true,
		},
		{
			name:     "within password maximum",
			aging:    "19990:0:99999:7:::",
			password: "123",
			want:     true,
		},
		{
			name:     "account expires tomorrow",
			aging:    "19990:0:99999:7::20001:",
			password: "123",
			want:     true,
		},
		{
			name:     "account expires today",
			aging:    "19990:0:99999:7::20000:",
			password: "123",
			want:     false,
		},
		{
			name:     "account expired",
			aging:    "19990:0:99999:7::19999:",
			password: "123",
			want:     false,
		},
		{
			name:     "account expired on epoch day zero",
			aging:    "19990:0:99999:7::0:",
			password: "123",
			want:     false,
		},
		{
			name:     "negative expire disables expiry",
			aging:    "19990:0:99999:7::-5:",
			password: "123",
			want:     true,
		},
		{
			name:     "password one day before maximum",
			aging:    "19911:0:90:7:::",
			password: "123",
			want:     true,
		},
		{
			name:     "password reaches maximum today",
			aging:    "19910:0:90:7:::",
			password: "123",
			want:     false,
		},
		{
			name:     "password aged out and inactive",
			aging:    "19900:0:90:7:5::",
			password: "123",
			want:     false,
		},
		{
			name:     "maximum set without last change",
			aging:    ":0:90:7:::",
			password: "123",
			want:     true,
		},
		{
			name:     "password change forced",
			aging:    "0:0:99999:7:::",
			password: "123",
			want:     false,
		},
		{
			name:     "last change in the future",
			aging:    "20010:0:5:7:::",
			password: "123",
			want:     true,
		},
		{
			name:     "wrong password on valid account",
			aging:    "19990:0:99999:7:::",
			password: "wrong",
			want:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shadow := strings.NewReader("user:" + testHash + ":" + tt.aging + "\n")

			assert.Equal(t, tt.want, AuthUserFromShadow("user", tt.password, shadow, now))
		})
	}
}

func TestAuthUserFromShadowSkipsMalformedLine(t *testing.T) {
	now := today(20000)

	shadow := "bad:" + testHash + ":19990:0:99999:7::never:\n" +
		"good:" + testHash + ":19990:0:99999:7:::\n"

	assert.False(t, AuthUserFromShadow("bad", "123", strings.NewReader(shadow), now))
	assert.True(t, AccountExpiredFromShadow("bad", strings.NewReader(shadow), now))
	assert.True(t, AuthUserFromShadow("good", "123", strings.NewReader(shadow), now))
}

func TestAccountExpiredFromShadow(t *testing.T) {
	now := today(20000)

	tests := []struct {
		name     string
		shadow   string
		username string
		want     bool
	}{
		{
			name:     "account not expired",
			shadow:   "user:*:19990:0:99999:7::20001:\n",
			username: "user",
			want:     false,
		},
		{
			name:     "account expired",
			shadow:   "user:*:19990:0:99999:7::20000:\n",
			username: "user",
			want:     true,
		},
		{
			name:     "forced password change does not expire the account",
			shadow:   "user:*:0:0:90:7:::\n",
			username: "user",
			want:     false,
		},
		{
			name:     "aged-out password does not expire the account",
			shadow:   "user:*:19000:0:90:7:::\n",
			username: "user",
			want:     false,
		},
		{
			name:     "aged-out password on the last day of the inactivity period",
			shadow:   "user:*:19906:0:90:7:5::\n",
			username: "user",
			want:     false,
		},
		{
			name:     "inactivity period ends today",
			shadow:   "user:*:19905:0:90:7:5::\n",
			username: "user",
			want:     true,
		},
		{
			name:     "inactivity period over",
			shadow:   "user:*:19000:0:90:7:5::\n",
			username: "user",
			want:     true,
		},
		{
			name:     "password one day before maximum with an inactivity period of zero",
			shadow:   "user:*:19911:0:90:7:0::\n",
			username: "user",
			want:     false,
		},
		{
			name:     "password reaches maximum today with an inactivity period of zero",
			shadow:   "user:*:19910:0:90:7:0::\n",
			username: "user",
			want:     true,
		},
		{
			name:     "inactivity period without a password maximum",
			shadow:   "user:*:19000:0::7:5::\n",
			username: "user",
			want:     false,
		},
		{
			name:     "inactivity period without a last change",
			shadow:   "user:*::0:90:7:5::\n",
			username: "user",
			want:     false,
		},
		{
			name:     "inactivity period with a forced password change",
			shadow:   "user:*:0:0:90:7:5::\n",
			username: "user",
			want:     false,
		},
		{
			name:     "inactivity period with the last change in the future",
			shadow:   "user:*:20010:0:5:7:0::\n",
			username: "user",
			want:     false,
		},
		{
			name:     "account without an entry",
			shadow:   "other:*:19990:0:99999:7::19000:\n",
			username: "user",
			want:     false,
		},
		{
			name:     "account line with the wrong field count",
			shadow:   "user:*\n",
			username: "user",
			want:     true,
		},
		{
			name:     "account line with a malformed expire field",
			shadow:   "user:*:19990:0:99999:7::20000x:\n",
			username: "user",
			want:     true,
		},
		{
			name:     "malformed line shadows a later valid one",
			shadow:   "user:*:19990:0:99999:7::20000x:\nuser:*:19990:0:99999:7:::\n",
			username: "user",
			want:     true,
		},
		{
			name:     "another account's line is malformed",
			shadow:   "other:*\nuser:*:19990:0:99999:7:::\n",
			username: "user",
			want:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, AccountExpiredFromShadow(tt.username, strings.NewReader(tt.shadow), now))
		})
	}
}

func TestParseErrorsDoNotEchoFileContent(t *testing.T) {
	const poison = "SUPERSECRET-injected-by-a-hostile-image"

	tests := []struct {
		name     string
		data     string
		parse    func(io.Reader) error
		wantLine string
	}{
		{
			name: "passwd uid field",
			data: "root:x:0:0:root:/root:/bin/bash\nbad:x:" + poison + ":0::/:/bin/sh\n",
			parse: func(r io.Reader) error {
				_, err := parsePasswdReader(r)

				return err
			},
			wantLine: "passwd line 2",
		},
		{
			name: "passwd gid field",
			data: "bad:x:0:" + poison + "::/:/bin/sh\n",
			parse: func(r io.Reader) error {
				_, err := parsePasswdReader(r)

				return err
			},
			wantLine: "passwd line 1",
		},
		{
			name: "passwd field count",
			data: "bad:x:0:0:" + poison + "\n",
			parse: func(r io.Reader) error {
				_, err := parsePasswdReader(r)

				return err
			},
			wantLine: "passwd line 1",
		},
		{
			name: "group gid field",
			data: "root:x:0:root\nbad:x:" + poison + ":member\n",
			parse: func(r io.Reader) error {
				_, err := parseGroupReader(r)

				return err
			},
			wantLine: "group line 2",
		},
		{
			name: "shadow field count",
			data: "bad:" + poison + "\n",
			parse: func(r io.Reader) error {
				line, err := io.ReadAll(r)
				if err != nil {
					return err
				}

				_, err = parseShadowLine(string(line))

				return err
			},
			wantLine: "wrong number of fields",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.parse(strings.NewReader(tt.data))

			require.Error(t, err)
			assert.NotContains(t, err.Error(), poison)
			assert.Contains(t, err.Error(), tt.wantLine)
		})
	}
}
