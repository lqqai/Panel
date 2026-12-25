// Package swarm drives Docker Swarm through the docker CLI using argument arrays only
// (never a shell). It exposes Swarm state detection, read-only node/service/task listings and
// a small set of safe mutations: scale, force-restart, remove, logs and stack deploy/rm.
package swarm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"panel/internal/agentcore/orchexec"
)

const (
	StateInactive    = "inactive"
	StatePending     = "pending"
	StateActive      = "active"
	StateError       = "error"
	StateLocked      = "locked"
	StateUnavailable = "unavailable" // docker CLI missing or daemon unreachable
	StateUnsupported = "unsupported" // e.g. Podman is the active runtime

	MaxComposeBytes = 1 << 20
	MaxScale        = 1000
)

var (
	reServiceRef = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	reStackName  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}$`)
	reEnvKey     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

	ErrNotManager = errors.New("this node is not a swarm manager")
	ErrNotActive  = errors.New("swarm is not active on this node")
)

// Manager executes swarm commands through an injectable Runner.
type Manager struct {
	run orchexec.Runner
	bin string
}

// NewManager uses the real docker CLI.
func NewManager() *Manager { return &Manager{run: orchexec.Exec, bin: "docker"} }

// NewManagerWithRunner is for tests.
func NewManagerWithRunner(r orchexec.Runner) *Manager { return &Manager{run: r, bin: "docker"} }

// ---------------------------------------------------------------- validation

func ValidateServiceRef(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !reServiceRef.MatchString(s) {
		return "", fmt.Errorf("invalid service name or id: %q", s)
	}
	return s, nil
}

func ValidateStackName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !reStackName.MatchString(s) {
		return "", fmt.Errorf("invalid stack name: %q (letters, digits, '-' and '_' only)", s)
	}
	return s, nil
}

func ValidateReplicas(n int) error {
	if n < 0 || n > MaxScale {
		return fmt.Errorf("replicas must be between 0 and %d", MaxScale)
	}
	return nil
}

// ---------------------------------------------------------------- command builders

func ScaleArgs(service string, replicas int) []string {
	return []string{"service", "scale", "--detach", service + "=" + strconv.Itoa(replicas)}
}

func RestartArgs(service string) []string {
	return []string{"service", "update", "--force", "--detach", service}
}

func RemoveArgs(service string) []string { return []string{"service", "rm", service} }

func LogsArgs(service string, tail int) []string {
	if tail <= 0 {
		tail = 200
	}
	if tail > 5000 {
		tail = 5000
	}
	return []string{"service", "logs", "--tail", strconv.Itoa(tail), "--timestamps", "--no-trunc", service}
}

func StackDeployArgs(name, composeFile string, prune, registryAuth bool) []string {
	args := []string{"stack", "deploy", "--compose-file", composeFile}
	if prune {
		args = append(args, "--prune")
	}
	if registryAuth {
		args = append(args, "--with-registry-auth")
	}
	return append(args, name)
}

func StackRemoveArgs(name string) []string { return []string{"stack", "rm", name} }

// ---------------------------------------------------------------- status

// Status is the structured swarm state of this node (never an error for "not installed").
type Status struct {
	Installed  bool     `json:"installed"`
	Available  bool     `json:"available"`
	State      string   `json:"state"`
	IsManager  bool     `json:"is_manager"`
	NodeID     string   `json:"node_id,omitempty"`
	NodeAddr   string   `json:"node_addr,omitempty"`
	Nodes      int      `json:"nodes"`
	Managers   int      `json:"managers"`
	Error      string   `json:"error,omitempty"`
	ReasonCode string   `json:"reason_code,omitempty"`
	Hints      []string `json:"hints,omitempty"`
}

// Active reports whether swarm mode is on for this node.
func (s Status) Active() bool { return s.State == StateActive }

// InitHints are copy-only commands; the panel never runs `swarm init/join` itself.
var InitHints = []string{
	"docker swarm init --advertise-addr <NODE_IP>",
	"docker swarm join --token <WORKER_TOKEN> <MANAGER_IP>:2377",
}

// ParseSwarmInfo parses the output of `docker info --format '{{json .Swarm}}'`.
func ParseSwarmInfo(b []byte) (Status, error) {
	b = []byte(strings.TrimSpace(string(b)))
	st := Status{Installed: true, Available: true, State: StateInactive}
	if len(b) == 0 || string(b) == "null" {
		return st, nil
	}
	var raw struct {
		NodeID           string `json:"NodeID"`
		NodeAddr         string `json:"NodeAddr"`
		LocalNodeState   string `json:"LocalNodeState"`
		ControlAvailable bool   `json:"ControlAvailable"`
		Error            string `json:"Error"`
		Nodes            int    `json:"Nodes"`
		Managers         int    `json:"Managers"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return Status{}, fmt.Errorf("parse swarm info: %w", err)
	}
	if s := strings.ToLower(strings.TrimSpace(raw.LocalNodeState)); s != "" {
		st.State = s
	}
	st.NodeID, st.NodeAddr = raw.NodeID, raw.NodeAddr
	st.IsManager = raw.ControlAvailable
	st.Nodes, st.Managers = raw.Nodes, raw.Managers
	st.Error = raw.Error
	return st, nil
}

