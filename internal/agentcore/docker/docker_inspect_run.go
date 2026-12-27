package docker

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"panel/internal/vault"
)

type rawInspectJSON struct {
	ID    string `json:"Id"`
	Name  string `json:"Name"`
	State struct {
		Running bool `json:"Running"`
	} `json:"State"`
	Config struct {
		Image      string            `json:"Image"`
		Env        []string          `json:"Env"`
		Cmd        []string          `json:"Cmd"`
		Entrypoint []string          `json:"Entrypoint"`
		WorkingDir string            `json:"WorkingDir"`
		User       string            `json:"User"`
		OpenStdin  bool              `json:"OpenStdin"`
		Tty        bool              `json:"Tty"`
		Labels     map[string]string `json:"Labels"`
		MacAddress string            `json:"MacAddress"`
	} `json:"Config"`
	HostConfig struct {
		AutoRemove      bool   `json:"AutoRemove"`
		PublishAllPorts bool   `json:"PublishAllPorts"`
		Privileged      bool   `json:"Privileged"`
		NetworkMode     string `json:"NetworkMode"`
		ExtraHosts      []string `json:"ExtraHosts"`
		NanoCpus        int64  `json:"NanoCpus"`
		CpuShares       int64  `json:"CpuShares"`
		Memory          int64  `json:"Memory"`
		ShmSize         int64  `json:"ShmSize"`
		RestartPolicy   struct {
			Name              string `json:"Name"`
			MaximumRetryCount int    `json:"MaximumRetryCount"`
		} `json:"RestartPolicy"`
		PortBindings map[string][]struct {
			HostIp   string `json:"HostIp"`
			HostPort string `json:"HostPort"`
		} `json:"PortBindings"`
	} `json:"HostConfig"`
	Mounts []struct {
		Type        string `json:"Type"`
		Name        string `json:"Name"`
		Source      string `json:"Source"`
		Destination string `json:"Destination"`
		RW          bool   `json:"RW"`
	} `json:"Mounts"`
	NetworkSettings struct {
		Networks map[string]struct {
			IPAMConfig *struct {
				IPv4Address string `json:"IPv4Address"`
				IPv6Address string `json:"IPv6Address"`
			} `json:"IPAMConfig"`
		} `json:"Networks"`
	} `json:"NetworkSettings"`
}

