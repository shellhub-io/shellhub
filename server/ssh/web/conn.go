package web

import (
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
	"golang.org/x/net/websocket"
)

// Socket is the transport under a [Conn]. It is an interface so tests can drive a connection
// without a real WebSocket.
type Socket interface {
	io.ReadWriteCloser
}

// Conn is the browser's end of a web terminal session. Writes are serialised, because the
// terminal, the ping loop and the signing exchange all write to the same socket.
type Conn struct {
	// Socket is the internal websocket connection the messages come from.
	Socket Socket
	// Pinger is reponsable to inform the server that a SSH session is open.
	Pinger *time.Ticker

	writes    sync.Mutex
	deadlines sync.Mutex
	closed    chan struct{}
	closing   sync.Once
	closeErr  error
}

var aLongTimeAgo = time.Unix(1, 0)

const closeFrameTimeout = time.Second

// NewConn wraps socket, starting the ticker that keeps the session marked as live.
func NewConn(socket Socket) *Conn {
	return &Conn{
		Socket: socket,
		Pinger: time.NewTicker(30 * time.Second),
		closed: make(chan struct{}),
	}
}

const maxEncodedRuneSize = 6

// TermniosMaxLineLength is the maximum line length for a terminal input in characters.
//
// [termios] is a POSIX-defined API for configuring terminal I/O settings in Unix-like systems (Linux, macOS, *BSD, etc.).
// It provides fine-grained control over how terminals (TTYs and PTYs) handle input, output, and line discipline
// features like canonical mode, echo, signals, and baud rates.
//
// Essentially, [termios] settings control how the PTY slave, used by our web terminal, processes input and output data.
// It also affects how the slave buffers input, handles special chars (like Ctrl-C), line editing, etc. In canonical
// mode, the terminal processes input line-by-line, meaning it waits for a newline character before sending the data to
// the application. The maximum line length is 4096 characters, any input longer than that is truncated.
//
// [termios] documentation says:
//
//	The maximum line length is 4096 chars (including the
//	terminating newline character); lines longer than 4096 chars
//	are truncated.  After 4095 characters, input processing (e.g.,
//	ISIG and ECHO* processing) continues, but any input data after
//	4095 characters up to (but not including) any terminating
//	newline is discarded.  This ensures that the terminal can
//	always receive more input until at least one line can be read.
//
// [termios]: https://www.man7.org/linux/man-pages/man3/termios.3.html
const TermniosMaxLineLength = 4096

// ReadMessageBufferSize is the size of the buffer used to read messages from the websocket connection.
//
// It fits the empty message, [MessageMinSize], plus [TermniosMaxLineLength] runes of at most six
// bytes each, the longest escape JSON.stringify and encoding/json write for one rune. Input the
// rune limit accepts is refused when it arrives as non-compact JSON or with a rune escaped as a
// surrogate pair.
const ReadMessageBufferSize = MessageMinSize + (TermniosMaxLineLength * maxEncodedRuneSize)

// ReadMessage decodes the next message into message, returning the bytes consumed. The read
// is bounded by [ReadMessageBufferSize] so that a client cannot force unbounded buffering.
// A close message comes back with nil Data.
//
// It returns [ErrConnReadMessageJSONInvalid] joined with the decoder's error when the message
// cannot be decoded, which is io.EOF, io.ErrUnexpectedEOF or a net.Error once the browser is gone,
// cut off mid-message or past a read deadline. It returns
// [ErrConnReadMessageJSONInvalid] alone when the data is not what the message's kind expects,
// [ErrConnReadMessageInputTooLong] when an input is longer than [TermniosMaxLineLength] runes,
// and [ErrConnReadMessageKindInvalid] for a kind the browser does not send.
func (c *Conn) ReadMessage(message *Message) (int, error) {
	limit := io.LimitReader(c.Socket, ReadMessageBufferSize)
	decoder := json.NewDecoder(limit)

	var data json.RawMessage
	message.Data = &data

	if err := decoder.Decode(message); err != nil {
		log.WithError(err).Error("failed to read a line from the websocket connection")

		return 0, errors.Join(ErrConnReadMessageJSONInvalid, err)
	}

	switch message.Kind {
	case messageKindInput:
		var str string

		if err := json.Unmarshal(data, &str); err != nil {
			return 0, errors.Join(ErrConnReadMessageJSONInvalid)
		}

		if utf8.RuneCountInString(str) > TermniosMaxLineLength {
			return 0, errors.Join(ErrConnReadMessageInputTooLong)
		}

		message.Data = str
	case messageKindResize:
		var dim Dimensions

		if err := json.Unmarshal(data, &dim); err != nil {
			return 0, errors.Join(ErrConnReadMessageJSONInvalid)
		}

		message.Data = dim
	case messageKindSignature:
		var sig string

		if err := json.Unmarshal(data, &sig); err != nil {
			return 0, errors.Join(ErrConnReadMessageJSONInvalid)
		}

		message.Data = sig
	case messageKindReauthDone:
		var code string

		if err := json.Unmarshal(data, &code); err != nil {
			return 0, errors.Join(ErrConnReadMessageJSONInvalid)
		}

		message.Data = code
	case messageKindClose:
		message.Data = nil
	default:
		return 0, errors.Join(ErrConnReadMessageKindInvalid)
	}

	return int(decoder.InputOffset()), nil
}