// Detect queries the docker daemon for its swarm state.
func (m *Manager) Detect(ctx context.Context) Status {
	res, err := m.run(ctx, orchexec.Spec{Name: m.bin, Args: []string{"info", "--format", "{{json .Swarm}}"}, Timeout: 10 * time.Second})
	if err != nil {
		if orchexec.IsNotInstalled(err) {
			return Status{State: StateUnavailable, ReasonCode: "cli_missing"}
		}
		return Status{Installed: true, State: StateUnavailable, ReasonCode: "daemon_unreachable", Error: err.Error()}
	}
	st, perr := ParseSwarmInfo(res.Stdout)
	if perr != nil {
		return Status{Installed: true, State: StateUnavailable, ReasonCode: "bad_response", Error: perr.Error()}
	}
	if st.State == StateInactive {
		st.Hints = InitHints
	}
	return st
}

// requireManager returns a descriptive error unless swarm is active with manager role.
func (m *Manager) requireManager(ctx context.Context) error {
	st := m.Detect(ctx)
	switch {
	case !st.Active():
		return fmt.Errorf("%w (state=%s)", ErrNotActive, st.State)
	case !st.IsManager:
		return ErrNotManager
	}
	return nil
}

func (m *Manager) docker(ctx context.Context, timeout time.Duration, args ...string) (orchexec.Result, error) {
	return m.run(ctx, orchexec.Spec{Name: m.bin, Args: args, Timeout: timeout})
}

// ---------------------------------------------------------------- JSON line helpers

func parseLines[T any](b []byte) ([]T, error) {
	var out []T
	for _, ln := range orchexec.SplitJSONLines(b) {
		var v T
		if err := json.Unmarshal(ln, &v); err != nil {
			return nil, fmt.Errorf("parse json line: %w", err)
		}
		out = append(out, v)
	}
	return out, nil
}

// flexBool accepts true/false or "true"/"*" style strings found across docker CLI versions.
type flexBool bool

func (f *flexBool) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	*f = flexBool(s == "true" || s == "*" || s == "1")
	return nil
}

// ---------------------------------------------------------------- nodes

type NodeSummary struct {
	ID            string `json:"id"`
	Hostname      string `json:"hostname"`
	Status        string `json:"status"`
	Availability  string `json:"availability"`
	ManagerStatus string `json:"manager_status"`
	EngineVersion string `json:"engine_version"`
	Self          bool   `json:"self"`
}

