package dockerengine

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/shellhub-io/shellhub/pkg/models"
)

// Operations returns what the principal may do with a container carrying labels. onHost says it has a hold on
// the host.
func (p Policy) Operations(labels map[string]string, onHost bool) []models.ContainerOperation {
	allowed := []models.ContainerOperation{}

	for _, op := range []models.ContainerOperation{models.ContainerView, models.ContainerExec, models.ContainerOperate, models.ContainerManage} {
		if p.allows(op, labels, onHost && op == models.ContainerExec) {
			allowed = append(allowed, op)
		}
	}

	return allowed
}

// Refusal returns the status and the message of a refusal by a [Proxy], or of an engine answer that
// [ReadRefusal] read. It returns false for any other error.
func Refusal(err error) (status int, message string, ok bool) {
	if refused, found := asRefusal(err); found {
		return refused.status, refused.reason(), true
	}

	return 0, "", false
}

// ReadRefusal turns an answer the engine or a [Proxy] refused a call with into its error, which
// [Refusal] reads back with the answer's status and message. An answer over 4 MiB reads back as a 502
// that says so. An answer without a message, and one that cannot be read, give an error [Refusal] does
// not know. The caller closes the body.
func ReadRefusal(resp *http.Response) error {
	raw, err := readLimited(resp.Body, maxInspect)
	if err != nil {
		return err
	}

	var answer struct {
		Message string `json:"message"`
	}

	if json.Unmarshal(raw, &answer) != nil || answer.Message == "" {
		return fmt.Errorf("the engine answered %d", resp.StatusCode)
	}

	return &refusal{status: resp.StatusCode, message: answer.Message}
}