// WriteMessage sends message as JSON, returning the bytes written.
func (c *Conn) WriteMessage(message *Message) (int, error) {
	c.writes.Lock()
	defer c.writes.Unlock()

	buffer, err := json.Marshal(message)
	if err != nil {
		return 0, errors.Join(ErrConnReadMessageJSONInvalid)
	}

	wrote, err := c.Socket.Write(buffer)
	if err != nil {
		return wrote, errors.Join(ErrConnReadMessageSocketWrite, err)
	}

	return wrote, nil
}

// WriteBinary sends data as a binary frame, which is how terminal output is carried. On a WebSocket
// it returns 0 and [ErrConnReadMessageSocketWrite] joined with the socket's error when the frame is
// not sent; any other socket falls back to a plain write and returns what its Write returns.
func (c *Conn) WriteBinary(data []byte) (int, error) {
	c.writes.Lock()
	defer c.writes.Unlock()

	socket, ok := c.Socket.(*websocket.Conn)
	if !ok {
		return c.Socket.Write(data)
	}

	if err := sendFrame(socket, websocket.BinaryFrame, data); err != nil {
		return 0, errors.Join(ErrConnReadMessageSocketWrite, err)
	}

	return len(data), nil
}

// WritePing sends a ping frame, telling the browser the session is still open.
func (c *Conn) WritePing() error {
	c.writes.Lock()
	defer c.writes.Unlock()

	socket, ok := c.Socket.(*websocket.Conn)
	if !ok {
		return nil
	}

	return sendFrame(socket, websocket.PingFrame, nil)
}

func sendFrame(socket *websocket.Conn, payloadType byte, data []byte) error {
	frame := websocket.Codec{
		Marshal: func(any) ([]byte, byte, error) {
			return data, payloadType, nil
		},
	}

	return frame.Send(socket, nil)
}

func (c *Conn) Read(buffer []byte) (int, error) {
	return c.Socket.Read(buffer)
}

func (c *Conn) Write(buffer []byte) (int, error) {
	c.writes.Lock()
	defer c.writes.Unlock()

	return c.Socket.Write(buffer)
}

// Close stops the ping ticker, ends [Conn.KeepAlive] and closes the socket. When the socket
// implements SetWriteDeadline, a write in flight is failed at once rather than waited for, and no
// close frame is sent after it; with no write in flight the close frame gets at most a second, and
// Close returns the socket's timeout error when a browser that stopped reading leaves it unsent.
// Any other socket waits for the write in flight and for the close frame. Only the first call
// closes anything; every call returns the error of that first socket close.
func (c *Conn) Close() error {
	return c.CloseWith(nil)
}

// CloseWith is [Conn.Close], sending last before the close frame. A write in flight is waited
// for instead of failed, and that write, last and the close frame share one second; a browser that
// stopped reading fails them all at its end. A failure to send last is not reported, and a later
// call sends nothing.
func (c *Conn) CloseWith(last *Message) error {
	c.closing.Do(func() {
		c.Pinger.Stop()
		close(c.closed)

		if last != nil || c.writes.TryLock() {
			c.limitWrites(time.Now().Add(closeFrameTimeout)) //nolint:forbidigo // a network deadline needs the wall clock

			if last != nil {
				c.writes.Lock()

				if buffer, err := json.Marshal(last); err == nil {
					c.Socket.Write(buffer) //nolint:errcheck // the socket closes next either way, and a browser that misses last only resumes as after a drop
				}
			}
		} else {
			c.limitWrites(aLongTimeAgo)
			c.writes.Lock()
		}
		defer c.writes.Unlock()

		c.closeErr = c.Socket.Close()
	})

	return c.closeErr
}

// KeepAlive pings on every tick until the connection is closed, and closes it itself when a ping
// fails: a failed ping means the browser left, and closing is what tells a terminal that is
// waiting on its shell rather than reading the socket. It is meant to be run in its own goroutine.
func (c *Conn) KeepAlive() {
	socket, ok := c.Socket.(*websocket.Conn)
	if !ok {
		return
	}

	defer c.Close() //nolint:errcheck // either the browser left or the connection is closed already, so a close failure has no one to go to

	for {
		if !c.extendDeadline(socket) {
			return
		}

		if err := c.WritePing(); err != nil {
			return
		}

		select {
		case <-c.Pinger.C:
		case <-c.closed:
			return
		}
	}
}

func (c *Conn) extendDeadline(socket *websocket.Conn) bool {
	c.deadlines.Lock()
	defer c.deadlines.Unlock()

	select {
	case <-c.closed:
		return false
	default:
	}

	return socket.SetDeadline(time.Now().Add((time.Second*30)*2)) == nil //nolint:forbidigo // a network deadline needs the wall clock
}

func (c *Conn) limitWrites(deadline time.Time) {
	c.deadlines.Lock()
	defer c.deadlines.Unlock()

	if socket, ok := c.Socket.(interface{ SetWriteDeadline(time.Time) error }); ok {
		socket.SetWriteDeadline(deadline) //nolint:errcheck // a refused deadline leaves the pending write, or the close frame, under the deadline KeepAlive last set
	}
}
