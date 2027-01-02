package dockerengine

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

const (
	shopID = "aaaaaaaaaaaaaaaa"
	bankID = "bbbbbbbbbbbbbbbb"

	rootID  = "cccccccccccccccc"
	sockID  = "dddddddddddddddd"
	boundID = "eeeeeeeeeeeeeeee"
	plainID = "ffffffffffffffff"
)

type received struct {
	line string
	body string
}

func fakeEngine(t *testing.T) (dial func(context.Context) (net.Conn, error), calls *[]received) {
	t.Helper()

	shop := `{"com.docker.compose.project":"shop"}`
	bank := `{"com.docker.compose.project":"bank"}`
	answers := map[string]string{
		"/containers/web/json":               `{"Id":"` + shopID + `","Name":"/web","Config":{"Env":["PASSWORD=secret","EMPTY="],"Labels":` + shop + `}}`,
		"/containers/" + shopID + "/json":    `{"Id":"` + shopID + `","Name":"/web","Config":{"Env":["PASSWORD=secret","EMPTY="],"Labels":` + shop + `}}`,
		"/containers/vault/json":             `{"Id":"` + bankID + `","Name":"/vault","Config":{"Labels":` + bank + `}}`,
		"/containers/" + bankID + "/json":    `{"Id":"` + bankID + `","Name":"/vault","Config":{"Labels":` + bank + `}}`,
		"/containers/root/json":              `{"Id":"` + rootID + `","Name":"/root","Config":{"Labels":` + shop + `},"HostConfig":{"Privileged":true}}`,
		"/containers/sock/json":              `{"Id":"` + sockID + `","Name":"/sock","Config":{"Labels":` + shop + `},"Mounts":[{"Type":"bind","Source":"/var/run/docker.sock"}]}`,
		"/containers/bound/json":             `{"Id":"` + boundID + `","Name":"/bound","Config":{"Labels":` + shop + `},"Mounts":[{"Type":"volume","Name":"shop_bound"}]}`,
		"/containers/plain/json":             `{"Id":"` + plainID + `","Name":"/plain","Config":{"Labels":` + shop + `},"HostConfig":{"CapAdd":["CAP_NET_BIND_SERVICE"],"SecurityOpt":["no-new-privileges"],"MaskedPaths":["/proc/kcore"],"PidMode":""},"Mounts":[{"Type":"volume","Name":"shop_data"}]}`,
		"/containers/" + rootID + "/json":    `{"Id":"` + rootID + `","Name":"/root","Config":{"Labels":` + shop + `},"HostConfig":{"Privileged":true}}`,
		"/containers/" + rootID + "/top":     `{"Titles":["PID"],"Processes":[]}`,
		"/containers/" + rootID + "/archive": `{}`,
		"/containers/beside/json":            `{"Id":"besideroot","Name":"/beside","Config":{"Labels":` + shop + `},"HostConfig":{"PidMode":"container:` + rootID + `"}}`,
		"/containers/watched/json":           `{"Id":"watched","Name":"/watched","Config":{"Labels":` + shop + `}}`,
		"/containers/watcher/json":           `{"Id":"watcher","Name":"/watcher","Config":{"Labels":{}},"HostConfig":{"PidMode":"container:watched"},"Mounts":[{"Type":"bind","Source":"/"}]}`,
		"/containers/orphan/json":            `{"Id":"orphan","Name":"/orphan","Config":{"Labels":` + shop + `},"HostConfig":{"NetworkMode":"container:gone"}}`,
		"/containers/made/json":              `{"Id":"made","Name":"/named-by-the-engine","Config":{"Labels":` + shop + `}}`,
		"/exec/root-exec/json":               `{"ContainerID":"` + rootID + `"}`,
		"/volumes/shop_bound":                `{"Name":"shop_bound","Labels":` + shop + `,"Options":{"type":"none","o":"bind","device":"/etc"}}`,
		"/exec/shop-exec/json":               `{"ContainerID":"` + shopID + `"}`,
		"/exec/privileged/json":              `{"ContainerID":"` + shopID + `","ProcessConfig":{"entrypoint":"sh","privileged":true}}`,
		"/exec/bank-exec/json":               `{"ContainerID":"` + bankID + `"}`,
		"/volumes/shop_data":                 `{"Name":"shop_data","Labels":` + shop + `}`,
		"/volumes/bank_data":                 `{"Name":"bank_data","Labels":` + bank + `}`,
		"/networks/shop_default":             `{"Id":"n1","Name":"shop_default","Driver":"bridge","Labels":` + shop + `,"Containers":{"1":{"Name":"web"},"2":{"Name":"vault"}}}`,
		"/networks/shop_lan":                 `{"Id":"n3","Name":"shop_lan","Driver":"macvlan","Labels":` + shop + `}`,
		"/networks/shop_nic":                 `{"Id":"n4","Name":"shop_nic","Driver":"bridge","Labels":` + shop + `,"Options":{"com.docker.network.bridge.name":"br-lan"}}`,
		"/networks/shop_mtu":                 `{"Id":"n5","Name":"shop_mtu","Driver":"bridge","Labels":` + shop + `,"Options":{"com.docker.network.driver.mtu":"1400"}}`,
		"/networks/shop_marked":              `{"Id":"n13","Name":"shop_marked","Driver":"bridge","Labels":` + shop + `,"Options":{"com.docker.network.bridge.default_bridge":"true","com.docker.network.bridge.name":"br-lan"}}`,
		"/networks/shop_disguised":           `{"Id":"n6","Name":"shop_disguised","Driver":"macvlan","Labels":` + shop + `,"Options":{"com.docker.network.bridge.default_bridge":"true"}}`,
		"/networks/ns:x":                     `{"Id":"n8","Name":"ns:x","Driver":"bridge","Labels":` + shop + `}`,
		"/networks/shop_used":                `{"Id":"n9","Name":"shop_used","Driver":"bridge","Labels":` + shop + `}`,
		"/volumes/shop_used":                 `{"Name":"shop_used","Driver":"local","Labels":` + shop + `}`,
		"/networks/" + fullID:                `{"Id":"n10","Name":"` + fullID + `","Driver":"bridge","Labels":` + shop + `}`,
		"/networks/slirp4netns":              `{"Id":"n11","Name":"slirp4netns","Driver":"bridge","Labels":` + shop + `}`,
		"/networks/private":                  `{"Id":"n12","Name":"private","Driver":"bridge","Labels":` + shop + `}`,
		"/networks/pasta":                    `{"Id":"n7","Name":"pasta","Driver":"bridge","Labels":` + shop + `}`,
		"/networks/docker0":                  `{"Id":"docker0","Name":"bridge","Driver":"bridge","Labels":` + shop + `,"Options":{"com.docker.network.bridge.default_bridge":"true","com.docker.network.bridge.name":"docker0"}}`,
		"/containers/plugged/json":           `{"Id":"plugged","Name":"/plugged","Config":{"Labels":` + shop + `},"Mounts":[{"Type":"volume","Name":"shop_plugin","Driver":"other"}]}`,
		"/networks/0057":                     `{"Id":"0057","Name":"host","Driver":"host","Labels":` + shop + `}`,
		"/volumes/shop_plugin":               `{"Name":"shop_plugin","Driver":"other","Labels":` + shop + `}`,
		"/networks/n1":                       `{"Id":"n1","Name":"shop_default","Driver":"bridge","Labels":` + shop + `,"Containers":{"1":{"Name":"web"},"2":{"Name":"vault"}}}`,
		"/networks/beef":                     `{"Id":"beef0123","Name":"beef","Driver":"bridge","Labels":` + shop + `}`,
		"/networks":                          `[{"Id":"n1","Labels":` + shop + `,"Containers":{"1":{"Name":"web"},"2":{"Name":"vault"}}},{"Id":"n2","Labels":` + bank + `}]`,
		"/events": `{"Type":"container","Action":"start","Actor":{"ID":"1","Attributes":{"com.docker.compose.project":"bank"}}}` +
			`{"Type":"container","Action":"start","Actor":{"ID":"2","Attributes":{"com.docker.compose.project":"shop"}}}` +
			`{"Type":"network","Action":"connect","Actor":{"ID":"1"}}` +
			`{"Type":"container","Action":"create","Actor":{"ID":"` + shopID + `"}}` +
			`{"Type":"container","Action":"destroy","Actor":{"ID":"gone"}}`,
		"/networks/bank_default": `{"Id":"n2","Name":"bank_default","Driver":"bridge","Labels":` + bank + `}`,
		"/images/json":           `[]`,
		"/images/alpine/json":    `{"Id":"i1","Config":{"Labels":null}}`,
		"/images/sneaky/json":    `{"Id":"i2","Config":{"Labels":` + shop + `}}`,
		"/containers/json":       `[{"Id":"1","Labels":` + shop + `},{"Id":"2","Labels":` + bank + `},{"Id":"3","Labels":{}},{"Id":"watcher","Labels":{}},{"Id":"watched","Labels":{}}]`,
		"/volumes":               `{"Volumes":[{"Name":"s","Labels":` + shop + `,"Options":{"device":"/etc"}},{"Name":"b","Labels":` + bank + `},{"Name":"n","Labels":null}],"Warnings":null}`,
	}

	calls = new([]received)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if answer, ok := answers[r.URL.Path]; ok && r.Method == http.MethodGet {
			_, _ = io.WriteString(w, answer)

			return
		}

		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"message":"No such thing"}`)

			return
		}

		body, _ := io.ReadAll(r.Body)
		*calls = append(*calls, received{line: r.Method + " " + r.URL.Path, body: string(body)})

		if status := map[string]int{"/volumes/shop_used": http.StatusConflict, "/networks/shop_used": http.StatusForbidden}[r.URL.Path]; status != 0 && r.Method == http.MethodDelete {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"message":"in use - [`+bankID+`]"}`)

			return
		}

		if r.URL.Query().Get("name") == "taken-on-podman" {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"message":"creating container storage: the container name \"taken\" is already in use by `+strings.Repeat("ab", 32)+`. You have to remove that container"}`)

			return
		}

		if r.URL.Query().Get("name") == "taken" {
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"message":"Conflict. The container name \"/taken\" is already in use by container \"`+bankID+`\". You have to remove it."}`)

			return
		}

		if r.URL.Path == "/containers/create" || strings.HasSuffix(r.URL.Path, "/exec") {
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"Id":"made"}`)

			return
		}

		_, _ = io.WriteString(w, `{}`)
	}))
	t.Cleanup(server.Close)

	return func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}, calls
}

var project = func(name string) map[string]string {
	return map[string]string{"com.docker.compose.project": name}
}

func allow(labels map[string]string, operations ...models.ContainerOperation) models.ContainerPolicy {
	return models.ContainerPolicy{Labels: labels, Operations: operations}
}

func everything(name string) Policy {
	return Policy{allow(project(name), models.ContainerExec, models.ContainerManage)}
}

func onHost(policy Policy) Policy {
	policy = slices.Clone(policy)
	for i := range policy {
		policy[i].HostAccess = true
	}

	return policy
}

func call(t *testing.T, policy Policy, method, target, body string) (*httptest.ResponseRecorder, []received) {
	t.Helper()

	dial, calls := fakeEngine(t)

	proxy := New(policy, dial, new(ledger))
	t.Cleanup(proxy.Close)

	w := httptest.NewRecorder()
	proxy.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body)))

	return w, *calls
}

func TestProxyReachesOnlyGrantedContainers(t *testing.T) {
	cases := []struct {
		name, method, target, body string
		status                     int
		forwarded                  string
	}{
		{"stops its own by name, pinned to the ID", "POST", "/v1.57/containers/web/stop", "", 200, "POST /v1.57/containers/" + shopID + "/stop"},
		{"hides another project's", "POST", "/v1.57/containers/vault/stop", "", 404, ""},
		{"hides another project's by ID", "DELETE", "/containers/" + bankID, "", 404, ""},
		{"runs a command in its own", "POST", "/containers/web/exec", `{"Cmd":["id"]}`, 201, "POST /containers/" + shopID + "/exec"},
		{"refuses a privileged exec", "POST", "/containers/web/exec", `{"Cmd":["id"],"Privileged":true}`, 403, ""},
		{"starts its own exec", "POST", "/exec/shop-exec/start", `{}`, 200, "POST /exec/shop-exec/start"},
		{"hides another project's exec", "POST", "/exec/bank-exec/start", `{}`, 404, ""},
		{"refuses a path that is not clean", "POST", "/containers/web/../vault/stop", "", 403, ""},
		{"refuses an update", "POST", "/containers/web/update", `{}`, 403, ""},
		{"refuses a route it does not know", "POST", "/swarm/init", `{}`, 403, ""},
		{"refuses a build", "POST", "/build", "", 403, ""},
		{"refuses a prune", "POST", "/containers/prune", "", 403, ""},
		{"refuses the Podman API", "POST", "/libpod/containers/vault/stop", "", 403, ""},
		{"joins its own container to its own network", "POST", "/networks/shop_default/connect", `{"Container":"web"}`, 200, "POST /networks/n1/connect"},
		{"hides another project's container from its network", "POST", "/networks/shop_default/connect", `{"Container":"vault"}`, 404, ""},
		{"creates a volume it labels", "POST", "/volumes/create", `{"Name":"v","Labels":{"com.docker.compose.project":"shop"}}`, 200, "POST /volumes/create"},
		{"refuses a volume over a host path", "POST", "/volumes/create", `{"Name":"v","DriverOpts":{"device":"/"},"Labels":{"com.docker.compose.project":"shop"}}`, 403, ""},
		{"refuses joining another network through the endpoint", "POST", "/networks/shop_default/connect", `{"Container":"web","EndpointConfig":{"NetworkID":"bank_default"}}`, 403, ""},
		{"refuses an old API that shares the host's cgroup namespace", "POST", "/v1.40/containers/create", `{"Image":"alpine"}`, 403, ""},
		{"refuses a filter that probes for a container", "GET", `/containers/json?filters={"before":["vault"]}`, "", 403, ""},
		{"refuses taking over a volume by its name", "POST", "/volumes/create", `{"Name":"bank_data","Labels":{"com.docker.compose.project":"shop"}}`, 403, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, calls := call(t, everything("shop"), tc.method, tc.target, tc.body)

			assert.Equal(t, tc.status, w.Code, w.Body.String())

			if tc.forwarded == "" {
				assert.Empty(t, calls)

				return
			}

			require.Len(t, calls, 1)
			assert.Equal(t, tc.forwarded, calls[0].line)
		})
	}
}

type outcome int

const (
	refused outcome = iota
	passes
	needsHostAccess
)

func TestProxyContainerCreate(t *testing.T) {
	cases := []struct {
		name    string
		host    string
		root    string
		outcome outcome
	}{
		{"plain", `{}`, "", passes},
		{"zero values the CLI always sends", `{"Privileged":false,"CapAdd":null,"Devices":[],"PidMode":"","VolumesFrom":null,"MaskedPaths":null,"UsernsMode":""}`, "", passes},
		{"its own volume and network", `{"Binds":["shop_data:/data:ro"],"NetworkMode":"shop_default"}`, "", passes},
		{"its own volume as a mount", `{"Mounts":[{"Type":"volume","Source":"shop_data","Target":"/data"}]}`, "", passes},
		{"another project's volume", `{"Binds":["bank_data:/data"]}`, "", refused},
		{"another project's volume as a mount", `{"Mounts":[{"Type":"volume","Source":"bank_data","Target":"/data"}]}`, "", refused},
		{"a volume that does not exist", `{"Binds":["nothing:/data"]}`, "", refused},
		{"another project's network", `{"NetworkMode":"bank_default"}`, "", refused},
		{"another project's network endpoint", `{}`, `"NetworkingConfig":{"EndpointsConfig":{"bank_default":{}}}`, refused},
		{"another project's process namespace", `{"PidMode":"container:vault"}`, "", refused},
		{"its own process namespace", `{"PidMode":"container:web"}`, "", passes},
		{"a host path", `{"Binds":["/:/host"]}`, "", needsHostAccess},
		{"a host path as a mount", `{"Mounts":[{"Type":"bind","Source":"/","Target":"/host"}]}`, "", needsHostAccess},
		{"a volume mount with driver options", `{"Mounts":[{"Type":"volume","Target":"/x","VolumeOptions":{"DriverConfig":{"Options":{"device":"/"}}}}]}`, "", needsHostAccess},
		{"privileged", `{"Privileged":true}`, "", needsHostAccess},
		{"privileged in another case", `{"privileged":true}`, "", refused},
		{"privileged after a repeated key", `{"Privileged":false,"Privileged":true}`, "", needsHostAccess},
		{"the host network", `{"NetworkMode":"host"}`, "", needsHostAccess},
		{"the host PID namespace", `{"PidMode":"host"}`, "", needsHostAccess},
		{"the host IPC namespace", `{"IpcMode":"host"}`, "", needsHostAccess},
		{"the host user namespace", `{"UsernsMode":"host"}`, "", needsHostAccess},
		{"the host cgroup namespace", `{"CgroupnsMode":"host"}`, "", needsHostAccess},
		{"an added capability", `{"CapAdd":["SYS_ADMIN"]}`, "", needsHostAccess},
		{"a device", `{"Devices":[{"PathOnHost":"/dev/sda"}]}`, "", needsHostAccess},
		{"no seccomp", `{"SecurityOpt":["seccomp=unconfined"]}`, "", needsHostAccess},
		{"unmasked paths", `{"MaskedPaths":[]}`, "", needsHostAccess},
		{"another container's volumes", `{"VolumesFrom":["vault"]}`, "", refused},
		{"a cgroup parent", `{"CgroupParent":"/x"}`, "", needsHostAccess},
		{"another runtime", `{"Runtime":"other"}`, "", needsHostAccess},
		{"a sysctl", `{"Sysctls":{"kernel.x":"1"}}`, "", needsHostAccess},
		{"a capability Docker already gives", `{"CapAdd":["NET_BIND_SERVICE"]}`, "", passes},
		{"a volume over a host path", `{"Binds":["shop_bound:/data"]}`, "", needsHostAccess},
		{"its own container's volumes", `{"VolumesFrom":["web:ro"]}`, "", passes},
		{"the volumes of its own container that mounts the host", `{"VolumesFrom":["sock"]}`, "", needsHostAccess},
		{"the process namespace of its own privileged container", `{"PidMode":"container:root"}`, "", needsHostAccess},
		{"a log driver that sends data away", `{"LogConfig":{"Type":"syslog"}}`, "", needsHostAccess},
		{"a field from a later API", `{"FutureField":"x"}`, "", refused},
		{"emptied system paths in another case", `{"maskedpaths":[],"readonlypaths":[]}`, "", passes},
		{"emptied read-only paths", `{"ReadonlyPaths":[]}`, "", needsHostAccess},
		{"another project's network in another case", `{}`, `"networkingconfig":{"EndpointsConfig":{"bank_default":{"Aliases":["x"]}}}`, refused},
		{"another project's network by ID in its own endpoint", `{}`, `"NetworkingConfig":{"EndpointsConfig":{"shop_default":{"NetworkID":"bank_default"}}}`, refused},
		{"a sysctl with an empty value", `{"Sysctls":{"kernel.x":""}}`, "", needsHostAccess},
		{"the host UTS namespace", `{"UTSMode":"host"}`, "", needsHostAccess},
		{"a device request", `{"DeviceRequests":[{"Driver":"nvidia"}]}`, "", needsHostAccess},
		{"a device cgroup rule", `{"DeviceCgroupRules":["a *:* rwm"]}`, "", needsHostAccess},
		{"no AppArmor", `{"SecurityOpt":["apparmor=unconfined"]}`, "", needsHostAccess},
		{"no SELinux", `{"SecurityOpt":["label=disable"]}`, "", needsHostAccess},
		{"a host setting at the root", `{}`, `"Privileged":true`, refused},
		{"its own network on the device's LAN", `{"NetworkMode":"shop_lan"}`, "", needsHostAccess},
		{"its own network over a bridge of the device", `{"NetworkMode":"shop_nic"}`, "", needsHostAccess},
		{"its own network with a smaller MTU", `{"NetworkMode":"shop_mtu"}`, "", passes},
		{"its own network over a bridge of the device that says it is the default bridge", `{"NetworkMode":"shop_marked"}`, "", needsHostAccess},
		{"its own network on the device's LAN that says it is the default bridge", `{"NetworkMode":"shop_disguised"}`, "", needsHostAccess},
		{"its own network named as a mode of Podman", `{"NetworkMode":"pasta"}`, "", refused},
		{"its own network named as a mode of Podman with options", `{"NetworkMode":"ns:x"}`, "", refused},
		{"the same as an endpoint", `{}`, `"NetworkingConfig":{"EndpointsConfig":{"ns:x":{}}}`, refused},
		{"an endpoint with no name", `{}`, `"NetworkingConfig":{"EndpointsConfig":{"":{}}}`, refused},
		{"its own network named slirp4netns", `{"NetworkMode":"slirp4netns"}`, "", refused},
		{"its own network named private", `{"NetworkMode":"private"}`, "", refused},
		{"another project's volume after a comma in a path", `{}`, `"Volumes":{"/x,source=bank_data":{}}`, refused},
		{"a quote in a volume's path", `{}`, `"Volumes":{"/x\"y":{}}`, refused},
		{"a line break in a volume's path", `{}`, `"Volumes":{"/x\ny":{}}`, refused},
		{"a quote in a mount's target", `{"Mounts":[{"Type":"volume","Target":"/x\"y"}]}`, "", refused},
		{"a line break in a mount's target", `{"Mounts":[{"Type":"volume","Target":"/x\ny"}]}`, "", refused},
		{"a network named as a path to another", `{"NetworkMode":"../networks/shop_default"}`, "", refused},
		{"the processes of a container another reaches the host from", `{"PidMode":"container:watched"}`, "", needsHostAccess},
		{"a container named as a path to another", `{"PidMode":"container:x/../web"}`, "", refused},
		{"the default bridge by another name", `{"NetworkMode":"docker0"}`, "", passes},
		{"the volumes of its own container that mounts one from a plugin", `{"VolumesFrom":["plugged"]}`, "", needsHostAccess},
		{"the host network by its ID", `{"NetworkMode":"0057"}`, "", needsHostAccess},
		{"the host network as an endpoint", `{}`, `"NetworkingConfig":{"EndpointsConfig":{"host":{}}}`, needsHostAccess},
		{"its own volume from a plugin", `{"Binds":["shop_plugin:/data"]}`, "", needsHostAccess},
		{"an address of its choice", `{"NetworkMode":"shop_default"}`, `"NetworkingConfig":{"EndpointsConfig":{"shop_default":{"IPAMConfig":{"IPv4Address":"169.254.169.254"}}}}`, needsHostAccess},
		{"no address", `{"NetworkMode":"shop_default"}`, `"NetworkingConfig":{"EndpointsConfig":{"shop_default":{"IPAMConfig":{"IPv4Address":""}}}}`, passes},
		{"a volume of its own", `{}`, `"Volumes":{"/data":{}}`, passes},
		{"a host path written as a volume of its own", `{}`, `"Volumes":{"/:/host":{}}`, refused},
		{"another project's volume written as one of its own", `{}`, `"Volumes":{"bank_data:/x":{}}`, refused},
		{"another project's volume in a mount's target", `{"Mounts":[{"Type":"volume","Target":"/x,source=bank_data"}]}`, "", refused},
		{"a driver option in a mount's source", `{"Mounts":[{"Type":"volume","Source":"shop_data,volume-opt=o=bind","Target":"/x"}]}`, "", refused},
		{"how large a log grows", `{"LogConfig":{"Type":"json-file","Config":{"max-size":"10m","max-file":"3"}}}`, "", passes},
		{"where on the host a log goes", `{"LogConfig":{"Type":"json-file","Config":{"path":"/etc/cron.d/x"}}}`, "", needsHostAccess},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"Image":"alpine","Labels":{"com.docker.compose.project":"shop"},"HostConfig":` + tc.host
			if tc.root != "" {
				body += "," + tc.root
			}

			body += "}"

			w, calls := call(t, everything("shop"), http.MethodPost, "/v1.57/containers/create", body)
			w2, calls2 := call(t, onHost(everything("shop")), http.MethodPost, "/v1.57/containers/create", body)

			assert.Equal(t, tc.outcome == passes, w.Code/100 == 2, w.Body.String())
			assert.Equal(t, tc.outcome == passes, len(calls) == 1)
			assert.Equal(t, tc.outcome != refused, w2.Code/100 == 2, w2.Body.String())
			assert.Equal(t, tc.outcome != refused, len(calls2) == 1)

			if tc.outcome == needsHostAccess {
				assert.Contains(t, w.Body.String(), "host access")
			}
		})
	}
}

