// Package k3s gives the panel lightweight K3s support. Everything goes through
// `k3s kubectl ... -o json` (or a plain kubectl pointed at /etc/rancher/k3s/k3s.yaml) with
// exec argument arrays — there is no shell involved and user supplied names are validated
// against Kubernetes DNS-1123 rules before they reach an argv slot.
package k3s

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"panel/internal/agentcore/orchexec"
)

const (
	KubeconfigPath = "/etc/rancher/k3s/k3s.yaml"
	MaxYAMLBytes   = 1 << 20
	MaxScale       = 1000

	installURLGlobal = "https://get.k3s.io"
	installURLCN     = "https://rancher-mirror.rancher.cn/k3s/k3s-install.sh"
)

var (
	reDNSLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)
	reDNSName  = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]{0,251}[a-z0-9])?$`)
	reVersion  = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(\+k3s[0-9]+)?$`)

	ErrNotReady = errors.New("k3s is not installed or its API server is not reachable")
)

// ---------------------------------------------------------------- probe & manager

type Probe struct {
	GOOS     string
	Getenv   func(string) string
	Exists   func(string) bool
	LookPath func(string) (string, error)
}

func DefaultProbe() Probe {
	return Probe{
		GOOS:     runtime.GOOS,
		Getenv:   os.Getenv,
		Exists:   func(p string) bool { _, err := os.Stat(p); return err == nil },
		LookPath: exec.LookPath,
	}
}

type Manager struct {
	run   orchexec.Runner
	probe Probe
}

func NewManager() *Manager { return &Manager{run: orchexec.Exec, probe: DefaultProbe()} }

func NewManagerWithRunner(r orchexec.Runner, p Probe) *Manager { return &Manager{run: r, probe: p} }

// ---------------------------------------------------------------- validation

func ValidateName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !reDNSName.MatchString(s) {
		return "", fmt.Errorf("invalid resource name: %q", s)
	}
	return s, nil
}

func ValidateNamespace(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !reDNSLabel.MatchString(s) {
		return "", fmt.Errorf("invalid namespace: %q", s)
	}
	return s, nil
}

func ValidateReplicas(n int) error {
	if n < 0 || n > MaxScale {
		return fmt.Errorf("replicas must be between 0 and %d", MaxScale)
	}
	return nil
}

func validateManifest(y string) error {
	if strings.TrimSpace(y) == "" {
		return errors.New("yaml is required")
	}
	if len(y) > MaxYAMLBytes {
		return fmt.Errorf("yaml too large (max %d bytes)", MaxYAMLBytes)
	}
	if strings.ContainsRune(y, 0) {
		return errors.New("yaml contains NUL bytes")
	}
	return nil
}

// ---------------------------------------------------------------- install script

// InstallScript builds the (constant-template, validated-input) shell script run by the install
// task. region "cn" selects the Rancher China mirror and INSTALL_K3S_MIRROR=cn.
func InstallScript(region, version string) (string, error) {
	version = strings.TrimSpace(version)
	if version != "" && !reVersion.MatchString(version) {
		return "", fmt.Errorf("invalid k3s version %q (want e.g. v1.30.4+k3s1)", version)
	}
	url, env := installURLGlobal, ""
	if strings.EqualFold(strings.TrimSpace(region), "cn") {
		url, env = installURLCN, "INSTALL_K3S_MIRROR=cn "
	}
	if version != "" {
		env += "INSTALL_K3S_VERSION=" + version + " "
	}
	return fmt.Sprintf(`f=$(mktemp) && curl -fsSL %s -o "$f" && %ssh "$f"; rc=$?; rm -f "$f"; exit $rc`, url, env), nil
}

// ---------------------------------------------------------------- status

