package dockerengine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/models"
)

// Call is one request a principal made of the engine, as the audit sees it. Container is the full ID
// of the container it acted on and Name that container's name, both empty when it acted on none.
// Operation is the permission it needed, empty when none allows it. Action says what it does, such
// as "container stop", and Target what else it names: an image, a network, a volume or a new name.
// Command is the command line of an exec or of a container being created, its words joined by
// spaces. Exec is the ID of an exec being started. Refused is why the call was not let through, and
// empty when it was.
type Call struct {
	Container string
	Name      string
	Operation models.ContainerOperation
	Action    string
	Target    string
	Command   string
	Exec      string
	Refused   string

	routine bool
	creates bool
}

func (c *Call) is(op models.ContainerOperation, action string) {
	c.Operation, c.Action = op, action
}

func (c *Call) on(container resource) {
	c.Container, c.Name = container.id, strings.TrimPrefix(container.name, "/")
}

// Audit is told of a call before it reaches the engine, and of a call that was refused. It hears
// nothing of the lists, the inspects and the daemon's own routes that were let through. An error
// keeps the call from reaching the engine.
type Audit interface {
	Begin(ctx context.Context, call Call) (Record, error)
}

// Record is what the audit keeps of one call. Created is called when the engine created the exec or
// the container the call asked for, before the principal learns of it, and an error keeps that
// from them. End is called once the call is over, with whether the engine turned it down. Neither is called
// for a refused call. End is not called for a call that created an exec, whose end is that of the call
// that starts it, nor for a start whose exec may still be running.
type Record interface {
	Created(id, name string) error
	End(failed bool)
}

// Proxy is an [http.Handler] serving the Docker Engine API under one principal's policy. A route it
// does not know is refused.
type Proxy struct {
	policy  Policy
	engine  engine
	forward *httputil.ReverseProxy
	audit   Audit
}

// New returns a proxy that enforces policy and reaches the engine through dial, which is called
// once for each connection it needs. A call policy refuses never reaches the engine, though
// deciding it may inspect the resources it names.
func New(policy Policy, dial func(ctx context.Context) (net.Conn, error), audit Audit) *Proxy {
	transport := &http.Transport{
		DialContext:         func(ctx context.Context, _, _ string) (net.Conn, error) { return dial(ctx) },
		DisableCompression:  true,
		MaxIdleConnsPerHost: inspectors,
	}

	return &Proxy{
		policy: policy,
		engine: engine{transport: transport},
		audit:  audit,
		forward: &httputil.ReverseProxy{
			Transport:     transport,
			FlushInterval: -1,
			Rewrite: func(r *httputil.ProxyRequest) {
				r.Out.URL.Scheme = "http"
				r.Out.URL.Host = "docker"
				r.Out.Host = "docker"
				r.Out.Header.Del("Accept-Encoding")
			},
			ModifyResponse: func(resp *http.Response) error {
				if filter, ok := resp.Request.Context().Value(filterKey{}).(responseFilter); ok {
					return filter(resp)
				}

				return nil
			},
			ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) { writeError(w, err) },
		},
	}
}

// Close closes the idle connections to the engine.
func (p *Proxy) Close() {
	if transport, ok := p.engine.transport.(*http.Transport); ok {
		transport.CloseIdleConnections()
	}
}

type (
	filterKey      struct{}
	responseFilter func(resp *http.Response) error
)

// ServeHTTP implements [http.Handler].
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, route := splitVersion(r.URL.Path)

	call := &Call{Action: r.Method + " " + route}

	filter, err := p.decide(r, call)
	if err != nil {
		if reason, refused := refusedByPolicy(err); refused {
			call.Refused = reason
			_, _ = p.audit.Begin(r.Context(), *call)
		}

		writeError(w, err)

		return
	}

	if !streams(r) {
		dropUncheckedBody(r)
	}

	if !upgrades(r) {
		r.Header.Del("Upgrade")
		r.Header.Del("Connection")
	}

	if !call.routine {
		record, err := p.audit.Begin(r.Context(), *call)
		if err != nil {
			writeError(w, unrecorded())

			return
		}

		watch := &exchange{ctx: r.Context(), proxy: p, call: call, record: record, next: filter, open: call.Exec != ""}
		filter = watch.see

		defer watch.end()
	}

	if filter != nil {
		r = r.WithContext(context.WithValue(r.Context(), filterKey{}, filter))
	}

	p.forward.ServeHTTP(w, r)
}