// ParseNodes parses `docker node ls --format '{{json .}}'`.
func ParseNodes(b []byte) ([]NodeSummary, error) {
	type rawNode struct {
		ID            string   `json:"ID"`
		Hostname      string   `json:"Hostname"`
		Status        string   `json:"Status"`
		Availability  string   `json:"Availability"`
		ManagerStatus string   `json:"ManagerStatus"`
		EngineVersion string   `json:"EngineVersion"`
		Self          flexBool `json:"Self"`
	}
	raws, err := parseLines[rawNode](b)
	if err != nil {
		return nil, err
	}
	out := make([]NodeSummary, 0, len(raws))
	for _, r := range raws {
		out = append(out, NodeSummary{
			ID: strings.TrimSuffix(r.ID, " *"), Hostname: r.Hostname, Status: r.Status,
			Availability: r.Availability, ManagerStatus: r.ManagerStatus,
			EngineVersion: r.EngineVersion, Self: bool(r.Self) || strings.HasSuffix(r.ID, " *"),
		})
	}
	return out, nil
}

func (m *Manager) ListNodes(ctx context.Context) ([]NodeSummary, error) {
	if err := m.requireManager(ctx); err != nil {
		return nil, err
	}
	res, err := m.docker(ctx, 15*time.Second, "node", "ls", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	return ParseNodes(res.Stdout)
}

// ---------------------------------------------------------------- services

type PortInfo struct {
	Protocol      string `json:"protocol"`
	TargetPort    int    `json:"target_port"`
	PublishedPort int    `json:"published_port"`
	PublishMode   string `json:"publish_mode,omitempty"`
}

type ServiceSummary struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Mode          string     `json:"mode"`
	Replicas      string     `json:"replicas"`
	Running       int        `json:"running"`
	Desired       int        `json:"desired"`
	Image         string     `json:"image"`
	Ports         []PortInfo `json:"ports"`
	PortsText     string     `json:"ports_text"`
	UpdateState   string     `json:"update_state,omitempty"`
	UpdateMessage string     `json:"update_message,omitempty"`
	Stack         string     `json:"stack,omitempty"`
	UpdatedAt     string     `json:"updated_at,omitempty"`
}

var reReplicas = regexp.MustCompile(`^\s*(\d+)\s*/\s*(\d+)`)

// ParseReplicas parses "3/5 (max 1 per node)" → (3, 5). Global/job services without a count give (0,0,false).
func ParseReplicas(s string) (running, desired int, ok bool) {
	m := reReplicas.FindStringSubmatch(s)
	if len(m) != 3 {
		return 0, 0, false
	}
	running, _ = strconv.Atoi(m[1])
	desired, _ = strconv.Atoi(m[2])
	return running, desired, true
}

// ParseServiceList parses `docker service ls --format '{{json .}}'`.
func ParseServiceList(b []byte) ([]ServiceSummary, error) {
	type rawSvc struct {
		ID       string `json:"ID"`
		Name     string `json:"Name"`
		Mode     string `json:"Mode"`
		Replicas string `json:"Replicas"`
		Image    string `json:"Image"`
		Ports    string `json:"Ports"`
	}
	raws, err := parseLines[rawSvc](b)
	if err != nil {
		return nil, err
	}
	out := make([]ServiceSummary, 0, len(raws))
	for _, r := range raws {
		run, des, _ := ParseReplicas(r.Replicas)
		out = append(out, ServiceSummary{
			ID: r.ID, Name: r.Name, Mode: r.Mode, Replicas: r.Replicas,
			Running: run, Desired: des, Image: stripDigest(r.Image), PortsText: r.Ports, Ports: []PortInfo{},
		})
	}
	return out, nil
}

func stripDigest(image string) string {
	if i := strings.Index(image, "@sha256:"); i >= 0 {
		return image[:i]
	}
	return image
}

