package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/tests/environment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

func propertyFilter(t *testing.T, name, operator string, value any) string {
	t.Helper()

	return andFilter(t, query.FilterProperty{Name: name, Operator: operator, Value: value})
}

func andFilter(t *testing.T, properties ...query.FilterProperty) string {
	t.Helper()

	nodes := make([]query.Filter, 0, 2*len(properties))
	for i := range properties {
		if i > 0 {
			nodes = append(nodes, query.Filter{Type: query.FilterTypeOperator, Params: &query.FilterOperator{Name: "and"}})
		}

		nodes = append(nodes, query.Filter{Type: query.FilterTypeProperty, Params: &properties[i]})
	}

	encoded, err := json.Marshal(nodes)
	require.NoError(t, err)

	return base64.RawURLEncoding.EncodeToString(encoded)
}

func refuseLogin(t *testing.T, ctx context.Context, compose *environment.DockerCompose, device *models.Device, username string) string {
	t.Helper()

	before := currentSessions(t, ctx, compose)

	refused := sessionAfter(t, ctx, compose, before, func() {
		dialer := net.Dialer{} //nolint:exhaustruct // the zero dialer is what ssh.Dial uses

		conn, err := dialer.DialContext(ctx, "tcp", compose.SSHAddress())
		require.NoError(t, err)

		defer conn.Close() //nolint:errcheck // the handshake failed, so nothing is left to flush

		_, _, _, err = ssh.NewClientConn(conn, compose.SSHAddress(), &ssh.ClientConfig{ //nolint:exhaustruct // the remaining fields keep their defaults
			User:            loginSSHID(username, device),
			Auth:            []ssh.AuthMethod{ssh.Password("not-the-password")},
			HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // the test stack's host key is ephemeral
		})
		require.Error(t, err)
	})

	return refused.UID
}

func requireSessionsListed(t *testing.T, ctx context.Context, compose *environment.DockerCompose, filter string, want ...string) {
	t.Helper()

	requireSessionsListedBy(t, compose.R(ctx), filter, want...)
}

func requireSessionsListedBy(t *testing.T, request *resty.Request, filter string, want ...string) {
	t.Helper()

	assert.ElementsMatch(t, want, listSessionUIDs(t, request, filter))
}

func listSessionUIDs(t *testing.T, request *resty.Request, filter string) []string {
	t.Helper()

	sessions := []models.Session{}

	resp, err := request.
		SetQueryParams(map[string]string{"filter": filter, "per_page": "100"}).
		SetResult(&sessions).
		Get("/api/sessions")
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode(), resp.String())

	uids := make([]string, 0, len(sessions))
	for _, session := range sessions {
		uids = append(uids, session.UID)
	}

	require.Equal(t, strconv.Itoa(len(uids)), resp.Header().Get("X-Total-Count"))

	return uids
}