func streams(r *http.Request) bool {
	_, route := splitVersion(r.URL.Path)
	segments := strings.Split(strings.TrimPrefix(route, "/"), "/")

	return len(segments) == 3 &&
		slices.Contains([]string{"PUT containers archive", "POST containers attach", "POST exec start"}, r.Method+" "+segments[0]+" "+segments[2])
}

func upgrades(r *http.Request) bool {
	return streams(r) && r.Method == http.MethodPost && strings.EqualFold(r.Header.Get("Upgrade"), "tcp") && len(r.Header.Values("Upgrade")) == 1
}

var versioned = regexp.MustCompile(`^(/v[0-9]+(?:\.[0-9]+)*)(/.*)$`)

func splitVersion(full string) (version, rest string) {
	if match := versioned.FindStringSubmatch(full); match != nil {
		return match[1], match[2]
	}

	return "", full
}

func unambiguous(route string) bool {
	inner, rooted := strings.CutPrefix(route, "/")

	return rooted && !slices.ContainsFunc(strings.Split(inner, "/"), func(segment string) bool {
		return segment == "" || segment == "." || segment == ".."
	})
}

func (p *Proxy) decide(r *http.Request, call *Call) (responseFilter, error) {
	if !unambiguous(r.URL.Path) {
		return nil, forbid("the path %q is not allowed", r.URL.Path)
	}

	r.URL.RawPath = ""

	version, route := splitVersion(r.URL.Path)
	segments := strings.Split(strings.TrimPrefix(route, "/"), "/")

	if err := checkQuery(r, segments); err != nil {
		return nil, err
	}

	pin := func(parts ...string) { r.URL.Path = version + "/" + strings.Join(parts, "/") }

	switch segments[0] {
	case "_ping", "version", "info":
		call.routine = true

		return nil, p.decideDaemon(r, segments)
	case "events":
		if len(segments) != 1 || r.Method != http.MethodGet {
			break
		}

		call.routine = true

		return p.filterEvents, nil
	case "containers":
		return p.decideContainer(r, segments[1:], call, pin)
	case "exec":
		return nil, p.decideExec(r, segments[1:], call)
	case "networks":
		return p.decideNetwork(r, segments[1:], call, pin)
	case "volumes":
		return p.decideVolume(r, segments[1:], call)
	case "images":
		return nil, p.decideImage(r, segments[1:], call)
	case "distribution":
		if r.Method == http.MethodGet && p.policy.allowsSomewhere(models.ContainerManage) {
			call.routine = true

			return nil, nil
		}
	case "build", "session", "grpc":
		return nil, forbid("building images is not supported; pull the image from a registry")
	}

	return nil, unsupported(r)
}

func unsupported(r *http.Request) error {
	_, route := splitVersion(r.URL.Path)

	return forbid("%s %s is not supported", r.Method, route)
}

func (p *Proxy) refuseCreate(what string) error {
	sets := p.policy.managed()
	if len(sets) == 0 {
		return forbid("no container policy lets you create a %s", what)
	}

	wanted := make([]string, 0, len(sets))

	for _, set := range sets {
		pairs := make([]string, 0, len(set))
		for _, key := range slices.Sorted(maps.Keys(set)) {
			pairs = append(pairs, key+"="+set[key])
		}

		wanted = append(wanted, strings.Join(pairs, ","))
	}

	return forbid("the %s must carry the labels of a container policy that lets you manage it: %s", what, strings.Join(wanted, " or "))
}

func (p *Proxy) reach(ctx context.Context, op models.ContainerOperation, k kind, name string) (resource, error) {
	found, err := p.engine.inspect(ctx, k, name)

	if isShortID(k, name) && !isMissing(err) && (err != nil || !p.policy.Allows(models.ContainerView, found.labels)) {
		if id, expandErr := p.expand(ctx, k, name); expandErr != nil || id != "" {
			if expandErr != nil {
				return resource{}, expandErr
			}

			found, err = p.engine.inspect(ctx, k, id)
		} else if err != nil {
			err = noSuch(k, name)
		}
	}

	if err != nil {
		return resource{}, err
	}

	if p.policy.Allows(op, found.labels) {
		return found, nil
	}

	if p.policy.Allows(models.ContainerView, found.labels) {
		return found, forbid("no container policy lets you %s the %s %q", op, k, name)
	}

	return found, hidden(k, name)
}