// ParseInspectJSON converts `docker inspect` (object or 1-element array) into InspectInfo.
func ParseInspectJSON(raw []byte) (InspectInfo, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return InspectInfo{}, ErrContainerNotFound
	}
	var r rawInspectJSON
	if trimmed[0] == '[' {
		var arr []rawInspectJSON
		if err := json.Unmarshal(trimmed, &arr); err != nil {
			return InspectInfo{}, fmt.Errorf("parse docker inspect array: %w", err)
		}
		if len(arr) == 0 {
			return InspectInfo{}, ErrContainerNotFound
		}
		r = arr[0]
	} else {
		if err := json.Unmarshal(trimmed, &r); err != nil {
			return InspectInfo{}, fmt.Errorf("parse docker inspect object: %w", err)
		}
	}

	name := strings.TrimPrefix(strings.TrimSpace(r.Name), "/")
	labels := make(map[string]string, len(r.Config.Labels))
	for k, v := range r.Config.Labels {
		labels[k] = v
	}

	// Parse PortBindings and collapse Linux dual-stack (0.0.0.0 + ::) into HostIP "".
	type portKey struct {
		cport int
		proto string
		hport int
	}
	grouped := make(map[portKey][]string)
	for key, bindings := range r.HostConfig.PortBindings {
		cpStr, proto, hasProto := strings.Cut(key, "/")
		cp, err := strconv.Atoi(cpStr)
		if err != nil || cp <= 0 {
			continue
		}
		if !hasProto || proto == "" {
			proto = "tcp"
		}
		for _, b := range bindings {
			hp, herr := strconv.Atoi(strings.TrimSpace(b.HostPort))
			if herr != nil || hp <= 0 {
				continue
			}
			k := portKey{cport: cp, proto: proto, hport: hp}
			grouped[k] = append(grouped[k], strings.TrimSpace(b.HostIp))
		}
	}
	var ports []PortSpec
	for k, hips := range grouped {
		hasV4Any := false
		hasV6Any := false
		for _, hip := range hips {
			if hip == "" || hip == "0.0.0.0" {
				hasV4Any = true
			} else if hip == "::" {
				hasV6Any = true
			}
		}
		if hasV4Any && hasV6Any && len(hips) == 2 {
			ports = append(ports, PortSpec{HostIP: "", HostPort: k.hport, ContainerPort: k.cport, Protocol: k.proto})
			continue
		}
		for _, hip := range hips {
			ports = append(ports, PortSpec{HostIP: hip, HostPort: k.hport, ContainerPort: k.cport, Protocol: k.proto})
		}
	}
	sort.Slice(ports, func(i, j int) bool {
		if ports[i].ContainerPort != ports[j].ContainerPort {
			return ports[i].ContainerPort < ports[j].ContainerPort
		}
		if ports[i].Protocol != ports[j].Protocol {
			return ports[i].Protocol < ports[j].Protocol
		}
		if ports[i].HostPort != ports[j].HostPort {
			return ports[i].HostPort < ports[j].HostPort
		}
		return ports[i].HostIP < ports[j].HostIP
	})

	// Parse networks: put NetworkMode first, then remaining networks sorted alphabetically.
	mode := strings.TrimSpace(r.HostConfig.NetworkMode)
	if mode == "default" {
		mode = "bridge"
	}
	buildNetSpec := func(nwName string, first bool) NetworkSpec {
		ns := NetworkSpec{Network: nwName}
		if first {
			ns.MacAddress = strings.TrimSpace(r.Config.MacAddress)
		}
		if ep, ok := r.NetworkSettings.Networks[nwName]; ok && ep.IPAMConfig != nil {
			ns.IPv4 = strings.TrimSpace(ep.IPAMConfig.IPv4Address)
			ns.IPv6 = strings.TrimSpace(ep.IPAMConfig.IPv6Address)
		}
		return ns
	}
	var networks []NetworkSpec
	seenNet := make(map[string]bool)
	if mode != "" {
		networks = append(networks, buildNetSpec(mode, true))
		seenNet[mode] = true
	}
	var extraNames []string
	for nwName := range r.NetworkSettings.Networks {
		if !seenNet[nwName] {
			extraNames = append(extraNames, nwName)
		}
	}
	sort.Strings(extraNames)
	for _, nwName := range extraNames {
		networks = append(networks, buildNetSpec(nwName, len(networks) == 0))
	}
	if len(networks) == 0 {
		networks = []NetworkSpec{{Network: "bridge"}}
	}

	// Parse mounts (volumes and bind mounts).
	var mounts []MountSpec
	for _, mt := range r.Mounts {
		if mt.Destination == "" || mt.Type == "tmpfs" {
			continue
		}
		src := mt.Source
		tp := mt.Type
		if tp == "volume" {
			if mt.Name != "" {
				src = mt.Name
			}
		} else if tp == "" {
			tp = "bind"
		}
		if src == "" {
			continue
		}
		mounts = append(mounts, MountSpec{
			Type:     tp,
			Source:   src,
			Target:   mt.Destination,
			ReadOnly: !mt.RW,
		})
	}
	sort.Slice(mounts, func(i, j int) bool {
		return mounts[i].Target < mounts[j].Target
	})

	// Parse extra hosts using Cut so IPv6 addresses remain intact.
	var extraHosts []ExtraHostSpec
	for _, eh := range r.HostConfig.ExtraHosts {
		if host, ip, ok := strings.Cut(eh, ":"); ok && host != "" && ip != "" {
			extraHosts = append(extraHosts, ExtraHostSpec{Hostname: host, IP: ip})
		}
	}

	rpName := strings.TrimSpace(r.HostConfig.RestartPolicy.Name)
	if rpName == "" {
		rpName = "no"
	}

	spec := ContainerCreateSpec{
		Name:            name,
		Image:           strings.TrimSpace(r.Config.Image),
		AutoRemove:      r.HostConfig.AutoRemove,
		PublishAllPorts: r.HostConfig.PublishAllPorts,
		Ports:           ports,
		Networks:        networks,
		Mounts:          mounts,
		ExtraHosts:      extraHosts,
		Entrypoint:      append([]string(nil), r.Config.Entrypoint...),
		Command:         append([]string(nil), r.Config.Cmd...),
		WorkingDir:      r.Config.WorkingDir,
		User:            r.Config.User,
		OpenStdin:       r.Config.OpenStdin,
		TTY:             r.Config.Tty,
		Privileged:      r.HostConfig.Privileged,
		Resources: ResourcesSpec{
			NanoCPUs:     r.HostConfig.NanoCpus,
			CPUShares:    r.HostConfig.CpuShares,
			MemoryBytes:  r.HostConfig.Memory,
			ShmSizeBytes: r.HostConfig.ShmSize,
		},
		Env:           append([]string(nil), r.Config.Env...),
		Labels:        labels,
		RestartPolicy: RestartPolicySpec{Name: rpName, MaximumRetryCount: r.HostConfig.RestartPolicy.MaximumRetryCount},
	}

	return InspectInfo{
		ID:         r.ID,
		Name:       name,
		Running:    r.State.Running,
		AutoRemove: r.HostConfig.AutoRemove,
		Spec:       spec,
	}, nil
}