func TestSessionList(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	compose := newSSHEnvironment(t, ctx, legacyNamespace)
	_, first := startAcceptedAgent(t, ctx, compose)
	_, second := startAcceptedAgent(t, ctx, compose)
	signer := registerDeviceKey(t, ctx, compose)

	oldest := finishSession(t, ctx, compose, first, signer, "true")
	onSecond := finishSession(t, ctx, compose, second, signer, "true")

	_, opened := openSession(t, ctx, compose, first, signer, "")
	live := opened.UID
	requireSessionActive(t, ctx, compose, live, true)

	t.Run("by device_uid", func(t *testing.T) {
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "device_uid", "eq", first.UID), oldest, live)
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "device_uid", "eq", second.UID), onSecond)
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "device_uid", "ne", first.UID), onSecond)
	})

	t.Run("by active status", func(t *testing.T) {
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "active", "bool", true), live)
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "active", "bool", false), oldest, onSecond)
	})

	t.Run("by closed status", func(t *testing.T) {
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "closed", "bool", true), oldest, onSecond)
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "closed", "bool", false), live)
	})

	t.Run("an operator the field does not take is refused", func(t *testing.T) {
		var refusal responses.Error

		resp, err := compose.R(ctx).
			SetQueryParam("filter", propertyFilter(t, "device_uid", "gt", first.UID)).
			SetError(&refusal).
			Get("/api/sessions")
		require.NoError(t, err)
		require.Equal(t, 400, resp.StatusCode(), resp.String())

		assert.Equal(t, map[string]string{"filter": query.ErrFilterPropertyInvalid.Error()}, refusal.Fields)
	})

	t.Run("newest started first", func(t *testing.T) {
		sessions := []models.Session{}

		resp, err := compose.R(ctx).SetResult(&sessions).Get("/api/sessions")
		require.NoError(t, err)
		require.Equal(t, 200, resp.StatusCode(), resp.String())

		uids := make([]string, 0, len(sessions))
		for i, session := range sessions {
			uids = append(uids, session.UID)

			if i > 0 {
				assert.False(t, session.StartedAt.After(sessions[i-1].StartedAt), "the list is newest first")
			}
		}

		assert.Equal(t, []string{live, onSecond, oldest}, uids)
	})

	refused := refuseLogin(t, ctx, compose, first, "intruder")

	t.Run("by login account", func(t *testing.T) {
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "username", "eq", "intruder"), refused)
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "username", "eq", ShellHubAgentUsername), oldest, onSecond, live)
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "username", "ne", "intruder"), oldest, onSecond, live)
	})

	t.Run("by authentication", func(t *testing.T) {
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "authenticated", "bool", false), refused)
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "authenticated", "bool", true), oldest, onSecond, live)
	})

	t.Run("by recording on an instance that does not record", func(t *testing.T) {
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "recorded", "bool", false), oldest, onSecond, live, refused)
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "recorded", "bool", true))
	})

	t.Run("by start time, bounds excluded", func(t *testing.T) {
		after := getSession(t, ctx, compose, oldest).StartedAt.UTC().Format(time.RFC3339Nano)
		before := getSession(t, ctx, compose, live).StartedAt.UTC().Format(time.RFC3339Nano)

		requireSessionsListed(t, ctx, compose, propertyFilter(t, "started_at", "gt", after), onSecond, live, refused)
		requireSessionsListed(t, ctx, compose, propertyFilter(t, "started_at", "lt", before), oldest, onSecond)
		requireSessionsListed(t, ctx, compose, andFilter(t,
			query.FilterProperty{Name: "started_at", Operator: "gt", Value: after},
			query.FilterProperty{Name: "started_at", Operator: "lt", Value: before},
		), onSecond)
	})

	t.Run("by login account, authentication and start time together", func(t *testing.T) {
		since := getSession(t, ctx, compose, oldest).StartedAt.UTC().Format(time.RFC3339Nano)

		requireSessionsListed(t, ctx, compose, andFilter(t,
			query.FilterProperty{Name: "username", Operator: "eq", Value: "intruder"},
			query.FilterProperty{Name: "authenticated", Operator: "bool", Value: false},
			query.FilterProperty{Name: "started_at", Operator: "gt", Value: since},
		), refused)
		requireSessionsListed(t, ctx, compose, andFilter(t,
			query.FilterProperty{Name: "username", Operator: "eq", Value: ShellHubAgentUsername},
			query.FilterProperty{Name: "authenticated", Operator: "bool", Value: false},
		))
	})

	t.Run("a member of another namespace does not see the matching sessions", func(t *testing.T) {
		compose.NewUser(t, "session-filter-outsider", "session-filter-outsider@shellhub.io", ShellHubPassword)
		compose.NewNamespace(t, "session-filter-outsider", "filterspace", uuid.Generate())
		outsider := compose.AuthUser(t, "session-filter-outsider", ShellHubPassword)

		requireSessionsListedBy(t, asBearer(t, compose, outsider.Token), propertyFilter(t, "username", "eq", "intruder"))
	})

	t.Run("a value the field cannot compare is refused", func(t *testing.T) {
		cases := []struct {
			description string
			filter      string
		}{
			{"eq on a boolean column", propertyFilter(t, "authenticated", "eq", "true")},
			{"a bool value that is not a boolean", propertyFilter(t, "recorded", "bool", "maybe")},
			{"a start time that is not RFC 3339", propertyFilter(t, "started_at", "gt", "yesterday")},
			{"a start time given as a number", propertyFilter(t, "started_at", "gt", 1795737600)},
			{"a start time before year one", propertyFilter(t, "started_at", "gt", "0000-06-01T00:00:00Z")},
			{"a substring search on the login account", propertyFilter(t, "username", "contains", "intr")},
		}

		for _, tc := range cases {
			t.Run(tc.description, func(t *testing.T) {
				var refusal responses.Error

				resp, err := compose.R(ctx).
					SetQueryParam("filter", tc.filter).
					SetError(&refusal).
					Get("/api/sessions")
				require.NoError(t, err)
				require.Equal(t, 400, resp.StatusCode(), resp.String())

				assert.Equal(t, map[string]string{"filter": query.ErrFilterPropertyInvalid.Error()}, refusal.Fields)
			})
		}
	})
}
