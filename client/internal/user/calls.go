package user

import (
	"context"
	"strconv"

	"github.com/shellhub-io/shellhub/pkg/models"
)

const devicesPerPage = 100

// Info reports the server's version, its API and SSH endpoints, and the SSH gateway's
// host keys.
func (c *Client) Info(ctx context.Context) (*models.Info, error) {
	info := new(models.Info)
	response, err := c.http.R().SetContext(ctx).SetResult(info).Get("/api/info")

	return send(response, err, info)
}

// ListDevices lists the accepted devices of the client's namespace that match filter,
// all of them, page after page.
func (c *Client) ListDevices(ctx context.Context, filter DeviceFilter) ([]models.Device, error) {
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

// CreateSSHIdentity registers publicKey, an authorized_keys line, as the caller's SSH
// identity named name, labelled as the command line client's machine key, and returns the
// caller's identity when the caller already holds the key in the namespace. A key another
// principal holds there returns [client.ErrConflict], as does one a concurrent request
// registered first.
func (c *Client) CreateSSHIdentity(ctx context.Context, publicKey, name string) (*models.SSHIdentity, error) {
	identity := new(models.SSHIdentity)
	response, err := c.http.R().
		SetContext(ctx).
		SetBody(map[string]string{"data": publicKey, "name": name, "source": string(models.SSHIdentitySourceCLI)}).
		SetResult(identity).
		Post("/api/ssh-identities")

	return send(response, err, identity)
}

// GetNamespace reads the namespace tenant, which the caller must be a member of.
func (c *Client) GetNamespace(ctx context.Context, tenant string) (*models.Namespace, error) {
	namespace := new(models.Namespace)
	response, err := c.http.R().
		SetContext(ctx).
		SetPathParam("tenant", tenant).
		SetResult(namespace).
		Get("/api/namespaces/{tenant}")

	return send(response, err, namespace)
}
