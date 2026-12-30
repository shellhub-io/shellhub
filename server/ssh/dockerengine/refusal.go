package dockerengine

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	gossh "golang.org/x/crypto/ssh"
)

type refusal struct {
	status  int
	message string
	hides   bool
}

const ours = "shellhub: "

func (r *refusal) Error() string { return r.message }

func (r *refusal) reason() string { return strings.TrimPrefix(r.message, ours) }

func refuse(status int, format string, args ...any) error {
	return &refusal{status: status, message: ours + fmt.Sprintf(format, args...)}
}

func forbid(format string, args ...any) error {
	return refuse(http.StatusForbidden, format, args...)
}

func missing(format string, args ...any) error {
	return &refusal{status: http.StatusNotFound, message: fmt.Sprintf(format, args...)}
}

func unreachable(reason gossh.RejectionReason) string {
	switch reason {
	case gossh.UnknownChannelType:
		return "the agent on this device is too old to reach containers, update it"
	case gossh.Prohibited:
		return "containers are turned off on this device"
	default:
		return "this device has no Docker Engine the agent can reach"
	}
}

func unrecorded() error {
	return refuse(http.StatusBadGateway, "the call could not be recorded, so it did not go through")
}

func hidden(k kind, name string) error {
	return &refusal{status: http.StatusNotFound, message: noSuch(k, name).Error(), hides: true}
}

func asRefusal(err error) (*refusal, bool) { return errors.AsType[*refusal](err) }

func refusedByPolicy(err error) (reason string, refused bool) {
	found, ok := asRefusal(err)

	switch {
	case ok && found.hides:
		return "no container policy lets them view it", true
	case ok && found.status == http.StatusForbidden:
		return found.reason(), true
	default:
		return "", false
	}
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	message := ours + "the device's Docker Engine did not answer"

	if refused, ok := asRefusal(err); ok {
		status, message = refused.status, refused.message
	} else if closed, ok := errors.AsType[*gossh.OpenChannelError](err); ok {
		message = ours + unreachable(closed.Reason)
	}

	body, err := json.Marshal(map[string]string{"message": message})
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
