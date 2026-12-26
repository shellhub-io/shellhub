package web

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/banner"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/challenge"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	"github.com/shellhub-io/shellhub/server/ssh/web/mocks"
	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
	gossh "golang.org/x/crypto/ssh"
	"golang.org/x/net/websocket"
)

type zeroReadNoEOFReader struct{}

func (r *zeroReadNoEOFReader) Read(p []byte) (int, error) {
	return 0, nil
}

type singleRead struct {
	data []byte
	read bool
}

func (r *singleRead) Read(p []byte) (int, error) {
	if r.read {
		return 0, io.EOF
	}

	n := copy(p, r.data)
	r.read = true

	return n, nil
}

func terminalOn(conn *Conn) *terminal {
	term := &terminal{output: &outputLog{size: recentOutputSize}}
	term.conn.Store(conn)

	return term
}

func TestRelayOutput_Regression_EndNegative(t *testing.T) {
	mock := mocks.NewMockSocket(t)
	mock.On("Write", []byte{}).Return(0, nil).Once()

	conn := NewConn(mock)

	reader := &singleRead{data: []byte{0x80, 0x81, 0x82}}

	assert.NotPanics(t, func() {
		terminalOn(conn).relayOutput(reader)
	}, "relayOutput must not panic when end becomes -1 (all UTF-8 continuation bytes)")
}

func TestRelayOutput_Regression_LoneContinuationBytesBecomeReplacementCharacters(t *testing.T) {
	term := &terminal{output: &outputLog{size: recentOutputSize}}

	term.relayOutput(iotest.OneByteReader(strings.NewReader("\x80\x80\x80\x80\x80a")))

	assert.Equal(t, "\U0000FFFD\U0000FFFD\U0000FFFD\U0000FFFD\U0000FFFDa", string(term.output.kept))
}

func TestRelayOutput_Regression_ZeroReadThenEOF(t *testing.T) {
	conn := &Conn{
		Socket: mocks.NewMockSocket(t),
	}

	reader := iotest.TimeoutReader(&zeroReadNoEOFReader{})

	assert.NotPanics(t, func() {
		terminalOn(conn).relayOutput(reader)
	}, "expected relayOutput to handle zero read without panicking")
}

// TestBannerNewBannerErrorSetsKind verifies that NewBannerError populates the Kind
// by calling banner.Classify on the message at construction time.
func TestBannerNewBannerErrorSetsKind(t *testing.T) {
	cases := []struct {
		description string
		kind        banner.Kind
	}{
		{
			description: "KindConnectionFailed",
			kind:        banner.KindConnectionFailed,
		},
		{
			description: "KindAccessDenied",
			kind:        banner.KindAccessDenied,
		},
		{
			description: "KindInvalidSSHID",
			kind:        banner.KindInvalidSSHID,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			msg := banner.Message(tc.kind)
			e := NewBannerError(msg)

			assert.Equal(t, tc.kind, e.Kind())
			assert.Equal(t, msg, e.Message, "NewBannerError must preserve the raw message verbatim")
			assert.Equal(t, msg, e.Error(), "Error() must return the raw message verbatim")
		})
	}
}

// TestBannerNewBannerErrorUnrecognizedSetsKindNone verifies that an unrecognized
// banner string yields KindNone, and that mapBannerError then returns ErrConnect —
// the production-critical path that prevents arbitrary banner text from leaking to
// web clients.
func TestBannerNewBannerErrorUnrecognizedSetsKindNone(t *testing.T) {
	e := NewBannerError("totally unknown banner text")

	require.Equal(t, banner.KindNone, e.Kind())

	got := mapBannerError(e)

	assert.ErrorIs(t, got, ErrConnect, "expected ErrConnect for unrecognized banner, got %v", got)
}

// TestMapBannerErrorEmptyMessage verifies that mapBannerError returns ErrConnect
// for a BannerError with an empty Message (KindNone with no text). This is the
// default branch of mapBannerError when no log entry is emitted, which is
// distinct from the non-empty-unknown-text path in
// TestBannerNewBannerErrorUnrecognizedSetsKindNone.
func TestMapBannerErrorEmptyMessage(t *testing.T) {
	e := NewBannerError("")

	require.Equal(t, banner.KindNone, e.Kind())

	got := mapBannerError(e)

	assert.ErrorIs(t, got, ErrConnect, "expected ErrConnect for empty-message BannerError, got %v", got)
}

func dialWithBanner(t *testing.T, bannerText string) error {
	t.Helper()

	l, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := &gliderssh.Server{
		BannerHandler: func(_ gliderssh.Context) string {
			return bannerText
		},
		Handler: func(s gliderssh.Session) {},
	}

	go srv.Serve(l) //nolint:errcheck

	t.Cleanup(func() {
		srv.Close() //nolint:errcheck
		l.Close()   //nolint:errcheck
	})

	_, dialErr := gossh.Dial("tcp", l.Addr().String(), &gossh.ClientConfig{ //nolint:exhaustruct
		User:            "test",
		Auth:            []gossh.AuthMethod{gossh.Password("test")},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec
		BannerCallback:  bannerCallback(),
	})

	return dialErr
}

