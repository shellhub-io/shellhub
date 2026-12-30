package dockerengine

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
)

const maxBody = 1 << 20

type object = map[string]any

func readObject(r *http.Request) (object, error) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		return nil, err
	}

	if len(raw) > maxBody {
		return nil, forbid("the request body is larger than 1 MiB")
	}

	body := object{}
	if len(bytes.TrimSpace(raw)) == 0 {
		return body, nil
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	if err := decoder.Decode(&body); err != nil || body == nil {
		return nil, refuse(http.StatusBadRequest, "the request body is not a JSON object")
	}

	return body, nil
}

func replaceBody(r *http.Request, body object) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}

	r.Body = checkedBody{bytes.NewReader(raw)}
	r.ContentLength = int64(len(raw))
	r.TransferEncoding = nil
	r.Header.Set("Content-Type", "application/json")

	return nil
}

type checkedBody struct{ *bytes.Reader }

func (checkedBody) Close() error { return nil }

func dropUncheckedBody(r *http.Request) {
	if _, checked := r.Body.(checkedBody); checked {
		return
	}

	r.Body = http.NoBody
	r.ContentLength = 0
	r.TransferEncoding = nil
	r.Header.Del("Content-Type")
}

func isEmpty(value any) bool {
	if entries, ok := value.(object); ok {
		return len(entries) == 0
	}

	return isZero(value)
}

func isZero(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case bool:
		return !v
	case string:
		return v == ""
	case json.Number:
		n, err := v.Float64()

		return err == nil && n == 0
	case []any:
		return len(v) == 0
	case object:
		for _, inner := range v {
			if !isZero(inner) {
				return false
			}
		}

		return true
	default:
		return false
	}
}

type fieldCheck func(value any) error

func checkFields(scope string, body object, checks map[string]fieldCheck, free ...string) error {
	for name, value := range body {
		if slices.Contains(free, name) {
			continue
		}

		if check, ok := checks[name]; ok {
			if err := check(value); err != nil {
				return err
			}

			continue
		}

		if !isZero(value) {
			return forbid("%s%s is not allowed", scope, name)
		}

		delete(body, name)
	}

	return nil
}

func oneOf(field string, allowed ...string) fieldCheck {
	return func(value any) error {
		text, isText := value.(string)
		if value == nil || (isText && slices.Contains(allowed, text)) {
			return nil
		}

		return forbid("%s %v is not allowed", field, value)
	}
}

func labelsOf(body object) (map[string]string, error) {
	labels := map[string]string{}

	raw, ok := body["Labels"].(object)
	if !ok {
		if isZero(body["Labels"]) {
			return labels, nil
		}

		return nil, forbid("Labels must be an object of strings")
	}

	for key, value := range raw {
		text, ok := value.(string)
		if !ok {
			return nil, forbid("label %q must be a string", key)
		}

		labels[key] = text
	}

	return labels, nil
}

func objects(field string, value any) ([]object, error) {
	if isZero(value) {
		return nil, nil
	}

	list, ok := value.([]any)
	if !ok {
		return nil, forbid("%s must be a list", field)
	}

	out := make([]object, 0, len(list))

	for _, item := range list {
		entry, ok := item.(object)
		if !ok {
			return nil, forbid("%s must hold objects", field)
		}

		out = append(out, entry)
	}

	return out, nil
}

func isHostPath(source string) bool {
	return strings.HasPrefix(source, "/") || strings.HasPrefix(source, ".") || strings.HasPrefix(source, "~")
}

func optionalObject(field string, value any) (object, error) {
	if value == nil {
		return object{}, nil
	}

	options, ok := value.(object)
	if !ok {
		return nil, forbid("%s must be an object", field)
	}

	return options, nil
}

func stringsIn(field string, value any) ([]string, error) {
	if isZero(value) {
		return nil, nil
	}

	list, ok := value.([]any)
	if !ok {
		return nil, forbid("%s must be a list", field)
	}

	out := make([]string, 0, len(list))

	for _, item := range list {
		text, ok := item.(string)
		if !ok {
			return nil, forbid("%s must hold strings", field)
		}

		out = append(out, text)
	}

	return out, nil
}
