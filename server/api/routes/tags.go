package routes

import (
	"net/http"
	"strconv"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	errs "github.com/shellhub-io/shellhub/server/api/routes/errors"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

// The tag routes, relative to the API's base path. The URLOld* spellings are kept because
// deployed clients still call them.
const (
	URLGetTags           = "/tags"
	URLCreateTag         = "/tags"
	URLUpdateTag         = "/tags/:name"
	URLDeleteTag         = "/tags/:name"
	URLPushTagToDevice   = "/devices/:uid/tags/:name"
	URLPullTagFromDevice = "/devices/:uid/tags/:name"
	URLSetDeviceTag      = "/devices/:uid/tags/:name"

	URLOldGetTags           = "/namespaces/:tenant/tags"
	URLOldCreateTag         = "/namespaces/:tenant/tags"
	URLOldUpdateTag         = "/namespaces/:tenant/tags/:name"
	URLOldDeleteTag         = "/namespaces/:tenant/tags/:name"
	URLOldPushTagToDevice   = "/namespaces/:tenant/devices/:uid/tags/:name"
	URLOldPullTagFromDevice = "/namespaces/:tenant/devices/:uid/tags/:name"
)

// CreateTag adds a tag to the namespace and answers 201 with the new tag's ID in X-Inserted-ID.
// It returns the binding or validation error for a malformed request, ErrNamespaceNotFound,
// ErrDuplicateTagName for a name the namespace already has, ErrNamespaceTagLimitReached when the
// namespace already holds its limit of tags, and the store's error.
func (h *Handler) CreateTag(c *gateway.Context) error {
	req := new(requests.CreateTag)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	insertedID, err := h.service.CreateTag(c.Ctx(), req)
	if err != nil {
		return err
	}

	c.Response().Header().Add("X-Inserted-ID", insertedID)

	return c.NoContent(http.StatusCreated)
}

// GetTags serves the namespace's tags.
func (h *Handler) GetTags(c *gateway.Context) error {
	req := new(requests.ListTags)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if err := req.Unmarshal(); err != nil {
		log.WithError(err).WithField("filter", req.Filters.Raw).Warn("failed to decode tags list filter")

		return errs.NewErrInvalidEntity(map[string]string{"filter": err.Error()})
	}

	if err := query.ValidateFilters(&req.Filters, services.TagFilterFields); err != nil {
		return errs.NewErrInvalidEntity(map[string]string{"filter": err.Error()})
	}

	req.Paginator.Normalize()
	req.Sorter.Normalize()

	if err := query.ValidateSorter(&req.Sorter, services.TagSortFields); err != nil {
		return errs.NewErrInvalidEntity(map[string]string{"sort_by": err.Error()})
	}

	tags, totalCount, err := h.service.ListTags(c.Ctx(), req)
	if err != nil {
		return err
	}

	c.Response().Header().Set("X-Total-Count", strconv.FormatInt(totalCount, 10))

	return c.JSON(http.StatusOK, tags)
}

// UpdateTag renames a tag, which renames it everywhere it is attached, and answers with the tag as
// stored after the rename.
func (h *Handler) UpdateTag(c *gateway.Context) error {
	req := new(requests.UpdateTag)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	tag, err := h.service.UpdateTag(c.Ctx(), req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, tag)
}

// DeleteTag removes a tag and detaches it from everything carrying it.
func (h *Handler) DeleteTag(c *gateway.Context) error {
	req := new(requests.DeleteTag)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if err := h.service.DeleteTag(c.Ctx(), req); err != nil {
		return err
	}

	return c.NoContent(http.StatusNoContent)
}

// PushTagToDevice attaches an existing tag to a device and answers 204. It returns the binding or
// validation error for a malformed request, ErrNamespaceNotFound, ErrTagNameNotFound,
// ErrDeviceNotFound when the device does not exist or the tag is deleted while it is being
// attached, ErrMaxTagReached when the device has no room left for another tag,
// ErrDeviceSelectorOutOfReach when a device selector holds the tag and the caller's role lacks
// its source's EditPermission, and the store's error from the transaction, from reading and
// locking the device, from listing those selectors or from attaching the tag.
func (h *Handler) PushTagToDevice(c *gateway.Context) error {
	req := new(requests.PushTag)

	if err := c.Bind(req); err != nil {
		return err
	}

	req.TargetID = c.Param("uid")

	if err := c.Validate(req); err != nil {
		return err
	}

	if err := h.service.PushTagTo(c.Ctx(), store.TagTargetDevice, req); err != nil {
		return err
	}

	return c.NoContent(http.StatusNoContent)
}

// SetDeviceTag attaches a tag of the vocabulary to a device when the device does not carry it, sets
// the value it holds there, and answers 204. A null or absent value leaves a plain label. It
// returns the binding or validation error for a malformed request and the errors
// [services.TagsService.SetDeviceTag] returns.
func (h *Handler) SetDeviceTag(c *gateway.Context) error {
	req := new(requests.SetDeviceTag)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if err := h.service.SetDeviceTag(c.Ctx(), req); err != nil {
		return err
	}

	return c.NoContent(http.StatusNoContent)
}

// PullTagFromDevice detaches a tag from a device, leaving the tag itself in place, and answers 204.
// It returns the binding or validation error for a malformed request, ErrNamespaceNotFound,
// ErrTagNameNotFound when the tag does not exist or the device does not exist or does not carry
// it, and the store's error from detaching the tag.
func (h *Handler) PullTagFromDevice(c *gateway.Context) error {
	req := new(requests.PullTag)

	if err := c.Bind(req); err != nil {
		return err
	}

	req.TargetID = c.Param("uid")

	if err := c.Validate(req); err != nil {
		return err
	}

	if err := h.service.PullTagFrom(c.Ctx(), store.TagTargetDevice, req); err != nil {
		return err
	}

	return c.NoContent(http.StatusNoContent)
}
