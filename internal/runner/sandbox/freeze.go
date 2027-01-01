package sandbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/MattJColes/feature-complete/internal/core/redact"
)

// nonRootUser is the uid:gid a service runs as when its model names no user
// or names root.
const nonRootUser = "65532:65532"

// runNetworkKey is the network key every frozen service joins.
const runNetworkKey = "fc-run"

// Limits are the resources each sandbox container may use.
type Limits struct {
	Memory string
	CPUs   float64
	PIDs   int64
}

// DefaultLimits are the sandbox-hardening defaults: 4 GB, 2 CPUs and 512
// PIDs. They are starting points to tune, not measured values.
func DefaultLimits() Limits { return Limits{Memory: "4g", CPUs: 2, PIDs: 512} }

// FreezeOptions say how to harden a compose model.
type FreezeOptions struct {
	// Workspace is the pull request checkout. Every host path the model
	// names must resolve inside it.
	Workspace string
	// Project is the compose project name; it scopes images and volumes.
	Project string
	// RunNetwork is the Docker network, created --internal, that every
	// service joins and no other.
	RunNetwork string
	// Runtime is the container runtime, runsc for gVisor, or empty.
	Runtime string
	Limits  Limits
	// Gateway, when set, points every service's outside calls at the
	// gateway and has it trust the run's CA.
	Gateway *GatewayEnv
}

// GatewayEnv is what each service needs to reach the gateway.
type GatewayEnv struct {
	// Proxy is the gateway's URL on the run network.
	Proxy string
	// CAVolume is the Docker volume the gateway writes its CA certificate
	// to. The runner makes it; the model names it as external.
	CAVolume string
}

// Where the gateway's CA is, in the frozen model and in each service.
const (
	// GatewayCAVolumeKey is the CA volume's key in the frozen model.
	GatewayCAVolumeKey = "fc-gateway-ca"
	// GatewayCADir is where each service mounts the CA volume, read-only.
	GatewayCADir = "/etc/fc-gateway"
	// GatewayCAFile is the CA certificate as each service sees it.
	GatewayCAFile = GatewayCADir + "/ca.pem"
	// gatewayService is the gateway's name on the run network, which no
	// service may take.
	gatewayService = "fc-gateway"
)

// gatewayCAVars name a CA bundle in the common clients: OpenSSL and Go,
// Python requests, Node, the AWS SDKs and curl. Each is set only when the
// service did not set it.
func gatewayCAVars() []string {
	return []string{"SSL_CERT_FILE", "REQUESTS_CA_BUNDLE", "NODE_EXTRA_CA_CERTS", "AWS_CA_BUNDLE", "CURL_CA_BUNDLE"}
}

// PolicyError lists what a compose model asked for that the sandbox will not
// give it. It ends boot as boot_failed.
type PolicyError struct {
	Problems []string
}

func (e *PolicyError) Error() string {
	return "the compose model asks for what the sandbox does not allow: " + strings.Join(e.Problems, "; ")
}

// Service keys and what freezing does with each. A key in none of these sets
// is refused: an unknown key might carry a privilege, so it fails closed.
func keptServiceKeys() []string {
	return []string{
		"image", "build", "command", "entrypoint", "environment", "working_dir",
		"healthcheck", "depends_on", "labels", "stop_signal", "stop_grace_period",
		"init", "expose", "extra_hosts", "profiles", "platform", "tty", "stdin_open",
		"scale", "hostname", "pull_policy", "shm_size", "volumes", "tmpfs", "user",
		"env_file",
	}
}

func droppedServiceKeys() []string {
	return []string{
		"ports", "networks", "container_name", "restart", "logging", "dns", "dns_search",
		"dns_opt", "mac_address", "domainname", "deploy", "mem_limit", "memswap_limit",
		"mem_reservation", "mem_swappiness", "cpus", "cpu_count", "cpu_percent", "cpu_shares",
		"cpu_quota", "cpu_period", "cpu_rt_runtime", "cpu_rt_period", "cpuset", "pids_limit",
		"group_add", "ulimits", "links", "external_links", "cap_drop", "read_only",
		"oom_score_adj", "develop", "attach", "annotations", "blkio_config",
	}
}