func TestProxyContainerCreateLabels(t *testing.T) {
	cases := []struct {
		name, image, labels string
		allowed             bool
	}{
		{"none, so the only managed set is added", "alpine", `null`, true},
		{"unrelated ones, so the only managed set is added", "alpine", `{"team":"a"}`, true},
		{"another project's", "alpine", `{"com.docker.compose.project":"bank"}`, false},
		{"its own", "alpine", `{"com.docker.compose.project":"shop"}`, true},
		{"its own from the image", "sneaky", `{}`, true},
		{"another project's over the image's", "sneaky", `{"com.docker.compose.project":"bank"}`, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, calls := call(t, everything("shop"), http.MethodPost, "/containers/create", `{"Image":"`+tc.image+`","Labels":`+tc.labels+`}`)

			if tc.allowed {
				assert.Equal(t, 2, w.Code/100, w.Body.String())

				return
			}

			assert.Equal(t, http.StatusForbidden, w.Code)
			assert.Contains(t, w.Body.String(), "com.docker.compose.project=shop")
			assert.Empty(t, calls)
		})
	}
}

func TestProxyChecksWhatANetworkIsCreatedWith(t *testing.T) {
	for name, tc := range map[string]struct {
		body    string
		outcome outcome
	}{
		"a bridge":             {`{"Name":"new","Driver":"bridge","Options":{}}`, passes},
		"another driver":       {`{"Name":"new","Driver":"macvlan"}`, needsHostAccess},
		"a smaller MTU":        {`{"Name":"new","Options":{"com.docker.network.driver.mtu":"1400"}}`, passes},
		"driver options":       {`{"Name":"new","Options":{"com.docker.network.bridge.name":"br-lan"}}`, needsHostAccess},
		"a name read as an ID": {`{"Name":"` + fullID + `"}`, refused},
		"another scope":        {`{"Name":"new","Scope":"swarm"}`, refused},
		"another IPAM driver":  {`{"Name":"new","IPAM":{"Driver":"other"}}`, refused},
	} {
		t.Run(name, func(t *testing.T) {
			w, _ := call(t, everything("shop"), http.MethodPost, "/networks/create", tc.body)
			assert.Equal(t, tc.outcome == passes, w.Code/100 == 2, w.Body.String())

			w, _ = call(t, onHost(everything("shop")), http.MethodPost, "/networks/create", tc.body)
			assert.Equal(t, tc.outcome != refused, w.Code/100 == 2, w.Body.String())
		})
	}
}