type serviceInspect struct {
	ID        string `json:"ID"`
	UpdatedAt string `json:"UpdatedAt"`
	Spec      struct {
		Name   string            `json:"Name"`
		Labels map[string]string `json:"Labels"`
		Mode   struct {
			Replicated *struct {
				Replicas *int `json:"Replicas"`
			} `json:"Replicated"`
			Global *struct{} `json:"Global"`
		} `json:"Mode"`
		TaskTemplate struct {
			ContainerSpec struct {
				Image string `json:"Image"`
			} `json:"ContainerSpec"`
		} `json:"TaskTemplate"`
	} `json:"Spec"`
	Endpoint struct {
		Ports []struct {
			Protocol      string `json:"Protocol"`
			TargetPort    int    `json:"TargetPort"`
			PublishedPort int    `json:"PublishedPort"`
			PublishMode   string `json:"PublishMode"`
		} `json:"Ports"`
	} `json:"Endpoint"`
	UpdateStatus *struct {
		State   string `json:"State"`
		Message string `json:"Message"`
	} `json:"UpdateStatus"`
}

// MergeInspect enriches list rows with `docker service inspect` data: published ports,
// update state, stack namespace and the digest-free image.
func MergeInspect(list []ServiceSummary, inspectOut []byte) []ServiceSummary {
	insp, err := parseLines[serviceInspect](inspectOut)
	if err != nil {
		return list
	}
	byName := make(map[string]serviceInspect, len(insp))
	for _, in := range insp {
		byName[in.Spec.Name] = in
	}
	for i := range list {
		in, ok := byName[list[i].Name]
		if !ok {
			continue
		}
		if img := stripDigest(in.Spec.TaskTemplate.ContainerSpec.Image); img != "" {
			list[i].Image = img
		}
		for _, p := range in.Endpoint.Ports {
			list[i].Ports = append(list[i].Ports, PortInfo{Protocol: p.Protocol, TargetPort: p.TargetPort, PublishedPort: p.PublishedPort, PublishMode: p.PublishMode})
		}
		if in.UpdateStatus != nil {
			list[i].UpdateState, list[i].UpdateMessage = in.UpdateStatus.State, in.UpdateStatus.Message
		}
		list[i].Stack = in.Spec.Labels["com.docker.stack.namespace"]
		list[i].UpdatedAt = in.UpdatedAt
		if list[i].Desired == 0 && in.Spec.Mode.Replicated != nil && in.Spec.Mode.Replicated.Replicas != nil {
			list[i].Desired = *in.Spec.Mode.Replicated.Replicas
		}
	}
	return list
}