// TestBannerKindMapsToSentinel verifies that each banner.Kind maps to the expected
// sentinel error via the production path: a real SSH dial with a BannerCallback
// returning NewBannerError, followed by errors.As extraction and mapBannerError.
// This mirrors exactly what newSession does at session.go:173-189.
func TestBannerKindMapsToSentinel(t *testing.T) {
	cases := []struct {
		description string
		kind        banner.Kind
		want        error
	}{
		{
			description: "KindConnectionFailed maps to ErrConnect",
			kind:        banner.KindConnectionFailed,
			want:        ErrConnect,
		},
		{
			description: "KindAccessDenied maps to ErrAccessDenied",
			kind:        banner.KindAccessDenied,
			want:        ErrAccessDenied,
		},
		{
			description: "KindInvalidSSHID maps to ErrInvalidSSHID",
			kind:        banner.KindInvalidSSHID,
			want:        ErrInvalidSSHID,
		},
		{
			description: "KindNone (empty banner) produces no BannerError and the dial succeeds",
			kind:        banner.KindNone,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			dialErr := dialWithBanner(t, banner.Message(tc.kind))

			var e *BannerError

			if tc.kind == banner.KindNone {
				require.NoError(t, dialErr, "expected dial to succeed when banner is empty")
				assert.NotErrorAs(t, dialErr, &e, "expected no BannerError for empty banner")

				return
			}

			require.ErrorAs(t, dialErr, &e, "expected errors.As to extract *BannerError from dial error, got: %v", dialErr)

			assert.Equal(t, tc.kind, e.Kind())

			got := mapBannerError(e)

			assert.ErrorIs(t, got, tc.want, "expected %v, got %v", tc.want, got)
		})
	}
}

// TestApprovalChallengeCarriesTheCodeToTheBrowser pins the contract between the
// gateway and this bridge: the gateway puts the approval code in the challenge's
// question, and the bridge forwards exactly that to the browser and answers with
// whatever the browser sends back.
//
// It calls the bridge's challenge callback directly. The gateway half of this
// contract is pinned separately, by TestWebChallengeCarriesTheCodeInTheQuestion
// in the auth package; neither catches a field mismatch alone.
func TestApprovalChallengeCarriesTheCodeToTheBrowser(t *testing.T) {
	const code = "WXYZ2K7Q"

	browser, bridge := net.Pipe()

	t.Cleanup(func() {
		browser.Close() //nolint:errcheck
		bridge.Close()  //nolint:errcheck
	})

	conn := &Conn{Socket: bridge}

	answered := make(chan []string, 1)

	go func() {
		answers, err := approvalChallenge(conn, new(refusal))(challenge.Approval, "", []string{code}, []bool{true})
		if err != nil {
			close(answered)

			return
		}

		answered <- answers
	}()

	forwarded := struct {
		Kind messageKind `json:"kind"`
		Data string      `json:"data"`
	}{}

	require.NoError(t, json.NewDecoder(browser).Decode(&forwarded))

	assert.Equal(t, messageKindReauth, forwarded.Kind, "the browser is told an approval is waiting")
	assert.Equal(t, code, forwarded.Data, "the code has to survive the trip, or the modal opens on nothing")

	_, err := (&Conn{Socket: browser}).WriteMessage(&Message{Kind: messageKindReauthDone, Data: "CONF7788"})
	require.NoError(t, err)

	select {
	case answers, ok := <-answered:
		require.True(t, ok, "the challenge failed instead of answering")
		require.Len(t, answers, 1)
		assert.Equal(t, "CONF7788", answers[0], "what the person confirmed is what answers the challenge")
	case <-time.After(5 * time.Second):
		require.Fail(t, "the bridge never answered the challenge")
	}
}

// TestApprovalChallengeRefusesAnEmptyCode covers the shape of the bug this test
// file exists to catch: a gateway that names the challenge correctly but leaves
// the code out would otherwise open a modal on an empty string.
func TestApprovalChallengeRefusesAnEmptyCode(t *testing.T) {
	_, bridge := net.Pipe()

	t.Cleanup(func() { bridge.Close() }) //nolint:errcheck

	_, err := approvalChallenge(&Conn{Socket: bridge}, new(refusal))(challenge.Approval, "", []string{""}, []bool{true})

	require.ErrorIs(t, err, ErrApprovalCodeMissing)
}

// TestDeniedChallengeIsNotAnApproval verifies the bridge does not treat a
// refusal as something the person can answer: a modal opened here would wait on
// a decision the gateway has already made.
func TestDeniedChallengeIsNotAnApproval(t *testing.T) {
	_, bridge := net.Pipe()

	t.Cleanup(func() { bridge.Close() }) //nolint:errcheck

	answers, err := approvalChallenge(&Conn{Socket: bridge}, new(refusal))(challenge.Denied, "a reason", []string{""}, []bool{false})

	require.NoError(t, err)
	assert.Equal(t, []string{""}, answers, "a refusal is answered with nothing, not forwarded to the browser")
}

// TestDeniedChallengeCarriesTheReasonToTheBrowser is why the refusal is recorded
// rather than only logged. A refusal has no answer the gateway reads, so the
// dial that follows fails as a plain authentication error, and the browser was
// being told its key is not authorized for the device on a login the person had
// just rejected themselves.
func TestDeniedChallengeCarriesTheReasonToTheBrowser(t *testing.T) {
	_, bridge := net.Pipe()

	t.Cleanup(func() { bridge.Close() }) //nolint:errcheck

	refused := new(refusal)

	require.NoError(t, refused.Err(), "a login nobody refused carries no reason")

	_, err := approvalChallenge(&Conn{Socket: bridge}, refused)(
		challenge.Denied, "This login was rejected in the console.", []string{""}, []bool{false})
	require.NoError(t, err)

	got := refused.Err()

	require.ErrorIs(t, got, ErrApprovalRefused)
	assert.Equal(t, "the login approval was refused: This login was rejected in the console.", got.Error(),
		"the console matches this exact prefix to render the reason, so the whole string is the contract")
}

const sessionUID = "the-session-uid"

