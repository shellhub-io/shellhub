package agentd

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAwaitPairing(t *testing.T) {
	start := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)

	pending := func(expiresIn int) *models.DevicePairingStatus {
		return &models.DevicePairingStatus{Status: models.DeviceStatusPending, ExpiresIn: expiresIn}
	}

	accepted := &models.DevicePairingStatus{Status: models.DeviceStatusAccepted, TenantID: "tenant1"}

	cases := []struct {
		description string
		expiresIn   int
		polls       []*models.DevicePairingStatus
		expected    string
		expectedErr error
	}{
		{
			description: "returns the tenant once the device is accepted",
			expiresIn:   600,
			polls:       []*models.DevicePairingStatus{pending(600), accepted},
			expected:    "tenant1",
		},
		{
			description: "keeps waiting past the first deadline while the server renews the code",
			expiresIn:   600,
			polls:       []*models.DevicePairingStatus{pending(600), pending(600), pending(600), accepted},
			expected:    "tenant1",
		},
		{
			description: "keeps waiting through a failed poll",
			expiresIn:   600,
			polls:       []*models.DevicePairingStatus{nil, accepted},
			expected:    "tenant1",
		},
		{
			description: "fails once the server stops renewing the code",
			expiresIn:   600,
			polls:       []*models.DevicePairingStatus{pending(600), pending(300), pending(0), pending(0), pending(0)},
			expectedErr: ErrPairingExpired,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(tt *testing.T) {
			clk := clock.NewFixed(start)

			polls := 0
			status := func(context.Context) (*models.DevicePairingStatus, error) {
				clk.Advance(5 * time.Minute)

				if polls >= len(tc.polls) {
					return pending(0), nil
				}

				poll := tc.polls[polls]
				polls++

				if poll == nil {
					return nil, errors.New("server unreachable")
				}

				return poll, nil
			}

			tenant, err := AwaitPairing(context.Background(), clk, time.Millisecond, tc.expiresIn, status)
			require.ErrorIs(tt, err, tc.expectedErr)
			assert.Equal(tt, tc.expected, tenant)
		})
	}
}

func TestAwaitPairingEndsABlockedStatusCallWhenItsContextEnds(t *testing.T) {
	logs := logtest.NewGlobal()
	defer logs.Reset()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	called := make(chan struct{})
	status := func(statusCtx context.Context) (*models.DevicePairingStatus, error) {
		close(called)
		<-statusCtx.Done()

		return nil, statusCtx.Err()
	}

	type result struct {
		tenant string
		err    error
	}

	returned := make(chan result, 1)
	go func() {
		tenant, err := AwaitPairing(ctx, clock.NewFixed(time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)), time.Millisecond, 600, status)
		returned <- result{tenant, err}
	}()

	<-called
	cancel()

	select {
	case got := <-returned:
		require.ErrorIs(t, got.err, context.Canceled)
		assert.Empty(t, got.tenant)
		assert.Empty(t, logs.AllEntries(), "a stop was logged as a failed poll")
	case <-time.After(2 * time.Second):
		t.Fatal("the status call never saw its context end")
	}
}

func TestAwaitPairingKeepsAnAcceptanceThatArrivesAsItsContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	status := func(context.Context) (*models.DevicePairingStatus, error) {
		cancel()

		return &models.DevicePairingStatus{Status: models.DeviceStatusAccepted, TenantID: "tenant1"}, nil
	}

	tenant, err := AwaitPairing(ctx, clock.NewFixed(time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)), time.Millisecond, 600, status)
	require.NoError(t, err)
	assert.Equal(t, "tenant1", tenant)
}

func TestPairingWaitNote(t *testing.T) {
	cases := []struct {
		description string
		status      func(context.Context) (*models.DevicePairingStatus, error)
		expected    string
	}{
		{
			description: "says the server renews the code, without a deadline, when it does",
			status: func(context.Context) (*models.DevicePairingStatus, error) {
				return &models.DevicePairingStatus{Status: models.DeviceStatusPending, ExpiresIn: 600}, nil
			},
			expected: "the server renews the code while this waits",
		},
		{
			description: "gives the deadline from creation when the server does not renew",
			status: func(context.Context) (*models.DevicePairingStatus, error) {
				return &models.DevicePairingStatus{Status: models.DeviceStatusPending}, nil
			},
			expected: "code expires in 10 minutes",
		},
		{
			description: "gives the deadline from creation when the status cannot be read",
			status: func(context.Context) (*models.DevicePairingStatus, error) {
				return nil, errors.New("unreachable")
			},
			expected: "code expires in 10 minutes",
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(tt *testing.T) {
			assert.Equal(tt, tc.expected, PairingWaitNote(context.Background(), 600, tc.status))
		})
	}
}

func TestAwaitAcceptanceAfterExpiry(t *testing.T) {
	pending := &models.DevicePairing{Status: models.DeviceStatusPending, Code: "Y9BD55MV"}      //nolint:exhaustruct // a pending pairing has a code and no tenant
	accepted := &models.DevicePairing{Status: models.DeviceStatusAccepted, TenantID: "tenant1"} //nolint:exhaustruct // an accepted pairing has a tenant and no code

	t.Run("learns its tenant from a code someone else minted and had accepted", func(t *testing.T) {
		answers := []*models.DevicePairing{pending, pending, accepted}
		pairings := 0

		tenant, err := AwaitAcceptanceAfterExpiry(context.Background(), time.Millisecond,
			func() (string, error) { return "", nil },
			func(context.Context) (*models.DevicePairing, error) {
				answer := answers[pairings]
				pairings++

				return answer, nil
			})

		require.NoError(t, err)
		assert.Equal(t, "tenant1", tenant)
		assert.Equal(t, 3, pairings)
	})

	t.Run("takes the tenant a pair run persisted", func(t *testing.T) {
		tenant, err := AwaitAcceptanceAfterExpiry(context.Background(), time.Millisecond,
			func() (string, error) { return "tenant2", nil },
			func(context.Context) (*models.DevicePairing, error) {
				t.Fatal("no pairing is asked for once the tenant is on disk")

				return nil, nil
			})

		require.NoError(t, err)
		assert.Equal(t, "tenant2", tenant)
	})

	t.Run("keeps waiting through a failed pairing request", func(t *testing.T) {
		calls := 0

		tenant, err := AwaitAcceptanceAfterExpiry(context.Background(), time.Millisecond,
			func() (string, error) { return "", nil },
			func(context.Context) (*models.DevicePairing, error) {
				calls++
				if calls == 1 {
					return nil, errors.New("server unreachable")
				}

				return accepted, nil
			})

		require.NoError(t, err)
		assert.Equal(t, "tenant1", tenant)
	})

	t.Run("ends with its context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := AwaitAcceptanceAfterExpiry(ctx, time.Hour,
			func() (string, error) { return "", nil },
			func(context.Context) (*models.DevicePairing, error) { return pending, nil })

		require.ErrorIs(t, err, context.Canceled)
	})
}