type Status struct {
	Supported    bool   `json:"supported"`
	Installed    bool   `json:"installed"`
	Role         string `json:"role,omitempty"` // server | agent
	Version      string `json:"version,omitempty"`
	CLI          string `json:"cli,omitempty"` // "k3s kubectl" | "kubectl"
	Kubeconfig   string `json:"kubeconfig,omitempty"`
	ServiceState string `json:"service_state,omitempty"`
	Reachable    bool   `json:"reachable"`
	// ReasonCode: unsupported_os | not_installed | agent_only | no_kubectl | api_unreachable
	ReasonCode string `json:"reason_code,omitempty"`
	Error      string `json:"error,omitempty"`
}

var reK3sVersion = regexp.MustCompile(`k3s version (v[0-9]+\.[0-9]+\.[0-9]+(?:\+k3s[0-9]+)?)`)

// ParseK3sVersion extracts "v1.30.4+k3s1" from `k3s --version`.
func ParseK3sVersion(out string) string {
	if m := reK3sVersion.FindStringSubmatch(out); len(m) == 2 {
		return m[1]
	}
	return ""
}

func (m *Manager) k3sPath() string {
	if p, err := m.probe.LookPath("k3s"); err == nil {
		return p
	}
	if m.probe.Exists("/usr/local/bin/k3s") {
		return "/usr/local/bin/k3s"
	}
	return ""
}

// kubectlBase returns the executable and its leading args.
func (m *Manager) kubectlBase() (name string, args []string, label string, ok bool) {
	if p := m.k3sPath(); p != "" {
		return p, []string{"kubectl"}, "k3s kubectl", true
	}
	if p, err := m.probe.LookPath("kubectl"); err == nil {
		if m.probe.Getenv("KUBECONFIG") == "" && m.probe.Exists(KubeconfigPath) {
			return p, []string{"--kubeconfig", KubeconfigPath}, "kubectl", true
		}
		return p, nil, "kubectl", true
	}
	return "", nil, "", false
}

// BuildKubectlArgs assembles the full argv for a kubectl sub-command.
func BuildKubectlArgs(base []string, extra ...string) []string {
	out := append([]string{}, base...)
	out = append(out, "--request-timeout=20s")
	return append(out, extra...)
}