func startShell(t *testing.T, handler gliderssh.Handler, options ...func(*gliderssh.Server)) (string, gossh.PublicKey) {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := gossh.NewSignerFromKey(private)
	require.NoError(t, err)

	server := &gliderssh.Server{ //nolint:exhaustruct // a shell that accepts any login needs only its handlers and its key
		Handler:     handler,
		HostSigners: []gliderssh.Signer{signer},
		RequestHandlers: map[string]gliderssh.RequestHandler{
			"session-uid@shellhub.io": func(gliderssh.Context, *gliderssh.Server, *gossh.Request) (bool, []byte) {
				return true, []byte(sessionUID)
			},
		},
	}

	for _, option := range options {
		option(server)
	}

	go server.Serve(listener) //nolint:errcheck // Close ends Serve, and the test does not care how

	t.Cleanup(func() { server.Close() }) //nolint:errcheck // the listener is gone either way

	return listener.Addr().String(), signer.PublicKey()
}

func dialShell(t *testing.T, handler gliderssh.Handler, options ...func(*gliderssh.Server)) *gossh.Client {
	t.Helper()

	address, _ := startShell(t, handler, options...)

	raw, err := new(net.Dialer).DialContext(t.Context(), "tcp", address)
	require.NoError(t, err)

	sshConn, chans, reqs, err := gossh.NewClientConn(raw, address, &gossh.ClientConfig{ //nolint:exhaustruct // a test login needs a user and a host key policy
		User:            "test",
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // the server is the test's own
	})
	require.NoError(t, err)

	return gossh.NewClient(sshConn, chans, reqs)
}

func dialShellAsTheTerminal(t *testing.T, handler gliderssh.Handler) *gossh.Client {
	t.Helper()

	address, hostKey := startShell(t, handler, func(server *gliderssh.Server) {
		server.PasswordHandler = func(gliderssh.Context, string) bool { return true }
	})

	creds := &Credentials{Username: "user", Password: "password", Device: "device"} //nolint:exhaustruct // a password login names nothing else

	client, err := dialDevice(t.Context(), nil, webhandoff.NewStore(), nil, creds, Info{IP: "127.0.0.1"}, gossh.FixedHostKey(hostKey), address, log.NewEntry(log.StandardLogger()))
	require.NoError(t, err)

	t.Cleanup(func() { _ = client.Close() })

	return client
}

func echoShell(s gliderssh.Session) {
	_, resizes, _ := s.Pty()

	go func() {
		for window := range resizes {
			fmt.Fprintf(s, "[%dx%d]", window.Width, window.Height) //nolint:errcheck // a lost write fails awaitOutput instead
		}
	}()

	io.Copy(s, s) //nolint:errcheck // the copy ends on EOF or a closed session, and either way the shell is done
}

var theCredentials = &Credentials{Device: "device-uid", DeviceName: "the-device", Username: "root", UserID: "the-user", TenantID: tenantID, Resumable: true}

var theOwner = theCredentials.owner()

func serveBrowser(t *testing.T, client *gossh.Client, open *terminals) (*websocket.Conn, <-chan capturedFrame, <-chan error) {
	t.Helper()

	return browse(t, func(conn *Conn) error {
		return serveSession(t.Context(), conn, client, Dimensions{Cols: 80, Rows: 24}, log.NewEntry(log.StandardLogger()), open, theCredentials)
	})
}

func resumeBrowser(t *testing.T, open *terminals, offset int64, dim Dimensions) (*websocket.Conn, <-chan capturedFrame, <-chan error) {
	t.Helper()

	return browse(t, func(conn *Conn) error {
		return open.resume(sessionUID, conn, offset, dim, log.NewEntry(log.StandardLogger()))
	})
}

func browse(t *testing.T, serve func(*Conn) error) (*websocket.Conn, <-chan capturedFrame, <-chan error) {
	t.Helper()

	served := make(chan error, 1)

	browser := dialTerminal(t, func(socket *websocket.Conn) {
		conn := NewConn(socket)
		defer conn.Close() //nolint:errcheck // the test asserts on what the browser received, which a failed close cannot change

		served <- serve(conn)
	})

	frames := make(chan capturedFrame)

	go func() {
		defer close(frames)

		for {
			var frame capturedFrame
			if err := frameCapture.Receive(browser, &frame); err != nil {
				return
			}

			frames <- frame
		}
	}()

	return browser, frames, served
}

func awaitOutput(t *testing.T, frames <-chan capturedFrame, want string) string {
	t.Helper()

	var received strings.Builder

	for !strings.Contains(received.String(), want) {
		select {
		case frame, ok := <-frames:
			require.True(t, ok, "the terminal closed before %q arrived; it sent %q", want, received.String())

			if frame.payloadType == websocket.BinaryFrame {
				received.Write(frame.data)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%q never arrived; the terminal sent %q", want, received.String())
		}
	}

	return received.String()
}

func awaitReplayStart(t *testing.T, frames <-chan capturedFrame) string {
	t.Helper()

	for {
		select {
		case frame, ok := <-frames:
			require.True(t, ok, "the terminal closed before telling where its replay starts")

			var message struct {
				Kind messageKind `json:"kind"`
				Data string      `json:"data"`
			}
			if frame.payloadType == websocket.TextFrame && json.Unmarshal(frame.data, &message) == nil && message.Kind == messageKindOffset {
				return message.Data
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the terminal never told where its replay starts")
		}
	}
}

func awaitServed(t *testing.T, served <-chan error) {
	t.Helper()

	select {
	case err := <-served:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the terminal kept serving")
	}
}

func TestServeSessionRelaysTheShell(t *testing.T) {
	browser, output, served := serveBrowser(t, dialShell(t, echoShell), newTerminals(time.Minute))

	awaitOutput(t, output, "[80x24]")

	require.NoError(t, websocket.JSON.Send(browser, Message{Kind: messageKindInput, Data: "hello"}))
	awaitOutput(t, output, "hello")

	require.NoError(t, websocket.JSON.Send(browser, Message{Kind: messageKindResize, Data: Dimensions{Cols: 100, Rows: 30}}))
	awaitOutput(t, output, "[100x30]")

	require.NoError(t, browser.Close())
	awaitServed(t, served)
}

func TestServeSessionOpensTheTerminalAtTheSizeSentAheadOfTheSignature(t *testing.T) {
	client := dialShell(t, echoShell)

	browser, frames, served := browse(t, func(conn *Conn) error {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}

		held, err := gossh.NewSignerFromKey(key)
		if err != nil {
			return err
		}

		public := held.PublicKey()
		if _, err := (&Signer{conn: conn, publicKey: &public}).Sign(rand.Reader, []byte("challenge")); err != nil {
			return err
		}

		return serveSession(t.Context(), conn, client, Dimensions{Cols: 80, Rows: 24}, log.NewEntry(log.StandardLogger()), newTerminals(time.Minute), theCredentials)
	})

	require.NoError(t, websocket.JSON.Send(browser, Message{Kind: messageKindResize, Data: Dimensions{Cols: 132, Rows: 43}}))
	require.NoError(t, websocket.JSON.Send(browser, Message{Kind: messageKindSignature, Data: "c2lnbmVk"}))

	assert.Equal(t, "[132x43]", awaitOutput(t, frames, "]"), "the shell must open at the size the browser sent")

	require.NoError(t, websocket.JSON.Send(browser, Message{Kind: messageKindClose}))
	awaitServed(t, served)
}

func TestServeSessionEndsTheShellWhenTheBrowserClosesIt(t *testing.T) {
	ended := make(chan struct{})

	browser, output, served := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		defer close(ended)

		echoShell(s)
	}), newTerminals(time.Minute))

	awaitOutput(t, output, "[80x24]")

	require.NoError(t, websocket.JSON.Send(browser, Message{Kind: messageKindClose}))

	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the shell outlived the browser closing it")
	}

	awaitServed(t, served)
}