func isShortID(k kind, name string) bool {
	return (k == kindContainer || k == kindNetwork) && looksLikeAnID(name) && !isFullID(name)
}

func (p *Proxy) expand(ctx context.Context, k kind, short string) (id string, err error) {
	labels, err := p.engine.labelsOf(ctx, k)
	if err != nil {
		return "", err
	}

	for full, own := range labels {
		if !strings.HasPrefix(full, short) || !p.policy.Allows(models.ContainerView, own) {
			continue
		}

		if id != "" {
			return "", refuse(http.StatusBadRequest, "more than one %s has an ID that starts with %s", k, short)
		}

		id = full
	}

	return id, nil
}

func (p *Proxy) mustReach(ctx context.Context, op models.ContainerOperation, k kind, name string) error {
	_, err := p.reach(ctx, op, k, name)

	return err
}

func (p *Proxy) decideDaemon(r *http.Request, segments []string) error {
	if len(segments) == 1 && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		return nil
	}

	return unsupported(r)
}

type containerAction struct {
	op      models.ContainerOperation
	name    string
	routine bool
	enters  bool
	prepare func(p *Proxy, r *http.Request, call *Call) error
	finish  func(p *Proxy, r *http.Request, container resource) (responseFilter, error)
}

var containerActions = map[string]containerAction{
	"GET json":         {op: models.ContainerView, name: "inspect", routine: true, finish: hideEnvironmentWithoutExec},
	"GET logs":         {op: models.ContainerView, name: "logs"},
	"GET logs details": {op: models.ContainerExec, name: "logs"},
	"GET top":          {op: models.ContainerView, name: "top"},
	"GET top ps_args":  {op: models.ContainerExec, name: "top", enters: true},
	"GET stats":        {op: models.ContainerView, name: "stats"},
	"POST wait":        {op: models.ContainerView, name: "wait", routine: true},
	"POST attach":      {op: models.ContainerExec, name: "attach", enters: true},
	"POST resize":      {op: models.ContainerExec, name: "resize", routine: true},
	"POST exec":        {op: models.ContainerExec, name: "exec", enters: true, prepare: prepareExec},
	"GET archive":      {op: models.ContainerExec, name: "copy out", enters: true},
	"HEAD archive":     {op: models.ContainerExec, name: "copy out", routine: true, enters: true},
	"PUT archive":      {op: models.ContainerExec, name: "copy in", enters: true},
	"POST start":       {op: models.ContainerOperate, name: "start", finish: emptyBody},
	"POST stop":        {op: models.ContainerOperate, name: "stop"},
	"POST restart":     {op: models.ContainerOperate, name: "restart"},
	"POST kill":        {op: models.ContainerOperate, name: "kill"},
	"POST pause":       {op: models.ContainerOperate, name: "pause"},
	"POST unpause":     {op: models.ContainerOperate, name: "unpause"},
	"POST rename":      {op: models.ContainerOperate, name: "rename", prepare: prepareRename, finish: hideNameHolder},
	"DELETE ":          {op: models.ContainerManage, name: "remove", finish: refuseLinkRemoval},
}

func containerActionOf(r *http.Request, action string) (containerAction, bool) {
	key := r.Method + " " + action
	if key == "GET top" && r.URL.Query().Has("ps_args") {
		key += " ps_args"
	}

	if key == "GET logs" && !slices.Contains([]string{"", "0", "false", "False"}, r.URL.Query().Get("details")) {
		key += " details"
	}

	found, ok := containerActions[key]

	return found, ok
}

func prepareExec(_ *Proxy, r *http.Request, call *Call) error {
	command, err := checkExecCreate(r)
	call.creates, call.Command = true, command

	return err
}

func prepareRename(_ *Proxy, r *http.Request, call *Call) error {
	call.Target = r.URL.Query().Get("name")

	return nil
}

func hideEnvironmentWithoutExec(p *Proxy, _ *http.Request, container resource) (responseFilter, error) {
	if p.policy.Allows(models.ContainerExec, container.labels) {
		return nil, nil
	}

	return hideEnvironment, nil
}