func (m *Manager) kubectl(ctx context.Context, stdin []byte, timeout time.Duration, combine bool, maxOut int, extra ...string) (orchexec.Result, error) {
	name, base, _, ok := m.kubectlBase()
	if !ok {
		return orchexec.Result{}, fmt.Errorf("%w: kubectl", orchexec.ErrNotInstalled)
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return m.run(ctx, orchexec.Spec{Name: name, Args: BuildKubectlArgs(base, extra...), Stdin: stdin, Timeout: timeout, Combine: combine, MaxOutput: maxOut})
}

// Detect reports the K3s installation state without ever failing.
func (m *Manager) Detect(ctx context.Context) Status {
	st := Status{Supported: m.probe.GOOS == "linux"}
	if !st.Supported {
		st.ReasonCode = "unsupported_os"
		return st
	}
	bin := m.k3sPath()
	hasCfg := m.probe.Exists(KubeconfigPath)
	serverUnit := m.probe.Exists("/etc/systemd/system/k3s.service")
	agentUnit := m.probe.Exists("/etc/systemd/system/k3s-agent.service")
	st.Installed = bin != "" || hasCfg || serverUnit || agentUnit
	if !st.Installed {
		st.ReasonCode = "not_installed"
		return st
	}
	st.Role = "server"
	if agentUnit && !serverUnit && !hasCfg {
		st.Role = "agent"
	}
	if hasCfg {
		st.Kubeconfig = KubeconfigPath
	}
	if bin != "" {
		if res, err := m.run(ctx, orchexec.Spec{Name: bin, Args: []string{"--version"}, Timeout: 5 * time.Second}); err == nil {
			st.Version = ParseK3sVersion(string(res.Stdout))
		}
	}
	unit := "k3s"
	if st.Role == "agent" {
		unit = "k3s-agent"
	}
	if res, _ := m.run(ctx, orchexec.Spec{Name: "systemctl", Args: []string{"is-active", unit}, Timeout: 4 * time.Second}); len(res.Stdout) > 0 {
		st.ServiceState = strings.TrimSpace(string(res.Stdout))
	}
	if st.Role == "agent" {
		st.ReasonCode = "agent_only"
		return st
	}
	_, _, label, ok := m.kubectlBase()
	if !ok {
		st.ReasonCode = "no_kubectl"
		return st
	}
	st.CLI = label
	res, err := m.kubectl(ctx, nil, 10*time.Second, false, 0, "get", "--raw=/readyz")
	if err != nil {
		st.ReasonCode, st.Error = "api_unreachable", err.Error()
		return st
	}
	st.Reachable = strings.TrimSpace(string(res.Stdout)) == "ok"
	if !st.Reachable {
		st.ReasonCode = "api_unreachable"
	}
	return st
}

// Available is a cheap check (no process spawn): Linux and a usable kubectl entry point.
func (m *Manager) Available() bool { return m.ready(context.Background()) == nil }

func (m *Manager) ready(ctx context.Context) error {
	if m.probe.GOOS != "linux" {
		return fmt.Errorf("%w: unsupported OS", ErrNotReady)
	}
	if _, _, _, ok := m.kubectlBase(); !ok {
		return fmt.Errorf("%w: kubectl not found", ErrNotReady)
	}
	return nil
}

// ---------------------------------------------------------------- listing

var kindResource = map[string]string{
	"namespaces":  "namespaces",
	"nodes":       "nodes",
	"deployments": "deployments",
	"pods":        "pods",
	"services":    "services",
	"ingresses":   "ingresses.networking.k8s.io",
}

var clusterScoped = map[string]bool{"namespaces": true, "nodes": true}

// Kinds lists supported resource kinds in display order.
func Kinds() []string {
	return []string{"namespaces", "nodes", "deployments", "pods", "services", "ingresses"}
}

// GetArgs builds `get <resource> -o json [-A | -n ns]`.
func GetArgs(kind, namespace string) ([]string, error) {
	res, ok := kindResource[kind]
	if !ok {
		return nil, fmt.Errorf("unsupported kind %q", kind)
	}
	args := []string{"get", res, "-o", "json"}
	if clusterScoped[kind] {
		return args, nil
	}
	ns := strings.TrimSpace(namespace)
	if ns == "" || strings.EqualFold(ns, "all") {
		return append(args, "-A"), nil
	}
	ns, err := ValidateNamespace(ns)
	if err != nil {
		return nil, err
	}
	return append(args, "-n", ns), nil
}

// List returns the parsed items for kind (type depends on kind).
func (m *Manager) List(ctx context.Context, kind, namespace string) (any, error) {
	if err := m.ready(ctx); err != nil {
		return nil, err
	}
	args, err := GetArgs(kind, namespace)
	if err != nil {
		return nil, err
	}
	res, err := m.kubectl(ctx, nil, 30*time.Second, false, 16<<20, args...)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "namespaces":
		return ParseNamespaces(res.Stdout)
	case "nodes":
		return ParseNodes(res.Stdout)
	case "deployments":
		return ParseDeployments(res.Stdout)
	case "pods":
		return ParsePods(res.Stdout)
	case "services":
		return ParseServices(res.Stdout)
	default:
		return ParseIngresses(res.Stdout)
	}
}

// Overview aggregates counts of every kind plus a short list of unhealthy pods.
type Overview struct {
	Namespaces       int               `json:"namespaces"`
	Nodes            int               `json:"nodes"`
	NodesReady       int               `json:"nodes_ready"`
	Deployments      int               `json:"deployments"`
	DeploymentsReady int               `json:"deployments_ready"`
	Pods             int               `json:"pods"`
	PodsRunning      int               `json:"pods_running"`
	Services         int               `json:"services"`
	Ingresses        int               `json:"ingresses"`
	Problems         []PodItem         `json:"problems"`
	Errors           map[string]string `json:"errors,omitempty"`
}