func TestServeSessionEndsWhenTheBrowserClosesItAndStopsReading(t *testing.T) {
	client := dialShell(t, func(s gliderssh.Session) {
		for {
			if _, err := io.WriteString(s, "output "); err != nil {
				return
			}
		}
	})

	browser, output, served := serveBrowser(t, client, newTerminals(time.Minute))

	awaitOutput(t, output, "output")

	require.NoError(t, websocket.JSON.Send(browser, Message{Kind: messageKindClose}))

	awaitServed(t, served)
}

func TestServeSessionEndsWithTheShell(t *testing.T) {
	open := newTerminals(time.Minute)

	_, output, served := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		io.WriteString(s, "bye") //nolint:errcheck // a lost write fails awaitOutput instead
	}), open)

	awaitOutput(t, output, "bye")
	awaitServed(t, served)

	_, kept := open.get(sessionUID)
	assert.False(t, kept, "a terminal whose shell exited cannot be resumed")
}

func TestServeSessionEndsAfterAnExitStatusThatDoesNotDecode(t *testing.T) {
	tests := []struct {
		description string
		request     string
	}{
		{description: "an exit status without a payload", request: "exit-status"},
		{description: "an exit signal without a payload", request: "exit-signal"},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			running := goleak.IgnoreCurrent()
			t.Cleanup(func() { goleak.VerifyNone(t, running) })

			ended := make(chan struct{})

			browser, output, served := serveBrowser(t, dialShellAsTheTerminal(t, func(s gliderssh.Session) {
				defer close(ended)

				s.SendRequest(test.request, false, nil) //nolint:errcheck // a lost request fails awaitOutput instead

				for range 128 {
					s.SendRequest("keepalive@openssh.com", false, nil) //nolint:errcheck // a lost request fails awaitOutput instead
				}

				io.WriteString(s, "still running") //nolint:errcheck // a lost write fails awaitOutput instead

				<-s.Context().Done()
			}), newTerminals(time.Minute))

			awaitOutput(t, output, "still running")

			require.NoError(t, websocket.JSON.Send(browser, Message{Kind: messageKindClose}))

			awaitServed(t, served)

			select {
			case <-ended:
			case <-time.After(5 * time.Second):
				t.Fatal("the shell outlived the browser closing it")
			}
		})
	}
}

func TestServeSessionSendsTheShellsLastOutputBeforeEnding(t *testing.T) {
	client := dialShell(t, func(s gliderssh.Session) {
		io.WriteString(s, "bye") //nolint:errcheck // a lost write fails the read below instead
	})
	_, output, served := serveBrowser(t, client, newTerminals(time.Minute))

	select {
	case err := <-served:
		t.Fatalf("the terminal ended (%v) before the browser read the shell's last output", err)
	case <-time.After(500 * time.Millisecond):
	}

	awaitOutput(t, output, "bye")

	go func() {
		for range output {
		}
	}()

	awaitServed(t, served)
}

func TestServeSessionSendsStderrAsBinaryOutput(t *testing.T) {
	_, output, served := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		io.WriteString(s.Stderr(), "oops") //nolint:errcheck // a lost write fails awaitOutput instead
	}), newTerminals(time.Minute))

	awaitOutput(t, output, "oops")
	awaitServed(t, served)
}

func TestServeSessionKeepsTheShellWhenTheBrowserDrops(t *testing.T) {
	ended := make(chan struct{})
	open := newTerminals(time.Minute)

	browser, output, served := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		defer close(ended)

		echoShell(s)
	}), open)

	awaitOutput(t, output, "[80x24]")

	require.NoError(t, browser.Close())
	awaitServed(t, served)

	select {
	case <-ended:
		t.Fatal("the shell ended with the browser's socket")
	case <-time.After(200 * time.Millisecond):
	}

	_, kept := open.get(sessionUID)
	assert.True(t, kept, "a dropped terminal has to be found to be resumed")
}

