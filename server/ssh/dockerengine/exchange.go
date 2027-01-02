package dockerengine

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
)

const (
	exitWithin = time.Second
	exitPoll   = 50 * time.Millisecond
)

type exchange struct {
	ctx    context.Context
	proxy  *Proxy
	call   *Call
	record Record
	next   responseFilter

	status int
	open   bool
	over   atomic.Bool
}

func (o *exchange) see(resp *http.Response) error {
	o.status = resp.StatusCode

	switch {
	case o.call.creates && resp.StatusCode == http.StatusCreated:
		if err := o.created(resp); err != nil {
			return err
		}
	case o.call.Exec != "" && strings.HasPrefix(resp.Header.Get("Content-Type"), "application/vnd.docker."):
		resp.Body = o.watchTheEnd(resp.Body)
	}

	if o.next == nil {
		return nil
	}

	return o.next(resp)
}

func (o *exchange) created(resp *http.Response) error {
	raw, err := readAnswer(resp)
	if err != nil {
		return err
	}

	replaceAnswer(resp, raw)

	var answer struct {
		ID string `json:"Id"`
	}

	if err := json.Unmarshal(raw, &answer); err != nil {
		return err
	}

	name := o.call.Name

	if o.call.Operation == models.ContainerExec {
		o.open = true
	} else if name == "" {
		if found, err := o.proxy.engine.inspect(resp.Request.Context(), kindContainer, answer.ID); err == nil {
			name = strings.TrimPrefix(found.name, "/")
		}
	}

	if err := o.record.Created(answer.ID, name); err != nil {
		return unrecorded()
	}

	return nil
}

func (o *exchange) end() {
	alreadyRunning := o.status == http.StatusConflict
	turnedDown := o.status >= http.StatusBadRequest && !alreadyRunning
	if o.open && !o.over.Load() && !turnedDown {
		return
	}

	o.record.End(o.status == 0 || o.status >= http.StatusBadRequest)
}

func (o *exchange) stillRuns() bool {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(o.ctx), exitWithin)
	defer cancel()

	for {
		running, err := o.proxy.engine.execRuns(ctx, o.call.Exec)
		if err != nil {
			return !isMissing(err)
		}

		if !running {
			return false
		}

		select {
		case <-ctx.Done():
			return true
		case <-time.After(exitPoll):
		}
	}
}

func (o *exchange) watchTheEnd(body io.ReadCloser) io.ReadCloser {
	watched := watchedBody{ReadCloser: body, ended: sync.OnceFunc(func() { o.over.Store(!o.stillRuns()) })}

	if duplex, ok := body.(io.ReadWriteCloser); ok {
		return watchedDuplex{watchedBody: watched, duplex: duplex}
	}

	return watched
}

type watchedBody struct {
	io.ReadCloser
	ended func()
}

func (b watchedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if errors.Is(err, io.EOF) {
		b.ended()
	}

	return n, err
}

type watchedDuplex struct {
	watchedBody
	duplex io.ReadWriteCloser
}

func (d watchedDuplex) Write(p []byte) (int, error) { return d.duplex.Write(p) }

func (d watchedDuplex) CloseWrite() error {
	if half, ok := d.duplex.(interface{ CloseWrite() error }); ok {
		return half.CloseWrite()
	}

	return http.ErrNotSupported
}
