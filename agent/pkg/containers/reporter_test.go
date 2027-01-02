package containers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeEngine struct {
	mu      sync.Mutex
	answers map[string]string
	events  chan string
}

func (f *fakeEngine) set(path, answer string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.answers[path] = answer
}

func (f *fakeEngine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/events" {
		w.WriteHeader(http.StatusOK)
		_ = http.NewResponseController(w).Flush()

		for {
			select {
			case event := <-f.events:
				_, _ = io.WriteString(w, event)
				_ = http.NewResponseController(w).Flush()
			case <-r.Context().Done():
				return
			}
		}
	}

	f.mu.Lock()
	answer, ok := f.answers[r.URL.Path]
	f.mu.Unlock()

	if !ok {
		http.NotFound(w, r)

		return
	}

	_, _ = io.WriteString(w, answer)
}

func startEngine(t *testing.T, answers map[string]string) (*fakeEngine, func(context.Context) (net.Conn, error)) {
	t.Helper()

	for path, answer := range map[string]string{
		"/version": `{"Version":"29.10.2","ApiVersion":"1.57","Components":[{"Name":"Engine"}]}`,
		"/info":    `{"OperatingSystem":"Debian 13","KernelVersion":"7.3","Architecture":"x86_64","NCPU":12,"MemTotal":1024,"Driver":"overlayfs","Images":3}`,
	} {
		if _, set := answers[path]; !set {
			answers[path] = answer
		}
	}

	engine := &fakeEngine{answers: answers, events: make(chan string)}
	server := httptest.NewServer(engine)
	t.Cleanup(server.Close)

	return engine, func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}
}