func emptyBody(_ *Proxy, r *http.Request, _ resource) (responseFilter, error) {
	return nil, replaceBody(r, object{})
}

func hideNameHolder(*Proxy, *http.Request, resource) (responseFilter, error) { return hideHolder, nil }

func refuseLinkRemoval(_ *Proxy, r *http.Request, _ resource) (responseFilter, error) {
	link := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("link")))
	if !slices.Contains([]string{"", "0", "no", "false", "none"}, link) {
		return nil, forbid("removing a link is not supported")
	}

	return nil, nil
}

func (p *Proxy) decideContainer(r *http.Request, segments []string, call *Call, pin func(...string)) (responseFilter, error) {
	if len(segments) == 0 || len(segments) > 2 {
		return nil, unsupported(r)
	}

	switch strings.Join(append([]string{r.Method}, segments...), " ") {
	case "GET json":
		call.routine = true

		return p.decideContainerList(r)
	case "POST create":
		call.is(models.ContainerManage, "container create")
		call.Name = r.URL.Query().Get("name")
		call.creates = true

		return hideHolder, p.checkContainerCreate(r.Context(), r, call)
	}

	action, ok := containerActionOf(r, strings.Join(segments[1:], ""))
	if !ok {
		return nil, unsupported(r)
	}

	call.is(action.op, "container "+action.name)
	call.routine = action.routine

	var malformed error
	if action.prepare != nil {
		malformed = action.prepare(p, r, call)
	}

	container, err := p.reach(r.Context(), action.op, kindContainer, segments[0])
	call.on(container)

	if err != nil {
		return nil, err
	}

	if action.enters {
		if err := p.enter(r.Context(), container); err != nil {
			return nil, err
		}
	}

	if malformed != nil {
		return nil, malformed
	}

	pin(append([]string{"containers", container.id}, segments[1:]...)...)

	if action.finish == nil {
		return nil, nil
	}

	return action.finish(p, r, container)
}

func (p *Proxy) decideContainerList(r *http.Request) (responseFilter, error) {
	if err := checkListFilters(r); err != nil {
		return nil, err
	}

	query := r.URL.Query()
	if query.Get("limit") == "" {
		return p.filterList(""), nil
	}

	limit, err := strconv.Atoi(query.Get("limit"))
	if err != nil {
		return nil, refuse(http.StatusBadRequest, "the limit is not a number")
	}

	query.Del("limit")

	if limit <= 0 {
		r.URL.RawQuery = query.Encode()

		return p.filterList(""), nil
	}

	query.Set("all", "1")
	r.URL.RawQuery = query.Encode()

	return func(resp *http.Response) error {
		if err := p.filterList("")(resp); err != nil || resp.StatusCode != http.StatusOK {
			return err
		}

		return keepFirst(resp, limit)
	}, nil
}

func keepFirst(resp *http.Response, limit int) error {
	raw, err := readAnswer(resp)
	if err != nil {
		return err
	}

	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return err
	}

	raw, err = json.Marshal(items[:min(limit, len(items))])
	if err != nil {
		return err
	}

	replaceAnswer(resp, raw)

	return nil
}

func filterNames(r *http.Request) ([]string, error) {
	raw := r.URL.Query().Get("filters")
	if raw == "" {
		return nil, nil
	}

	var filters object
	if err := json.Unmarshal([]byte(raw), &filters); err != nil {
		return nil, refuse(http.StatusBadRequest, "the filters are not a JSON object")
	}

	return slices.Collect(maps.Keys(filters)), nil
}

func checkListFilters(r *http.Request) error {
	names, err := filterNames(r)
	if err != nil {
		return err
	}

	for _, name := range names {
		if name == "before" || name == "since" {
			return forbid("the filter %s is not supported", name)
		}
	}

	return nil
}

func checkVolumeFilters(r *http.Request) error {
	names, err := filterNames(r)
	if err != nil {
		return err
	}

	for _, name := range names {
		if !slices.Contains([]string{"dangling", "driver", "label", "name"}, name) {
			return forbid("the filter %s is not supported", name)
		}
	}

	return nil
}

var execActions = map[string]string{
	"POST start": "container exec", "POST resize": "exec resize", "GET json": "exec inspect",
}

