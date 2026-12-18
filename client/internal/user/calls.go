package user

import (
	"context"
	"strconv"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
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

// ResolveDeviceCode reads the device behind code, a pairing or login code an agent printed, as
// the console's accept page does. It returns [client.ErrNotFound] for a code that is unknown,
// expired, or for a device in a namespace the caller is not a member of or the client does not
// act in, which the server does not tell apart, and [client.ErrUnauthorized] or
// [client.ErrForbidden] when the client acts in a namespace the sign-in no longer reaches.
func (c *Client) ResolveDeviceCode(ctx context.Context, code string) (*models.DeviceLoginCodePreview, error) {
	preview := new(models.DeviceLoginCodePreview)
	response, err := c.http.R().
		SetContext(ctx).
		SetPathParam("code", code).
		SetResult(preview).
		Get("/api/devices/login-code/{code}")

	return send(response, err, preview)
}

// AcceptPairing accepts the tenant-less agent behind code into the namespace tenant, which the
// client must act in. It returns [client.ErrNotFound] for a code that is unknown, expired or no
// longer pending, [client.ErrForbidden] when the caller may not accept devices there, when the
// namespace is legacy, when the client acts in another namespace, or when the accept would
// replace an offline device and the caller may not remove devices, [client.ErrConflict] carrying
// the offline device's name on the "replace" field when replace is false and the accept would
// replace it, and [client.ErrUnknown] when the namespace reached its device limit, which the
// server answers with 402.
func (c *Client) AcceptPairing(ctx context.Context, code, tenant string, replace bool) (*models.DevicePairingAccepted, error) {
	accepted := new(models.DevicePairingAccepted)
	response, err := c.http.R().
		SetContext(ctx).
		SetPathParam("code", code).
		SetBody(requests.DevicePairingAccept{TenantID: tenant, Replace: replace}). //nolint:exhaustruct // the code travels in the path
		SetResult(accepted).
		Post("/api/devices/pairing/{code}/accept")

	return send(response, err, accepted)
}

// AcceptDevice accepts the pending device uid in the namespace the client acts in. It returns
// [client.ErrNotFound] when there is no such device there, [client.ErrForbidden] when the caller
// may not accept devices there, or when the accept would replace an offline device and the caller
// may not remove devices, [client.ErrConflict] carrying the offline device's name on the
// "replace" field when replace is false and the accept would replace it, and [client.ErrUnknown]
// when the namespace reached its device limit, which the server answers with 402.
func (c *Client) AcceptDevice(ctx context.Context, uid string, replace bool) error {
	response, err := c.http.R().
		SetContext(ctx).
		SetPathParam("uid", uid).
		SetBody(requests.DeviceUpdateStatus{Replace: replace}). //nolint:exhaustruct // the uid and the status travel in the path
		Patch("/api/devices/{uid}/accept")

	_, err = send(response, err, new(struct{}))

	return err
}

// GetDevice reads the device uid in the namespace the client acts in. It returns
// [client.ErrNotFound] when there is none, and [client.ErrUnauthorized] or [client.ErrForbidden]
// when the client acts in a namespace the sign-in no longer reaches.
func (c *Client) GetDevice(ctx context.Context, uid string) (*models.Device, error) {
	device := new(models.Device)
	response, err := c.http.R().
		SetContext(ctx).
		SetPathParam("uid", uid).
		SetResult(device).
		Get("/api/devices/{uid}")

	return send(response, err, device)
}

// InstallScript fetches the agent installer the server serves, with the server's address written
// into it. It returns the error [client.ErrorFromResponse] maps when the server refuses.
func (c *Client) InstallScript(ctx context.Context) ([]byte, error) {
	response, err := c.http.R().SetContext(ctx).Get("/install.sh")
	if _, err := send(response, err, new(struct{})); err != nil {
		return nil, err
	}

	return response.Body(), nil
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
