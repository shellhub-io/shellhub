package cmd

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

type deviceRun struct {
	login   string
	command string
	pty     bool
	term    string
	cols    uint32
	rows    uint32
	resized [][2]uint32
}

type fakeDevice struct {
	mu sync.Mutex

	signer   gossh.Signer
	accepted gossh.PublicKey
	runs     []*deviceRun
	forwards []string

	handle func(run *deviceRun, stdin io.Reader, stdout, stderr io.Writer) uint32
	files  *sftp.Handlers
	timed  *timedFiles
	noSFTP bool

	connector bool

	conns        []*gossh.ServerConn
	frozen       bool
	refused      bool
	refusals     int
	jumpRefusals int
}

func (d *fakeDevice) drop() {
	d.mu.Lock()
	conns := d.conns
	d.conns = nil
	d.mu.Unlock()

	for _, conn := range conns {
		_ = conn.Close()
	}
}

func (d *fakeDevice) freeze() {
	d.mu.Lock()
	d.frozen = true
	d.mu.Unlock()
}

func (d *fakeDevice) thaw() {
	d.mu.Lock()
	d.frozen = false
	d.mu.Unlock()
}

func (d *fakeDevice) answer(requests <-chan *gossh.Request) {
	for request := range requests {
		d.mu.Lock()
		frozen := d.frozen
		d.mu.Unlock()

		if frozen {
			continue
		}

		if request.WantReply {
			_ = request.Reply(true, nil)
		}
	}
}

func newFakeDevice(t *testing.T) *fakeDevice {
	t.Helper()

	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := gossh.NewSignerFromKey(private)
	require.NoError(t, err)

	files := sftp.InMemHandler()
	timed := &timedFiles{FileReader: files.FileGet, FileWriter: files.FilePut, FileCmder: files.FileCmd, FileLister: files.FileList, mtimes: map[string]time.Time{}, modes: map[string]os.FileMode{}, links: map[string]string{}, real: map[string]string{}, writtenAt: map[string]os.FileMode{}} //nolint:exhaustruct // the lock needs no value, and a test that lists a directory naming itself sets selfIn
	files.FileGet, files.FilePut, files.FileCmd, files.FileList = timed, timed, timed, timed

	return &fakeDevice{signer: signer, files: &files, timed: timed} //nolint:exhaustruct // the remaining fields are set by the test
}

func (d *fakeDevice) hostKey() string {
	return strings.TrimSpace(string(gossh.MarshalAuthorizedKey(d.signer.PublicKey())))
}

func (d *fakeDevice) recorded() []*deviceRun {
	d.mu.Lock()
	defer d.mu.Unlock()

	return append([]*deviceRun(nil), d.runs...)
}

func (d *fakeDevice) serve(t *testing.T, conn net.Conn) {
	t.Helper()

	config := &gossh.ServerConfig{ //nolint:exhaustruct // the remaining fields keep their defaults
		PublicKeyCallback: func(meta gossh.ConnMetadata, key gossh.PublicKey) (*gossh.Permissions, error) { //nolint:gosec // the fake only counts refusals for the tests; it grants nothing from that state
			d.mu.Lock()
			defer d.mu.Unlock()

			if d.accepted != nil && string(d.accepted.Marshal()) != string(key.Marshal()) {
				d.refusals++

				return nil, errDeviceRefused
			}

			return &gossh.Permissions{Extensions: map[string]string{"login": meta.User()}}, nil //nolint:exhaustruct // only the login is carried
		},
	}
	config.AddHostKey(d.signer)

	server, channels, requests, err := gossh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer func() { _ = server.Close() }()

	d.mu.Lock()
	d.conns = append(d.conns, server)
	d.mu.Unlock()

	go d.answer(requests)

	for incoming := range channels {
		switch incoming.ChannelType() {
		case "session":
			go d.session(server.Permissions.Extensions["login"], incoming)
		case "direct-tcpip":
			d.mu.Lock()
			connector := d.connector
			d.mu.Unlock()

			if connector {
				_ = incoming.Reject(gossh.ConnectionFailed, "failed dialing the agent to host and port: ssh: rejected: administratively prohibited (port forwarding is disabled)")

				continue
			}

			go d.forward(t.Context(), incoming)
		default:
			_ = incoming.Reject(gossh.UnknownChannelType, "unknown channel type")
		}
	}
}

var errDeviceRefused = errors.New("the device refused the key")

