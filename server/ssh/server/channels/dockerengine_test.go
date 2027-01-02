package channels

import (
	"bytes"
	"io"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	gossh "golang.org/x/crypto/ssh"
)

type watchedChannel struct {
	nopChannel
	requests []string
	stderr   bytes.Buffer
}

func (c *watchedChannel) SendRequest(name string, _ bool, _ []byte) (bool, error) {
	c.requests = append(c.requests, name)

	return true, nil
}

func (c *watchedChannel) Stderr() io.ReadWriter { return &c.stderr }

func TestAConnectionForContainersOnlyReachesTheDeviceWithNothingElse(t *testing.T) {
	command := func(line string) []byte { return gossh.Marshal(models.SSHCommand{Command: line}) }

	for _, req := range []*gossh.Request{
		{Type: ShellRequestType},
		{Type: ExecRequestType, Payload: command("id")},
		{Type: ExecRequestType, Payload: command("docker system dial-stdio; id")},
		{Type: ExecRequestType, Payload: command("docker ps")},
		{Type: SubsystemRequestType, Payload: command("sftp")},
		{Type: PtyRequestType},
		{Type: EnvRequestType},
		{Type: SignalRequestType},
		{Type: WindowChangeRequestType},
		{Type: AuthRequestOpenSSHRequest},
		{Type: "x11-req"},
	} {
		t.Run(req.Type+string(req.Payload), func(t *testing.T) {
			sess := &fakeSession{containersOnly: true}
			device, client := new(watchedChannel), new(watchedChannel)

			relay := &sessionRelay{
				sess: sess, logger: log.NewEntry(log.StandardLogger()), done: make(chan bool, 1), clientGone: make(chan struct{}),
				agent: &session.AgentChannel{Channel: device}, client: &session.ClientChannel{Channel: client},
			}

			relay.handleClientRequest(req)

			assert.Empty(t, device.requests)
			assert.False(t, sess.called("Event"))

			if req.Type == ShellRequestType || req.Type == ExecRequestType || req.Type == SubsystemRequestType {
				assert.Contains(t, client.stderr.String(), "for the docker CLI")
			}
		})
	}
}