func firstReport(t *testing.T, dial func(context.Context) (net.Conn, error)) *requests.ContainerReport {
	t.Helper()

	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	reports := make(chan *requests.ContainerReport)

	go NewReporter(dial, func(ctx context.Context, report *requests.ContainerReport) error {
		select {
		case reports <- report:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}).Run(ctx)

	return <-reports
}

func TestAReportDescribesEachContainer(t *testing.T) {
	_, dial := startEngine(t, map[string]string{
		"/containers/json":    `[{"Id":"bb"},{"Id":"aa"},{"Id":"gone"},{"Id":"cc","Names":["/stuck"],"Image":"redis","State":"dead","Labels":{"team":"a"}}]`,
		"/containers/cc/json": "not JSON",
		"/containers/aa/json": `{"Id":"aa","Name":"/shop-web-1","State":{"Status":"running","StartedAt":"2026-01-02T03:04:05Z","FinishedAt":"0001-01-01T00:00:00Z"},` +
			`"Config":{"Image":"nginx","Labels":{"com.docker.compose.project":"shop","long":"` + strings.Repeat("x", 256) + `","accents":"` + strings.Repeat("é", 200) + `"},"Env":["SECRET=1"]}}`,
		"/containers/bb/json": `{"Id":"bb","Name":"/root","State":{"Status":"exited","ExitCode":137},"Config":{"Image":"alpine"},"HostConfig":{"Privileged":true}}`,
	})

	report := firstReport(t, dial)

	assert.Equal(t, requests.ReportedEngine{
		Name: "Docker", Version: "29.10.2", APIVersion: "1.57", OS: "Debian 13", Kernel: "7.3", Arch: "x86_64",
		StorageDriver: "overlayfs", CPUs: 12, Memory: 1024, Images: 3,
	}, report.Engine)

	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	assert.Equal(t, []requests.ReportedContainer{
		{ID: "aa", Name: "shop-web-1", Image: "nginx", State: "running", Labels: map[string]string{"com.docker.compose.project": "shop", "accents": strings.Repeat("é", 200)}, StartedAt: &started},
		{ID: "bb", Name: "root", Image: "alpine", State: "exited", ExitCode: 137, Labels: map[string]string{}, HostHold: "privileged mode"},
		{ID: "cc", Name: "stuck", Image: "redis", State: "dead", Labels: map[string]string{"team": "a"}, HostHold: holdUnknown},
	}, report.Containers)
}

func TestADeviceWithoutContainersReportsAnEmptyList(t *testing.T) {
	_, dial := startEngine(t, map[string]string{"/containers/json": `[]`})

	report := firstReport(t, dial)

	sent, err := json.Marshal(report)
	require.NoError(t, err)
	assert.Contains(t, string(sent), `"containers":[]`, "the server refuses null")
}

func TestAChangeIsReportedAndSilenceIsNot(t *testing.T) {
	engine, dial := startEngine(t, map[string]string{"/containers/json": `[]`})
	reports := make(chan int)

	reporter := NewReporter(dial, func(_ context.Context, report *requests.ContainerReport) error {
		reports <- len(report.Containers)

		return nil
	})
	reporter.settle = 0

	go reporter.Run(t.Context())

	assert.Equal(t, 0, <-reports, "what there is when it starts")

	engine.events <- `{"Action":"die"}`

	engine.set("/containers/aa/json", `{"Id":"aa","State":{"Status":"running"}}`)
	engine.set("/containers/json", `[{"Id":"aa"}]`)

	engine.events <- `{"Action":"start"}`

	assert.Equal(t, 1, <-reports, "the event that changed nothing sent nothing")
}

func TestAReportTheServerRefusedGoesOutAgain(t *testing.T) {
	_, dial := startEngine(t, map[string]string{"/containers/json": `[]`})
	attempts := make(chan struct{})

	reporter := NewReporter(dial, func(context.Context, *requests.ContainerReport) error {
		attempts <- struct{}{}

		return errors.New("refused")
	})
	reporter.retry = 0

	go reporter.Run(t.Context())

	<-attempts
	<-attempts
}

func TestAServerThatTakesNoReportsIsAskedSeldom(t *testing.T) {
	_, dial := startEngine(t, map[string]string{"/containers/json": `[]`})
	attempts := make(chan struct{})

	reporter := NewReporter(dial, func(context.Context, *requests.ContainerReport) error {
		attempts <- struct{}{}

		return ErrUnsupported
	})
	reporter.retry, reporter.refresh = time.Hour, time.Millisecond

	go reporter.Run(t.Context())

	<-attempts
	<-attempts
}

func TestPodmanIsCalledByItsName(t *testing.T) {
	_, dial := startEngine(t, map[string]string{"/containers/json": `[]`, "/version": `{"Version":"5.6.0","Components":[{"Name":"Podman Engine"}]}`})

	engine := firstReport(t, dial).Engine
	assert.Equal(t, "Podman", engine.Name)
	assert.Equal(t, "5.6.0", engine.Version)
}

func TestAStateTheServerWouldRefuseIsMadeToFit(t *testing.T) {
	_, dial := startEngine(t, map[string]string{
		"/containers/json":   `[{"Id":"a"},{"Id":"b"},{"Id":"c"}]`,
		"/containers/a/json": `{"Id":"a","State":{"Status":"running"}}`,
		"/containers/b/json": `{"Id":"b"}`,
		"/containers/c/json": `{"Id":"c","State":{"Status":"` + strings.Repeat("x", 40) + `"}}`,
	})

	states := map[string]string{}
	for _, one := range firstReport(t, dial).Containers {
		states[one.ID] = one.State
	}

	assert.Equal(t, map[string]string{"a": "running", "b": "unknown", "c": strings.Repeat("x", 32)}, states)
}

func TestAReportTellsWhichContainersShareTheProcessesOfOneThatReachesTheHost(t *testing.T) {
	answers := map[string]string{
		"/containers/json":     `[{"Id":"web"},{"Id":"probe"},{"Id":"db"}]`,
		"/containers/web/json": `{"Id":"web"}`, "/containers/db/json": `{"Id":"db"}`,
		"/containers/probe/json": `{"Id":"probe","HostConfig":{"PidMode":"container:web"},"Mounts":[{"Type":"bind","Source":"/"}]}`,
	}

	holds := func() map[string]string {
		_, dial := startEngine(t, answers)

		report := firstReport(t, dial)

		found := map[string]string{}
		for _, one := range report.Containers {
			found[one.ID] = one.HostHold
		}

		return found
	}

	assert.Equal(t, map[string]string{
		"web": "its processes shared with a container that reaches the host", "probe": `the host path "/" mounted`, "db": "",
	}, holds())

	answers["/containers/json"] = `[{"Id":"web"},{"Id":"db"},{"Id":"probe","State":"running"}]`
	answers["/containers/probe/json"] = "not JSON"

	assert.Equal(t, map[string]string{"web": holdUnknown, "probe": holdUnknown, "db": holdUnknown}, holds())
}