// Summarize builds an Overview from already parsed lists (pure, fixture-testable).
func Summarize(ns []NamespaceItem, nodes []NodeItem, deps []DeploymentItem, pods []PodItem, svcs []ServiceItem, ings []IngressItem) Overview {
	o := Overview{Namespaces: len(ns), Nodes: len(nodes), Deployments: len(deps), Pods: len(pods), Services: len(svcs), Ingresses: len(ings), Problems: []PodItem{}}
	for _, n := range nodes {
		if n.Ready {
			o.NodesReady++
		}
	}
	for _, d := range deps {
		if d.Replicas == 0 || d.Ready >= d.Replicas {
			o.DeploymentsReady++
		}
	}
	for _, p := range pods {
		switch p.Status {
		case "Running":
			o.PodsRunning++
		case "Completed", "Succeeded":
		default:
			if len(o.Problems) < 20 {
				o.Problems = append(o.Problems, p)
			}
		}
	}
	return o
}

// Overview fetches all kinds concurrently; a failing kind only lands in Errors.
func (m *Manager) Overview(ctx context.Context) (Overview, error) {
	if err := m.ready(ctx); err != nil {
		return Overview{}, err
	}
	type result struct {
		kind string
		val  any
		err  error
	}
	ch := make(chan result, len(Kinds()))
	for _, k := range Kinds() {
		go func(k string) {
			v, err := m.List(ctx, k, "")
			ch <- result{k, v, err}
		}(k)
	}
	var (
		ns   []NamespaceItem
		nds  []NodeItem
		deps []DeploymentItem
		pods []PodItem
		svcs []ServiceItem
		ings []IngressItem
		errs = map[string]string{}
	)
	for range Kinds() {
		r := <-ch
		if r.err != nil {
			errs[r.kind] = r.err.Error()
			continue
		}
		switch v := r.val.(type) {
		case []NamespaceItem:
			ns = v
		case []NodeItem:
			nds = v
		case []DeploymentItem:
			deps = v
		case []PodItem:
			pods = v
		case []ServiceItem:
			svcs = v
		case []IngressItem:
			ings = v
		}
	}
	o := Summarize(ns, nds, deps, pods, svcs, ings)
	if len(errs) > 0 {
		o.Errors = errs
	}
	if len(errs) == len(Kinds()) {
		for _, e := range errs {
			return o, errors.New(e)
		}
	}
	return o, nil
}

// ---------------------------------------------------------------- mutations

func (m *Manager) PodLogs(ctx context.Context, namespace, pod, container string, tail int, previous bool) (string, error) {
	args, err := PodLogsArgs(namespace, pod, container, tail, previous)
	if err != nil {
		return "", err
	}
	if err := m.ready(ctx); err != nil {
		return "", err
	}
	res, err := m.kubectl(ctx, nil, 25*time.Second, true, 2<<20, args...)
	return string(res.Stdout), err
}

// PodLogsArgs builds the `logs` argv.
func PodLogsArgs(namespace, pod, container string, tail int, previous bool) ([]string, error) {
	ns, err := ValidateNamespace(namespace)
	if err != nil {
		return nil, err
	}
	p, err := ValidateName(pod)
	if err != nil {
		return nil, err
	}
	if tail <= 0 {
		tail = 200
	}
	if tail > 5000 {
		tail = 5000
	}
	args := []string{"logs", "-n", ns, "--tail=" + strconv.Itoa(tail), "--timestamps"}
	if previous {
		args = append(args, "--previous")
	}
	if c := strings.TrimSpace(container); c != "" {
		if c, err = ValidateNamespace(c); err != nil { // container names are DNS labels
			return nil, fmt.Errorf("invalid container name: %q", container)
		}
		args = append(args, "-c", c)
	}
	return append(args, p), nil
}