func TestServeSessionEndsAShellNoOneCanResumeWhenTheBrowserDrops(t *testing.T) {
	tests := []struct {
		description string
		opened      Credentials
	}{
		{
			description: "opened by an account that did not ask to resume it",
			opened:      Credentials{UserID: theOwner.userID, TenantID: tenantID},
		},
		{
			description: "opened through an API key",
			opened:      Credentials{TenantID: tenantID, Resumable: true},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			ended := make(chan struct{})
			open := newTerminals(time.Minute)
			client := dialShell(t, func(s gliderssh.Session) {
				defer close(ended)

				echoShell(s)
			})

			browser, output, served := browse(t, func(conn *Conn) error {
				return serveSession(t.Context(), conn, client, Dimensions{Cols: 80, Rows: 24}, log.NewEntry(log.StandardLogger()), open, &test.opened)
			})

			awaitOutput(t, output, "[80x24]")
			require.NoError(t, websocket.Message.Send(browser, `{"kind":1,"data":"attached"}`))
			awaitOutput(t, output, "attached")

			_, kept := open.get(sessionUID)
			assert.False(t, kept, "a terminal no one can resume is kept, so the resume route finds it")

			require.NoError(t, browser.Close())
			awaitServed(t, served)

			select {
			case <-ended:
			case <-time.After(5 * time.Second):
				t.Fatal("a terminal no one can resume outlived its dropped browser")
			}
		})
	}
}

func TestServeSessionEndsWhenTheBrowserLeavesBeforeTheShellOpens(t *testing.T) {
	asked := make(chan struct{})

	client := dialShell(t, echoShell, func(server *gliderssh.Server) {
		server.ChannelHandlers = map[string]gliderssh.ChannelHandler{
			"session": func(_ *gliderssh.Server, _ *gossh.ServerConn, _ gossh.NewChannel, ctx gliderssh.Context) {
				close(asked)
				<-ctx.Done()
			},
		}
	})

	ctx, leave := context.WithCancel(t.Context())
	defer leave()

	open := newTerminals(time.Minute)

	_, _, served := browse(t, func(conn *Conn) error {
		return serveSession(ctx, conn, client, Dimensions{Cols: 80, Rows: 24}, log.NewEntry(log.StandardLogger()), open, theCredentials)
	})

	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("the device was never asked for a session")
	}

	select {
	case err := <-served:
		t.Fatalf("the terminal ended (%v) while its browser waited for the device", err)
	case <-time.After(200 * time.Millisecond):
	}

	leave()

	select {
	case err := <-served:
		require.ErrorIs(t, err, ErrSession)
	case <-time.After(5 * time.Second):
		t.Fatal("a terminal without a shell outlived its browser")
	}

	closed := make(chan struct{})

	go func() {
		defer close(closed)

		client.Wait() //nolint:errcheck // the connection is closed whatever Wait reports
	}()

	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the connection to the device outlived the browser")
	}

	_, kept := open.get(sessionUID)
	assert.False(t, kept, "a terminal without a shell cannot be resumed")
}

func TestServeSessionKeepsTheShellWhenTheBrowserStopsAnsweringAfterItOpened(t *testing.T) {
	ended := make(chan struct{})
	open := newTerminals(time.Minute)

	client := dialShell(t, func(s gliderssh.Session) {
		defer close(ended)

		echoShell(s)
	})

	ctx, leave := context.WithCancel(t.Context())
	defer leave()

	browser, output, served := browse(t, func(conn *Conn) error {
		return serveSession(ctx, conn, client, Dimensions{Cols: 80, Rows: 24}, log.NewEntry(log.StandardLogger()), open, theCredentials)
	})

	awaitOutput(t, output, "[80x24]")

	leave()

	select {
	case <-ended:
		t.Fatal("the shell ended when its browser stopped answering")
	case <-time.After(200 * time.Millisecond):
	}

	_, kept := open.get(sessionUID)
	assert.True(t, kept, "a terminal whose browser stopped answering has to be found to be resumed")

	require.NoError(t, browser.Close())
	awaitServed(t, served)
}

func TestServeSessionNoticesTheBrowserDropWhileTheShellDoesNotReadItsInput(t *testing.T) {
	tests := []struct {
		description string
		opened      Credentials
		kept        bool
	}{
		{
			description: "a terminal no one can resume ends",
			opened:      Credentials{UserID: theOwner.userID, TenantID: tenantID},
			kept:        false,
		},
		{
			description: "a terminal that can be resumed is detached",
			opened:      *theCredentials,
			kept:        true,
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			ended := make(chan struct{})
			open := newTerminals(time.Minute)
			client := dialShell(t, func(s gliderssh.Session) {
				defer close(ended)

				<-s.Context().Done()
			})

			conns := make(chan *Conn, 1)

			browser, output, served := browse(t, func(conn *Conn) error {
				conns <- conn

				return serveSession(t.Context(), conn, client, Dimensions{Cols: 80, Rows: 24}, log.NewEntry(log.StandardLogger()), open, &test.opened)
			})

			go func() {
				for range output {
				}
			}()

			var sent atomic.Int64

			go func() {
				input := Message{Kind: messageKindInput, Data: strings.Repeat("x", TermniosMaxLineLength)}

				for {
					if err := websocket.JSON.Send(browser, input); err != nil {
						return
					}

					sent.Add(1)
				}
			}()

			require.Eventually(t, func() bool {
				before := sent.Load()
				time.Sleep(100 * time.Millisecond)

				return before > 0 && sent.Load() == before
			}, 30*time.Second, 10*time.Millisecond, "the shell never stopped taking input")

			require.NoError(t, browser.SetWriteDeadline(aLongTimeAgo), "the terminal reads no close frame while it waits on the shell")
			browser.Close() //nolint:errcheck // the close frame cannot reach a terminal that is not reading

			go (<-conns).KeepAlive()

			awaitServed(t, served)

			if test.kept {
				term, kept := open.get(sessionUID)
				require.True(t, kept, "a dropped terminal has to be found to be resumed")
				assert.NotNil(t, term.detachedAt.Load(), "the terminal did not notice that its browser dropped")

				return
			}

			select {
			case <-ended:
			case <-time.After(5 * time.Second):
				t.Fatal("a terminal no one can resume outlived its dropped browser")
			}
		})
	}
}

