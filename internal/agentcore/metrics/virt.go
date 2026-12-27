package metrics

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/host"
)

// VirtInfo describes the detected host virtualization environment.
type VirtInfo struct {
	VirtType    string `json:"virt_type"`
	VirtRole    string `json:"virt_role"`
	VirtProduct string `json:"virt_product,omitempty"`
}

// VirtSignals collects raw OS indicators passed to ClassifyVirtualization.
type VirtSignals struct {
	GOOS              string
	HasDockerEnv      bool
	HasPodmanEnv      bool
	HasProcVZ         bool
	HasProcBC         bool
	SystemdDetectVirt string
	Cgroup            string
	PID1Environ       string
	SysVendor         string
	ProductName       string
	BoardVendor       string
	HypervisorType    string
	CPUInfo           string
	GopsVirtSystem    string
	GopsVirtRole      string
}

var (
	virtOnce   sync.Once
	cachedVirt VirtInfo
)

func cleanDMIValue(s string) string {
	v := strings.TrimSpace(s)
	if v == "" {
		return ""
	}
	low := strings.ToLower(v)
	placeholders := []string{
		"to be filled by o.e.m.",
		"default string",
		"not specified",
		"none",
		"unknown",
		"n/a",
		"system product name",
		"system manufacturer",
		"oem",
		"invalid",
		"0123456789",
	}
	for _, p := range placeholders {
		if low == p {
			return ""
		}
	}
	return v
}

func formatVirtProduct(vendor, product string) string {
	v := cleanDMIValue(vendor)
	p := cleanDMIValue(product)
	if v == "" {
		return p
	}
	if p == "" {
		return v
	}
	if strings.Contains(strings.ToLower(p), strings.ToLower(v)) {
		return p
	}
	return v + " " + p
}

func mapSystemdVirt(raw string) (string, string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "":
		return "", "", false
	case "none":
		return "dedicated", "baremetal", true
	case "docker":
		return "docker", "container", true
	case "podman":
		return "podman", "container", true
	case "lxc", "lxc-libvirt", "systemd-nspawn":
		return "lxc", "container", true
	case "openvz":
		return "openvz", "container", true
	case "wsl":
		return "wsl", "container", true
	case "kvm", "qemu", "amazon", "google", "oracle", "bochs":
		return "kvm", "vm", true
	case "vmware":
		return "vmware", "vm", true
	case "xen":
		return "xen", "vm", true
	case "microsoft", "hyperv":
		return "hyperv", "vm", true
	case "virtualbox":
		return "virtualbox", "vm", true
	case "bhyve":
		return "bhyve", "vm", true
	case "parallels":
		return "parallels", "vm", true
	case "vm-other":
		return "vm", "vm", true
	default:
		return "", "", false
	}
}

