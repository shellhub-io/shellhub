package containers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"reflect"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	log "github.com/sirupsen/logrus"
)

const (
	settle  = time.Second
	refresh = 10 * time.Minute
	retry   = 30 * time.Second
	sending = time.Minute
	reading = 2 * time.Minute

	restPerPass = 5
)

// ErrUnsupported is what a [Send] returns for a server that takes no reports.
var ErrUnsupported = errors.New("the server takes no container reports")

// Send delivers a report to the server. It returns [ErrUnsupported] when the server takes no reports, and
// the reporter then waits ten minutes before trying again. After any other error it waits thirty seconds.
type Send func(ctx context.Context, report *requests.ContainerReport) error

// Reporter keeps the server's list of the device's containers the same as the engine's.
type Reporter struct {
	engine *engine
	send   Send

	settle, refresh, retry time.Duration
}

// NewReporter returns a reporter that reads the engine through dial and hands each report to send.
func NewReporter(dial func(context.Context) (net.Conn, error), send Send) *Reporter {
	return &Reporter{engine: newEngine(dial), send: send, settle: settle, refresh: refresh, retry: retry}
}

// Run reports the containers when it starts, a second after the engine says one changed, and every ten
// minutes, until ctx is done. It rests five times as long as reading the engine took, so a device with
// many containers is not read without pause. While the engine or the server is out of reach it tries
// again every thirty seconds, and every ten minutes when the server takes no reports. A report equal to the last one the server took goes out only every ten minutes.
func (r *Reporter) Run(ctx context.Context) {
	for ctx.Err() == nil {
		err := r.follow(ctx)
		if err != nil && ctx.Err() == nil {
			log.WithError(err).Debug("stopped following the device's containers")
		}

		if errors.Is(err, ErrUnsupported) {
			wait(ctx, r.refresh)
		} else {
			wait(ctx, r.retry)
		}
	}
}

func wait(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}

func (r *Reporter) follow(ctx context.Context) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	stream, err := r.engine.changes(ctx)
	if err != nil {
		return err
	}
	defer stream.Close() //nolint:errcheck // the stream is over

	changed := make(chan struct{}, 1)
	ended := make(chan error, 1)

	go func() { ended <- listen(stream, changed) }()

	again := time.NewTicker(r.refresh)
	defer again.Stop()

	var last *requests.ContainerReport

	for {
		report, took, err := r.read(ctx)
		if err != nil {
			return err
		}

		if !reflect.DeepEqual(report, last) {
			if err := r.deliver(ctx, report); err != nil {
				return err
			}

			last = report
		}

		select {
		case <-changed:
			wait(ctx, max(r.settle, restPerPass*took))
		case <-again.C:
			last = nil
		case err := <-ended:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (r *Reporter) read(ctx context.Context) (report *requests.ContainerReport, took time.Duration, err error) {
	ctx, cancel := context.WithTimeout(ctx, reading)
	defer cancel()

	started := time.Now() //nolint:forbidigo // how long the engine takes to answer

	report, err = r.engine.report(ctx)

	return report, time.Since(started), err
}

func (r *Reporter) deliver(ctx context.Context, report *requests.ContainerReport) error {
	ctx, cancel := context.WithTimeout(ctx, sending)
	defer cancel()

	return r.send(ctx, report)
}

func listen(stream io.Reader, changed chan<- struct{}) error {
	events := json.NewDecoder(stream)

	for {
		var event json.RawMessage
		if err := events.Decode(&event); err != nil {
			return err
		}

		select {
		case changed <- struct{}{}:
		default:
		}
	}
}
