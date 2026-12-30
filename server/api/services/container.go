package services

import (
	"context"
	"errors"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
)

const (
	composeProject = "com.docker.compose.project"
	composeService = "com.docker.compose.service"
)

// ContainerService keeps the containers the agents report, lists them, and answers which devices have
// any. A method that takes a scope returns [store.ErrInvalidScope] for one that is not
// bounded, and every method returns the store's error for a failure it does not name.
type ContainerService interface {
	// ReportContainers replaces the engine and the containers known of the device with report's. A container
	// ID repeated in report keeps its first entry, and text the database cannot hold is cleaned. It returns
	// [ErrDeviceNotFound] when the scope holds no such device, and [ErrDeviceNotAccepted] when it is not
	// accepted.
	ReportContainers(ctx context.Context, sc scope.Scope, deviceUID string, report *requests.ContainerReport) error
	// ListContainers returns the page of the containers on devices that req asks for, by project, name and
	// device, and how many match in all.
	ListContainers(ctx context.Context, sc scope.Scope, devices []string, req *requests.ContainerList) ([]models.Container, int64, error)
	// ContainerHosts returns every accepted device with a Docker Engine, by name, each with the container
	// policies that apply to principal on it from sourceIP. It returns [ErrNamespaceNotFound] when the
	// namespace cannot be resolved.
	ContainerHosts(ctx context.Context, sc scope.Scope, principal models.Principal, sourceIP string) ([]models.ContainerHost, error)
}

func (s *service) ReportContainers(ctx context.Context, sc scope.Scope, deviceUID string, report *requests.ContainerReport) error {
	seen := make(map[string]bool, len(report.Containers))
	containers := make([]models.Container, 0, len(report.Containers))

	for _, reported := range report.Containers {
		if seen[reported.ID] {
			continue
		}

		seen[reported.ID] = true

		labels := make(map[string]string, len(reported.Labels))
		for key, value := range reported.Labels {
			labels[cleanText(key)] = cleanText(value)
		}

		containers = append(containers, models.Container{
			ID: reported.ID, Name: cleanText(reported.Name), Image: cleanText(reported.Image), State: cleanText(reported.State),
			Project: labels[composeProject], Service: labels[composeService], Labels: labels,
			HostHold: cleanText(reported.HostHold), ExitCode: reported.ExitCode,
			StartedAt: reported.StartedAt, FinishedAt: reported.FinishedAt,
		})
	}

	engine := models.ContainerEngine{
		Name: cleanText(report.Engine.Name), Version: cleanText(report.Engine.Version), APIVersion: cleanText(report.Engine.APIVersion),
		OS: cleanText(report.Engine.OS), Kernel: cleanText(report.Engine.Kernel), Arch: cleanText(report.Engine.Arch),
		StorageDriver: cleanText(report.Engine.StorageDriver),
		CPUs:          report.Engine.CPUs, Memory: report.Engine.Memory, Images: report.Engine.Images,
	}

	err := s.store.ContainerReplace(ctx, sc, deviceUID, engine, containers)

	switch {
	case errors.Is(err, store.ErrNoDocuments):
		return NewErrDeviceNotFound(models.UID(deviceUID), err)
	case errors.Is(err, store.ErrDeviceNotAccepted):
		return ErrDeviceNotAccepted
	}

	return err
}

func (s *service) ListContainers(ctx context.Context, sc scope.Scope, devices []string, req *requests.ContainerList) ([]models.Container, int64, error) {
	return s.store.ContainerList(ctx, sc, devices, req)
}

func (s *service) ContainerHosts(ctx context.Context, sc scope.Scope, principal models.Principal, sourceIP string) ([]models.ContainerHost, error) {
	named, err := s.containerPoliciesNaming(ctx, sc, principal)
	if err != nil {
		return nil, err
	}

	options := s.store.Options()

	devices, _, err := s.store.DeviceList(ctx, sc, store.DeviceAcceptableAsFalse,
		options.WithDeviceStatus(models.DeviceStatusAccepted),
		options.Match(&query.Filters{Data: []query.Filter{{
			Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "docker_engine", Operator: "bool", Value: true},
		}}}),
		options.Sort(&query.Sorter{By: "name", Order: query.OrderAsc, Tiebreak: "id"}),
	)
	if err != nil {
		return nil, err
	}

	hosts := make([]models.ContainerHost, 0, len(devices))
	uids := make([]string, 0, len(devices))

	for i := range devices {
		policies := containerPoliciesOn(named, &devices[i], sourceIP)

		tags := make([]string, len(devices[i].Tags))
		for at, tag := range devices[i].Tags {
			tags[at] = tag.Name
		}

		hosts = append(hosts, models.ContainerHost{
			DeviceUID: devices[i].UID, DeviceName: devices[i].Name,
			Online: devices[i].Online, LastSeen: devices[i].LastSeen, Tags: tags, CanConnect: len(policies) > 0, Policies: policies,
		})
		uids = append(uids, devices[i].UID)
	}

	counts, err := s.store.ContainerCount(ctx, sc, uids)
	if err != nil {
		return nil, err
	}

	byDevice := make(map[string]models.ContainerCount, len(counts))
	for _, count := range counts {
		byDevice[count.DeviceUID] = count
	}

	engines, err := s.store.ContainerEngineList(ctx, sc)
	if err != nil {
		return nil, err
	}

	engineOf := make(map[string]*models.ContainerEngine, len(engines))
	for i := range engines {
		engineOf[engines[i].DeviceUID] = &engines[i]
	}

	for i := range hosts {
		hosts[i].Engine = engineOf[hosts[i].DeviceUID]

		hosts[i].Running, hosts[i].Total = byDevice[hosts[i].DeviceUID].Running, byDevice[hosts[i].DeviceUID].Total
	}

	return hosts, nil
}