// ClassifyVirtualization determines bare-metal vs VM vs container from raw signals.
func ClassifyVirtualization(sig VirtSignals) VirtInfo {
	prod := formatVirtProduct(sig.SysVendor, sig.ProductName)
	if prod == "" {
		prod = cleanDMIValue(sig.BoardVendor)
	}
	makeInfo := func(vt, vr string) VirtInfo {
		return VirtInfo{VirtType: vt, VirtRole: vr, VirtProduct: prod}
	}

	// 1. Strong container markers.
	if sig.HasDockerEnv {
		return makeInfo("docker", "container")
	}
	if sig.HasPodmanEnv {
		return makeInfo("podman", "container")
	}
	if sig.HasProcVZ && !sig.HasProcBC {
		return makeInfo("openvz", "container")
	}
	cgLow := strings.ToLower(sig.Cgroup)
	envLow := strings.ToLower(sig.PID1Environ)
	if strings.Contains(cgLow, "/docker/") || strings.Contains(cgLow, "docker-") {
		return makeInfo("docker", "container")
	}
	if strings.Contains(cgLow, "/libpod") || strings.Contains(envLow, "container=podman") {
		return makeInfo("podman", "container")
	}
	if strings.Contains(cgLow, "/lxc/") || strings.Contains(envLow, "container=lxc") {
		return makeInfo("lxc", "container")
	}

	// 2. systemd-detect-virt result (reliable on Debian/Ubuntu/RHEL).
	if vt, vr, ok := mapSystemdVirt(sig.SystemdDetectVirt); ok && vr != "baremetal" {
		return makeInfo(vt, vr)
	}

	// 3. DMI / hypervisor sysfs signatures.
	dmiLow := strings.ToLower(sig.SysVendor + " " + sig.ProductName + " " + sig.BoardVendor)
	hvLow := strings.ToLower(strings.TrimSpace(sig.HypervisorType))
	switch {
	case strings.Contains(dmiLow, "vmware"):
		return makeInfo("vmware", "vm")
	case strings.Contains(dmiLow, "innotek") || strings.Contains(dmiLow, "virtualbox") || strings.Contains(dmiLow, "vbox"):
		return makeInfo("virtualbox", "vm")
	case strings.Contains(dmiLow, "parallels"):
		return makeInfo("parallels", "vm")
	case strings.Contains(dmiLow, "bhyve"):
		return makeInfo("bhyve", "vm")
	case strings.Contains(dmiLow, "microsoft") && (strings.Contains(dmiLow, "virtual machine") || strings.Contains(dmiLow, "hyper-v")):
		return makeInfo("hyperv", "vm")
	case hvLow == "xen" || strings.Contains(dmiLow, "xen") || strings.Contains(dmiLow, "hvm domu"):
		return makeInfo("xen", "vm")
	case strings.Contains(dmiLow, "kvm") ||
		strings.Contains(dmiLow, "qemu") ||
		strings.Contains(dmiLow, "bochs") ||
		strings.Contains(dmiLow, "openstack") ||
		strings.Contains(dmiLow, "kubevirt") ||
		strings.Contains(dmiLow, "proxmox") ||
		strings.Contains(dmiLow, "nutanix") ||
		strings.Contains(dmiLow, "amazon ec2") ||
		strings.Contains(dmiLow, "google compute") ||
		strings.Contains(dmiLow, "alibaba cloud") ||
		strings.Contains(dmiLow, "tencent cloud") ||
		strings.Contains(dmiLow, "digitalocean") ||
		strings.Contains(dmiLow, "vultr") ||
		strings.Contains(dmiLow, "linode") ||
		strings.Contains(dmiLow, "scaleway"):
		return makeInfo("kvm", "vm")
	}

	// 4. Explicit systemd-detect-virt=none is strong evidence of bare metal.
	if strings.EqualFold(strings.TrimSpace(sig.SystemdDetectVirt), "none") {
		return makeInfo("dedicated", "baremetal")
	}

	// 5. gopsutil guest-only virtualization (never treat role=host as a guest VM).
	if strings.EqualFold(strings.TrimSpace(sig.GopsVirtRole), "guest") {
		if vt, vr, ok := mapSystemdVirt(sig.GopsVirtSystem); ok && vr != "baremetal" {
			return makeInfo(vt, vr)
		}
		if strings.TrimSpace(sig.GopsVirtSystem) != "" {
			return makeInfo("vm", "vm")
		}
	}

	// 6. CPU hypervisor flag fallback.
	if strings.Contains(strings.ToLower(sig.CPUInfo), "hypervisor") {
		return makeInfo("vm", "vm")
	}

	if sig.GOOS == "linux" {
		return makeInfo("dedicated", "baremetal")
	}
	return VirtInfo{VirtProduct: prod}
}

func readTrimmedFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// DetectVirtualization gathers OS signals once and caches the result.
func DetectVirtualization() VirtInfo {
	virtOnce.Do(func() {
		sig := VirtSignals{GOOS: runtime.GOOS}
		if hi, err := host.Info(); err == nil && hi != nil {
			sig.GopsVirtSystem = hi.VirtualizationSystem
			sig.GopsVirtRole = hi.VirtualizationRole
		}
		if runtime.GOOS == "linux" {
			sig.HasDockerEnv = fileExists("/.dockerenv")
			sig.HasPodmanEnv = fileExists("/run/.containerenv")
			sig.HasProcVZ = fileExists("/proc/vz")
			sig.HasProcBC = fileExists("/proc/bc")
			sig.Cgroup = readTrimmedFile("/proc/1/cgroup")
			sig.PID1Environ = readTrimmedFile("/proc/1/environ")
			sig.SysVendor = readTrimmedFile("/sys/class/dmi/id/sys_vendor")
			sig.ProductName = readTrimmedFile("/sys/class/dmi/id/product_name")
			sig.BoardVendor = readTrimmedFile("/sys/class/dmi/id/board_vendor")
			sig.HypervisorType = readTrimmedFile("/sys/hypervisor/type")
			sig.CPUInfo = readTrimmedFile("/proc/cpuinfo")
			if _, err := exec.LookPath("systemd-detect-virt"); err == nil {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				out, _ := exec.CommandContext(ctx, "systemd-detect-virt").Output()
				sig.SystemdDetectVirt = strings.TrimSpace(string(out))
			}
		}
		cachedVirt = ClassifyVirtualization(sig)
	})
	return cachedVirt
}