func refusedServiceKeys() []string {
	return []string{
		"privileged", "cap_add", "devices", "device_cgroup_rules", "network_mode", "pid",
		"ipc", "uts", "userns_mode", "cgroup", "cgroup_parent", "security_opt", "sysctls",
		"volumes_from", "runtime", "isolation", "oom_kill_disable", "gpus", "storage_opt",
		"credential_spec", "use_api_socket", "secrets", "configs", "post_start", "pre_stop",
		"provider", "models",
	}
}

// Build keys, the same way.
func keptBuildKeys() []string {
	return []string{
		"context", "dockerfile", "dockerfile_inline", "args", "target", "labels",
		"no_cache", "pull", "platforms", "shm_size", "cache_from", "extra_hosts",
	}
}

func droppedBuildKeys() []string { return []string{"tags", "network", "ulimits", "isolation"} }

// Top-level keys freezing understands. Others are refused.
func knownTopKeys() []string {
	return []string{"name", "services", "networks", "volumes"}
}

// Freeze checks a compose model and writes the hardened model the sandbox
// runs. unresolved is `docker compose config --format json
// --no-env-resolution`, read to check env file paths before anything reads
// them; resolved is the same without that flag. The frozen model keeps only
// keys freezing knows, forces least privilege on every service and joins
// them to the run network alone. notes say what was dropped or changed.
func Freeze(unresolved, resolved []byte, opts FreezeOptions) (frozen []byte, notes []string, err error) {
	ws, err := filepath.EvalSymlinks(opts.Workspace)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve the workspace: %w", err)
	}
	var raw, m composeModel
	if err := json.Unmarshal(unresolved, &raw); err != nil {
		return nil, nil, fmt.Errorf("read the unresolved compose model: %w", err)
	}
	if err := json.Unmarshal(resolved, &m); err != nil {
		return nil, nil, fmt.Errorf("read the compose model: %w", err)
	}
	f := freezer{ws: ws, opts: opts}
	f.checkEnvFiles(raw)
	out := f.freeze(m)
	if len(f.problems) > 0 {
		sort.Strings(f.problems)
		return nil, nil, &PolicyError{Problems: f.problems}
	}
	frozen, err = json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("write the frozen compose model: %w", err)
	}
	sort.Strings(f.notes)
	return frozen, f.notes, nil
}

type composeModel struct {
	Services map[string]map[string]any `json:"services"`
	Volumes  map[string]map[string]any `json:"volumes"`
	Extra    map[string]json.RawMessage
}

func (c *composeModel) UnmarshalJSON(data []byte) error {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return fmt.Errorf("compose model: %w", err)
	}
	if s, ok := all["services"]; ok {
		if err := json.Unmarshal(s, &c.Services); err != nil {
			return fmt.Errorf("compose services: %w", err)
		}
	}
	if v, ok := all["volumes"]; ok {
		if err := json.Unmarshal(v, &c.Volumes); err != nil {
			return fmt.Errorf("compose volumes: %w", err)
		}
	}
	c.Extra = all
	return nil
}

type freezer struct {
	ws       string
	opts     FreezeOptions
	problems []string
	notes    []string
}

func (f *freezer) refuse(format string, args ...any) {
	f.problems = append(f.problems, fmt.Sprintf(format, args...))
}

func (f *freezer) note(format string, args ...any) {
	f.notes = append(f.notes, fmt.Sprintf(format, args...))
}

func (f *freezer) checkEnvFiles(raw composeModel) {
	for name, svc := range raw.Services {
		files, _ := svc["env_file"].([]any)
		for _, e := range files {
			path := ""
			switch v := e.(type) {
			case string:
				path = v
			case map[string]any:
				path, _ = v["path"].(string)
			}
			if !f.inside(path) {
				f.refuse("%s: env_file %q is outside the repository", name, path)
			}
		}
	}
}

