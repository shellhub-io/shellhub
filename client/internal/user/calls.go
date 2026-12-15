package user

import (
	"context"
	"strconv"

	"github.com/shellhub-io/shellhub/pkg/models"
)

const devicesPerPage = 100

func (c *user) Info(ctx context.Context) (*models.Info, error) {
	info := new(models.Info)
	response, err := c.http.R().SetContext(ctx).SetResult(info).Get("/api/info")

	return send(response, err, info)
}

func (c *user) ExchangeCLILoginCode(ctx context.Context, code, verifier string) (*models.UserAuthResponse, error) {
	res := new(models.UserAuthResponse)
	response, err := c.http.R().
		SetContext(ctx).
		SetBody(map[string]string{"code": code, "verifier": verifier}).
		SetResult(res).
		Post("/api/cli/login/token")

	return send(response, err, res)
}

func (c *user) ListDevices(ctx context.Context, filter DeviceFilter) ([]models.Device, error) {
	all := make([]models.Device, 0)

	for page := 1; ; page++ {
		devices := make([]models.Device, 0)

		request := c.http.R().
			SetContext(ctx).
			SetQueryParam("status", "accepted").
			SetQueryParam("page", strconv.Itoa(page)).
			SetQueryParam("per_page", strconv.Itoa(devicesPerPage)).
			SetResult(&devices)

		if filter.Name != "" {
			request.SetQueryParam("filters[name][contains]", filter.Name)
		}

		if filter.Tag != "" {
			request.SetQueryParam("filters[tags.name][eq]", filter.Tag)
		}

		if filter.Online {
			request.SetQueryParam("filters[online][bool]", "true")
		}

		response, err := request.Get("/api/devices")
		if _, err := send(response, err, &devices); err != nil {
			return nil, err
		}

		all = append(all, devices...)

		if len(devices) < devicesPerPage {
			return all, nil
		}
	}
}

func (c *user) CreateSSHIdentity(ctx context.Context, publicKey, name string) (*models.SSHIdentity, error) {
	identity := new(models.SSHIdentity)
	response, err := c.http.R().
		SetContext(ctx).
		SetBody(map[string]string{"data": publicKey, "name": name, "source": string(models.SSHIdentitySourceCLI)}).
		SetResult(identity).
		Post("/api/ssh-identities")

	return send(response, err, identity)
}

func (c *user) ListSSHIdentities(ctx context.Context) ([]models.SSHIdentity, error) {
	identities := make([]models.SSHIdentity, 0)
	response, err := c.http.R().
		SetContext(ctx).
		SetQueryParam("per_page", "100").
		SetResult(&identities).
		Get("/api/ssh-identities")

	if _, err := send(response, err, &identities); err != nil {
		return nil, err
	}

	return identities, nil
}

func (c *user) DeleteSSHIdentity(ctx context.Context, id string) error {
	response, err := c.http.R().
		SetContext(ctx).
		SetPathParam("id", id).
		Delete("/api/ssh-identities/{id}")

	_, err = send(response, err, &struct{}{})

	return err
}

func (c *user) GetNamespace(ctx context.Context, tenant string) (*models.Namespace, error) {
	namespace := new(models.Namespace)
	response, err := c.http.R().
		SetContext(ctx).
		SetPathParam("tenant", tenant).
		SetResult(namespace).
		Get("/api/namespaces/{tenant}")

	return send(response, err, namespace)
}