func (m *Manager) InspectContainer(id string) (InspectInfo, error) {
	cleanID, err := ValidateContainerRef(id)
	if err != nil {
		return InspectInfo{}, err
	}
	if runtime.GOOS == "windows" {
		out, err := exec.Command("docker", "inspect", cleanID).CombinedOutput()
		if err != nil {
			s := string(out)
			if strings.Contains(s, "No such object") || strings.Contains(s, "No such container") {
				return InspectInfo{}, ErrContainerNotFound
			}
			return InspectInfo{}, fmt.Errorf("docker inspect failed: %s (%w)", strings.TrimSpace(s), err)
		}
		return ParseInspectJSON(out)
	}
	b, code, err := m.apiReq("GET", "/containers/"+url.PathEscape(cleanID)+"/json", nil)
	if code == http.StatusNotFound {
		return InspectInfo{}, ErrContainerNotFound
	}
	if err != nil || code >= 400 {
		return InspectInfo{}, fmt.Errorf("docker inspect failed (%d): %s %v", code, strings.TrimSpace(string(b)), err)
	}
	return ParseInspectJSON(b)
}

func buildRunArgs(spec ContainerCreateSpec) ([]string, []NetworkSpec, error) {
	return buildContainerArgs(spec, "run")
}

func buildContainerArgs(spec ContainerCreateSpec, subcmd string) ([]string, []NetworkSpec, error) {
	spec.Name = strings.TrimSpace(spec.Name)
	spec.Image = strings.TrimSpace(spec.Image)
	if spec.Image == "" {
		return nil, nil, errors.New("image is required")
	}
	if strings.HasPrefix(spec.Image, "-") {
		return nil, nil, errors.New("invalid image name")
	}
	if spec.Name != "" {
		if _, err := ValidateContainerRef(spec.Name); err != nil {
			return nil, nil, err
		}
	}

	args := []string{"run", "-d"}
	if subcmd == "create" {
		args = []string{"create"}
	}
	if spec.Name != "" {
		args = append(args, "--name", spec.Name)
	}
	if spec.AutoRemove {
		args = append(args, "--rm")
	}
	if spec.PublishAllPorts {
		args = append(args, "-P")
	} else {
		for _, p := range spec.Ports {
			if p.HostPort <= 0 || p.ContainerPort <= 0 {
				continue
			}
			proto := strings.TrimSpace(p.Protocol)
			if proto == "" {
				proto = "tcp"
			}
			hip := strings.TrimSpace(p.HostIP)
			var mapping string
			if hip == "" {
				mapping = fmt.Sprintf("%d:%d/%s", p.HostPort, p.ContainerPort, proto)
			} else {
				if strings.Contains(hip, ":") && !strings.HasPrefix(hip, "[") {
					hip = "[" + hip + "]"
				}
				mapping = fmt.Sprintf("%s:%d:%d/%s", hip, p.HostPort, p.ContainerPort, proto)
			}
			args = append(args, "-p", mapping)
		}
	}

	var extraNetworks []NetworkSpec
	primaryNetAdded := false
	for _, nw := range spec.Networks {
		nwName := strings.TrimSpace(nw.Network)
		if nwName == "" {
			continue
		}
		if !primaryNetAdded {
			primaryNetAdded = true
			args = append(args, "--network", nwName)
			if nw.IPv4 != "" {
				args = append(args, "--ip", nw.IPv4)
			}
			if nw.IPv6 != "" {
				args = append(args, "--ip6", nw.IPv6)
			}
			if nw.MacAddress != "" {
				args = append(args, "--mac-address", nw.MacAddress)
			}
		} else if nwName != "host" && nwName != "none" {
			extraNetworks = append(extraNetworks, nw)
		}
	}

	for _, mt := range spec.Mounts {
		if mt.Source == "" || mt.Target == "" {
			continue
		}
		ro := ""
		if mt.ReadOnly {
			ro = ":ro"
		}
		args = append(args, "-v", fmt.Sprintf("%s:%s%s", mt.Source, mt.Target, ro))
	}
	for _, eh := range spec.ExtraHosts {
		if eh.Hostname != "" && eh.IP != "" {
			args = append(args, "--add-host", fmt.Sprintf("%s:%s", eh.Hostname, eh.IP))
		}
	}
	if spec.WorkingDir != "" {
		args = append(args, "-w", spec.WorkingDir)
	}
	if spec.User != "" {
		args = append(args, "-u", spec.User)
	}
	if len(spec.Entrypoint) > 0 {
		args = append(args, "--entrypoint", spec.Entrypoint[0])
	}
	if spec.OpenStdin {
		args = append(args, "-i")
	}
	if spec.TTY {
		args = append(args, "-t")
	}
	if spec.Privileged {
		args = append(args, "--privileged")
	}
	if spec.Resources.NanoCPUs > 0 {
		args = append(args, "--cpus", fmt.Sprintf("%.2f", float64(spec.Resources.NanoCPUs)/1e9))
	}
	if spec.Resources.CPUShares > 0 {
		args = append(args, "--cpu-shares", strconv.FormatInt(spec.Resources.CPUShares, 10))
	}
	if spec.Resources.MemoryBytes > 0 {
		if mb := spec.Resources.MemoryBytes / (1024 * 1024); mb > 0 {
			args = append(args, "-m", fmt.Sprintf("%dm", mb))
		}
	}
	if spec.Resources.ShmSizeBytes > 0 {
		if mb := spec.Resources.ShmSizeBytes / (1024 * 1024); mb > 0 {
			args = append(args, "--shm-size", fmt.Sprintf("%dm", mb))
		}
	}
	for _, capName := range spec.CapAdd {
		if c := strings.TrimSpace(capName); c != "" && !strings.HasPrefix(c, "-") {
			args = append(args, "--cap-add", c)
		}
	}
	for _, dev := range spec.Devices {
		if d := strings.TrimSpace(dev); d != "" && !strings.HasPrefix(d, "-") {
			args = append(args, "--device", d)
		}
	}
	if g := strings.TrimSpace(spec.GPUs); g != "" && !strings.HasPrefix(g, "-") {
		args = append(args, "--gpus", g)
	}
	for _, e := range spec.Env {
		if strings.TrimSpace(e) != "" {
			args = append(args, "-e", e)
		}
	}
	labelKeys := make([]string, 0, len(spec.Labels))
	for k := range spec.Labels {
		if k != "" {
			labelKeys = append(labelKeys, k)
		}
	}
	sort.Strings(labelKeys)
	for _, k := range labelKeys {
		args = append(args, "-l", fmt.Sprintf("%s=%s", k, spec.Labels[k]))
	}
	if spec.RestartPolicy.Name != "" && !spec.AutoRemove {
		rp := spec.RestartPolicy.Name
		if rp == "on-failure" && spec.RestartPolicy.MaximumRetryCount > 0 {
			rp = fmt.Sprintf("on-failure:%d", spec.RestartPolicy.MaximumRetryCount)
		}
		args = append(args, "--restart", rp)
	}
	args = append(args, spec.Image)
	if len(spec.Entrypoint) > 1 {
		args = append(args, spec.Entrypoint[1:]...)
	}
	args = append(args, spec.Command...)
	return args, extraNetworks, nil
}