func (p *Proxy) decideExec(r *http.Request, segments []string, call *Call) error {
	if len(segments) != 2 {
		return unsupported(r)
	}

	action, ok := execActions[r.Method+" "+segments[1]]
	if !ok {
		return unsupported(r)
	}

	call.is(models.ContainerExec, action)
	call.routine = segments[1] != "start"

	found, err := p.engine.exec(r.Context(), segments[0])
	if err != nil {
		return err
	}

	call.Command = found.command

	container, err := p.reach(r.Context(), models.ContainerExec, kindContainer, found.container)
	call.on(container)

	if err != nil {
		return err
	}

	if segments[1] != "start" {
		return nil
	}

	if found.privileged {
		return forbid("a privileged exec is not allowed")
	}

	if err := p.enter(r.Context(), container); err != nil {
		return err
	}

	call.Exec = segments[0]

	return nil
}

func (p *Proxy) enter(ctx context.Context, container resource) error {
	if p.policy.AllowsOnHost(models.ContainerExec, container.labels) {
		return nil
	}

	held, err := p.engine.holdOnHost(ctx, container)
	if err != nil {
		return err
	}

	if held != "" {
		return forbid("the container %q has %s, so entering it needs a container policy with host access", strings.TrimPrefix(container.name, "/"), held)
	}

	return nil
}

func (p *Proxy) decideNetwork(r *http.Request, segments []string, call *Call, pin func(...string)) (responseFilter, error) {
	ctx := r.Context()

	switch {
	case len(segments) == 0 && r.Method == http.MethodGet:
		call.routine = true

		return p.filterNetworks, nil
	case len(segments) == 1 && segments[0] == "create" && r.Method == http.MethodPost:
		call.is(models.ContainerManage, "network create")

		return nil, p.checkNetworkCreate(ctx, r, call)
	case len(segments) == 1 && (r.Method == http.MethodGet || r.Method == http.MethodDelete):
		op, action := models.ContainerView, "network inspect"
		if r.Method == http.MethodDelete {
			op, action = models.ContainerManage, "network remove"
		}

		call.is(op, action)
		call.Target = segments[0]
		call.routine = r.Method == http.MethodGet

		network, err := p.reach(ctx, op, kindNetwork, segments[0])
		if err != nil {
			return nil, err
		}

		pin("networks", network.id)

		if r.Method == http.MethodGet {
			return p.filterNetwork, nil
		}

		if !isFullID(network.name) {
			pin("networks", network.name)
		}

		return hideUsers(kindNetwork), nil
	case len(segments) == 2 && r.Method == http.MethodPost && (segments[1] == "connect" || segments[1] == "disconnect"):
		call.is(models.ContainerManage, "network "+segments[1])
		call.Target = segments[0]

		network, err := p.reach(ctx, models.ContainerManage, kindNetwork, segments[0])
		if err != nil {
			return nil, err
		}

		if err := p.checkMembership(ctx, r, network, segments[1] == "disconnect", call); err != nil {
			return nil, err
		}

		pin("networks", network.id, segments[1])

		return nil, nil
	}

	return nil, unsupported(r)
}

func (p *Proxy) decideVolume(r *http.Request, segments []string, call *Call) (responseFilter, error) {
	switch {
	case len(segments) == 0 && r.Method == http.MethodGet:
		call.routine = true

		return p.filterVolumes, checkVolumeFilters(r)
	case len(segments) == 1 && segments[0] == "create" && r.Method == http.MethodPost:
		call.is(models.ContainerManage, "volume create")

		return nil, p.checkVolumeCreate(r.Context(), r, call)
	case len(segments) == 1 && r.Method == http.MethodGet:
		call.is(models.ContainerView, "volume inspect")
		call.routine = true

		volume, err := p.reach(r.Context(), models.ContainerView, kindVolume, segments[0])
		if err != nil || p.policy.Allows(models.ContainerManage, volume.labels) {
			return nil, err
		}

		return func(resp *http.Response) error { return rewriteObject(resp, hideVolumeOptions) }, nil
	case len(segments) == 1 && r.Method == http.MethodDelete:
		call.is(models.ContainerManage, "volume remove")
		call.Target = segments[0]

		return hideUsers(kindVolume), p.mustReach(r.Context(), models.ContainerManage, kindVolume, segments[0])
	}

	return nil, unsupported(r)
}