func ScaleArgs(namespace, deployment string, replicas int) ([]string, error) {
	ns, err := ValidateNamespace(namespace)
	if err != nil {
		return nil, err
	}
	d, err := ValidateName(deployment)
	if err != nil {
		return nil, err
	}
	if err := ValidateReplicas(replicas); err != nil {
		return nil, err
	}
	return []string{"scale", "-n", ns, "--replicas=" + strconv.Itoa(replicas), "deployment/" + d}, nil
}

func RolloutRestartArgs(namespace, deployment string) ([]string, error) {
	ns, err := ValidateNamespace(namespace)
	if err != nil {
		return nil, err
	}
	d, err := ValidateName(deployment)
	if err != nil {
		return nil, err
	}
	return []string{"rollout", "restart", "-n", ns, "deployment/" + d}, nil
}

func DeletePodArgs(namespace, pod string) ([]string, error) {
	ns, err := ValidateNamespace(namespace)
	if err != nil {
		return nil, err
	}
	p, err := ValidateName(pod)
	if err != nil {
		return nil, err
	}
	return []string{"delete", "pod", "-n", ns, "--wait=false", p}, nil
}

func (m *Manager) run1(ctx context.Context, args []string, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if rerr := m.ready(ctx); rerr != nil {
		return "", rerr
	}
	res, cerr := m.kubectl(ctx, nil, 40*time.Second, true, 1<<20, args...)
	return strings.TrimSpace(string(res.Stdout)), cerr
}

func (m *Manager) ScaleDeployment(ctx context.Context, namespace, name string, replicas int) (string, error) {
	args, err := ScaleArgs(namespace, name, replicas)
	return m.run1(ctx, args, err)
}

func (m *Manager) RestartDeployment(ctx context.Context, namespace, name string) (string, error) {
	args, err := RolloutRestartArgs(namespace, name)
	return m.run1(ctx, args, err)
}

func (m *Manager) DeletePod(ctx context.Context, namespace, name string) (string, error) {
	args, err := DeletePodArgs(namespace, name)
	return m.run1(ctx, args, err)
}

// ApplyArgs builds `apply -f - [-n ns] [--dry-run=server]`.
func ApplyArgs(namespace string, dryRun bool) ([]string, error) {
	args := []string{"apply", "-f", "-"}
	if ns := strings.TrimSpace(namespace); ns != "" {
		ns, err := ValidateNamespace(ns)
		if err != nil {
			return nil, err
		}
		args = append(args, "-n", ns)
	}
	if dryRun {
		args = append(args, "--dry-run=server")
	}
	return args, nil
}

// ApplyResult carries the server-side dry-run output and (when applied) the real output.
type ApplyResult struct {
	DryRunOutput string `json:"dry_run_output"`
	Output       string `json:"output"`
	Applied      bool   `json:"applied"`
}

// Apply always runs `--dry-run=server` first. When dryRunOnly is false and the precheck passed,
// it then applies for real. A failed precheck is returned as the error and nothing is applied.
func (m *Manager) Apply(ctx context.Context, manifest, namespace string, dryRunOnly bool) (ApplyResult, error) {
	var out ApplyResult
	if err := validateManifest(manifest); err != nil {
		return out, err
	}
	if err := m.ready(ctx); err != nil {
		return out, err
	}
	dry, err := ApplyArgs(namespace, true)
	if err != nil {
		return out, err
	}
	res, err := m.kubectl(ctx, []byte(manifest), 60*time.Second, true, 1<<20, dry...)
	out.DryRunOutput = strings.TrimSpace(string(res.Stdout))
	if err != nil {
		return out, fmt.Errorf("dry-run=server failed: %w", err)
	}
	if dryRunOnly {
		return out, nil
	}
	real, err := ApplyArgs(namespace, false)
	if err != nil {
		return out, err
	}
	res, err = m.kubectl(ctx, []byte(manifest), 90*time.Second, true, 1<<20, real...)
	out.Output = strings.TrimSpace(string(res.Stdout))
	if err != nil {
		return out, err
	}
	out.Applied = true
	return out, nil
}