func (m *Manager) CreateContainer(spec ContainerCreateSpec) (string, error) {
	return m.createContainerWithState(spec, true)
}

func (m *Manager) createContainerWithState(spec ContainerCreateSpec, start bool) (string, error) {
	subcmd := "run"
	if !start {
		subcmd = "create"
	}
	args, extraNetworks, err := buildContainerArgs(spec, subcmd)
	if err != nil {
		return "", err
	}
	if spec.ForcePull {
		m.LoginMatchingRegistry(spec.Image)
		if out, err := exec.Command("docker", "pull", strings.TrimSpace(spec.Image)).CombinedOutput(); err != nil {
			return "", fmt.Errorf("docker pull: %s (%w)", string(out), err)
		}
	}

	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("docker run failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	newID := strings.TrimSpace(string(out))

	for _, nw := range extraNetworks {
		cArgs := []string{"network", "connect"}
		if nw.IPv4 != "" {
			cArgs = append(cArgs, "--ip", nw.IPv4)
		}
		if nw.IPv6 != "" {
			cArgs = append(cArgs, "--ip6", nw.IPv6)
		}
		cArgs = append(cArgs, nw.Network, newID)
		if cerrOut, cerr := exec.Command("docker", cArgs...).CombinedOutput(); cerr != nil {
			_ = m.RemoveContainer(newID, true, false)
			return "", fmt.Errorf("docker network connect %s failed: %s (%w)", nw.Network, strings.TrimSpace(string(cerrOut)), cerr)
		}
	}
	return newID, nil
}

// RecreateContainer replaces an existing container with updated config, rolling back on failure when possible.
func (m *Manager) RecreateContainer(id string, spec ContainerCreateSpec) (string, error) {
	old, err := m.InspectContainer(id)
	if err != nil {
		return "", err
	}
	spec.Name = strings.TrimSpace(spec.Name)
	if spec.Name == "" {
		spec.Name = old.Name
	}
	spec.Image = strings.TrimSpace(spec.Image)

	if _, _, err := buildContainerArgs(spec, "run"); err != nil {
		return "", err
	}
	purgeBinds, purgeVols, err := validatePurgeMounts(spec)
	if err != nil {
		return "", err
	}
	if spec.ForcePull {
		m.LoginMatchingRegistry(spec.Image)
		if out, err := exec.Command("docker", "pull", spec.Image).CombinedOutput(); err != nil {
			return "", fmt.Errorf("docker pull: %s (%w)", strings.TrimSpace(string(out)), err)
		}
		spec.ForcePull = false
	}

	if len(purgeBinds) > 0 || len(purgeVols) > 0 {
		if err := m.RemoveContainer(old.ID, true, false); err != nil {
			return "", fmt.Errorf("remove original container before purge failed: %w", err)
		}
		for _, d := range purgeBinds {
			if err := purgeDockerDirContents(d); err != nil {
				return "", fmt.Errorf("purge bind dir %s: %w", d, err)
			}
			if err := os.MkdirAll(d, 0o755); err != nil {
				return "", fmt.Errorf("recreate bind dir %s: %w", d, err)
			}
		}
		for _, v := range purgeVols {
			if out, err := exec.Command("docker", "volume", "rm", "-f", v).CombinedOutput(); err != nil {
				return "", fmt.Errorf("remove volume %s: %s (%w)", v, strings.TrimSpace(string(out)), err)
			}
		}
		newID, err := m.createContainerWithState(spec, old.Running)
		if err != nil {
			return "", fmt.Errorf("recreate failed after purging data: %w", err)
		}
		return newID, nil
	}

	if old.AutoRemove {
		if err := m.RemoveContainer(old.ID, true, false); err != nil {
			return "", fmt.Errorf("remove --rm container failed: %w", err)
		}
		newID, err := m.createContainerWithState(spec, old.Running)
		if err != nil {
			return "", fmt.Errorf("recreate failed (original --rm container could not be rolled back): %w", err)
		}
		return newID, nil
	}

	backupName := old.Name + "-panel-bak-" + vault.RandomHex(4)
	if out, err := exec.Command("docker", "rename", old.ID, backupName).CombinedOutput(); err != nil {
		return "", fmt.Errorf("docker rename backup failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	rollback := func() string {
		var rbErrs []string
		if out, rerr := exec.Command("docker", "rename", old.ID, old.Name).CombinedOutput(); rerr != nil {
			rbErrs = append(rbErrs, fmt.Sprintf("rename back: %s (%v)", strings.TrimSpace(string(out)), rerr))
		}
		if old.Running {
			if serr := m.ContainerAction(old.ID, "start"); serr != nil {
				rbErrs = append(rbErrs, fmt.Sprintf("restart original: %v", serr))
			}
		}
		return strings.Join(rbErrs, "; ")
	}

	if old.Running {
		if err := m.ContainerAction(old.ID, "stop"); err != nil {
			rb := rollback()
			if rb != "" {
				return "", fmt.Errorf("stop original failed (%w); rollback errors: %s", err, rb)
			}
			return "", fmt.Errorf("stop original failed: %w", err)
		}
	}

	newID, err := m.createContainerWithState(spec, old.Running)
	if err != nil {
		rb := rollback()
		if rb != "" {
			return "", fmt.Errorf("%w (rollback errors: %s)", err, rb)
		}
		return "", err
	}

	_ = m.RemoveContainer(old.ID, true, false)
	return newID, nil
}

// ContainerUpgradeResult summarizes a safe container upgrade and optional auto-rollback.
type ContainerUpgradeResult struct {
	NewID         string `json:"id"`
	Image         string `json:"image"`
	RollbackImage string `json:"rollback_image,omitempty"`
	RolledBack    bool   `json:"rolled_back,omitempty"`
	Reason        string `json:"reason,omitempty"`
	PrevDigest    string `json:"prev_digest,omitempty"`
	NewDigest     string `json:"new_digest,omitempty"`
	Strategy      string `json:"strategy,omitempty"`
	HealthStatus  string `json:"health_status,omitempty"`
}

func (m *Manager) inspectContainerImageID(ref string) string {
	out, err := exec.Command("docker", "inspect", "--format", "{{.Image}}", ref).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (m *Manager) inspectContainerStateHealth(ref string) (status string, running bool, health string) {
	out, err := exec.Command("docker", "inspect", "--format", "{{.State.Status}}|{{.State.Running}}|{{if .State.Health}}{{.State.Health.Status}}{{end}}", ref).Output()
	if err != nil {
		return "", false, ""
	}
	parts := strings.SplitN(strings.TrimSpace(string(out)), "|", 3)
	if len(parts) < 2 {
		return "", false, ""
	}
	status = strings.ToLower(parts[0])
	running = parts[1] == "true"
	if len(parts) == 3 {
		health = strings.ToLower(parts[2])
	}
	return status, running, health
}

// UpgradeContainerWithRollback snapshots the current image ID, pulls & recreates the container,
// monitors its startup state for up to 5s, and automatically rolls back if it crashes or fails health check.
func (m *Manager) UpgradeContainerWithRollback(id string) (ContainerUpgradeResult, error) {
	info, err := m.InspectContainer(id)
	if err != nil {
		return ContainerUpgradeResult{}, err
	}
	res := ContainerUpgradeResult{
		Image:         info.Spec.Image,
		RollbackImage: m.inspectContainerImageID(info.ID),
	}
	origSpec := info.Spec
	origImage := origSpec.Image
	upgradeSpec := info.Spec
	upgradeSpec.ForcePull = true

	// Save a rollback tag pointing to the old image ID so Docker won't lose it if untagged.
	rollbackTag := ""
	if res.RollbackImage != "" {
		safeName := regexp.MustCompile(`[^a-zA-Z0-9_.-]+`).ReplaceAllString(info.Name, "-")
		rollbackTag = "panel-rollback/" + strings.ToLower(strings.Trim(safeName, "-")) + ":" + vault.RandomHex(4)
		if exec.Command("docker", "tag", res.RollbackImage, rollbackTag).Run() == nil {
			res.RollbackImage = rollbackTag
		}
	}

	newID, err := m.RecreateContainer(id, upgradeSpec)
	if err != nil {
		return res, err
	}
	res.NewID = newID

	if !info.Running {
		return res, nil
	}

	// Verify startup health briefly (up to 5 seconds).
	failReason := ""
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(1 * time.Second)
		st, running, health := m.inspectContainerStateHealth(newID)
		if st == "exited" || st == "dead" || st == "restarting" || !running {
			failReason = fmt.Sprintf("container state became %q after upgrade", st)
			break
		}
		if health == "unhealthy" {
			failReason = "container reported unhealthy after upgrade"
			break
		}
		if health == "healthy" {
			failReason = ""
			break
		}
	}

	if failReason != "" && res.RollbackImage != "" {
		rbSpec := origSpec
		rbSpec.Image = res.RollbackImage
		rbSpec.ForcePull = false
		if rbID, rerr := m.RecreateContainer(newID, rbSpec); rerr == nil {
			res.NewID = rbID
			res.Image = origImage
			res.RolledBack = true
			res.Reason = failReason
			return res, nil
		} else {
			return res, fmt.Errorf("%s; auto-rollback also failed: %w", failReason, rerr)
		}
	}
	if failReason != "" {
		res.Reason = failReason
		return res, fmt.Errorf("%s (no rollback image available)", failReason)
	}
	return res, nil
}

// RollbackContainer recreates the given container using a previously saved rollback image ID/tag.
func (m *Manager) RollbackContainer(id, rollbackImage string) (string, error) {
	rbImg := strings.TrimSpace(rollbackImage)
	if rbImg == "" {
		return "", errors.New("rollback image is empty")
	}
	info, err := m.InspectContainer(id)
	if err != nil {
		return "", err
	}
	spec := info.Spec
	spec.Image = rbImg
	spec.ForcePull = false
	return m.RecreateContainer(id, spec)
}

// ParseDockerRun parses a raw `docker run ...` command string into ContainerCreateSpec.
func ParseDockerRun(raw string) ContainerCreateSpec {
	re := regexp.MustCompile(`"([^"]*)"|'([^']*)'|(\S+)`)
	matches := re.FindAllStringSubmatch(raw, -1)
	tokens := make([]string, 0, len(matches))
	for _, m := range matches {
		if m[1] != "" {
			tokens = append(tokens, m[1])
		} else if m[2] != "" {
			tokens = append(tokens, m[2])
		} else {
			tokens = append(tokens, m[3])
		}
	}

	spec := ContainerCreateSpec{
		Labels:        map[string]string{},
		RestartPolicy: RestartPolicySpec{Name: "no"},
	}
	// Expand --flag=val and combined short boolean flags (-it, -dP, etc.)
	expanded := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		if strings.HasPrefix(tok, "--") {
			if eq := strings.IndexByte(tok, '='); eq > 2 {
				expanded = append(expanded, tok[:eq], tok[eq+1:])
				continue
			}
		} else if len(tok) > 2 && strings.HasPrefix(tok, "-") && !strings.ContainsAny(tok[1:], "=") {
			allBool := true
			for _, ch := range tok[1:] {
				if !strings.ContainsRune("ditP", ch) {
					allBool = false
					break
				}
			}
			if allBool {
				for _, ch := range tok[1:] {
					expanded = append(expanded, "-"+string(ch))
				}
				continue
			}
		}
		expanded = append(expanded, tok)
	}
	tokens = expanded
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		if t == "docker" || t == "run" || t == "-d" || t == "--detach" {
			continue
		}
		next := func() string {
			if i+1 < len(tokens) {
				i++
				return tokens[i]
			}
			return ""
		}
		switch {
		case t == "--name":
			spec.Name = next()
		case t == "--pull":
			spec.ForcePull = next() == "always"
		case t == "--rm":
			spec.AutoRemove = true
		case t == "-P" || t == "--publish-all":
			spec.PublishAllPorts = true
		case t == "-p" || t == "--publish":
			val := next()
			addrProto := strings.SplitN(val, "/", 2)
			proto := "tcp"
			if len(addrProto) == 2 {
				proto = addrProto[1]
			}
			parts := strings.Split(addrProto[0], ":")
			var hip string
			var hp, cp int
			if len(parts) == 3 {
				hip = parts[0]
				hp, _ = strconv.Atoi(parts[1])
				cp, _ = strconv.Atoi(parts[2])
			} else if len(parts) == 2 {
				hip = "0.0.0.0"
				hp, _ = strconv.Atoi(parts[0])
				cp, _ = strconv.Atoi(parts[1])
			}
			if hp > 0 && cp > 0 {
				spec.Ports = append(spec.Ports, PortSpec{HostIP: hip, HostPort: hp, ContainerPort: cp, Protocol: proto})
			}
		case t == "-v" || t == "--volume":
			vp := strings.Split(next(), ":")
			if len(vp) >= 2 {
				tp := "volume"
				if strings.HasPrefix(vp[0], "/") {
					tp = "bind"
				}
				spec.Mounts = append(spec.Mounts, MountSpec{Type: tp, Source: vp[0], Target: vp[1], ReadOnly: len(vp) >= 3 && vp[2] == "ro"})
			}
		case t == "--add-host":
			hp := strings.SplitN(next(), ":", 2)
			if len(hp) == 2 {
				spec.ExtraHosts = append(spec.ExtraHosts, ExtraHostSpec{Hostname: hp[0], IP: hp[1]})
			}
		case t == "-e" || t == "--env":
			spec.Env = append(spec.Env, next())
		case t == "-l" || t == "--label":
			kv := strings.SplitN(next(), "=", 2)
			if len(kv) == 2 {
				spec.Labels[kv[0]] = kv[1]
			}
		case t == "--network" || t == "--net":
			spec.Networks = append(spec.Networks, NetworkSpec{Network: next()})
		case t == "-w" || t == "--workdir":
			spec.WorkingDir = next()
		case t == "-u" || t == "--user":
			spec.User = next()
		case t == "--entrypoint":
			spec.Entrypoint = []string{next()}
		case t == "--restart":
			rp := strings.SplitN(next(), ":", 2)
			spec.RestartPolicy.Name = rp[0]
			if len(rp) == 2 {
				spec.RestartPolicy.MaximumRetryCount, _ = strconv.Atoi(rp[1])
			}
		case t == "--privileged":
			spec.Privileged = true
		case t == "-i" || t == "--interactive":
			spec.OpenStdin = true
		case t == "-t" || t == "--tty":
			spec.TTY = true
		case t == "--cpus":
			if f, err := strconv.ParseFloat(next(), 64); err == nil {
				spec.Resources.NanoCPUs = int64(f * 1e9)
			}
		case t == "--cpu-shares":
			if v, err := strconv.ParseInt(next(), 10, 64); err == nil {
				spec.Resources.CPUShares = v
			}
		case t == "-m" || t == "--memory":
			spec.Resources.MemoryBytes = parseDockerMem(next())
		case t == "--shm-size":
			spec.Resources.ShmSizeBytes = parseDockerMem(next())
		case t == "--cap-add":
			if c := strings.TrimSpace(next()); c != "" {
				spec.CapAdd = append(spec.CapAdd, c)
			}
		case t == "--device":
			if d := strings.TrimSpace(next()); d != "" {
				spec.Devices = append(spec.Devices, d)
			}
		case t == "--gpus":
			spec.GPUs = strings.TrimSpace(next())
		case !strings.HasPrefix(t, "-") && spec.Image == "":
			spec.Image = t
		case spec.Image != "":
			spec.Command = append(spec.Command, t)
		}
	}
	return spec
}

