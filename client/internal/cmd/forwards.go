package cmd

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/spf13/cobra"
)

const (
	forwardsDir = "forwards"
	endedKept   = time.Hour
	stopWait    = 5 * time.Second
	recordPoll  = 50 * time.Millisecond
)

var now = clock.New().Now

var (
	detach    = detachProcess
	terminate = terminateProcess
)

var forwardID = regexp.MustCompile(`^[0-9a-f]{6}$`)

type forwardMode string

const (
	modeForeground forwardMode = "foreground"
	modeBackground forwardMode = "background"
	modeService    forwardMode = "service"
)

type forwardPorts struct {
	Local  string `json:"local"`
	Remote string `json:"remote"`
}

type forwardRecord struct {
	ID      string         `json:"id"`
	PID     int            `json:"pid"`
	Device  string         `json:"device"`
	Mode    forwardMode    `json:"mode"`
	State   forwardState   `json:"state"`
	Reason  string         `json:"reason,omitempty"`
	Ports   []forwardPorts `json:"ports"`
	Started time.Time      `json:"started"`
	Ended   time.Time      `json:"ended,omitzero"`
}

func detachProcess(args []string, logPath string) (func(), error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}

	log, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600) //nolint:gosec // the log lives in the CLI's own directory
	if err != nil {
		return nil, err
	}
	defer func() { _ = log.Close() }()

	child := exec.Command(self, args...) //nolint:gosec,noctx // the CLI starts itself, detached, and must outlive this command's context
	child.Stdout, child.Stderr = log, log
	child.SysProcAttr = detachAttributes()

	if err := child.Start(); err != nil {
		return nil, err
	}

	return func() { _ = child.Process.Kill() }, nil
}

func newForwardID() string {
	id := make([]byte, 3) //nolint:mnd // six hex digits are enough to tell forwards apart
	_, _ = rand.Read(id)

	return hex.EncodeToString(id)
}

func forwardsPath(name string) (string, error) {
	dir, err := session.EnsureDir()
	if err != nil {
		return "", err
	}

	forwards := filepath.Join(dir, forwardsDir)
	if err := os.MkdirAll(forwards, 0o700); err != nil {
		return "", err
	}

	return filepath.Join(forwards, name), nil
}

func writeRecord(record forwardRecord) error {
	path, err := forwardsPath(record.ID + ".json")
	if err != nil {
		return err
	}

	data, err := json.Marshal(record)
	if err != nil {
		return err
	}

	return session.WriteFileIn(filepath.Dir(path), filepath.Base(path), data)
}

func lockPath(id string) (string, error) { return forwardsPath(id + ".lock") }

func running(id string) bool {
	path, err := lockPath(id)

	return err == nil && session.Held(path)
}

func removeRecord(id string) {
	for _, name := range []string{id + ".json", id + ".log", id + ".lock"} {
		if path, err := forwardsPath(name); err == nil {
			_ = os.Remove(path)
		}
	}
}

func readRecord(id string) (forwardRecord, error) {
	var record forwardRecord

	path, err := forwardsPath(id + ".json")
	if err != nil {
		return record, err
	}

	data, err := os.ReadFile(path) //nolint:gosec // a file the CLI wrote in its own directory
	if err != nil {
		return record, err
	}

	return record, json.Unmarshal(data, &record)
}

func pruneRecords() ([]forwardRecord, error) {
	dir, err := forwardsPath("")
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	records := make([]forwardRecord, 0, len(entries))

	for _, entry := range entries {
		id, found := strings.CutSuffix(entry.Name(), ".json")
		if !found {
			continue
		}

		record, err := readRecord(id)
		if err != nil {
			continue
		}

		switch {
		case record.State != stateEnded && !running(id):
			removeRecord(id)

			continue
		case record.State == stateEnded && now().Sub(record.Ended) > endedKept:
			removeRecord(id)

			continue
		}

		records = append(records, record)
	}

	sort.Slice(records, func(i, j int) bool { return records[i].Started.Before(records[j].Started) })

	return records, nil
}

type recorder struct {
	mu      sync.Mutex
	record  forwardRecord
	release func()
	notice  io.Writer
}

func (r *recorder) start() error {
	path, err := lockPath(r.record.ID)
	if err != nil {
		return err
	}

	release, err := session.Hold(path)
	if err != nil {
		return fmt.Errorf("forward %s: %w", r.record.ID, err)
	}

	r.release = release

	if err := writeRecord(r.record); err != nil {
		release()

		return err
	}

	return nil
}

