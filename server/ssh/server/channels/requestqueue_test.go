package channels

import (
	"slices"
	"sync"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

const unansweredRequestType = "unanswered@test"

type unansweringEnd struct {
	*fakeChannel

	answer chan struct{}

	mu   sync.Mutex
	sent []string
}

func newUnansweringEnd() *unansweringEnd {
	return &unansweringEnd{fakeChannel: newFakeChannel(), answer: make(chan struct{})} //nolint:exhaustruct // mu and sent start at their zero values
}

func (e *unansweringEnd) SendRequest(name string, _ bool, _ []byte) (bool, error) {
	e.mu.Lock()
	e.sent = append(e.sent, name)
	e.mu.Unlock()

	if name == unansweredRequestType {
		<-e.answer
	}

	return true, nil
}

func (e *unansweringEnd) received() []string {
	e.mu.Lock()
	defer e.mu.Unlock()

	return slices.Clone(e.sent)
}

type closeRecordingConn struct {
	gossh.Conn

	closed chan struct{}
	once   sync.Once
}

func (c *closeRecordingConn) Close() error {
	c.once.Do(func() { close(c.closed) })

	return nil
}

func (c *closeRecordingConn) isClosed() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

type unansweredRelay struct {
	client, agent                 *unansweringEnd
	clientRequests, agentRequests chan *gossh.Request
	conn                          *closeRecordingConn
}

func relayBetweenUnansweringEnds(t *testing.T) *unansweredRelay {
	t.Helper()

	relay := &unansweredRelay{
		client:         newUnansweringEnd(),
		agent:          newUnansweringEnd(),
		clientRequests: make(chan *gossh.Request),
		agentRequests:  make(chan *gossh.Request),
		conn:           &closeRecordingConn{closed: make(chan struct{})}, //nolint:exhaustruct // only Close is called
	}

	relay.client.quiet()
	relay.agent.quiet()

	sess := &fakeSession{ //nolint:exhaustruct // only the agent and client channels matter here
		agent:  &session.AgentChannel{Channel: relay.agent, Requests: relay.agentRequests},
		client: &session.ClientChannel{Channel: relay.client, Requests: relay.clientRequests},
	}

	ctx := newStubContext()
	ctx.SetValue(gliderssh.ContextKeyConn, relay.conn)

	ended := make(chan struct{})

	go func() {
		defer close(ended)

		sessionChannel(ctx, sess, new(rejectingNewChannel))
	}()

	t.Cleanup(func() {
		close(relay.client.answer)
		close(relay.agent.answer)
		close(relay.clientRequests)
		close(relay.agentRequests)

		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			t.Error("the session channel did not end with its two ends")
		}
	})

	return relay
}

func sendRequests(t *testing.T, requests chan<- *gossh.Request, requestType string, payload []byte, count int) {
	t.Helper()

	for sent := range count {
		select {
		case requests <- &gossh.Request{Type: requestType, Payload: payload}: //nolint:exhaustruct // the request wants no reply
		case <-time.After(5 * time.Second):
			require.FailNowf(t, "the relay stopped taking requests", "%d requests were taken behind the one left unanswered", sent)
		}
	}
}

func sendUnanswered(t *testing.T, requests chan<- *gossh.Request, to *unansweringEnd) {
	t.Helper()

	sendRequests(t, requests, unansweredRequestType, nil, 1)

	require.Eventually(t, func() bool {
		return slices.Contains(to.received(), unansweredRequestType)
	}, 5*time.Second, time.Millisecond, "the request to leave unanswered was not relayed")
}

func TestSessionChannelKeepsTakingRequestsBehindOneLeftUnanswered(t *testing.T) {
	const behind = 40

	tests := []struct {
		name string
		ends func(relay *unansweredRelay) (from chan<- *gossh.Request, to *unansweringEnd)
	}{
		{
			name: "from the client while the device answers nothing",
			ends: func(relay *unansweredRelay) (chan<- *gossh.Request, *unansweringEnd) {
				return relay.clientRequests, relay.agent
			},
		},
		{
			name: "from the device while the client answers nothing",
			ends: func(relay *unansweredRelay) (chan<- *gossh.Request, *unansweringEnd) {
				return relay.agentRequests, relay.client
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			relay := relayBetweenUnansweringEnds(t)
			from, to := test.ends(relay)

			sendUnanswered(t, from, to)
			sendRequests(t, from, EnvRequestType, nil, behind)

			assert.Equal(t, []string{unansweredRequestType}, to.received(), "a request was relayed ahead of the answer to the one before it")
			assert.False(t, relay.conn.isClosed(), "the client was disconnected with few requests waiting")

			to.answer <- struct{}{}

			require.EventuallyWithT(t, func(tt *assert.CollectT) {
				assert.Len(tt, to.received(), 1+behind, "the requests that waited must be relayed once the one before them is answered")
			}, 5*time.Second, 10*time.Millisecond)
		})
	}
}

func TestSessionChannelDisconnectsAClientWithTooMuchWaitingBehindARequestLeftUnanswered(t *testing.T) {
	tests := []struct {
		name    string
		payload []byte
		fit     int
	}{
		{name: "too many requests", payload: nil, fit: maxWaitingRequests},
		{name: "too much payload", payload: make([]byte, maxWaitingPayload/4), fit: 4},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			relay := relayBetweenUnansweringEnds(t)

			sendUnanswered(t, relay.clientRequests, relay.agent)
			sendRequests(t, relay.clientRequests, EnvRequestType, test.payload, test.fit)

			assert.False(t, relay.conn.isClosed(), "the client was disconnected with the queue not yet full")

			sendRequests(t, relay.clientRequests, EnvRequestType, test.payload, 1)

			select {
			case <-relay.conn.closed:
			case <-time.After(5 * time.Second):
				t.Fatal("the client was not disconnected")
			}

			sendRequests(t, relay.clientRequests, EnvRequestType, test.payload, 40)
		})
	}
}
