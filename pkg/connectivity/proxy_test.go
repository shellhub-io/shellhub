package connectivity

import (
	"errors"
	"net/url"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/proxy"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProxyFailures(t *testing.T) {
	proxyURL := &url.URL{Scheme: "http", Host: "proxy.example:3128", User: url.UserPassword("alice", "xxxxx")}

	unreachable := &proxy.Error{Proxy: proxyURL, Kind: proxy.Unreachable, Err: errors.New("connection refused")}
	refused := &proxy.Error{Proxy: proxyURL, Kind: proxy.Refused, Status: 407, Err: errors.New("407 Proxy Authentication Required")}

	reports := []struct {
		name   string
		report func(logrus.FieldLogger, int, error)
	}{
		{"Lost", Lost},
		{"Refused", Refused},
	}

	cases := []struct {
		description string
		err         error
		message     string
		levels      map[int]logrus.Level
	}{
		{
			description: "an unreachable proxy warns once",
			err:         unreachable,
			message:     "Cannot reach the proxy, retrying until it answers",
			levels:      map[int]logrus.Level{1: logrus.WarnLevel, 2: logrus.DebugLevel, 11: logrus.DebugLevel, 21: logrus.DebugLevel},
		},
		{
			description: "a proxy refusal comes back every tenth attempt",
			err:         refused,
			message:     "The proxy refused the connection, retrying",
			levels:      map[int]logrus.Level{1: logrus.WarnLevel, 2: logrus.DebugLevel, 10: logrus.DebugLevel, 11: logrus.WarnLevel, 12: logrus.DebugLevel, 21: logrus.WarnLevel},
		},
		{
			description: "a wrapped proxy error is still a proxy error",
			err:         errors.Join(errors.New("Get \"https://cloud.shellhub.io/info\""), refused),
			message:     "The proxy refused the connection, retrying",
			levels:      map[int]logrus.Level{1: logrus.WarnLevel, 2: logrus.DebugLevel, 11: logrus.WarnLevel},
		},
	}

	for _, report := range reports {
		for _, tc := range cases {
			t.Run(report.name+": "+tc.description, func(t *testing.T) {
				for attempt, level := range tc.levels {
					backend, hook := logtest.NewNullLogger()
					backend.SetLevel(logrus.DebugLevel)

					report.report(backend, attempt, tc.err)

					entry := hook.LastEntry()
					require.NotNil(t, entry)

					assert.Equal(t, tc.message, entry.Message)
					assert.Equal(t, level, entry.Level, "attempt %d", attempt)
					assert.Equal(t, attempt, entry.Data["attempt"])
					assert.Equal(t, "http://alice:xxxxx@proxy.example:3128", entry.Data["proxy"])
					assert.Equal(t, tc.err, entry.Data[logrus.ErrorKey])
				}
			})
		}
	}
}

func TestOtherErrorsKeepTheirMessages(t *testing.T) {
	backend, hook := logtest.NewNullLogger()
	backend.SetLevel(logrus.DebugLevel)

	Lost(backend, 1, errors.New("no such host"))
	Refused(backend, 1, errors.New("the server answered 404 Not Found"))

	entries := hook.AllEntries()
	require.Len(t, entries, 2)
	assert.Equal(t, "Cannot reach the server, retrying until it answers", entries[0].Message)
	assert.Equal(t, "Cannot authorize the device, retrying until the server accepts it", entries[1].Message)

	for _, entry := range entries {
		assert.NotContains(t, entry.Data, "proxy")
	}
}