func (d *fakeDevice) session(login string, incoming gossh.NewChannel) {
	channel, requests, err := incoming.Accept()
	if err != nil {
		return
	}
	defer func() { _ = channel.Close() }()

	run := &deviceRun{login: login} //nolint:exhaustruct // filled from the requests below

	for request := range requests {
		switch request.Type {
		case "pty-req":
			var pty struct {
				Term             string
				Cols, Rows, W, H uint32
				Modes            string
			}
			_ = gossh.Unmarshal(request.Payload, &pty)

			d.mu.Lock()
			run.pty, run.term, run.cols, run.rows = true, pty.Term, pty.Cols, pty.Rows
			d.mu.Unlock()

			_ = request.Reply(true, nil)
		case "window-change":
			if len(request.Payload) >= 8 {
				d.mu.Lock()
				run.resized = append(run.resized, [2]uint32{binary.BigEndian.Uint32(request.Payload), binary.BigEndian.Uint32(request.Payload[4:])})
				d.mu.Unlock()
			}
		case "subsystem":
			var subsystem struct{ Name string }
			_ = gossh.Unmarshal(request.Payload, &subsystem)

			if subsystem.Name != "sftp" || d.noSFTP {
				_ = request.Reply(false, nil)

				continue
			}

			_ = request.Reply(true, nil)

			server := sftp.NewRequestServer(channel, *d.files)
			_ = server.Serve()
			_ = server.Close()

			return
		case "shell", "exec":
			if request.Type == "exec" {
				var exec struct{ Command string }
				_ = gossh.Unmarshal(request.Payload, &exec)
				run.command = exec.Command
			}

			_ = request.Reply(true, nil)

			d.mu.Lock()
			d.runs = append(d.runs, run)
			handle := d.handle
			d.mu.Unlock()

			go func() {
				status := uint32(0)
				if handle != nil {
					status = handle(run, channel, channel, channel.Stderr())
				}

				_ = channel.CloseWrite()
				_, _ = channel.SendRequest("exit-status", false, gossh.Marshal(struct{ Status uint32 }{status}))
				_ = channel.Close()
			}()
		default:
			_ = request.Reply(false, nil)
		}
	}
}

func (d *fakeDevice) forward(ctx context.Context, incoming gossh.NewChannel) {
	var destination struct {
		Host       string
		Port       uint32
		OriginHost string
		OriginPort uint32
	}

	if err := gossh.Unmarshal(incoming.ExtraData(), &destination); err != nil {
		_ = incoming.Reject(gossh.ConnectionFailed, "malformed direct-tcpip request")

		return
	}

	address := net.JoinHostPort(destination.Host, strconv.FormatUint(uint64(destination.Port), 10))

	d.mu.Lock()
	d.forwards = append(d.forwards, address)
	d.mu.Unlock()

	upstream, err := new(net.Dialer).DialContext(ctx, "tcp", address)
	if err != nil {
		_ = incoming.Reject(gossh.ConnectionFailed, err.Error())

		return
	}

	channel, requests, err := incoming.Accept()
	if err != nil {
		_ = upstream.Close()

		return
	}

	go gossh.DiscardRequests(requests)

	replied := make(chan struct{})

	go func() {
		defer close(replied)

		_, _ = io.Copy(channel, upstream)
		_ = channel.CloseWrite()
	}()

	_, _ = io.Copy(upstream, channel)

	if half, ok := upstream.(*net.TCPConn); ok {
		_ = half.CloseWrite()
	}

	<-replied
	_ = upstream.Close()
	_ = channel.Close()
}

type channelConn struct {
	gossh.Channel
}

func (channelConn) LocalAddr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)} } //nolint:exhaustruct // the port is not known

func (channelConn) RemoteAddr() net.Addr             { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)} } //nolint:exhaustruct // the port is not known
func (channelConn) SetDeadline(time.Time) error      { return nil }
func (channelConn) SetReadDeadline(time.Time) error  { return nil }
func (channelConn) SetWriteDeadline(time.Time) error { return nil }

func (d *fakeDevice) gateway(t *testing.T) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	config := &gossh.ServerConfig{ //nolint:exhaustruct // the remaining fields keep their defaults
		PublicKeyCallback: func(meta gossh.ConnMetadata, _ gossh.PublicKey) (*gossh.Permissions, error) {
			if meta.User() != jumpUser {
				return nil, errDeviceRefused
			}

			return &gossh.Permissions{}, nil //nolint:exhaustruct // nothing is carried
		},
	}
	config.AddHostKey(d.signer)

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go func() {
				server, channels, requests, err := gossh.NewServerConn(conn, config)
				if err != nil {
					return
				}
				defer func() { _ = server.Close() }()

				go gossh.DiscardRequests(requests)

				for incoming := range channels {
					if incoming.ChannelType() != "direct-tcpip" {
						_ = incoming.Reject(gossh.UnknownChannelType, "a jump carries direct-tcpip only")

						continue
					}

					d.mu.Lock()
					refused := d.refused
					d.mu.Unlock()

					if refused {
						d.mu.Lock()
						d.jumpRefusals++
						d.mu.Unlock()

						_ = incoming.Reject(gossh.Prohibited, "no device by that name accepts this key; run `shellhub login`")

						continue
					}

					channel, reqs, err := incoming.Accept()
					if err != nil {
						continue
					}

					go gossh.DiscardRequests(reqs)
					go d.serve(t, channelConn{Channel: channel})
				}
			}()
		}
	}()

	return listener.Addr().String()
}