func (f *freezer) freeze(m composeModel) map[string]any {
	for key := range m.Extra {
		if !slices.Contains(knownTopKeys(), key) && !strings.HasPrefix(key, "x-") {
			f.refuse("top-level %s is not supported", key)
		}
	}
	if len(m.Services) == 0 {
		f.refuse("the model has no services")
	}
	volumes := map[string]any{}
	for name, v := range m.Volumes {
		for key := range v {
			if key != "name" && key != "labels" {
				f.refuse("volume %s: %s is not allowed; sandbox volumes are local and new", name, key)
			}
		}
		volumes[name] = map[string]any{"name": f.opts.Project + "_" + name}
	}
	if f.opts.Gateway != nil {
		if _, ok := m.Services[gatewayService]; ok {
			f.refuse("service %s: the name is the gateway's on the run network", gatewayService)
		}
		if _, ok := m.Volumes[GatewayCAVolumeKey]; ok {
			f.refuse("volume %s: the name is the gateway's CA volume", GatewayCAVolumeKey)
		}
		volumes[GatewayCAVolumeKey] = map[string]any{"name": f.opts.Gateway.CAVolume, "external": true}
	}
	names := make([]string, 0, len(m.Services))
	for name := range m.Services {
		names = append(names, name)
	}
	sort.Strings(names)
	services := map[string]any{}
	for name, svc := range m.Services {
		out := f.service(name, svc, m.Volumes)
		if f.opts.Gateway != nil {
			f.gateway(name, out, names)
		}
		services[name] = out
	}
	out := map[string]any{
		"name":     f.opts.Project,
		"services": services,
		"networks": map[string]any{runNetworkKey: map[string]any{"name": f.opts.RunNetwork, "external": true}},
	}
	if len(volumes) > 0 {
		out["volumes"] = volumes
	}
	return out
}

func (f *freezer) service(name string, svc map[string]any, declared map[string]map[string]any) map[string]any {
	out := map[string]any{}
	for key, value := range svc {
		switch {
		case slices.Contains(keptServiceKeys(), key):
			if value != nil && key != "env_file" {
				out[key] = value
			}
		case slices.Contains(droppedServiceKeys(), key), strings.HasPrefix(key, "x-"):
			if value != nil {
				f.note("%s: dropped %s", name, key)
			}
		case slices.Contains(refusedServiceKeys(), key):
			f.refuse("%s: %s is not allowed in the sandbox", name, key)
		default:
			f.refuse("%s: %s is not supported by the sandbox", name, key)
		}
	}
	if build, ok := out["build"].(map[string]any); ok {
		out["build"] = f.build(name, build)
		out["image"] = f.opts.Project + "-" + strings.ToLower(name)
	}
	if user, _ := out["user"].(string); isRoot(user) {
		if user != "" {
			f.note("%s: ran as root; runs as %s", name, nonRootUser)
		}
		out["user"] = nonRootUser
	}
	if vols, ok := out["volumes"].([]any); ok {
		out["volumes"] = f.volumes(name, vols, declared)
	}
	tmpfs, _ := out["tmpfs"].([]any)
	if !slices.Contains(tmpfs, any("/tmp")) {
		tmpfs = append(tmpfs, "/tmp")
	}
	out["tmpfs"] = tmpfs
	out["cap_drop"] = []any{"ALL"}
	out["security_opt"] = []any{"no-new-privileges:true"}
	out["read_only"] = true
	out["mem_limit"] = f.opts.Limits.Memory
	out["memswap_limit"] = f.opts.Limits.Memory
	out["cpus"] = f.opts.Limits.CPUs
	out["pids_limit"] = f.opts.Limits.PIDs
	out["networks"] = map[string]any{runNetworkKey: nil}
	if f.opts.Runtime != "" {
		out["runtime"] = f.opts.Runtime
	}
	return out
}

// gateway points one frozen service at the gateway: the proxy variables,
// always, with the services' own names left out so calls between them stay
// direct; the CA volume, read-only; and the CA bundle variables, where the
// service set none. services are every service's name, sorted.
func (f *freezer) gateway(name string, out map[string]any, services []string) {
	env, _ := out["environment"].(map[string]any)
	if env == nil {
		env = map[string]any{}
	}
	set := func(k string) bool { v, ok := env[k]; return ok && v != nil }
	for _, key := range []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "STRIPE_SECRET_KEY"} {
		if !set(key) {
			env[key] = redact.SDKPlaceholder
		}
	}
	proxy := f.opts.Gateway.Proxy
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		if set(k) && env[k] != proxy {
			f.note("%s: %s points at the gateway, not %v", name, k, env[k])
		}
		env[k] = proxy
	}
	skip := append(slices.Clone(services), "localhost", "127.0.0.1", "::1")
	for _, k := range []string{"NO_PROXY", "no_proxy"} {
		if own, _ := env[k].(string); own != "" {
			for _, h := range strings.Split(own, ",") {
				if h = strings.TrimSpace(h); h != "" && !slices.Contains(skip, h) {
					skip = append(skip, h)
				}
			}
		}
	}
	for _, k := range []string{"NO_PROXY", "no_proxy"} {
		env[k] = strings.Join(skip, ",")
	}
	for _, k := range gatewayCAVars() {
		if !set(k) {
			env[k] = GatewayCAFile
		}
	}
	// Node's own fetch reads the proxy variables only when asked to.
	if !set("NODE_USE_ENV_PROXY") {
		env["NODE_USE_ENV_PROXY"] = "1"
	}
	out["environment"] = env
	if tmpfs, _ := out["tmpfs"].([]any); slices.Contains(tmpfs, any(GatewayCADir)) {
		f.refuse("%s: %s is where the gateway's CA is mounted", name, GatewayCADir)
	}
	vols, _ := out["volumes"].([]any)
	for _, v := range vols {
		if vol, _ := v.(map[string]any); vol["target"] == GatewayCADir {
			f.refuse("%s: %s is where the gateway's CA is mounted", name, GatewayCADir)
		}
	}
	out["volumes"] = append(vols, map[string]any{
		"type": "volume", "source": GatewayCAVolumeKey, "target": GatewayCADir, "read_only": true,
	})
}

