package dockerengine

import (
	"net/http"
	"slices"
)

var parameters = map[string][]string{
	"GET events": {"since", "until", "filters"},

	"GET containers json":     {"all", "limit", "size", "filters", "trunc_cmd"},
	"POST containers create":  {"name", "platform"},
	"DELETE containers *":     {"v", "force", "link"},
	"GET containers * json":   {"size"},
	"GET containers * logs":   {"follow", "stdout", "stderr", "since", "until", "timestamps", "tail", "details"},
	"GET containers * top":    {"ps_args"},
	"GET containers * stats":  {"stream", "one-shot"},
	"POST containers * wait":  {"condition"},
	"POST containers * start": {"detachKeys"},
	"POST containers * stop":  {"signal", "t"},

	"POST containers * restart": {"signal", "t"},
	"POST containers * kill":    {"signal"},
	"POST containers * pause":   {},
	"POST containers * unpause": {},
	"POST containers * rename":  {"name"},
	"POST containers * attach":  {"detachKeys", "logs", "stream", "stdin", "stdout", "stderr"},
	"POST containers * resize":  {"h", "w"},
	"POST containers * exec":    {},
	"GET containers * archive":  {"path"},
	"HEAD containers * archive": {"path"},
	"PUT containers * archive":  {"path", "noOverwriteDirNonDir", "copyUIDGID"},

	"POST exec * start":  {},
	"POST exec * resize": {"h", "w"},
	"GET exec * json":    {},

	"GET networks":               {"filters"},
	"GET networks *":             {"verbose", "scope"},
	"DELETE networks *":          {},
	"POST networks create":       {},
	"POST networks * connect":    {},
	"POST networks * disconnect": {},

	"GET volumes":         {"filters"},
	"GET volumes *":       {},
	"DELETE volumes *":    {"force"},
	"POST volumes create": {},

	"POST images create":      {"fromImage", "fromSrc", "tag", "platform", "repo", "message"},
	"GET images json":         {"all", "filters", "only_ids", "digests", "shared-size", "manifests", "identity"},
	"GET images * json":       {"platform", "manifests", "identity"},
	"GET images * history":    {"platform"},
	"GET distribution * json": {},
}

func parametersOf(method string, segments []string) []string {
	call := method + " " + segments[0]

	switch len(segments) {
	case 1:
		return parameters[call]
	case 2:
		if allowed, known := parameters[call+" "+segments[1]]; known {
			return allowed
		}

		return parameters[call+" *"]
	default:
		return parameters[call+" * "+segments[len(segments)-1]]
	}
}

func checkQuery(r *http.Request, segments []string) error {
	allowed := parametersOf(r.Method, segments)

	for name, values := range r.URL.Query() {
		if !slices.Contains(allowed, name) {
			return forbid("the query parameter %s is not supported here", name)
		}

		if len(values) > 1 {
			return forbid("the query parameter %s must be given once", name)
		}
	}

	return nil
}