type timedFiles struct {
	sftp.FileReader
	sftp.FileWriter
	sftp.FileCmder
	sftp.FileLister

	mu     sync.Mutex
	mtimes map[string]time.Time
	modes  map[string]os.FileMode
	links  map[string]string
	selfIn string
	real   map[string]string

	writtenAt map[string]os.FileMode
}

type modeAtFirstWrite struct {
	io.WriterAt

	once   sync.Once
	record func()
}

func (w *modeAtFirstWrite) WriteAt(data []byte, offset int64) (int, error) {
	w.once.Do(w.record)

	return w.WriterAt.WriteAt(data, offset)
}

func (f *timedFiles) Filewrite(request *sftp.Request) (io.WriterAt, error) {
	writer, err := f.FileWriter.Filewrite(request)
	if err != nil {
		return writer, err
	}

	name := request.Filepath

	return &modeAtFirstWrite{WriterAt: writer, once: sync.Once{}, record: func() {
		f.mu.Lock()
		f.writtenAt[name] = f.modes[name]
		f.mu.Unlock()
	}}, nil
}

type selfEntry struct{}

func (selfEntry) Name() string       { return "./" }
func (selfEntry) Size() int64        { return 0 }
func (selfEntry) Mode() os.FileMode  { return os.ModeDir | 0o755 }
func (selfEntry) ModTime() time.Time { return time.Time{} }
func (selfEntry) IsDir() bool        { return true }
func (selfEntry) Sys() any           { return nil }

type timedInfo struct {
	os.FileInfo

	mtime *time.Time
	mode  *os.FileMode
}

func (i timedInfo) ModTime() time.Time {
	if i.mtime != nil {
		return *i.mtime
	}

	return i.FileInfo.ModTime()
}

func (i timedInfo) Mode() os.FileMode {
	if i.mode != nil {
		return i.FileInfo.Mode()&^os.ModePerm | *i.mode
	}

	return i.FileInfo.Mode()
}

func (f *timedFiles) Filecmd(request *sftp.Request) error {
	if request.Method == "Setstat" || request.Method == "Fsetstat" {
		f.mu.Lock()

		if request.AttrFlags().Acmodtime {
			f.mtimes[request.Filepath] = time.Unix(int64(request.Attributes().Mtime), 0)
		}

		if request.AttrFlags().Permissions {
			f.modes[request.Filepath] = request.Attributes().FileMode().Perm()
		}

		f.mu.Unlock()

		return nil
	}

	if request.Method == "Symlink" {
		f.mu.Lock()
		f.links[request.Target] = request.Filepath
		f.mu.Unlock()
	}

	return f.FileCmder.Filecmd(request)
}

func (f *timedFiles) stamped(dir string, info os.FileInfo, self, follow bool) os.FileInfo {
	name := request(dir, info.Name(), self)

	f.mu.Lock()
	defer f.mu.Unlock()

	if target, ok := f.links[name]; ok && follow {
		name = target
	}

	stamped := timedInfo{FileInfo: info, mtime: nil, mode: nil}
	if mtime, ok := f.mtimes[name]; ok {
		stamped.mtime = &mtime
	}

	if mode, ok := f.modes[name]; ok {
		stamped.mode = &mode
	}

	return stamped
}

func request(dir, name string, self bool) string {
	if self {
		return dir
	}

	return strings.TrimSuffix(dir, "/") + "/" + name
}

func (f *timedFiles) Fileread(request *sftp.Request) (io.ReaderAt, error) {
	request.Filepath = f.throughLinks(request.Filepath)

	return f.FileReader.Fileread(request)
}

func (f *timedFiles) throughLinks(name string) string {
	f.mu.Lock()
	defer f.mu.Unlock()

	for link, target := range f.links {
		if rest, ok := strings.CutPrefix(name, link+"/"); ok {
			return target + "/" + rest
		}
	}

	return name
}

func (f *timedFiles) RealPath(name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if answer, ok := f.real[name]; ok {
		return answer, nil
	}

	return path.Clean("/" + name), nil
}

func (f *timedFiles) Filelist(request *sftp.Request) (sftp.ListerAt, error) {
	lister, err := f.FileLister.Filelist(request)
	if err != nil {
		return lister, err
	}

	var infos []os.FileInfo

	for offset := int64(0); ; {
		page := make([]os.FileInfo, 16)
		n, err := lister.ListAt(page, offset)
		infos = append(infos, page[:n]...)
		offset += int64(n)

		if err != nil || n == 0 {
			break
		}
	}

	f.mu.Lock()
	if request.Method == "List" && request.Filepath == f.selfIn {
		infos = append(infos, selfEntry{})
	}
	f.mu.Unlock()

	self := request.Method != "List"
	for i, info := range infos {
		infos[i] = f.stamped(request.Filepath, info, self, request.Method == "Stat")
	}

	return listerOf(infos), nil
}

type listerOf []os.FileInfo

func (l listerOf) ListAt(out []os.FileInfo, offset int64) (int, error) {
	if offset >= int64(len(l)) {
		return 0, io.EOF
	}

	n := copy(out, l[offset:])

	return n, nil
}