func TestServeSessionKeepsTheShellWhenTheBrowserGoesSilent(t *testing.T) {
	ended := make(chan struct{})
	open := newTerminals(time.Minute)

	client := dialShell(t, func(s gliderssh.Session) {
		defer close(ended)

		echoShell(s)
	})

	_, output, served := browse(t, func(conn *Conn) error {
		conn.Socket.(*websocket.Conn).SetReadDeadline(time.Now().Add(200 * time.Millisecond)) //nolint:errcheck,forbidigo,forcetypeassert // a socket deadline is wall-clock time, browse serves a WebSocket, and a deadline that failed to set keeps the terminal serving, which awaitServed fails on

		return serveSession(t.Context(), conn, client, Dimensions{Cols: 80, Rows: 24}, log.NewEntry(log.StandardLogger()), open, theCredentials)
	})

	go func() {
		for range output {
		}
	}()

	awaitServed(t, served)

	select {
	case <-ended:
		t.Fatal("the shell ended when the browser's socket timed out")
	case <-time.After(200 * time.Millisecond):
	}

	_, kept := open.get(sessionUID)
	assert.True(t, kept, "a browser that went silent has dropped, not closed the terminal")
}

func TestServeSessionKeepsTheShellWhenTheBrowserDropsMidMessage(t *testing.T) {
	ended := make(chan struct{})
	open := newTerminals(time.Minute)

	browser, output, served := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		defer close(ended)

		echoShell(s)
	}), open)

	awaitOutput(t, output, "[80x24]")

	require.NoError(t, websocket.Message.Send(browser, `{"kind":1,"da`))
	require.NoError(t, browser.Close())
	awaitServed(t, served)

	select {
	case <-ended:
		t.Fatal("the shell ended when the browser dropped halfway through a message")
	case <-time.After(200 * time.Millisecond):
	}

	_, kept := open.get(sessionUID)
	assert.True(t, kept, "a browser cut off mid-message has dropped, not broken the protocol")
}

func TestServeSessionEndsTheShellOnAMalformedMessage(t *testing.T) {
	ended := make(chan struct{})

	browser, output, served := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		defer close(ended)

		echoShell(s)
	}), newTerminals(time.Minute))

	awaitOutput(t, output, "[80x24]")

	require.NoError(t, websocket.Message.Send(browser, `{"kind":1,"data":5}`))

	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the shell outlived a browser that broke the protocol")
	}

	awaitServed(t, served)
}

func TestServeSessionEndsADroppedShellAfterTheTimeout(t *testing.T) {
	ended := make(chan struct{})
	open := newTerminals(100 * time.Millisecond)

	browser, output, served := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		defer close(ended)

		echoShell(s)
	}), open)

	awaitOutput(t, output, "[80x24]")

	require.NoError(t, browser.Close())
	awaitServed(t, served)

	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the dropped shell outlived the timeout")
	}

	assert.Eventually(t, func() bool {
		_, kept := open.get(sessionUID)

		return !kept
	}, 5*time.Second, 10*time.Millisecond, "a terminal that timed out cannot be resumed")
}

func TestServeSessionKeepsADroppedShellForADay(t *testing.T) {
	ended := make(chan struct{})
	now := clock.NewFixed(time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC))
	open := newTerminals(detachTimeout)
	open.clock = now

	browser, output, served := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		defer close(ended)

		echoShell(s)
	}), open)

	awaitOutput(t, output, "[80x24]")
	require.NoError(t, browser.Close())
	awaitServed(t, served)

	dropped := now.Now()

	for _, since := range []time.Duration{5 * time.Minute, 24*time.Hour - time.Nanosecond} {
		now.Set(dropped.Add(since))

		select {
		case <-ended:
			t.Fatalf("the dropped shell had ended %s after the drop", since)
		case <-time.After(100 * time.Millisecond):
		}

		listed := open.of(theCaller)
		require.Len(t, listed, 1, "a terminal dropped %s ago is still listed", since)
		assert.False(t, listed[0].Attached)
	}

	now.Set(dropped.Add(24 * time.Hour))

	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the dropped shell outlived a day")
	}

	assert.Eventually(t, func() bool {
		return len(open.of(theCaller)) == 0
	}, 5*time.Second, 10*time.Millisecond, "a terminal dropped a day ago is no longer listed")
}

func TestServeSessionForgetsADroppedShellThatExits(t *testing.T) {
	exit := make(chan struct{})
	open := newTerminals(time.Minute)

	browser, output, served := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		io.WriteString(s, "ready") //nolint:errcheck // a lost write fails awaitOutput instead
		<-exit
	}), open)

	awaitOutput(t, output, "ready")

	require.NoError(t, browser.Close())
	awaitServed(t, served)

	_, kept := open.get(sessionUID)
	require.True(t, kept, "the dropped terminal was not kept to begin with")

	close(exit)

	assert.Eventually(t, func() bool {
		_, kept := open.get(sessionUID)

		return !kept
	}, 5*time.Second, 10*time.Millisecond, "a terminal whose shell exited cannot be resumed")
}

