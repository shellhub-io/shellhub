package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/server/ssh/web/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/websocket"
)

func TestConnReadMessage_input(t *testing.T) {
	socket := new(mocks.MockSocket)
	conn := NewConn(socket)

	type Expected struct {
		message *Message
		read    int
		err     error
	}

	tests := []struct {
		description   string
		requiredMocks func()
		expect        Expected
	}{
		{
			description: "fail when socket reading fail",
			requiredMocks: func() {
				socket.On("Read", mock.AnythingOfType("[]uint8")).Return(0, errors.New("")).Once()
			},
			expect: Expected{
				message: &Message{
					Data: new(json.RawMessage),
				},
				read: 0,
				err:  ErrConnReadMessageJSONInvalid,
			},
		},
		{
			description: "fail when data read is not a JSON object",
			requiredMocks: func() {
				socket.On("Read", mock.AnythingOfType("[]uint8")).Return(8, nil).Once()
			},
			expect: Expected{
				message: &Message{Data: new(json.RawMessage)},
				read:    0,
				err:     ErrConnReadMessageJSONInvalid,
			},
		},
		{
			description: "success to read the message",
			requiredMocks: func() {
				socket.On("Read", mock.AnythingOfType("[]uint8")).Return(21, nil).Run(func(args mock.Arguments) {
					b, ok := args.Get(0).([]byte)
					require.True(t, ok)

					buf, err := json.Marshal(Message{
						Kind: messageKindInput,
						Data: "a",
					})
					require.NoError(t, err)

					copy(b, buf)
				}).Once()
			},
			expect: Expected{
				message: &Message{
					Kind: messageKindInput,
					Data: "a",
				},
				read: 21,
				err:  nil,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			test.requiredMocks()

			var message Message
			read, err := conn.ReadMessage(&message)

			assert.Equal(t, test.expect.message, &message)
			assert.Equal(t, test.expect.read, read)
			assert.ErrorIs(t, err, test.expect.err)
		})
	}
}

func TestConnReadMessage_inputSize(t *testing.T) {
	tests := []struct {
		description string
		input       string
		errs        []error
	}{
		{
			description: "accepts 4096 runes that each take six bytes in JSON",
			input:       strings.Repeat("\x1b", 4096),
		},
		{
			description: "refuses input longer than 4096 runes",
			input:       strings.Repeat("a", 4097),
			errs:        []error{ErrConnReadMessageInputTooLong},
		},
		{
			description: "refuses a message larger than the read limit",
			input:       strings.Repeat("\x1b", 4097),
			errs:        []error{ErrConnReadMessageJSONInvalid, io.ErrUnexpectedEOF},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			payload, err := json.Marshal(Message{Kind: messageKindInput, Data: test.input})
			require.NoError(t, err)

			socket := mocks.NewMockSocket(t)
			socket.EXPECT().Read(mock.Anything).RunAndReturn(bytes.NewReader(payload).Read)

			var message Message
			read, err := NewConn(socket).ReadMessage(&message)

			if len(test.errs) > 0 {
				for _, expected := range test.errs {
					require.ErrorIs(t, err, expected)
				}

				return
			}

			require.NoError(t, err)
			assert.Equal(t, len(payload), read)
			assert.Equal(t, &Message{Kind: messageKindInput, Data: test.input}, &message)
		})
	}
}

func TestConnReadMessage_resize(t *testing.T) {
	socket := new(mocks.MockSocket)
	conn := NewConn(socket)

	type Expected struct {
		message *Message
		read    int
		err     error
	}

	tests := []struct {
		description   string
		requiredMocks func()
		expect        Expected
	}{
		{
			description: "fail when socket reading fail",
			requiredMocks: func() {
				socket.On("Read", mock.AnythingOfType("[]uint8")).Return(0, errors.New("")).Once()
			},
			expect: Expected{
				message: &Message{Data: new(json.RawMessage)},
				read:    0,
				err:     ErrConnReadMessageJSONInvalid,
			},
		},
		{
			description: "fail when data read is not a JSON object",
			requiredMocks: func() {
				socket.On("Read", mock.AnythingOfType("[]uint8")).Return(8, nil).Once()
			},
			expect: Expected{
				message: &Message{Data: new(json.RawMessage)},
				read:    0,
				err:     ErrConnReadMessageJSONInvalid,
			},
		},
		{
			description: "success to read the message",
			requiredMocks: func() {
				socket.On("Read", mock.AnythingOfType("[]uint8")).Return(40, nil).Run(func(args mock.Arguments) {
					b, ok := args.Get(0).([]byte)
					require.True(t, ok)

					buf, err := json.Marshal(Message{
						Kind: messageKindResize,
						Data: Dimensions{Cols: 100, Rows: 50},
					})
					require.NoError(t, err)

					copy(b, buf)
				}).Once()
			},
			expect: Expected{
				message: func() *Message {
					return &Message{
						Kind: messageKindResize,
						Data: Dimensions{Cols: 100, Rows: 50},
					}
				}(),
				read: 40,
				err:  nil,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			test.requiredMocks()

			var message Message
			read, err := conn.ReadMessage(&message)

			assert.Equal(t, test.expect.message, &message)
			assert.Equal(t, test.expect.read, read)
			assert.ErrorIs(t, err, test.expect.err)
		})
	}
}