func TestProxyLetsAPersonChooseASubnetOnlyWithHostAccess(t *testing.T) {
	chosen := `{"Name":"new","IPAM":{"Driver":"default","Config":[{"Subnet":"169.254.169.0/24"}]}}`

	w, calls := call(t, everything("shop"), http.MethodPost, "/networks/create", chosen)
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "a subnet of your choice gives the network a hold on the device")
	assert.Empty(t, calls)

	w, _ = call(t, onHost(everything("shop")), http.MethodPost, "/networks/create", chosen)
	assert.Equal(t, 2, w.Code/100, w.Body.String())

	w, _ = call(t, everything("shop"), http.MethodPost, "/networks/create", `{"Name":"new","IPAM":{"Driver":"default","Options":{},"Config":[]}}`)
	assert.Equal(t, 2, w.Code/100, w.Body.String())
}

func TestProxyConnectsToTheHostsNetworksOnlyWithHostAccess(t *testing.T) {
	for _, tc := range []struct {
		name, target, body string
		held               bool
	}{
		{"its own network", "/networks/shop_default/connect", `{"Container":"web"}`, false},
		{"an address of its choice", "/networks/shop_default/connect", `{"Container":"web","EndpointConfig":{"IPAMConfig":{"IPv4Address":"169.254.169.254"}}}`, true},
		{"the device's LAN", "/networks/shop_lan/connect", `{"Container":"web"}`, true},
		{"leaving the device's LAN", "/networks/shop_lan/disconnect", `{"Container":"web"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, calls := call(t, everything("shop"), http.MethodPost, tc.target, tc.body)
			assert.Equal(t, tc.held, w.Code == http.StatusForbidden, w.Body.String())
			assert.Equal(t, tc.held, len(calls) == 0)

			w, _ = call(t, onHost(everything("shop")), http.MethodPost, tc.target, tc.body)
			assert.Equal(t, 2, w.Code/100, w.Body.String())
		})
	}
}

func TestProxyStartsNoPrivilegedExecMadeElsewhere(t *testing.T) {
	w, calls := call(t, onHost(everything("shop")), http.MethodPost, "/exec/privileged/start", "{}")

	assert.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	assert.Empty(t, calls)
}

func TestProxyRefusesAPathThatCouldBeReadTwoWays(t *testing.T) {
	for route, plain := range map[string]bool{
		"/containers/web/json":         true,
		"/v1.57/containers/..web/json": true,
		"/":                            false,
		"//containers/web/json":        false,
		"/containers/web//json":        false,
		"/containers/web/json/":        false,
		"/containers/./web/json":       false,
		"/containers/web/../vault":     false,
		"/containers/web/..":           false,
		"/containers/web%2F..%2Fvault": false,
	} {
		w, _ := call(t, everything("shop"), http.MethodGet, route, "")
		assert.Equal(t, plain, w.Code != http.StatusForbidden, route)
		assert.Equal(t, plain, !strings.Contains(w.Body.String(), "the path"), route)
	}
}

func TestProxyReadsAShortIDOnlyAmongWhatThePrincipalSees(t *testing.T) {
	ids := map[string]string{"abc1": "shop", "abd2": "bank", "abd3": "bank", "cd4": "bank", "ef5": "shop", "ef6": "shop"}

	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		container := func(id string) string {
			return `"Id":"` + id + `","Labels":{"com.docker.compose.project":"` + ids[id] + `"}`
		}

		if r.URL.Path == "/containers/json" || r.URL.Path == "/networks" {
			listed := []string{}
			for id := range ids {
				listed = append(listed, "{"+container(id)+"}")
			}

			_, _ = io.WriteString(w, "["+strings.Join(listed, ",")+"]")

			return
		}

		short := strings.Split(r.URL.Path, "/")[2]
		found := slices.DeleteFunc(slices.Collect(maps.Keys(ids)), func(id string) bool { return !strings.HasPrefix(id, short) })

		switch len(found) {
		case 0:
			w.WriteHeader(http.StatusNotFound)
		case 1:
			_, _ = io.WriteString(w, `{`+container(found[0])+`,"Config":{`+container(found[0])+`}}`)
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(engine.Close)

	proxy := New(everything("shop"), func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", engine.Listener.Addr().String())
	}, new(ledger))
	t.Cleanup(proxy.Close)

	for short, want := range map[string]int{
		"abc1": http.StatusOK,
		"ab":   http.StatusOK,
		"abd":  http.StatusNotFound,
		"cd":   http.StatusNotFound,
		"99":   http.StatusNotFound,
		"ef":   http.StatusBadRequest,
		"ef5":  http.StatusOK,
	} {
		for _, target := range []string{"/containers/" + short + "/json", "/networks/" + short} {
			w := httptest.NewRecorder()
			proxy.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))

			assert.Equal(t, want, w.Code, "%s: %s", target, w.Body.String())
		}
	}
}

func TestProxyTellsNothingOfAHiddenContainerByABadBody(t *testing.T) {
	hidden, _ := call(t, everything("shop"), http.MethodPost, "/containers/vault/exec", `{"Cmd":`)
	missing, _ := call(t, everything("shop"), http.MethodPost, "/containers/nothing/exec", `{"Cmd":`)
	own, _ := call(t, everything("shop"), http.MethodPost, "/containers/web/exec", `{"Cmd":`)

	assert.Equal(t, []int{http.StatusNotFound, http.StatusNotFound, http.StatusBadRequest}, []int{hidden.Code, missing.Code, own.Code})
}

func TestProxyRefusesAParameterAnEngineCouldReadAnotherWay(t *testing.T) {
	for line, allowed := range map[string]bool{
		"GET /containers/web/top":                                                       true,
		"GET /containers/web/top?ps_args=eww":                                           false,
		"GET /containers/web/top?PS_ARGS=eww":                                           false,
		"GET /containers/json?all=1":                                                    true,
		"GET /containers/json?before=vault":                                             false,
		"GET /volumes?filters=%7B%22name%22%3A%5B%22shop%22%5D%7D":                      true,
		"GET /volumes?filters=%7B%22opt%22%3A%5B%22o%3Dpassword%3Dguess%22%5D%7D":       false,
		"GET /containers/json?last=1":                                                   false,
		"GET /containers/json?Limit=1":                                                  false,
		"GET /containers/json?limit=1&limit=2":                                          false,
		"GET /containers/json?All=1":                                                    false,
		"GET /containers/json?all=1&all=0":                                              false,
		"GET /containers/json?Since=vault":                                              false,
		"GET /containers/json?filters=%7B%22before%22%3A%5B%22vault%22%5D%7D":           false,
		"GET /containers/json?Filters=%7B%22before%22%3A%5B%22vault%22%5D%7D":           false,
		"GET /containers/json?filters=%7B%7D&filters=%7B%22since%22%3A%5B%22v%22%5D%7D": false,
	} {
		method, target, _ := strings.Cut(line, " ")
		w, _ := call(t, Policy{allow(nil)}, method, target, "")
		assert.Equal(t, allowed, w.Code != http.StatusForbidden, "%s answered %d", line, w.Code)
	}

	for _, line := range []string{
		"DELETE /containers/web?link=0&link=1",
		"DELETE /containers/web?Link=1",
		"DELETE /containers/web?link=1",
		"POST /containers/create?Name=x",
		"POST /containers/web/rename?name=a&name=b",
		"POST /images/create?fromImage=alpine&FromSrc=http://elsewhere/root.tar",
		"POST /images/create?fromImage=alpine&fromImage=other",
		"POST /images/create?fromImage=alpine&Tag=3",
		"DELETE /networks/shop_default?force=1",
		"DELETE /containers/web?link=yes",
		"GET /version?x=1",
		"GET /images/library/alpine/json?x=1",
		"GET /containers/web/export?x=1",
		"DELETE /containers/web?depend=1",
		"DELETE /containers/web?volumes=1",
		"POST /containers/web/start?checkpoint=x",
	} {
		method, target, _ := strings.Cut(line, " ")
		w, calls := call(t, everything("shop"), method, target, `{"Image":"alpine"}`)
		assert.Equal(t, http.StatusForbidden, w.Code, line)
		assert.Empty(t, calls, line)
	}
}

var fullID = strings.Repeat("ab", 32)

func TestProxyRemovesANetworkByItsName(t *testing.T) {
	for asked, sent := range map[string]string{
		"shop_default": "DELETE /networks/shop_default",
		"n1":           "DELETE /networks/shop_default",
		"beef":         "DELETE /networks/beef",
		fullID:         "DELETE /networks/n10",
	} {
		w, calls := call(t, everything("shop"), http.MethodDelete, "/networks/"+asked, "")
		require.Equal(t, 2, w.Code/100, w.Body.String())
		require.Len(t, calls, 1)
		assert.Equal(t, sent, calls[0].line, "asked for %s", asked)
	}
}

func TestProxyDoesNotNameWhatKeepsAResource(t *testing.T) {
	for target, want := range map[string]struct {
		status  int
		message string
	}{
		"/volumes/shop_used":  {http.StatusConflict, "the volume is in use, or the engine does not let it go"},
		"/networks/shop_used": {http.StatusForbidden, "the network is in use, or the engine does not let it go"},
	} {
		w, _ := call(t, everything("shop"), http.MethodDelete, target, "")
		assert.Equal(t, want.status, w.Code, target)
		assert.JSONEq(t, `{"message":"`+want.message+`"}`, w.Body.String())
	}
}

func TestProxyTakesTheContainerOfAnExecFromThePathAlone(t *testing.T) {
	w, calls := call(t, everything("shop"), http.MethodPost, "/containers/web/exec", `{"Container":"vault","Cmd":["id"],"Privileged":false}`)
	require.Equal(t, 2, w.Code/100, w.Body.String())
	require.Len(t, calls, 1)

	assert.Equal(t, "POST /containers/"+shopID+"/exec", calls[0].line)
	assert.NotContains(t, calls[0].body, "vault")
}

func TestProxyTakesWhatOtherClientsAlwaysSend(t *testing.T) {
	for _, line := range []string{
		"DELETE /containers/web?v=False&link=False&force=False",
		"DELETE /containers/web?link=0",
		"DELETE /containers/web?link=false",
		"GET /containers/json?limit=-1&all=0&size=0&trunc_cmd=0",
		"GET /images/json?only_ids=0&all=0",
	} {
		method, target, _ := strings.Cut(line, " ")
		w, _ := call(t, everything("shop"), method, target, "")
		assert.Equal(t, 2, w.Code/100, "%s answered %d", line, w.Code)
	}
}

func TestProxyLimitsAListToWhatThePersonSees(t *testing.T) {
	for query, want := range map[string]string{
		"limit=1":       "2",
		"limit=5":       "2",
		"limit=0":       "2",
		"limit=-1":      "2",
		"all=1&limit=1": "2",
	} {
		w, _ := call(t, everything("bank"), http.MethodGet, "/containers/json?"+query, "")
		require.Equal(t, http.StatusOK, w.Code, query)

		var listed []struct {
			ID string `json:"Id"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &listed))
		require.Len(t, listed, 1, query)
		assert.Equal(t, want, listed[0].ID, "the first container on the device is hidden, and takes no place")
	}

	w, _ := call(t, Policy{allow(nil)}, http.MethodGet, "/containers/json?limit=2", "")

	var listed []any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &listed))
	assert.Len(t, listed, 2)

	w, _ = call(t, Policy{allow(nil)}, http.MethodGet, "/containers/json?limit=x", "")
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestProxySendsNoLimitToTheEngine(t *testing.T) {
	asked := make(chan string, 1)
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- r.URL.RawQuery

		_, _ = io.WriteString(w, `[]`)
	}))
	t.Cleanup(engine.Close)

	proxy := New(everything("shop"), func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", engine.Listener.Addr().String())
	}, new(ledger))
	t.Cleanup(proxy.Close)

	proxy.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/containers/json?limit=1&size=1", nil))

	assert.Equal(t, "all=1&size=1", <-asked, "a limit counts stopped containers too")
}

