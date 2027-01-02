package dockerengine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/hosthold"
)

type kind string

const (
	kindContainer kind = "container"
	kindNetwork   kind = "network"
	kindVolume    kind = "volume"
	kindImage     kind = "image"
)

type resource struct {
	id     string
	name   string
	labels map[string]string

	driver  string
	options map[string]string
	holds   hosthold.Container
}

type execution struct {
	container  string
	command    string
	privileged bool
}

type engine struct {
	transport http.RoundTripper
}

func (e engine) get(ctx context.Context, path string, query url.Values, limit int64, into any) error {
	target := url.URL{Scheme: "http", Host: "docker", Path: path, RawQuery: query.Encode()}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return err
	}

	resp, err := e.transport.RoundTrip(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // the body was read, and nothing acts on a failed close

	raw, err := readLimited(resp.Body, limit)
	if err != nil {
		return err
	}

	if resp.StatusCode == http.StatusOK {
		return json.Unmarshal(raw, into)
	}

	return refusalOf(resp.StatusCode, raw)
}

func refusalOf(status int, raw []byte) error {
	var answer struct {
		Message string `json:"message"`
	}

	_ = json.Unmarshal(raw, &answer)

	switch status {
	case http.StatusNotFound:
		return missing("%s", answer.Message)
	case http.StatusForbidden, http.StatusConflict, http.StatusBadGateway:
		return &refusal{status: status, message: answer.Message}
	default:
		return fmt.Errorf("the engine answered %d: %s", status, answer.Message)
	}
}

const (
	maxInspect = 4 << 20
	maxAnswer  = 32 << 20
)

func readLimited(answer io.Reader, limit int64) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(answer, limit+1))
	if err != nil {
		return nil, err
	}

	if int64(len(raw)) > limit {
		return nil, refuse(http.StatusBadGateway, "the engine's answer is larger than %d MiB", limit>>20)
	}

	return raw, nil
}

func isMissing(err error) bool {
	refused, ok := asRefusal(err)

	return ok && refused.status == http.StatusNotFound
}

func (e engine) inspect(ctx context.Context, k kind, name string) (resource, error) {
	if name == "" {
		return resource{}, missing("No such %s", k)
	}

	if !unambiguous("/"+name) || (k != kindImage && strings.Contains(name, "/")) {
		return resource{}, noSuch(k, name)
	}

	var answer struct {
		ID     string `json:"Id"`
		Name   string
		Labels map[string]string
		Config struct{ Labels map[string]string }

		Driver     string
		Options    map[string]string
		HostConfig hosthold.HostConfig
		Mounts     []hosthold.Mount
	}

	paths := map[kind]string{
		kindContainer: "/containers/" + name + "/json",
		kindNetwork:   "/networks/" + name,
		kindVolume:    "/volumes/" + name,
		kindImage:     "/images/" + name + "/json",
	}

	if err := e.get(ctx, paths[k], nil, maxInspect, &answer); err != nil {
		return resource{}, err
	}

	found := resource{
		id: answer.ID, name: answer.Name, labels: answer.Labels,
		driver: answer.Driver, options: answer.Options, holds: hosthold.Container{
			ID: answer.ID, Name: answer.Name, Host: answer.HostConfig, Mounts: answer.Mounts,
		},
	}

	switch k {
	case kindVolume:
		found.id = answer.Name
	case kindContainer, kindImage:
		found.labels = answer.Config.Labels
	case kindNetwork:
	}

	return found, nil
}

func (e engine) labelsOf(ctx context.Context, k kind) (map[string]map[string]string, error) {
	var listed []struct {
		ID     string            `json:"Id"`
		Labels map[string]string `json:"Labels"`
	}

	path, query := "/containers/json", url.Values{"all": {"1"}}
	if k == kindNetwork {
		path, query = "/networks", nil
	}

	if err := e.get(ctx, path, query, maxAnswer, &listed); err != nil {
		return nil, err
	}

	labels := make(map[string]map[string]string, len(listed))
	for _, one := range listed {
		labels[one.ID] = one.Labels
	}

	return labels, nil
}

func noSuch(k kind, name string) error {
	switch k {
	case kindNetwork:
		return missing("network %s not found", name)
	case kindVolume:
		return missing("get %s: no such volume", name)
	case kindContainer, kindImage:
	}

	return missing("No such %s: %s", k, name)
}

func (e engine) exec(ctx context.Context, id string) (found execution, err error) {
	var answer struct {
		ContainerID   string
		ProcessConfig struct {
			Entrypoint string   `json:"entrypoint"`
			Arguments  []string `json:"arguments"`
			Privileged bool     `json:"privileged"`
		}
	}

	if err := e.get(ctx, "/exec/"+id+"/json", nil, maxInspect, &answer); err != nil {
		return execution{}, err
	}

	process := answer.ProcessConfig

	return execution{
		container: answer.ContainerID, privileged: process.Privileged,
		command: strings.Join(append([]string{process.Entrypoint}, process.Arguments...), " "),
	}, nil
}

func (e engine) execRuns(ctx context.Context, id string) (bool, error) {
	var answer struct{ Running bool }

	err := e.get(ctx, "/exec/"+id+"/json", nil, maxInspect, &answer)

	return answer.Running, err
}