func TestResumeReplaysTheOutputAfterTheOffset(t *testing.T) {
	cases := []struct {
		description string
		offset      int64
		want        string
	}{
		{description: "everything from the start", offset: 0, want: "onetwo"},
		{description: "only what came after the browser's last byte", offset: 3, want: "two"},
		{description: "from inside what the browser already had", offset: 2, want: "etwo"},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			more := make(chan struct{})
			open := newTerminals(time.Minute)

			browser, output, served := serveBrowser(t, dialShellAsTheTerminal(t, func(s gliderssh.Session) {
				io.WriteString(s, "one") //nolint:errcheck // a lost write fails awaitOutput instead
				<-more
				io.WriteString(s, "two") //nolint:errcheck // a lost write fails the resumed browser's read instead
				<-s.Context().Done()
			}), open)

			awaitOutput(t, output, "one")
			require.NoError(t, browser.Close())
			awaitServed(t, served)

			close(more)

			term, kept := open.get(sessionUID)
			require.True(t, kept, "the dropped terminal was not kept")

			require.Eventually(t, func() bool {
				term.writes.Lock()
				defer term.writes.Unlock()

				return term.output.written == int64(len("onetwo"))
			}, 5*time.Second, 10*time.Millisecond, "the shell's output while detached never reached the terminal")

			_, resumed, _ := resumeBrowser(t, open, tc.offset, Dimensions{Cols: 80, Rows: 24})

			assert.Equal(t, strconv.FormatInt(tc.offset, 10), awaitReplayStart(t, resumed), "the replay starts at the browser's own offset")
			assert.Equal(t, tc.want, awaitOutput(t, resumed, "two"))
		})
	}
}

func TestResumeTellsABrowserPastTheKeptOutputWhereItsReplayStarts(t *testing.T) {
	more := make(chan struct{})
	open := newTerminals(time.Minute)
	missed := strings.Repeat("x", recentOutputSize) + "end"

	browser, output, served := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		io.WriteString(s, "one") //nolint:errcheck // a lost write fails awaitOutput instead
		<-more
		io.WriteString(s, missed) //nolint:errcheck // a lost write fails the resumed browser's read instead
		<-s.Context().Done()
	}), open)

	awaitOutput(t, output, "one")
	require.NoError(t, browser.Close())
	awaitServed(t, served)

	close(more)

	term, kept := open.get(sessionUID)
	require.True(t, kept, "the dropped terminal was not kept")

	written := int64(len("one") + len(missed))

	require.Eventually(t, func() bool {
		term.writes.Lock()
		defer term.writes.Unlock()

		return term.output.written == written
	}, 5*time.Second, 10*time.Millisecond, "the shell's output while detached never reached the terminal")

	_, resumed, _ := resumeBrowser(t, open, int64(len("one")), Dimensions{Cols: 80, Rows: 24})

	start := awaitReplayStart(t, resumed)
	replay := awaitOutput(t, resumed, "end")

	assert.Equal(t, strconv.FormatInt(written-int64(len(replay)), 10), start, "the browser counts on from where the replay starts, not from its own offset")
	assert.Len(t, replay, recentOutputSize)
}

func TestResumeAppliesTheBrowsersSize(t *testing.T) {
	open := newTerminals(time.Minute)

	browser, output, served := serveBrowser(t, dialShell(t, echoShell), open)

	awaitOutput(t, output, "[80x24]")
	require.NoError(t, browser.Close())
	awaitServed(t, served)

	_, resumed, _ := resumeBrowser(t, open, 0, Dimensions{Cols: 100, Rows: 30})

	awaitOutput(t, resumed, "[100x30]")
}

func TestResumeReplacesTheAttachedBrowser(t *testing.T) {
	open := newTerminals(time.Minute)

	_, output, served := serveBrowser(t, dialShell(t, echoShell), open)

	awaitOutput(t, output, "[80x24]")

	resumed, resumedOutput, _ := resumeBrowser(t, open, int64(len("[80x24]")), Dimensions{Cols: 80, Rows: 24})

	awaitServed(t, served)

	require.NoError(t, websocket.JSON.Send(resumed, Message{Kind: messageKindInput, Data: "still here"}))
	awaitOutput(t, resumedOutput, "still here")
}

type heldClock struct {
	clock.Timers

	read    func()
	release chan struct{}
}

func (c *heldClock) Now() time.Time {
	c.read()
	<-c.release

	return c.Timers.Now()
}

func TestServeSessionSendsNoOutputBeforeTheTerminalIsKept(t *testing.T) {
	read := make(chan struct{})
	held := &heldClock{Timers: clock.New(), read: sync.OnceFunc(func() { close(read) }), release: make(chan struct{})}
	release := sync.OnceFunc(func() { close(held.release) })

	open := newTerminals(time.Minute)
	open.clock = held

	_, output, _ := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		io.WriteString(s, "one") //nolint:errcheck // a lost write fails awaitOutput instead
		<-s.Context().Done()
	}), open)
	t.Cleanup(release)

	select {
	case <-read:
	case <-time.After(5 * time.Second):
		t.Fatal("the terminal never recorded when it opened")
	}

	early := time.After(200 * time.Millisecond)

	for waiting := true; waiting; {
		select {
		case frame, ok := <-output:
			require.True(t, ok, "the terminal closed before it was kept")
			require.NotEqual(t, byte(websocket.BinaryFrame), frame.payloadType, "the browser received output from a terminal it cannot resume yet")
		case <-early:
			waiting = false
		}
	}

	_, kept := open.get(sessionUID)
	require.False(t, kept, "the terminal was kept before its opening time was recorded")

	release()
	awaitOutput(t, output, "one")

	_, kept = open.get(sessionUID)
	assert.True(t, kept, "the browser received output from a terminal it cannot resume")
}

func TestResumeTellsTheReplacedBrowserWhyItWasClosed(t *testing.T) {
	open := newTerminals(time.Minute)

	_, first, _ := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		io.WriteString(s, "one") //nolint:errcheck // a lost write fails awaitOutput instead
		<-s.Context().Done()
	}), open)

	awaitOutput(t, first, "one")

	_, resumed, _ := resumeBrowser(t, open, 0, Dimensions{Cols: 80, Rows: 24})
	awaitReplayStart(t, resumed)

	var last struct {
		Kind messageKind `json:"kind"`
		Data string      `json:"data"`
	}

	for {
		select {
		case frame, ok := <-first:
			if !ok {
				assert.Equal(t, messageKindError, last.Kind, "the replaced browser was closed without being told why")
				assert.Equal(t, ErrTerminalReplaced.Error(), last.Data)

				return
			}

			if frame.payloadType == websocket.TextFrame {
				require.NoError(t, json.Unmarshal(frame.data, &last))
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the replaced browser was never closed")
		}
	}
}