func TestProxyAsksTheEngineForNoCompression(t *testing.T) {
	asked := make(chan string, 1)
	engine := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { asked <- r.Header.Get("Accept-Encoding") }))
	t.Cleanup(engine.Close)

	proxy := New(everything("shop"), func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", engine.Listener.Addr().String())
	}, new(ledger))
	t.Cleanup(proxy.Close)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/version", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	proxy.ServeHTTP(httptest.NewRecorder(), r)

	assert.Empty(t, <-asked)
}

func TestProxyDropsAVariableWithoutAValue(t *testing.T) {
	for target, body := range map[string]string{
		"/containers/create":   `{"Image":"alpine","Env":["A=1","*","SECRET","B="]}`,
		"/containers/web/exec": `{"Cmd":["env"],"Env":["A=1","*","SECRET","B="]}`,
	} {
		w, calls := call(t, everything("shop"), http.MethodPost, target, body)
		require.Equal(t, 2, w.Code/100, w.Body.String())
		require.Len(t, calls, 1)

		var sent struct {
			Env []string `json:"Env"`
		}
		require.NoError(t, json.Unmarshal([]byte(calls[0].body), &sent))
		assert.Equal(t, []string{"A=1", "B="}, sent.Env, target)
	}
}

func TestProxyForwardsWhatItChecked(t *testing.T) {
	body := `{"Image":"alpine","Labels":{"com.docker.compose.project":"shop"},"HostConfig":{"Privileged":true},"HostConfig":{"Memory":9007199254740993}}`

	w, calls := call(t, everything("shop"), http.MethodPost, "/containers/create", body)
	require.Equal(t, 2, w.Code/100, w.Body.String())
	require.Len(t, calls, 1)

	assert.NotContains(t, calls[0].body, "Privileged")
	assert.Contains(t, calls[0].body, "9007199254740993")
}