func (f *freezer) build(name string, build map[string]any) map[string]any {
	out := map[string]any{}
	for key, value := range build {
		switch {
		case key == "network" && value == "host":
			f.refuse("%s: build.network host is not allowed", name)
		case slices.Contains(keptBuildKeys(), key):
			out[key] = value
		case slices.Contains(droppedBuildKeys(), key):
			f.note("%s: dropped build.%s", name, key)
		default:
			f.refuse("%s: build.%s is not allowed in the sandbox", name, key)
		}
	}
	context, _ := out["context"].(string)
	if !f.inside(context) {
		f.refuse("%s: build context %q is outside the repository", name, context)
	}
	if dockerfile, _ := out["dockerfile"].(string); dockerfile != "" {
		if !filepath.IsAbs(dockerfile) {
			dockerfile = filepath.Join(context, dockerfile)
		}
		if !f.inside(dockerfile) {
			f.refuse("%s: build.dockerfile %q is outside the repository", name, dockerfile)
		}
	}
	args, _ := out["args"].(map[string]any)
	if args == nil {
		args = map[string]any{}
	}
	// The build proxy is passed at build time; the model's own proxy
	// settings would point the build somewhere else.
	for _, k := range proxyArgs() {
		delete(args, k)
	}
	if len(args) > 0 {
		out["args"] = args
	} else {
		delete(out, "args")
	}
	return out
}

func proxyArgs() []string {
	return []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy"}
}

func (f *freezer) volumes(name string, vols []any, declared map[string]map[string]any) []any {
	out := make([]any, 0, len(vols))
	for _, v := range vols {
		vol, _ := v.(map[string]any)
		kind, _ := vol["type"].(string)
		source, _ := vol["source"].(string)
		switch kind {
		case "bind":
			if !f.inside(source) {
				f.refuse("%s: bind mount %q is outside the repository", name, source)
				continue
			}
			vol["read_only"] = true
		case "volume":
			if _, ok := declared[source]; source != "" && !ok {
				f.refuse("%s: volume %q is not declared in the model", name, source)
				continue
			}
		case "tmpfs":
		default:
			f.refuse("%s: %s mounts are not allowed", name, kind)
			continue
		}
		out = append(out, vol)
	}
	return out
}

// inside reports whether path, with symlinks resolved, is the workspace or
// under it. A path that does not exist yet is judged by its nearest
// existing parent.
func (f *freezer) inside(path string) bool {
	if path == "" || !filepath.IsAbs(path) {
		return false
	}
	resolved, err := resolveExisting(filepath.Clean(path))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(f.ws, resolved)
	return err == nil && filepath.IsLocal(rel)
}

func resolveExisting(path string) (string, error) {
	var rest []string
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			return filepath.Join(append([]string{resolved}, rest...)...), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("resolve %s: %w", path, err)
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", fmt.Errorf("resolve %s: %w", path, err)
		}
		rest = append([]string{filepath.Base(path)}, rest...)
		path = parent
	}
}

// isRoot reports whether a compose user value is empty or names uid 0.
// Docker parses "00", "+0" and "000:0" as uid 0 as well.
func isRoot(user string) bool {
	uid, _, _ := strings.Cut(user, ":")
	if uid == "" || uid == "root" {
		return true
	}
	if n, err := strconv.ParseUint(strings.TrimPrefix(uid, "+"), 10, 32); err == nil {
		return n == 0
	}
	return false
}
