package channels

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/server/ssh/session"
	"go.uber.org/goleak"
	gossh "golang.org/x/crypto/ssh"
)

func TestSessionChannelTakesTheRequestsThatArriveAfterTheClientConnectionEnds(t *testing.T) {
	const queued = 40

	tests := []struct {
		name string
		from func(client, agent chan *gossh.Request) (from, other chan *gossh.Request)
	}{
		{
			name: "from the client",
			from: func(client, agent chan *gossh.Request) (chan *gossh.Request, chan *gossh.Request) {
				return client, agent
			},
		},
		{
			name: "from the device",
			from: func(client, agent chan *gossh.Request) (chan *gossh.Request, chan *gossh.Request) {
				return agent, client
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			running := goleak.IgnoreCurrent()

			client, agent := newFakeChannel(), newFakeChannel()
			client.quiet()
			agent.quiet()

			clientRequests, agentRequests := make(chan *gossh.Request), make(chan *gossh.Request)

			sess := &fakeSession{ //nolint:exhaustruct // only the agent and client channels matter here
				agent:  &session.AgentChannel{Channel: agent, Requests: agentRequests},
				client: &session.ClientChannel{Channel: client, Requests: clientRequests},
			}

			ctx := newStubContext()

			connection, endConnection := context.WithCancel(context.Background())
			ctx.Context = connection

			endConnection()

			ended := make(chan struct{})

			go func() {
				defer close(ended)

				sessionChannel(ctx, sess, new(rejectingNewChannel))
			}()

			from, other := test.from(clientRequests, agentRequests)

			close(other)

			go func() {
				defer close(from)

				for range queued {
					from <- &gossh.Request{Type: EnvRequestType} //nolint:exhaustruct // the request wants no reply
				}
			}()

			select {
			case <-ended:
			case <-time.After(5 * time.Second):
				t.Fatal("the session channel did not end with its connection")
			}

			goleak.VerifyNone(t, running)
		})
	}
}

func TestSessionChannelTakesTheDeviceRequestsWhenTheClientChannelCannotOpen(t *testing.T) {
	running := goleak.IgnoreCurrent()

	agent := newFakeChannel()
	agent.quiet()

	agentRequests := make(chan *gossh.Request)

	sess := &fakeSession{ //nolint:exhaustruct // only the agent channel and the client channel failure matter here
		agent:         &session.AgentChannel{Channel: agent, Requests: agentRequests},
		clientChanErr: errors.New("the client channel cannot open"),
	}

	sessionChannel(newStubContext(), sess, new(rejectingNewChannel))

	for range 40 {
		select {
		case agentRequests <- &gossh.Request{Type: EnvRequestType}: //nolint:exhaustruct // the request wants no reply
		case <-time.After(5 * time.Second):
			t.Fatal("nothing takes the device's requests after the client channel failed to open")
		}
	}

	close(agentRequests)

	goleak.VerifyNone(t, running)
}