func (p *Proxy) decideImage(r *http.Request, segments []string, call *Call) error {
	last := segments[max(len(segments)-1, 0):]

	switch {
	case r.Method == http.MethodGet && len(last) == 1 && (last[0] == "json" || last[0] == "history"):
		call.is(models.ContainerView, "image inspect")

		if len(segments) == 1 {
			call.Action = "image list"
		}

		call.routine = true

		if !p.policy.allowsSomewhere(models.ContainerView) {
			return forbid("no container policy lets you see images")
		}

		return nil
	case r.Method == http.MethodDelete:
		return forbid("images are shared by everyone on the device, so removing one is not supported")
	case r.Method == http.MethodPost && len(segments) == 1 && segments[0] == "create":
		if r.URL.Query().Get("fromImage") == "" || r.URL.Query().Has("fromSrc") {
			return forbid("importing an image is not supported")
		}

		call.is(models.ContainerManage, "image pull")
		call.Target = pulledImage(r.URL.Query())

		if !p.policy.allowsSomewhere(models.ContainerManage) {
			return forbid("no container policy lets you pull images")
		}

		return nil
	}

	return unsupported(r)
}

func pulledImage(query url.Values) string {
	image, tag := query.Get("fromImage"), query.Get("tag")

	switch {
	case tag == "":
		return image
	case strings.Contains(tag, ":"):
		return image + "@" + tag
	default:
		return image + ":" + tag
	}
}

func readAnswer(resp *http.Response) ([]byte, error) {
	raw, err := readLimited(resp.Body, maxAnswer)
	_ = resp.Body.Close()

	return raw, err
}

func replaceAnswer(resp *http.Response, raw []byte) {
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	resp.ContentLength = int64(len(raw))
	resp.TransferEncoding = nil
	resp.Header.Set("Content-Length", strconv.Itoa(len(raw)))
}

var holder = regexp.MustCompile(` by (?:container \\?"[0-9a-f]+\\?"|[0-9a-f]{12,})`)

func hideHolder(resp *http.Response) error {
	if resp.StatusCode < http.StatusBadRequest {
		return nil
	}

	raw, err := readAnswer(resp)
	if err != nil {
		return err
	}

	replaceAnswer(resp, holder.ReplaceAll(raw, nil))

	return nil
}

func hideUsers(k kind) responseFilter {
	return func(resp *http.Response) error {
		if resp.StatusCode != http.StatusConflict && resp.StatusCode != http.StatusForbidden {
			return nil
		}

		if _, err := readAnswer(resp); err != nil {
			return err
		}

		raw, err := json.Marshal(map[string]string{"message": fmt.Sprintf("the %s is in use, or the engine does not let it go", k)})
		if err != nil {
			return err
		}

		replaceAnswer(resp, raw)

		return nil
	}
}

func hideEnvironment(resp *http.Response) error {
	return rewriteObject(resp, func(container object) {
		config, _ := container["Config"].(object)
		variables, _ := config["Env"].([]any)

		for i, variable := range variables {
			text, _ := variable.(string)
			name, _, _ := strings.Cut(text, "=")
			variables[i] = name + "="
		}
	})
}

func hideVolumeOptions(volume object) {
	options, _ := volume["Options"].(object)
	for name := range options {
		options[name] = ""
	}
}

func (p *Proxy) filterVolumes(resp *http.Response) error {
	if err := p.filterList("Volumes")(resp); err != nil {
		return err
	}

	return rewriteObject(resp, func(body object) {
		volumes, _ := body["Volumes"].([]any)

		for _, one := range volumes {
			volume, _ := one.(object)

			labels, err := labelsOf(volume)
			if err != nil || !p.policy.Allows(models.ContainerManage, labels) {
				hideVolumeOptions(volume)
			}
		}
	})
}