func (m *Manager) ListServices(ctx context.Context) ([]ServiceSummary, error) {
	if err := m.requireManager(ctx); err != nil {
		return nil, err
	}
	res, err := m.docker(ctx, 15*time.Second, "service", "ls", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	list, err := ParseServiceList(res.Stdout)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return list, nil
	}
	args := []string{"service", "inspect", "--format", "{{json .}}"}
	for _, s := range list {
		args = append(args, s.ID)
	}
	if ires, ierr := m.docker(ctx, 15*time.Second, args...); ierr == nil || len(ires.Stdout) > 0 {
		list = MergeInspect(list, ires.Stdout)
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

// ---------------------------------------------------------------- tasks

type TaskSummary struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Service      string `json:"service"`
	Image        string `json:"image"`
	Node         string `json:"node"`
	DesiredState string `json:"desired_state"`
	CurrentState string `json:"current_state"`
	Error        string `json:"error,omitempty"`
	Ports        string `json:"ports,omitempty"`
}

// ParseTasks parses `docker service ps --no-trunc --format '{{json .}}'`.
func ParseTasks(b []byte) ([]TaskSummary, error) {
	type rawTask struct {
		ID           string `json:"ID"`
		Name         string `json:"Name"`
		Image        string `json:"Image"`
		Node         string `json:"Node"`
		DesiredState string `json:"DesiredState"`
		CurrentState string `json:"CurrentState"`
		Error        string `json:"Error"`
		Ports        string `json:"Ports"`
	}
	raws, err := parseLines[rawTask](b)
	if err != nil {
		return nil, err
	}
	out := make([]TaskSummary, 0, len(raws))
	for _, r := range raws {
		svc := r.Name
		if i := strings.LastIndex(svc, "."); i > 0 {
			svc = svc[:i]
		}
		out = append(out, TaskSummary{
			ID: r.ID, Name: r.Name, Service: svc, Image: stripDigest(r.Image), Node: r.Node,
			DesiredState: r.DesiredState, CurrentState: r.CurrentState, Error: r.Error, Ports: r.Ports,
		})
	}
	return out, nil
}

// ListTasks lists tasks of one service, or of every service when service is empty.
func (m *Manager) ListTasks(ctx context.Context, service string) ([]TaskSummary, error) {
	if err := m.requireManager(ctx); err != nil {
		return nil, err
	}
	targets := []string{}
	if service != "" {
		svc, err := ValidateServiceRef(service)
		if err != nil {
			return nil, err
		}
		targets = append(targets, svc)
	} else {
		res, err := m.docker(ctx, 15*time.Second, "service", "ls", "--format", "{{.Name}}")
		if err != nil {
			return nil, err
		}
		for _, ln := range strings.Split(string(res.Stdout), "\n") {
			if n := strings.TrimSpace(ln); n != "" && reServiceRef.MatchString(n) {
				targets = append(targets, n)
			}
			if len(targets) >= 100 {
				break
			}
		}
	}
	if len(targets) == 0 {
		return []TaskSummary{}, nil
	}
	args := append([]string{"service", "ps", "--no-trunc", "--format", "{{json .}}"}, targets...)
	res, err := m.docker(ctx, 20*time.Second, args...)
	if err != nil && len(res.Stdout) == 0 {
		return nil, err
	}
	tasks, perr := ParseTasks(res.Stdout)
	if perr != nil {
		return nil, perr
	}
	if len(tasks) > 500 {
		tasks = tasks[:500]
	}
	return tasks, nil
}

// ---------------------------------------------------------------- mutations

func (m *Manager) Scale(ctx context.Context, service string, replicas int) (string, error) {
	svc, err := ValidateServiceRef(service)
	if err != nil {
		return "", err
	}
	if err := ValidateReplicas(replicas); err != nil {
		return "", err
	}
	if err := m.requireManager(ctx); err != nil {
		return "", err
	}
	res, err := m.docker(ctx, 30*time.Second, ScaleArgs(svc, replicas)...)
	return strings.TrimSpace(string(res.Stdout)), err
}

func (m *Manager) Restart(ctx context.Context, service string) (string, error) {
	svc, err := ValidateServiceRef(service)
	if err != nil {
		return "", err
	}
	if err := m.requireManager(ctx); err != nil {
		return "", err
	}
	res, err := m.docker(ctx, 30*time.Second, RestartArgs(svc)...)
	return strings.TrimSpace(string(res.Stdout)), err
}

func (m *Manager) Remove(ctx context.Context, service string) error {
	svc, err := ValidateServiceRef(service)
	if err != nil {
		return err
	}
	if err := m.requireManager(ctx); err != nil {
		return err
	}
	_, err = m.docker(ctx, 30*time.Second, RemoveArgs(svc)...)
	return err
}

func (m *Manager) Logs(ctx context.Context, service string, tail int) (string, error) {
	svc, err := ValidateServiceRef(service)
	if err != nil {
		return "", err
	}
	if err := m.requireManager(ctx); err != nil {
		return "", err
	}
	res, err := m.run(ctx, orchexec.Spec{Name: m.bin, Args: LogsArgs(svc, tail), Timeout: 25 * time.Second, MaxOutput: 2 << 20, Combine: true})
	return string(res.Stdout), err
}

// ---------------------------------------------------------------- stacks

type StackSummary struct {
	Name         string `json:"name"`
	Services     int    `json:"services"`
	Orchestrator string `json:"orchestrator"`
}

// ParseStacks parses `docker stack ls --format '{{json .}}'`.
func ParseStacks(b []byte) ([]StackSummary, error) {
	type rawStack struct {
		Name         string `json:"Name"`
		Services     string `json:"Services"`
		Orchestrator string `json:"Orchestrator"`
	}
	raws, err := parseLines[rawStack](b)
	if err != nil {
		return nil, err
	}
	out := make([]StackSummary, 0, len(raws))
	for _, r := range raws {
		n, _ := strconv.Atoi(strings.TrimSpace(r.Services))
		out = append(out, StackSummary{Name: r.Name, Services: n, Orchestrator: r.Orchestrator})
	}
	return out, nil
}

func (m *Manager) ListStacks(ctx context.Context) ([]StackSummary, error) {
	if err := m.requireManager(ctx); err != nil {
		return nil, err
	}
	res, err := m.docker(ctx, 15*time.Second, "stack", "ls", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	return ParseStacks(res.Stdout)
}

// StackDeploySpec is the input of DeployStack.
type StackDeploySpec struct {
	Name         string
	ComposeYAML  string
	Env          []string // KEY=VALUE used for ${VAR} substitution in the compose file
	Prune        bool
	RegistryAuth bool
}

// ValidateStackSpec checks name, size and env entries.
func ValidateStackSpec(sp StackDeploySpec) (StackDeploySpec, error) {
	name, err := ValidateStackName(sp.Name)
	if err != nil {
		return sp, err
	}
	sp.Name = name
	if strings.TrimSpace(sp.ComposeYAML) == "" {
		return sp, errors.New("compose_yaml is required")
	}
	if len(sp.ComposeYAML) > MaxComposeBytes {
		return sp, fmt.Errorf("compose file too large (max %d bytes)", MaxComposeBytes)
	}
	if strings.ContainsRune(sp.ComposeYAML, 0) {
		return sp, errors.New("compose file contains NUL bytes")
	}
	if len(sp.Env) > 128 {
		return sp, errors.New("too many env entries (max 128)")
	}
	clean := make([]string, 0, len(sp.Env))
	for _, kv := range sp.Env {
		kv = strings.TrimSpace(kv)
		if kv == "" || strings.HasPrefix(kv, "#") {
			continue
		}
		k, _, ok := strings.Cut(kv, "=")
		if !ok || !reEnvKey.MatchString(k) {
			return sp, fmt.Errorf("invalid env entry %q (want KEY=VALUE)", k)
		}
		if strings.ContainsAny(kv, "\x00\r\n") {
			return sp, fmt.Errorf("env entry %q contains control characters", k)
		}
		clean = append(clean, kv)
	}
	sp.Env = clean
	return sp, nil
}

// DeployStack writes the compose file to a private temp dir and runs `docker stack deploy`.
func (m *Manager) DeployStack(ctx context.Context, sp StackDeploySpec) (string, error) {
	sp, err := ValidateStackSpec(sp)
	if err != nil {
		return "", err
	}
	if err := m.requireManager(ctx); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "panel-stack-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "compose.yml")
	if err := os.WriteFile(file, []byte(sp.ComposeYAML), 0o600); err != nil {
		return "", err
	}
	res, err := m.run(ctx, orchexec.Spec{
		Name: m.bin, Args: StackDeployArgs(sp.Name, file, sp.Prune, sp.RegistryAuth),
		Env: sp.Env, Timeout: 120 * time.Second, Combine: true,
	})
	return strings.TrimSpace(string(res.Stdout)), err
}

func (m *Manager) RemoveStack(ctx context.Context, name string) (string, error) {
	n, err := ValidateStackName(name)
	if err != nil {
		return "", err
	}
	if err := m.requireManager(ctx); err != nil {
		return "", err
	}
	res, err := m.run(ctx, orchexec.Spec{Name: m.bin, Args: StackRemoveArgs(n), Timeout: 60 * time.Second, Combine: true})
	return strings.TrimSpace(string(res.Stdout)), err
}