func TestProxyDropsTheStartBody(t *testing.T) {
	w, calls := call(t, everything("shop"), http.MethodPost, "/containers/web/start", `{"Privileged":true}`)
	require.Equal(t, http.StatusOK, w.Code)
	require.Len(t, calls, 1)

	assert.Equal(t, "{}", calls[0].body)
}

func TestProxyListsOnlyWhatAnyGrantCovers(t *testing.T) {
	both := slices.Concat(everything("shop"), everything("bank"))

	for name, tc := range map[string]struct {
		policy Policy
		want   []string
	}{
		"one grant":      {everything("shop"), []string{"1"}},
		"no policy":      {nil, []string{}},
		"two grants":     {both, []string{"1", "2"}},
		"a grant on all": {Policy{allow(nil)}, []string{"1", "2", "3", "watcher", "watched"}},
	} {
		t.Run(name, func(t *testing.T) {
			w, _ := call(t, tc.policy, http.MethodGet, "/containers/json", "")
			require.Equal(t, http.StatusOK, w.Code)

			var listed []struct {
				ID string `json:"Id"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &listed))

			got := make([]string, 0, len(listed))
			for _, it := range listed {
				got = append(got, it.ID)
			}

			assert.Equal(t, tc.want, got)
		})
	}

	w, _ := call(t, everything("shop"), http.MethodGet, "/volumes", "")
	assert.JSONEq(t, `{"Volumes":[{"Name":"s","Options":{"device":"/etc"},"Labels":{"com.docker.compose.project":"shop"}}],"Warnings":null}`, w.Body.String())
}

func TestProxySeparatesOperations(t *testing.T) {
	const view, exec, operate, manage = models.ContainerView, models.ContainerExec, models.ContainerOperate, models.ContainerManage

	for line, allowedWith := range map[string][]models.ContainerOperation{
		"GET /containers/web/json":               {view, exec, operate, manage},
		"GET /containers/web/logs":               {view, exec, operate, manage},
		"GET /containers/web/logs?details=0":     {view, exec, operate, manage},
		"GET /containers/web/logs?details=1":     {exec},
		"GET /containers/web/top":                {view, exec, operate, manage},
		"GET /containers/web/stats":              {view, exec, operate, manage},
		"POST /containers/web/wait":              {view, exec, operate, manage},
		"POST /containers/web/attach":            {exec},
		"POST /containers/web/resize":            {exec},
		"POST /containers/web/exec":              {exec},
		"POST /exec/shop-exec/start":             {exec},
		"GET /containers/web/archive":            {exec},
		"HEAD /containers/web/archive":           {exec},
		"PUT /containers/web/archive":            {exec},
		"GET /containers/web/top?ps_args=eww":    {exec},
		"POST /containers/web/start":             {operate, manage},
		"POST /containers/web/stop":              {operate, manage},
		"POST /containers/web/restart":           {operate, manage},
		"POST /containers/web/kill":              {operate, manage},
		"POST /containers/web/pause":             {operate, manage},
		"POST /containers/web/unpause":           {operate, manage},
		"POST /containers/web/rename?name=other": {operate, manage},
		"DELETE /containers/web":                 {manage},
		"DELETE /volumes/shop_data":              {manage},
		"DELETE /networks/shop_default":          {manage},
	} {
		method, target, _ := strings.Cut(line, " ")

		for _, op := range []models.ContainerOperation{view, exec, operate, manage} {
			w, _ := call(t, Policy{allow(nil, op)}, method, target, "")
			assert.Equal(t, slices.Contains(allowedWith, op), w.Code != http.StatusForbidden, "%s with %s answered %d", line, op, w.Code)
		}
	}
}

func TestProxyEntersAContainerWithAHoldOnTheHostOnlyWithHostAccess(t *testing.T) {
	for _, tc := range []struct {
		target, body string
		held         bool
	}{
		{"POST /containers/root/exec", `{"Cmd":["id"]}`, true},
		{"POST /containers/root/attach", "", true},
		{"PUT /containers/root/archive", "", true},
		{"GET /containers/root/archive?path=/etc", "", true},
		{"HEAD /containers/root/archive?path=/etc", "", true},
		{"GET /containers/root/top?ps_args=eww", "", true},
		{"GET /containers/root/top", "", false},
		{"POST /exec/root-exec/start", "{}", true},
		{"POST /containers/sock/exec", `{"Cmd":["id"]}`, true},
		{"POST /containers/bound/exec", `{"Cmd":["id"]}`, true},
		{"POST /containers/plugged/exec", `{"Cmd":["id"]}`, true},
		{"POST /containers/beside/exec", `{"Cmd":["id"]}`, true},
		{"POST /containers/watched/exec", `{"Cmd":["id"]}`, true},
		{"POST /containers/orphan/exec", `{"Cmd":["id"]}`, true},
		{"POST /containers/plain/exec", `{"Cmd":["id"]}`, false},
		{"POST /containers/root/restart", "", false},
	} {
		t.Run(tc.target, func(t *testing.T) {
			method, target, _ := strings.Cut(tc.target, " ")

			w, _ := call(t, everything("shop"), method, target, tc.body)
			assert.Equal(t, tc.held, w.Code == http.StatusForbidden, w.Body.String())

			w, _ = call(t, onHost(everything("shop")), method, target, tc.body)
			assert.Equal(t, 2, w.Code/100, w.Body.String())
		})
	}
}

func TestProxyHidesTheEnvironmentFromWhoCannotExec(t *testing.T) {
	inspect := func(policy Policy) []string {
		w, _ := call(t, policy, http.MethodGet, "/containers/web/json", "")
		require.Equal(t, http.StatusOK, w.Code)

		var body struct {
			Config struct {
				Env []string `json:"Env"`
			} `json:"Config"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))

		return body.Config.Env
	}

	assert.Equal(t, []string{"PASSWORD=", "EMPTY="}, inspect(Policy{allow(nil)}))
	assert.Equal(t, []string{"PASSWORD=secret", "EMPTY="}, inspect(everything("shop")))
}

func TestProxyNameConflictDoesNotNameTheHolder(t *testing.T) {
	w, _ := call(t, everything("shop"), http.MethodPost, "/containers/create?name=taken", `{"Image":"alpine"}`)

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Contains(t, w.Body.String(), "is already in use")
	assert.NotContains(t, w.Body.String(), bankID)
	assert.True(t, json.Valid(w.Body.Bytes()))
}

func TestProxyNameConflictOnPodmanDoesNotNameTheHolder(t *testing.T) {
	w, _ := call(t, everything("shop"), http.MethodPost, "/containers/create?name=taken-on-podman", `{"Image":"alpine"}`)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, w.Body.String(), "is already in use. You")
}