func rewriteObject(resp *http.Response, rewrite func(body object)) error {
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	raw, err := readAnswer(resp)
	if err != nil {
		return err
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	var body object
	if err := decoder.Decode(&body); err != nil {
		return err
	}

	rewrite(body)

	raw, err = json.Marshal(body)
	if err != nil {
		return err
	}

	replaceAnswer(resp, raw)

	return nil
}

type labelled struct {
	Labels map[string]string `json:"Labels"`
}

func (p *Proxy) filterList(field string) responseFilter {
	return func(resp *http.Response) error {
		if resp.StatusCode != http.StatusOK {
			return nil
		}

		raw, err := readAnswer(resp)
		if err != nil {
			return err
		}

		if field == "" {
			raw, err = p.visible(raw)
		} else {
			raw, err = p.visibleField(raw, field)
		}

		if err != nil {
			return err
		}

		replaceAnswer(resp, raw)

		return nil
	}
}

func (p *Proxy) filterNetworks(resp *http.Response) error {
	if err := p.filterList("")(resp); err != nil || resp.StatusCode != http.StatusOK {
		return err
	}

	var networks []object

	return p.rewriteNetworks(resp, &networks, func() []object { return networks })
}

func (p *Proxy) filterNetwork(resp *http.Response) error {
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	var network object

	return p.rewriteNetworks(resp, &network, func() []object { return []object{network} })
}

func (p *Proxy) rewriteNetworks(resp *http.Response, into any, networks func() []object) error {
	raw, err := readAnswer(resp)
	if err != nil {
		return err
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	if err := decoder.Decode(into); err != nil {
		return err
	}

	if err := p.hideNeighbours(resp.Request.Context(), networks()); err != nil {
		return err
	}

	raw, err = json.Marshal(into)
	if err != nil {
		return err
	}

	replaceAnswer(resp, raw)

	return nil
}

func (p *Proxy) hideNeighbours(ctx context.Context, networks []object) error {
	var labels map[string]map[string]string

	for _, network := range networks {
		attached, _ := network["Containers"].(object)
		if len(attached) == 0 {
			continue
		}

		if labels == nil {
			var err error
			if labels, err = p.engine.labelsOf(ctx, kindContainer); err != nil {
				return err
			}
		}

		for id := range attached {
			if own, known := labels[id]; !known || !p.policy.Allows(models.ContainerView, own) {
				delete(attached, id)
			}
		}
	}

	return nil
}

func (p *Proxy) visibleField(raw []byte, field string) ([]byte, error) {
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}

	filtered, err := p.visible(body[field])
	if err != nil {
		return nil, err
	}

	body[field] = filtered

	return json.Marshal(body)
}

func (p *Proxy) visible(raw []byte) ([]byte, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}

	kept := make([]json.RawMessage, 0, len(items))

	for _, item := range items {
		var it labelled
		if err := json.Unmarshal(item, &it); err != nil {
			return nil, err
		}

		if p.policy.Allows(models.ContainerView, it.Labels) {
			kept = append(kept, item)
		}
	}

	return json.Marshal(kept)
}

const maxEvent = 1 << 20

func (p *Proxy) filterEvents(resp *http.Response) error {
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	ctx := resp.Request.Context()

	labels, err := p.engine.labelsOf(ctx, kindContainer)
	if err != nil {
		return err
	}

	source := resp.Body
	reader, writer := io.Pipe()

	resp.Body = &eventStream{PipeReader: reader, source: source}

	go func() { _ = writer.CloseWithError(p.copyEvents(ctx, writer, source, labels)) }()

	return nil
}

func (p *Proxy) copyEvents(ctx context.Context, to io.Writer, from io.Reader, labels map[string]map[string]string) error {
	limited := &io.LimitedReader{R: from}
	decoder := json.NewDecoder(limited)

	for {
		limited.N = maxEvent

		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return err
		}

		var event struct {
			Type   string `json:"Type"`
			Action string `json:"Action"`
			Actor  struct {
				ID string `json:"ID"`
			} `json:"Actor"`
		}

		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}

		if event.Type != "container" {
			continue
		}

		id := event.Actor.ID

		own, known := labels[id]
		if !known {
			container, err := p.engine.inspect(ctx, kindContainer, id)
			if err != nil && !isMissing(err) {
				return err
			}

			if err != nil {
				continue
			}

			own = container.labels
			labels[id] = own
		}

		if event.Action == "destroy" {
			delete(labels, id)
		}

		op := models.ContainerView
		if strings.HasPrefix(event.Action, "exec") {
			op = models.ContainerExec
		}

		if !p.policy.Allows(op, own) {
			continue
		}

		if _, err := to.Write(append(raw, '\n')); err != nil {
			return err
		}
	}
}

type eventStream struct {
	*io.PipeReader
	source io.Closer
}

func (s *eventStream) Close() error {
	_ = s.PipeReader.Close()

	return s.source.Close()
}