// TestConnConcurrentWritesDoNotRace pins the synchronisation on Conn rather
// than on any one writer: output frames, control messages and keep-alive pings
// all share the socket, and the frame writer underneath is not goroutine-safe.
func TestConnConcurrentWritesDoNotRace(t *testing.T) {
	const rounds = 50

	output := bytes.Repeat([]byte{'o'}, 128)

	read := make(chan struct{})

	server := httptest.NewServer(websocket.Handler(func(socket *websocket.Conn) {
		conn := NewConn(socket)

		wg := sync.WaitGroup{}
		wg.Add(3)

		go func() {
			defer wg.Done()

			for range rounds {
				if _, err := conn.WriteBinary(output); err != nil {
					return
				}
			}
		}()

		go func() {
			defer wg.Done()

			for range rounds {
				if _, err := conn.WriteMessage(&Message{Kind: messageKindSession, Data: "uid"}); err != nil {
					return
				}
			}
		}()

		go func() {
			defer wg.Done()

			for range rounds {
				if err := conn.WritePing(); err != nil {
					return
				}
			}
		}()

		wg.Wait()
		<-read
	}))

	defer server.Close()

	client, err := websocket.Dial("ws"+strings.TrimPrefix(server.URL, "http"), "", server.URL)
	require.NoError(t, err)

	defer client.Close() //nolint:errcheck

	require.NoError(t, client.SetDeadline(time.Now().Add(30*time.Second))) //nolint:forbidigo // a network deadline

	binary := 0
	control := 0

	for range rounds * 2 {
		var frame capturedFrame

		require.NoError(t, frameCapture.Receive(client, &frame))

		if frame.payloadType == websocket.BinaryFrame {
			binary++

			assert.Equal(t, output, frame.data)

			continue
		}

		control++
	}

	close(read)

	assert.Equal(t, rounds, binary)
	assert.Equal(t, rounds, control)
}

func TestConnWritesDoNotRaceThePong(t *testing.T) {
	const rounds = 500

	output := bytes.Repeat([]byte{'o'}, 8192)

	server := httptest.NewServer(websocket.Handler(func(socket *websocket.Conn) {
		conn := NewConn(socket)

		var writers sync.WaitGroup

		writers.Go(func() {
			for range rounds {
				if _, err := conn.WriteBinary(output); err != nil {
					return
				}
			}
		})

		writers.Go(func() {
			for range rounds {
				if err := conn.WritePing(); err != nil {
					return
				}
			}
		})

		conn.Read(make([]byte, 1)) //nolint:errcheck // a failed pong fails the output too, which is what the browser asserts on

		writers.Wait()
	}))

	defer server.Close()

	client, err := websocket.Dial("ws"+strings.TrimPrefix(server.URL, "http"), "", server.URL)
	require.NoError(t, err)

	defer client.Close() //nolint:errcheck // the test is over and a close failure changes no assertion

	require.NoError(t, client.SetDeadline(time.Now().Add(30*time.Second))) //nolint:forbidigo // a network deadline

	for range rounds {
		require.NoError(t, pingFrame.Send(client, nil))

		var frame capturedFrame

		require.NoError(t, frameCapture.Receive(client, &frame))
		require.Equal(t, output, frame.data)
	}
}

var pingFrame = websocket.Codec{
	Marshal: func(_ any) ([]byte, byte, error) {
		return nil, websocket.PingFrame, nil
	},
}

type capturedFrame struct {
	payloadType byte
	data        []byte
}

var frameCapture = websocket.Codec{
	Marshal: func(_ any) ([]byte, byte, error) {
		return nil, websocket.UnknownFrame, websocket.ErrNotSupported
	},
	Unmarshal: func(msg []byte, payloadType byte, v any) error {
		frame, ok := v.(*capturedFrame)
		if !ok {
			return websocket.ErrNotSupported
		}

		frame.payloadType = payloadType
		frame.data = msg

		return nil
	},
}

func TestConnReadMessageAcceptsAClose(t *testing.T) {
	socket := mocks.NewMockSocket(t)
	socket.EXPECT().Read(mock.Anything).RunAndReturn(strings.NewReader(`{"kind":8}`).Read)

	var message Message
	_, err := NewConn(socket).ReadMessage(&message)

	require.NoError(t, err)
	assert.Equal(t, messageKindClose, message.Kind)
	assert.Nil(t, message.Data)
}