func TestProxyHidesVolumeOptionsFromWhoCannotManage(t *testing.T) {
	const path = `"device":"/etc"`

	for _, target := range []string{"/volumes", "/volumes/shop_bound"} {
		w, _ := call(t, Policy{allow(nil)}, http.MethodGet, target, "")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"device":""`, target)

		w, _ = call(t, everything("shop"), http.MethodGet, target, "")
		assert.Contains(t, w.Body.String(), path, target)
	}
}

func TestProxyUpgradesOnlyToARawStream(t *testing.T) {
	for line, want := range map[string]string{
		"POST /containers/web/attach tcp":        "tcp",
		"POST /v1.57/exec/shop-exec/start tcp":   "tcp",
		"POST /containers/web/attach h2c":        "",
		"PUT /containers/web/archive?path=/ tcp": "",
		"GET /containers/json tcp":               "",
	} {
		t.Run(line, func(t *testing.T) {
			asked := ""
			engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked = r.Header.Get("Upgrade")

				switch {
				case strings.HasSuffix(r.URL.Path, "/containers/json"):
					_, _ = io.WriteString(w, `[]`)
				case strings.HasPrefix(r.URL.Path, "/exec/"):
					_, _ = io.WriteString(w, `{"ContainerID":"c"}`)
				default:
					_, _ = io.WriteString(w, `{"Id":"c","Name":"/web","Config":{"Labels":{"com.docker.compose.project":"shop"}}}`)
				}
			}))
			t.Cleanup(engine.Close)

			proxy := New(everything("shop"), func(ctx context.Context) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, "tcp", engine.Listener.Addr().String())
			}, new(ledger))
			t.Cleanup(proxy.Close)

			part := strings.Fields(line)
			r := httptest.NewRequestWithContext(t.Context(), part[0], part[1], strings.NewReader("{}"))
			r.Header.Set("Connection", "Upgrade")
			r.Header.Set("Upgrade", part[2])

			w := httptest.NewRecorder()
			proxy.ServeHTTP(w, r)

			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			assert.Equal(t, want, asked)
		})
	}
}

func TestProxyImages(t *testing.T) {
	w, _ := call(t, everything("shop"), http.MethodDelete, "/images/alpine", "")
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "shared")

	w, _ = call(t, nil, http.MethodGet, "/images/alpine/json", "")
	assert.Equal(t, http.StatusForbidden, w.Code)

	w, calls := call(t, Policy{allow(nil)}, http.MethodPost, "/images/create?fromImage=alpine", "")
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Empty(t, calls)
}

func TestProxyKeepsTheOutputOpenAfterTheInputEnds(t *testing.T) {
	engineSide, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = engineSide.Close() })

	server := &http.Server{ReadHeaderTimeout: time.Minute, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/exec/e/json":
			_, _ = io.WriteString(w, `{"ContainerID":"`+shopID+`"}`)
		case "/containers/json":
			_, _ = io.WriteString(w, `[]`)
		case "/containers/" + shopID + "/json":
			_, _ = io.WriteString(w, `{"Id":"`+shopID+`","Config":{"Labels":{"com.docker.compose.project":"shop"}}}`)
		default:
			_, _ = io.Copy(io.Discard, r.Body)

			conn, buffered, err := http.NewResponseController(w).Hijack()
			if err != nil {
				return
			}
			defer conn.Close()

			_, _ = io.WriteString(conn, "HTTP/1.1 101 UPGRADED\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n")
			input, _ := io.ReadAll(buffered)
			_, _ = io.WriteString(conn, "after "+string(input))
		}
	})}
	go server.Serve(engineSide) //nolint:errcheck // it ends when the test closes the listener
	t.Cleanup(func() { _ = server.Close() })

	proxy := New(everything("shop"), func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", engineSide.Addr().String())
	}, new(ledger))
	t.Cleanup(proxy.Close)

	front := httptest.NewServer(proxy)
	t.Cleanup(front.Close)

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", front.Listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	_, err = io.WriteString(conn, "POST /exec/e/start HTTP/1.1\r\nHost: docker\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Length: 2\r\n\r\n{}")
	require.NoError(t, err)

	answer := bufio.NewReader(conn)
	resp, err := http.ReadResponse(answer, nil) //nolint:bodyclose // a 101 has no body
	require.NoError(t, err)
	require.Equal(t, http.StatusSwitchingProtocols, resp.StatusCode)

	_, err = io.WriteString(conn, "input")
	require.NoError(t, err)

	half, ok := conn.(*net.TCPConn)
	require.True(t, ok)
	require.NoError(t, half.CloseWrite())

	output, err := io.ReadAll(answer)
	require.NoError(t, err)
	assert.Equal(t, "after input", string(output))
}

func TestProxyExplainsADeviceWithoutAnEngineToReach(t *testing.T) {
	for reason, message := range map[gossh.RejectionReason]string{
		gossh.UnknownChannelType: "shellhub: the agent on this device is too old to reach containers, update it",
		gossh.Prohibited:         "shellhub: containers are turned off on this device",
		gossh.ConnectionFailed:   "shellhub: this device has no Docker Engine the agent can reach",
	} {
		t.Run(message, func(t *testing.T) {
			proxy := New(everything("shop"), func(context.Context) (net.Conn, error) {
				return nil, &gossh.OpenChannelError{Reason: reason}
			}, new(ledger))
			t.Cleanup(proxy.Close)

			for _, target := range []string{"/_ping", "/containers/json", "/containers/web/json"} {
				w := httptest.NewRecorder()
				proxy.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody))

				assert.Equal(t, http.StatusBadGateway, w.Code)
				assert.JSONEq(t, `{"message":"`+message+`"}`, w.Body.String())
			}
		})
	}
}

func TestProxyForwardsNoKeyInAnotherCase(t *testing.T) {
	body := `{"Image":"alpine","Labels":{"com.docker.compose.project":"shop"},"labels":{"com.docker.compose.project":""},` +
		`"networkingconfig":{"EndpointsConfig":{"bank_default":{}}},"NetworkingConfig":{"endpointsconfig":{"bank_default":{}}},` +
		`"HostConfig":{"maskedpaths":[],"readonlypaths":[]}}`

	w, calls := call(t, everything("shop"), http.MethodPost, "/containers/create", body)
	require.Equal(t, 2, w.Code/100, w.Body.String())
	require.Len(t, calls, 1)

	assert.JSONEq(t, `{"Image":"alpine","Labels":{"com.docker.compose.project":"shop"},"NetworkingConfig":{},"HostConfig":{"CgroupnsMode":"private"}}`, calls[0].body)
}

func TestProxyPinsTheContainersAndNetworksACreateNames(t *testing.T) {
	body := `{"Image":"sneaky","HostConfig":{"PidMode":"container:web","NetworkMode":"beef","VolumesFrom":["web:ro","web"]},"NetworkingConfig":{"EndpointsConfig":{"beef":{"Aliases":["a"]}}}}`

	w, calls := call(t, everything("shop"), http.MethodPost, "/containers/create", body)
	require.Equal(t, 2, w.Code/100, w.Body.String())
	require.Len(t, calls, 1)

	assert.JSONEq(t, `{"Image":"sneaky","Labels":{"com.docker.compose.project":"shop"},
		"HostConfig":{"CgroupnsMode":"private","PidMode":"container:`+shopID+`","NetworkMode":"beef0123","VolumesFrom":["`+shopID+`:ro","`+shopID+`"]},
		"NetworkingConfig":{"EndpointsConfig":{"beef0123":{"Aliases":["a"]}}}}`, calls[0].body)
}

func TestProxyDropsABodyItDidNotCheck(t *testing.T) {
	w, calls := call(t, everything("shop"), http.MethodPost, "/images/create?fromImage=alpine", "fromImage=&fromSrc=http://attacker/rootfs.tar&repo=nginx")
	require.Equal(t, 2, w.Code/100, w.Body.String())
	require.Len(t, calls, 1)

	assert.Empty(t, calls[0].body)
}

func TestProxyHidesTheContainersOfOthersOnASharedNetwork(t *testing.T) {
	for _, target := range []string{"/networks/shop_default", "/networks"} {
		w, _ := call(t, everything("shop"), http.MethodGet, target, "")
		require.Equal(t, http.StatusOK, w.Code)

		assert.Contains(t, w.Body.String(), `"web"`)
		assert.NotContains(t, w.Body.String(), "vault")
		assert.NotContains(t, w.Body.String(), "n2")
	}
}

func TestProxyRenameConflictDoesNotNameTheHolder(t *testing.T) {
	w, _ := call(t, everything("shop"), http.MethodPost, "/containers/web/rename?name=taken", "")

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.NotContains(t, w.Body.String(), bankID)
}

func TestProxyFollowsTheEventsOfItsOwnContainers(t *testing.T) {
	w, _ := call(t, everything("shop"), http.MethodGet, "/events", "")
	require.Equal(t, http.StatusOK, w.Code)

	var seen []string

	decoder := json.NewDecoder(w.Body)
	for decoder.More() {
		var event struct {
			Actor struct {
				ID string `json:"ID"`
			} `json:"Actor"`
		}
		require.NoError(t, decoder.Decode(&event))

		seen = append(seen, event.Actor.ID)
	}

	assert.Equal(t, []string{"1", shopID}, seen, "an event is matched by its container's labels, not by its attributes")
}

func TestProxyTellsWhatWasRunInAContainerOnlyToWhoMayRunIt(t *testing.T) {
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/containers/json" {
			_, _ = io.WriteString(w, `[{"Id":"c","Labels":{"com.docker.compose.project":"shop"}}]`)

			return
		}

		for _, action := range []string{"start", "exec_create: mysql -psecret", "exec_start: mysql -psecret", "exec_die", "stop"} {
			_, _ = io.WriteString(w, `{"Type":"container","Action":"`+action+`","Actor":{"ID":"c"}}`)
		}
	}))
	t.Cleanup(engine.Close)

	for name, tc := range map[string]struct {
		policy Policy
		seen   int
	}{
		"who only views":   {Policy{allow(project("shop"))}, 2},
		"who runs in it":   {Policy{allow(project("shop"), models.ContainerExec)}, 5},
		"who runs another": {Policy{allow(project("shop")), allow(project("bank"), models.ContainerExec)}, 2},
	} {
		t.Run(name, func(t *testing.T) {
			proxy := New(tc.policy, func(ctx context.Context) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, "tcp", engine.Listener.Addr().String())
			}, new(ledger))
			t.Cleanup(proxy.Close)

			w := httptest.NewRecorder()
			proxy.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/events", nil))

			assert.Equal(t, tc.seen, strings.Count(w.Body.String(), `"Action"`), w.Body.String())
			assert.Equal(t, tc.seen == 5, strings.Contains(w.Body.String(), "secret"))
		})
	}
}

type ledger struct {
	calls   []Call
	created []string
	ended   []bool
	broken  bool
	forgets bool
}

func (l *ledger) Begin(_ context.Context, call Call) (Record, error) {
	if l.broken {
		return nil, net.ErrClosed
	}

	call.routine, call.creates = false, false
	l.calls = append(l.calls, call)

	return l, nil
}

func (l *ledger) Created(id, name string) error {
	if l.forgets {
		return net.ErrClosed
	}

	l.created = append(l.created, strings.TrimSpace(id+" "+name))

	return nil
}

func (l *ledger) End(failed bool) { l.ended = append(l.ended, failed) }

func TestProxyTellsTheAuditWhatWasDone(t *testing.T) {
	const manage = models.ContainerManage

	worked, failed := []bool{false}, []bool{true}

	for _, tc := range []struct {
		target, body string
		want         Call
		created      []string
		ended        []bool
	}{
		{"POST /containers/web/stop", "", Call{Container: shopID, Name: "web", Operation: models.ContainerOperate, Action: "container stop"}, nil, worked},
		{"POST /containers/web/rename?name=taken", "", Call{Container: shopID, Name: "web", Operation: models.ContainerOperate, Action: "container rename", Target: "taken"}, nil, failed},
		{"GET /containers/web/logs", "", Call{Container: shopID, Name: "web", Operation: models.ContainerView, Action: "container logs"}, nil, failed},
		{"DELETE /containers/web", "", Call{Container: shopID, Name: "web", Operation: manage, Action: "container remove"}, nil, worked},
		{"PUT /containers/web/archive", "", Call{Container: shopID, Name: "web", Operation: models.ContainerExec, Action: "container copy in"}, nil, worked},
		{"POST /containers/web/exec", `{"Cmd":["ls","-l"]}`, Call{Container: shopID, Name: "web", Operation: models.ContainerExec, Action: "container exec", Command: "ls -l"}, []string{"made web"}, nil},
		{"POST /containers/create?name=new", `{"Image":"alpine","Entrypoint":["sh"],"Cmd":["-c","id"]}`, Call{Name: "new", Operation: manage, Action: "container create", Target: "alpine", Command: "sh -c id"}, []string{"made new"}, worked},
		{"POST /containers/create", `{"Image":"alpine"}`, Call{Operation: manage, Action: "container create", Target: "alpine"}, []string{"made named-by-the-engine"}, worked},
		{"POST /containers/create?name=taken", `{"Image":"alpine"}`, Call{Name: "taken", Operation: manage, Action: "container create", Target: "alpine"}, nil, failed},
		{"POST /images/create?fromImage=alpine&tag=3", "", Call{Operation: manage, Action: "image pull", Target: "alpine:3"}, nil, worked},
		{"POST /images/create?fromImage=alpine&tag=sha256:ab", "", Call{Operation: manage, Action: "image pull", Target: "alpine@sha256:ab"}, nil, worked},
		{"DELETE /volumes/shop_data", "", Call{Operation: manage, Action: "volume remove", Target: "shop_data"}, nil, worked},
		{"POST /volumes/create", `{"Name":"new"}`, Call{Operation: manage, Action: "volume create", Target: "new"}, nil, worked},
		{"POST /networks/shop_default/connect", `{"Container":"web"}`, Call{Container: shopID, Name: "web", Operation: manage, Action: "network connect", Target: "shop_default"}, nil, worked},
		{"POST /networks/shop_default/connect", `{"Container":"vault"}`, Call{Container: bankID, Name: "vault", Operation: manage, Action: "network connect", Target: "shop_default", Refused: "no container policy lets them view it"}, nil, nil},
		{"POST /containers/vault/exec", `{"Cmd":["id"]}`, Call{Container: bankID, Name: "vault", Operation: models.ContainerExec, Action: "container exec", Command: "id", Refused: "no container policy lets them view it"}, nil, nil},
		{"POST /containers/web/exec", `{"Cmd":["id"],"Privileged":true}`, Call{Container: shopID, Name: "web", Operation: models.ContainerExec, Action: "container exec", Command: "id", Refused: "the exec field Privileged is not allowed"}, nil, nil},
		{"GET /networks/bank_default", "", Call{Operation: models.ContainerView, Action: "network inspect", Target: "bank_default", Refused: "no container policy lets them view it"}, nil, nil},
		{"POST /swarm/init", "", Call{Action: "POST /swarm/init", Refused: "POST /swarm/init is not supported"}, nil, nil},
	} {
		t.Run(tc.target, func(t *testing.T) {
			dial, _ := fakeEngine(t)
			audit := new(ledger)
			proxy := New(everything("shop"), dial, audit)
			t.Cleanup(proxy.Close)

			method, target, _ := strings.Cut(tc.target, " ")
			proxy.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(tc.body)))

			assert.Equal(t, []Call{tc.want}, audit.calls)
			assert.Equal(t, tc.created, audit.created)
			assert.Equal(t, tc.ended, audit.ended)
		})
	}
}

func TestProxyEndsAnExecOnlyWhenTheEngineDoes(t *testing.T) {
	const stream, plain = "application/vnd.docker.raw-stream", "application/json"

	for name, tc := range map[string]struct {
		contentType string
		status      int
		leaves      bool
		running     string
		ended       []bool
	}{
		"the stream ends and the command does not": {stream, http.StatusOK, false, `{"Running":true}`, nil},
		"the device is lost with the stream":       {stream, http.StatusOK, false, `lost`, nil},
		"the command ends":                         {stream, http.StatusOK, false, "", []bool{false}},
		"it was started detached":                  {plain, http.StatusOK, false, "", nil},
		"it is already running":                    {plain, http.StatusConflict, false, "", nil},
		"it is gone":                               {plain, http.StatusNotFound, false, "", []bool{true}},
		"the command cannot run":                   {plain, http.StatusInternalServerError, false, "", []bool{true}},
		"the client leaves first":                  {stream, http.StatusOK, true, "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			var asked atomic.Int32

			ctx, leave := context.WithCancel(t.Context())
			defer leave()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/exec/e/json":
					if asked.Add(1) > 1 && tc.running != "" {
						_, _ = io.WriteString(w, tc.running)

						return
					}

					_, _ = io.WriteString(w, `{"ContainerID":"c","ProcessConfig":{"entrypoint":"ls","arguments":["-l"]}}`)
				case "/containers/json":
					_, _ = io.WriteString(w, `[]`)
				case "/containers/c/json":
					_, _ = io.WriteString(w, `{"Id":"c","Name":"/web","Config":{"Labels":{"com.docker.compose.project":"shop"}}}`)
				default:
					w.Header().Set("Content-Type", tc.contentType)
					w.WriteHeader(tc.status)
					_ = http.NewResponseController(w).Flush()

					if tc.leaves {
						leave()
						<-r.Context().Done()
					}
				}
			}))
			t.Cleanup(server.Close)

			audit := new(ledger)
			proxy := New(everything("shop"), func(ctx context.Context) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, "tcp", server.Listener.Addr().String())
			}, audit)
			t.Cleanup(proxy.Close)

			func() {
				defer func() { _ = recover() }()

				proxy.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodPost, "/exec/e/start", strings.NewReader("{}")))
			}()

			assert.Equal(t, []Call{{Container: "c", Name: "web", Operation: models.ContainerExec, Action: "container exec", Command: "ls -l", Exec: "e"}}, audit.calls)
			assert.Equal(t, tc.ended, audit.ended)
		})
	}
}

func TestProxyEntersNothingBesideARunningContainerItCannotRead(t *testing.T) {
	for state, want := range map[string]int{"running": http.StatusBadGateway, "exited": http.StatusOK} {
		t.Run(state, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/containers/json":
					_, _ = io.WriteString(w, `[{"Id":"broken","State":"`+state+`"}]`)
				case "/containers/broken/json":
					w.WriteHeader(http.StatusInternalServerError)
				default:
					_, _ = io.WriteString(w, `{"Id":"c","Name":"/web","Config":{"Labels":{"com.docker.compose.project":"shop"}}}`)
				}
			}))
			t.Cleanup(server.Close)

			proxy := New(everything("shop"), func(ctx context.Context) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, "tcp", server.Listener.Addr().String())
			}, new(ledger))
			t.Cleanup(proxy.Close)

			w := httptest.NewRecorder()
			proxy.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/containers/web/exec", strings.NewReader(`{"Cmd":["id"]}`)))

			assert.Equal(t, want, w.Code, w.Body.String())
		})
	}
}

func TestProxyKeepsAnExecItCannotRecordFromThePerson(t *testing.T) {
	dial, _ := fakeEngine(t)
	proxy := New(everything("shop"), dial, &ledger{forgets: true})
	t.Cleanup(proxy.Close)

	w := httptest.NewRecorder()
	proxy.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/containers/web/exec", strings.NewReader(`{"Cmd":["id"]}`)))

	assert.Equal(t, http.StatusBadGateway, w.Code)
	assert.NotContains(t, w.Body.String(), "made")
}

func TestProxyDoesNotTellTheAuditOfRoutineReads(t *testing.T) {
	dial, _ := fakeEngine(t)
	audit := new(ledger)
	proxy := New(everything("shop"), dial, audit)
	t.Cleanup(proxy.Close)

	for _, line := range []string{
		"GET /_ping", "GET /version", "GET /events", "GET /containers/json", "GET /containers/web/json", "POST /containers/web/wait",
		"POST /containers/web/resize", "HEAD /containers/web/archive", "GET /exec/shop-exec/json", "GET /networks", "GET /networks/shop_default",
		"GET /volumes", "GET /volumes/shop_data", "GET /images/alpine/json", "GET /containers/nothing/json", "POST /containers/nothing/stop",
	} {
		method, target, _ := strings.Cut(line, " ")
		proxy.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), method, target, http.NoBody))
	}

	assert.Empty(t, audit.calls)
}

func TestProxyMakesNoCallItCannotRecord(t *testing.T) {
	dial, calls := fakeEngine(t)
	proxy := New(everything("shop"), dial, &ledger{broken: true})
	t.Cleanup(proxy.Close)

	w := httptest.NewRecorder()
	proxy.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/containers/web/stop", http.NoBody))

	assert.Equal(t, http.StatusBadGateway, w.Code)
	assert.Empty(t, *calls)
}

func TestOperationsSayWhatThePersonMayDo(t *testing.T) {
	const view, exec, operate, manage = models.ContainerView, models.ContainerExec, models.ContainerOperate, models.ContainerManage

	shop := project("shop")

	assert.Equal(t, []models.ContainerOperation{view, exec, operate, manage}, everything("shop").Operations(shop, false))
	assert.Equal(t, []models.ContainerOperation{view, operate, manage}, everything("shop").Operations(shop, true))
	assert.Equal(t, []models.ContainerOperation{view, exec, operate, manage}, onHost(everything("shop")).Operations(shop, true))
	assert.Equal(t, []models.ContainerOperation{view}, Policy{allow(project("shop"))}.Operations(shop, false))
	assert.Empty(t, everything("shop").Operations(project("bank"), false))
}
