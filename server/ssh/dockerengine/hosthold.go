package dockerengine

import (
	"context"
	"errors"
	"net/url"
	"sync"

	"github.com/shellhub-io/shellhub/pkg/hosthold"
)

type holdReader struct{ engine }

func (r holdReader) Container(ctx context.Context, name string) (hosthold.Container, bool, error) {
	found, err := r.inspect(ctx, kindContainer, name)
	if isMissing(err) {
		return hosthold.Container{}, false, nil
	}

	return found.holds, err == nil, err
}

func (r holdReader) VolumeOptions(ctx context.Context, name string) (map[string]string, error) {
	volume, err := r.inspect(ctx, kindVolume, name)

	return volume.options, err
}

const inspectors = 8

func (r holdReader) Containers(ctx context.Context) ([]hosthold.Container, error) {
	var listed []struct {
		ID    string `json:"Id"`
		State string
	}

	if err := r.get(ctx, "/containers/json", url.Values{"all": {"1"}}, maxAnswer, &listed); err != nil {
		return nil, err
	}

	found := make([]*hosthold.Container, len(listed))
	failed := make([]error, len(listed))

	var reading sync.WaitGroup

	for first := range inspectors {
		reading.Go(func() {
			for i := first; i < len(listed); i += inspectors {
				one, err := r.inspect(ctx, kindContainer, listed[i].ID)

				switch {
				case err == nil:
					found[i] = &one.holds
				case !isMissing(err) && !hosthold.Idle(listed[i].State):
					failed[i] = err
				}
			}
		})
	}

	reading.Wait()

	if err := errors.Join(failed...); err != nil {
		return nil, err
	}

	all := make([]hosthold.Container, 0, len(found))

	for _, one := range found {
		if one != nil {
			all = append(all, *one)
		}
	}

	return all, nil
}

func (e engine) holdOnHost(ctx context.Context, container resource) (string, error) {
	return hosthold.Of(ctx, holdReader{e}, container.holds)
}