func TestResumeStopsTheDetachTimeout(t *testing.T) {
	open := newTerminals(300 * time.Millisecond)

	browser, output, served := serveBrowser(t, dialShell(t, echoShell), open)

	awaitOutput(t, output, "[80x24]")
	require.NoError(t, browser.Close())
	awaitServed(t, served)

	resumed, resumedOutput, _ := resumeBrowser(t, open, int64(len("[80x24]")), Dimensions{Cols: 80, Rows: 24})

	time.Sleep(600 * time.Millisecond)

	require.NoError(t, websocket.JSON.Send(resumed, Message{Kind: messageKindInput, Data: "past the timeout"}))
	awaitOutput(t, resumedOutput, "past the timeout")
}

func TestResumeRestartsTheDetachTimeoutOnTheNextDrop(t *testing.T) {
	ended := make(chan struct{})
	open := newTerminals(time.Second)

	browser, output, served := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		defer close(ended)

		echoShell(s)
	}), open)

	awaitOutput(t, output, "[80x24]")
	require.NoError(t, browser.Close())
	awaitServed(t, served)

	time.Sleep(600 * time.Millisecond)

	resumed, _, resumedServed := resumeBrowser(t, open, int64(len("[80x24]")), Dimensions{Cols: 80, Rows: 24})

	time.Sleep(600 * time.Millisecond)
	require.NoError(t, resumed.Close())
	awaitServed(t, resumedServed)

	select {
	case <-ended:
		t.Fatal("the second drop counted the time detached before the resume")
	case <-time.After(600 * time.Millisecond):
	}

	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the second drop never timed out")
	}
}

func keepTerminals(open *terminals, userID string, count int) {
	tenants := []string{tenantID, anotherTenantID}

	detachedAt := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

	for i := range count {
		kept := &terminal{owner: owner{userID: userID, tenantID: tenants[i%len(tenants)]}}
		if i%2 == 1 {
			kept.detachedAt.Store(&detachedAt)
		}

		open.add(fmt.Sprintf("%s-%d", userID, i), kept)
	}
}

func TestServeSessionRefusesAResumableTerminalPastTheLimit(t *testing.T) {
	open := newTerminals(time.Minute)
	keepTerminals(open, theOwner.userID, terminalsPerUser)

	_, _, served := serveBrowser(t, dialShell(t, echoShell), open)

	select {
	case err := <-served:
		require.ErrorIs(t, err, ErrTerminalLimit)
	case <-time.After(5 * time.Second):
		t.Fatal("the terminal past the limit kept serving")
	}

	_, kept := open.get(sessionUID)
	assert.False(t, kept, "a terminal past the limit is kept")
}

func TestServeSessionKeepsATerminalThatDropsAtTheLimit(t *testing.T) {
	open := newTerminals(time.Minute)
	keepTerminals(open, theOwner.userID, terminalsPerUser-1)

	browser, output, served := serveBrowser(t, dialShell(t, echoShell), open)

	awaitOutput(t, output, "[80x24]")
	require.NoError(t, browser.Close())
	awaitServed(t, served)

	_, kept := open.get(sessionUID)
	assert.True(t, kept, "a terminal that drops at the limit detaches like any other")
}

func TestResumeRefusesATerminalItDoesNotKeep(t *testing.T) {
	_, _, served := resumeBrowser(t, newTerminals(time.Minute), 0, Dimensions{Cols: 80, Rows: 24})

	select {
	case err := <-served:
		require.ErrorIs(t, err, ErrTerminalNotFound)
	case <-time.After(5 * time.Second):
		t.Fatal("the resume kept serving a terminal that is not kept")
	}
}

func TestOutputLog(t *testing.T) {
	cases := []struct {
		description string
		writes      []string
		offset      int64
		want        string
	}{
		{description: "everything after the offset when it is all kept", writes: []string{"abc", "def"}, offset: 2, want: "cdef"},
		{description: "only the newest bytes once past capacity", writes: []string{"abcd", "efgh"}, offset: 2, want: "cdefgh"},
		{description: "everything after the offset inside what is kept", writes: []string{"abcd", "efgh"}, offset: 4, want: "efgh"},
		{description: "what is kept when the offset fell out of it", writes: []string{"abcd", "efgh"}, offset: 0, want: "cdefgh"},
		{description: "nothing at the end of the output", writes: []string{"abc"}, offset: 3, want: ""},
		{description: "nothing at the end of the output once past capacity", writes: []string{"abcd", "efgh"}, offset: 8, want: ""},
		{description: "only the newest bytes of a write larger than capacity", writes: []string{"abcdefgh"}, offset: 0, want: "cdefgh"},
		{description: "nothing past the end of the output", writes: []string{"abc"}, offset: 10, want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			output := &outputLog{size: 6}

			for _, write := range tc.writes {
				output.write([]byte(write))
			}

			assert.Equal(t, tc.want, string(output.since(tc.offset)))
		})
	}
}

func TestTerminalsListATerminalWhoseBrowserStalledAWrite(t *testing.T) {
	open := newTerminals(time.Minute)
	stalled := &terminal{owner: theOwner}
	open.add(sessionUID, stalled)

	stalled.writes.Lock()
	defer stalled.writes.Unlock()

	listed := make(chan []keptTerminal, 1)
	go func() { listed <- open.of(theCaller) }()

	select {
	case kept := <-listed:
		assert.Len(t, kept, 1)
	case <-time.After(time.Second):
		t.Fatal("the list waited on the terminal's stalled write")
	}
}