func (r *recorder) update(change func(*forwardRecord)) {
	r.mu.Lock()
	defer r.mu.Unlock()

	change(&r.record)

	if err := writeRecord(r.record); err != nil {
		_, _ = fmt.Fprintf(r.notice, "could not record forward %s: %v\n", r.record.ID, err)
	}
}

func (r *recorder) finish(err error) {
	if err == nil {
		r.discard()

		return
	}

	defer r.release()

	r.update(func(record *forwardRecord) {
		record.State, record.Ended = stateEnded, now()
		if record.Reason == "" {
			record.Reason = err.Error()
		}
	})
}

func (r *recorder) discard() {
	defer r.release()

	removeRecord(r.record.ID)
}

func stopRecord(ctx context.Context, record forwardRecord) error {
	if record.State == stateEnded || !running(record.ID) {
		removeRecord(record.ID)

		return nil
	}

	if err := terminate(record.PID); err != nil {
		return fmt.Errorf("forward %s: %w", record.ID, err)
	}

	deadline := now().Add(stopWait)
	for now().Before(deadline) {
		if !running(record.ID) {
			removeRecord(record.ID)

			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(recordPoll):
		}
	}

	return fmt.Errorf("forward %s (pid %d) did not stop within %s", record.ID, record.PID, stopWait)
}

func stopAllForwards(ctx context.Context) error {
	records, err := pruneRecords()
	if err != nil {
		return err
	}

	var errs []error

	for _, record := range records {
		errs = append(errs, stopRecord(ctx, record))
	}

	return errors.Join(errs...)
}

type forwardRow struct {
	ID     string `json:"id"`
	Device string `json:"device"`
	Local  string `json:"local"`
	Remote string `json:"remote"`
	State  string `json:"state"`
	Mode   string `json:"mode"`
	Since  string `json:"since"`
	Reason string `json:"reason,omitempty"`
}

func age(since time.Time) string {
	elapsed := now().Sub(since).Round(time.Second)
	if elapsed >= time.Hour {
		return elapsed.Round(time.Minute).String()
	}

	return elapsed.String()
}

func rowsOf(records []forwardRecord) []forwardRow {
	rows := make([]forwardRow, 0, len(records))

	for _, record := range records {
		ports := record.Ports
		if len(ports) == 0 {
			ports = []forwardPorts{{Local: "-", Remote: record.Device}}
		}

		for _, port := range ports {
			rows = append(rows, forwardRow{
				ID: record.ID, Device: record.Device, Local: port.Local, Remote: port.Remote,
				State: string(record.State), Mode: string(record.Mode), Since: age(record.Started), Reason: record.Reason,
			})
		}
	}

	return rows
}

func newForwardListCommand() *cobra.Command {
	var output string

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "List the forwards running on this machine",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if output != "" && output != "json" {
				return errOnlyJSONOutput
			}

			records, err := pruneRecords()
			if err != nil {
				return err
			}

			rows := rowsOf(records)

			if output == "json" {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(rows)
			}

			table := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 3, ' ', 0) //nolint:mnd // three spaces between columns
			_, _ = fmt.Fprintln(table, "ID\tDEVICE\tLOCAL\tREMOTE\tSTATE\tMODE\tSINCE")

			for _, row := range rows {
				state := row.State
				if row.Reason != "" {
					state += ": " + row.Reason
				}

				cells := []string{row.ID, row.Device, row.Local, row.Remote, state, row.Mode, row.Since}
				for i, cell := range cells {
					cells[i] = printableCell(cell)
				}

				_, _ = fmt.Fprintln(table, strings.Join(cells, "\t"))
			}

			return table.Flush()
		},
	}

	command.Flags().StringVarP(&output, "output", "o", "", "output format: json")

	return command
}

func newForwardStopCommand() *cobra.Command {
	var all bool

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "stop <id>... | --all",
		Short: "Stop forwards running on this machine",
		RunE: func(cmd *cobra.Command, args []string) error {
			if all == (len(args) > 0) {
				return errors.New("name the forwards to stop, or pass --all")
			}

			if all {
				return stopAllForwards(cmd.Context())
			}

			var errs []error

			for _, id := range args {
				if !forwardID.MatchString(id) {
					errs = append(errs, fmt.Errorf("%q is not a forward id; see `shellhub port-forward ls`", id))

					continue
				}

				record, err := readRecord(id)
				if errors.Is(err, os.ErrNotExist) {
					errs = append(errs, fmt.Errorf("no forward %s; see `shellhub port-forward ls`", id))

					continue
				}

				if err != nil {
					errs = append(errs, err)

					continue
				}

				errs = append(errs, stopRecord(cmd.Context(), record))
			}

			return errors.Join(errs...)
		},
	}

	command.Flags().BoolVar(&all, "all", false, "stop every forward")

	return command
}
