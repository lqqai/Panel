package tools

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v4/mem"
)

const (
	seedboxSysctlPath    = "/etc/sysctl.d/99-panel-seedbox.conf"
	seedboxUdevRulePath  = "/etc/udev/rules.d/60-panel-seedbox-scheduler.rules"
	qbAuthSubnetList     = "127.0.0.1/32, 172.16.0.0/12"
)

var validQBTuningProfiles = map[string]bool{
	"auto":             true,
	"1g-hdd":           true,
	"1g-hdd-raid0":     true,
	"1g-ssd":           true,
	"1g-nvme":          true,
	"1g-ceph":          true,
	"over1g-hdd":       true,
	"over1g-hdd-raid0": true,
	"over1g-ssd":       true,
	"over1g-nvme":      true,
	"over1g-ceph":      true,
	"legacy":           true,
}

// SeedboxHostInfo captures detected host storage and link characteristics for tuning.
type SeedboxHostInfo struct {
	StorageKind     string   `json:"storage_kind"`     // hdd | hdd-raid0 | ssd | nvme | ceph | unknown
	LinkMbps        int      `json:"link_mbps"`        // detected default NIC speed in Mbps
	DetectedProfile string   `json:"detected_profile"` // resolved Dedicated-Seedbox profile name
	DiskDevices     []string `json:"disk_devices,omitempty"`
}

// QBTuningParams holds version-aware [BitTorrent] parameters derived from Dedicated-Seedbox.
type QBTuningParams struct {
	RequestedProfile          string
	ResolvedProfile           string
	AsyncIOThreads            int
	SendBufferLowWatermark    int
	SendBufferWatermark       int
	SendBufferWatermarkFactor int
	HashingThreads            int
	DiskIOType                string
	ConnectionSpeed           int
	DiskQueueSize             int64
	RequestQueueSize          int
	ZeroSocketBuffers         bool
}

// NormalizeQBTuningProfile validates and normalizes a requested tuning profile name.
func NormalizeQBTuningProfile(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	if p == "" {
		return "auto", nil
	}
	if strings.HasPrefix(p, "10g-") {
		p = "over1g-" + strings.TrimPrefix(p, "10g-")
	}
	if !validQBTuningProfiles[p] {
		return "", fmt.Errorf("unsupported tuning_profile: %s", raw)
	}
	return p, nil
}

// RecommendedQBCacheMiB computes a RAM-aware cache size (~1/4 physical RAM, capped at 16 GiB).
func RecommendedQBCacheMiB(totalMemMiB uint64) int {
	if totalMemMiB == 0 {
		return 512
	}
	if totalMemMiB <= 1024 {
		return 256
	}
	if totalMemMiB <= 2048 {
		return 512
	}
	// Snap common DIMM totals (kernel/firmware typically reserves ~1-6% of physical RAM).
	for _, stdGiB := range []uint64{4, 8, 16, 32, 64, 128} {
		stdMiB := stdGiB * 1024
		if totalMemMiB >= stdMiB*92/100 && totalMemMiB <= stdMiB {
			rec := int(stdGiB) * 256
			if rec > 16384 {
				return 16384
			}
			return rec
		}
	}
	totalGiB := (totalMemMiB + 512) / 1024
	rec := int(totalGiB) * 256
	if rec > 16384 {
		rec = 16384
	}
	maxSafe := int(totalMemMiB / 3)
	if rec > maxSafe {
		rec = maxSafe
	}
	if rec < 256 {
		rec = 256
	}
	return rec
}

func hostTotalMemMiB() uint64 {
	if vm, err := mem.VirtualMemory(); err == nil && vm != nil {
		return vm.Total / (1024 * 1024)
	}
	return 0
}

func qbVersionGE(a, b string) bool {
	parse := func(v string) []int {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		parts := strings.Split(v, ".")
		out := make([]int, 0, len(parts))
		for _, p := range parts {
			n, err := strconv.Atoi(p)
			if err != nil {
				break
			}
			out = append(out, n)
		}
		return out
	}
	pa, pb := parse(a), parse(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va = pa[i]
		}
		if i < len(pb) {
			vb = pb[i]
		}
		if va > vb {
			return true
		}
		if va < vb {
			return false
		}
	}
	return true
}

func isPhysicalDiskName(name string) bool {
	if name == "" {
		return false
	}
	for _, skip := range []string{"loop", "ram", "sr", "dm-", "md", "zram"} {
		if strings.HasPrefix(name, skip) {
			return false
		}
	}
	for _, prefix := range []string{"sd", "vd", "hd", "nvme", "xvd"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func stripPartitionName(devName string) string {
	devName = strings.TrimPrefix(strings.TrimSpace(devName), "/dev/")
	if strings.HasPrefix(devName, "nvme") {
		if idx := strings.LastIndex(devName, "p"); idx > 0 {
			allDigits := true
			for _, c := range devName[idx+1:] {
				if c < '0' || c > '9' {
					allDigits = false
					break
				}
			}
			if allDigits && idx+1 < len(devName) {
				return devName[:idx]
			}
		}
		return devName
	}
	if strings.HasPrefix(devName, "sd") || strings.HasPrefix(devName, "vd") || strings.HasPrefix(devName, "hd") || strings.HasPrefix(devName, "xvd") {
		trimmed := strings.TrimRight(devName, "0123456789")
		if trimmed != "" {
			return trimmed
		}
	}
	return devName
}

func collectLeafDisks(startName string, seen map[string]bool) (leaves []string, hasRaid0 bool) {
	name := stripPartitionName(strings.TrimPrefix(startName, "/dev/"))
	if name == "" || seen[name] {
		return nil, false
	}
	seen[name] = true

	if strings.HasPrefix(name, "md") {
		if lvl, err := os.ReadFile(filepath.Join("/sys/block", name, "md", "level")); err == nil {
			if strings.TrimSpace(string(lvl)) == "raid0" {
				hasRaid0 = true
			}
		}
	}

	slavesDir := filepath.Join("/sys/block", name, "slaves")
	if entries, err := os.ReadDir(slavesDir); err == nil && len(entries) > 0 {
		for _, e := range entries {
			sub, subRaid0 := collectLeafDisks(e.Name(), seen)
			leaves = append(leaves, sub...)
			if subRaid0 {
				hasRaid0 = true
			}
		}
		return leaves, hasRaid0
	}

	if isPhysicalDiskName(name) {
		return []string{name}, hasRaid0
	}

	// Fallback via lsblk parent kernel name (useful for LVM/device-mapper)
	if out, err := exec.Command("lsblk", "-ndo", "PKNAME", "/dev/"+name).Output(); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			pk := strings.TrimSpace(line)
			if pk == "" {
				continue
			}
			sub, subRaid0 := collectLeafDisks(pk, seen)
			leaves = append(leaves, sub...)
			if subRaid0 {
				hasRaid0 = true
			}
		}
	}
	return leaves, hasRaid0
}

func nearestExistingDir(p string) string {
	cur := strings.TrimSpace(p)
	if cur == "" {
		return "/"
	}
	cur = filepath.Clean(cur)
	for {
		if _, err := os.Stat(cur); err == nil {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "/"
		}
		cur = parent
	}
}

func detectDefaultLinkMbps() int {
	out, err := exec.Command("ip", "-o", "-4", "route", "show", "to", "default").Output()
	if err != nil {
		return 1000
	}
	fields := strings.Fields(string(out))
	iface := ""
	for i := 0; i < len(fields)-1; i++ {
		if fields[i] == "dev" {
			iface = fields[i+1]
			break
		}
	}
	if iface == "" {
		return 1000
	}
	b, err := os.ReadFile(filepath.Join("/sys/class/net", iface, "speed"))
	if err != nil {
		return 1000
	}
	spd, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || spd <= 0 {
		return 1000
	}
	return spd
}

// DetectSeedboxHost inspects the host backing storage and default NIC speed to recommend a profile.
func DetectSeedboxHost(savePath string) SeedboxHostInfo {
	if runtime.GOOS != "linux" {
		return SeedboxHostInfo{
			StorageKind:     "ssd",
			LinkMbps:        1000,
			DetectedProfile: "1g-ssd",
		}
	}

	info := SeedboxHostInfo{
		StorageKind: "unknown",
		LinkMbps:    detectDefaultLinkMbps(),
	}

	target := nearestExistingDir(savePath)
	source := ""
	fstype := ""
	if out, err := exec.Command("findmnt", "-no", "SOURCE,FSTYPE", "-T", target).Output(); err == nil {
		fields := strings.Fields(strings.TrimSpace(string(out)))
		if len(fields) >= 1 {
			source = fields[0]
		}
		if len(fields) >= 2 {
			fstype = strings.ToLower(fields[1])
		}
	} else if out, err := exec.Command("df", "-P", target).Output(); err == nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) >= 2 {
			fields := strings.Fields(lines[len(lines)-1])
			if len(fields) >= 1 {
				source = fields[0]
			}
		}
	}

	if strings.Contains(fstype, "ceph") {
		info.StorageKind = "ceph"
	} else if strings.HasPrefix(source, "/dev/") {
		resolvedDev := source
		if realDev, err := filepath.EvalSymlinks(source); err == nil && realDev != "" {
			resolvedDev = realDev
		}
		baseDev := filepath.Base(resolvedDev)
		seen := map[string]bool{}
		leaves, hasRaid0 := collectLeafDisks(baseDev, seen)
		uniq := map[string]bool{}
		for _, d := range leaves {
			if !uniq[d] {
				uniq[d] = true
				info.DiskDevices = append(info.DiskDevices, d)
			}
		}
		sort.Strings(info.DiskDevices)

		hasNVMe := false
		hasHDD := false
		hasSSD := false
		for _, d := range info.DiskDevices {
			if strings.HasPrefix(d, "nvme") {
				hasNVMe = true
				continue
			}
			rotaBytes, err := os.ReadFile(filepath.Join("/sys/block", d, "queue", "rotational"))
			if err != nil {
				continue
			}
			switch strings.TrimSpace(string(rotaBytes)) {
			case "0":
				hasSSD = true
			case "1":
				hasHDD = true
			}
		}

		switch {
		case hasRaid0 && hasHDD:
			info.StorageKind = "hdd-raid0"
		case hasNVMe && !hasHDD && !hasSSD:
			info.StorageKind = "nvme"
		case hasSSD && !hasHDD:
			info.StorageKind = "ssd"
		case hasHDD:
			info.StorageKind = "hdd"
		case hasNVMe:
			info.StorageKind = "nvme"
		}
	}

	netTier := "1g"
	if info.LinkMbps > 1000 {
		netTier = "over1g"
	}
	switch info.StorageKind {
	case "hdd", "hdd-raid0", "ssd", "nvme", "ceph":
		info.DetectedProfile = netTier + "-" + info.StorageKind
	default:
		info.DetectedProfile = "legacy"
	}
	return info
}

// ResolveQBTuningParams computes Dedicated-Seedbox qBittorrent session parameters for the target version.
func ResolveQBTuningParams(requestedProfile, qbVersion, ltVersion string, totalMemMiB uint64, host SeedboxHostInfo) QBTuningParams {
	req, err := NormalizeQBTuningProfile(requestedProfile)
	if err != nil {
		req = "auto"
	}
	resolved := req
	if resolved == "auto" {
		if validQBTuningProfiles[host.DetectedProfile] && host.DetectedProfile != "auto" {
			resolved = host.DetectedProfile
		} else {
			resolved = "legacy"
		}
	}

	out := QBTuningParams{
		RequestedProfile: req,
		ResolvedProfile:  resolved,
	}

	if resolved == "legacy" {
		switch host.StorageKind {
		case "hdd", "hdd-raid0":
			out.AsyncIOThreads = 4
			out.SendBufferLowWatermark = 3072
			out.SendBufferWatermark = 10240
			out.SendBufferWatermarkFactor = 150
		case "ssd", "nvme":
			out.AsyncIOThreads = 12
			out.SendBufferLowWatermark = 5120
			out.SendBufferWatermark = 20480
			out.SendBufferWatermarkFactor = 250
		default:
			out.AsyncIOThreads = 8
			out.SendBufferLowWatermark = 3072
			out.SendBufferWatermark = 15360
			out.SendBufferWatermarkFactor = 200
		}
		return out
	}

	switch resolved {
	case "1g-hdd":
		out.AsyncIOThreads, out.SendBufferLowWatermark, out.SendBufferWatermark, out.SendBufferWatermarkFactor = 4, 3072, 10240, 150
	case "1g-hdd-raid0":
		out.AsyncIOThreads, out.SendBufferLowWatermark, out.SendBufferWatermark, out.SendBufferWatermarkFactor = 8, 3072, 16384, 150
	case "1g-ssd":
		out.AsyncIOThreads, out.SendBufferLowWatermark, out.SendBufferWatermark, out.SendBufferWatermarkFactor = 12, 5120, 20480, 200
	case "1g-nvme":
		out.AsyncIOThreads, out.SendBufferLowWatermark, out.SendBufferWatermark, out.SendBufferWatermarkFactor = 16, 5120, 20480, 200
	case "1g-ceph":
		out.AsyncIOThreads, out.SendBufferLowWatermark, out.SendBufferWatermark, out.SendBufferWatermarkFactor = 8, 5120, 20480, 200
	case "over1g-hdd":
		out.AsyncIOThreads, out.SendBufferLowWatermark, out.SendBufferWatermark, out.SendBufferWatermarkFactor = 4, 3072, 16384, 250
	case "over1g-hdd-raid0":
		out.AsyncIOThreads, out.SendBufferLowWatermark, out.SendBufferWatermark, out.SendBufferWatermarkFactor = 8, 3072, 16384, 250
	case "over1g-ssd":
		out.AsyncIOThreads, out.SendBufferLowWatermark, out.SendBufferWatermark, out.SendBufferWatermarkFactor = 16, 5120, 32768, 300
	case "over1g-nvme":
		out.AsyncIOThreads, out.SendBufferLowWatermark, out.SendBufferWatermark, out.SendBufferWatermarkFactor = 32, 5120, 32768, 300
	case "over1g-ceph":
		out.AsyncIOThreads, out.SendBufferLowWatermark, out.SendBufferWatermark, out.SendBufferWatermarkFactor = 16, 5120, 32768, 250
	}

	if strings.HasPrefix(ltVersion, "v2.") {
		switch resolved {
		case "1g-hdd":
			out.HashingThreads, out.DiskIOType = 1, "Default"
		case "1g-hdd-raid0":
			out.HashingThreads, out.DiskIOType = 2, "Default"
		case "1g-ssd":
			out.HashingThreads, out.DiskIOType = 4, "Default"
		case "1g-nvme":
			out.HashingThreads, out.DiskIOType = 8, "MMap"
		case "1g-ceph":
			out.HashingThreads, out.DiskIOType = 2, "SimplePreadPwrite"
		case "over1g-hdd":
			out.HashingThreads, out.DiskIOType = 1, "Default"
		case "over1g-hdd-raid0":
			out.HashingThreads, out.DiskIOType = 2, "Default"
		case "over1g-ssd":
			out.HashingThreads, out.DiskIOType = 8, "Default"
		case "over1g-nvme":
			out.HashingThreads, out.DiskIOType = 16, "MMap"
		case "over1g-ceph":
			out.HashingThreads, out.DiskIOType = 4, "SimplePreadPwrite"
		}
		if out.DiskIOType == "SimplePreadPwrite" && !qbVersionGE(qbVersion, "5.0.1") {
			out.DiskIOType = "Posix"
		}
	}

	if qbVersionGE(qbVersion, "4.4.5") {
		out.ConnectionSpeed = 500
	}

	if qbVersionGE(qbVersion, "4.5.5") {
		capMiB := uint64(1024)
		if strings.Contains(resolved, "hdd") {
			capMiB = 512
		}
		ram := totalMemMiB
		if ram == 0 {
			ram = 2048
		}
		target := (ram + 3) / 4
		if target > capMiB {
			target = capMiB
		}
		mib := uint64(1)
		for mib < target {
			mib *= 2
		}
		out.DiskQueueSize = int64(mib * 1024 * 1024)

		reqBase := 2000
		switch resolved {
		case "1g-hdd", "over1g-hdd":
			reqBase = 1000
		case "1g-hdd-raid0", "over1g-hdd-raid0", "1g-ssd", "1g-ceph":
			reqBase = 2000
		case "1g-nvme", "over1g-ssd", "over1g-ceph":
			reqBase = 4000
		case "over1g-nvme":
			reqBase = 8000
		}
		mult := 2
		if strings.HasPrefix(resolved, "over1g-") {
			mult = 4
		}
		rq := reqBase * mult
		if rq > 10000 {
			rq = 10000
		}
		out.RequestQueueSize = rq
	}

	if qbVersionGE(qbVersion, "4.6.7") {
		out.ZeroSocketBuffers = true
	}

	return out
}

func storageClassFromProfile(resolvedProfile, fallbackStorage string) string {
	src := resolvedProfile
	if src == "" || src == "legacy" || src == "auto" {
		src = fallbackStorage
	}
	switch {
	case strings.Contains(src, "hdd"):
		return "hdd"
	case strings.Contains(src, "nvme"):
		return "nvme"
	default:
		return "ssd"
	}
}

// RenderSeedboxSysctl generates /etc/sysctl.d/99-panel-seedbox.conf aligned with Dedicated-Seedbox tuning.bash.
func RenderSeedboxSysctl(totalMemMiB uint64, linkMbps int, storageClass string, bbrAvailable bool, reservePorts []int) string {
	memMiB := totalMemMiB
	if memMiB < 512 {
		memMiB = 512
	}
	if linkMbps <= 0 {
		linkMbps = 1000
	}

	expire, writeback, dirtyBG := 1500, 200, 10
	switch storageClass {
	case "hdd":
		expire, writeback, dirtyBG = 1000, 100, 5
	case "nvme":
		expire, writeback, dirtyBG = 2000, 300, 10
	}

	var coreBuf int64
	switch {
	case memMiB <= 512:
		coreBuf = 4194304
	case memMiB <= 1024:
		coreBuf = 8388608
	case memMiB <= 2048:
		coreBuf = 16777216
	case memMiB <= 4096:
		coreBuf = 33554432
	case memMiB <= 32768:
		coreBuf = 67108864
	default:
		coreBuf = 134217728
	}
	if linkMbps <= 1000 && coreBuf > 33554432 {
		coreBuf = 33554432
	}

	minR, defR := 8192, 262144
	switch {
	case memMiB <= 2048:
		minR, defR = 4096, 131072
	case memMiB <= 4096:
		minR, defR = 8192, 131072
	}
	tcpRmem := fmt.Sprintf("%d %d %d", minR, defR, coreBuf)
	tcpWmem := fmt.Sprintf("4096 16384 %d", coreBuf)

	const pageBytes uint64 = 4096
	tcpPage := func(pct uint64) uint64 {
		return (memMiB*1048576*pct + 100*pageBytes - 1) / (100 * pageBytes)
	}
	tcpMem := fmt.Sprintf("%d %d %d", tcpPage(10), tcpPage(25), tcpPage(50))

	orphans, tw := 65536, 262144
	switch {
	case memMiB <= 1024:
		orphans, tw = 8192, 32768
	case memMiB <= 4096:
		orphans, tw = 32768, 131072
	case memMiB <= 16384:
		orphans, tw = 65536, 262144
	case memMiB <= 65536:
		orphans, tw = 131072, 524288
	default:
		orphans, tw = 262144, 1048576
	}

	budget, budgetUsecs, backlog := 2000, 2000, 16384
	if linkMbps > 1000 {
		budget, budgetUsecs, backlog = 5000, 4000, 32768
	}

	flowEntries := 65536
	if linkMbps >= 25000 {
		flowEntries = 262144
	} else if linkMbps > 1000 {
		flowEntries = 131072
	}

	var b strings.Builder
	b.WriteString("# Managed by Panel (aligned with Dedicated-Seedbox tuning.bash)\n")
	fmt.Fprintf(&b, "fs.file-max=1048576\n")
	fmt.Fprintf(&b, "fs.nr_open=1048576\n")
	fmt.Fprintf(&b, "vm.dirty_expire_centisecs=%d\n", expire)
	fmt.Fprintf(&b, "vm.dirty_writeback_centisecs=%d\n", writeback)
	fmt.Fprintf(&b, "vm.swappiness=10\n")
	fmt.Fprintf(&b, "vm.dirty_background_ratio=%d\n", dirtyBG)
	fmt.Fprintf(&b, "vm.dirty_ratio=30\n")
	fmt.Fprintf(&b, "vm.vfs_cache_pressure=50\n")
	fmt.Fprintf(&b, "vm.zone_reclaim_mode=0\n")
	fmt.Fprintf(&b, "net.core.netdev_budget=%d\n", budget)
	fmt.Fprintf(&b, "net.core.netdev_budget_usecs=%d\n", budgetUsecs)
	fmt.Fprintf(&b, "net.core.netdev_max_backlog=%d\n", backlog)
	fmt.Fprintf(&b, "net.core.rmem_max=%d\n", coreBuf)
	fmt.Fprintf(&b, "net.core.wmem_max=%d\n", coreBuf)
	fmt.Fprintf(&b, "net.core.optmem_max=131072\n")
	fmt.Fprintf(&b, "net.core.somaxconn=16384\n")
	fmt.Fprintf(&b, "net.core.rps_sock_flow_entries=%d\n", flowEntries)
	fmt.Fprintf(&b, "net.ipv4.tcp_mem=%s\n", tcpMem)
	fmt.Fprintf(&b, "net.ipv4.tcp_rmem=%s\n", tcpRmem)
	fmt.Fprintf(&b, "net.ipv4.tcp_wmem=%s\n", tcpWmem)
	fmt.Fprintf(&b, "net.ipv4.tcp_max_syn_backlog=16384\n")
	fmt.Fprintf(&b, "net.ipv4.tcp_syncookies=1\n")
	fmt.Fprintf(&b, "net.ipv4.tcp_abort_on_overflow=0\n")
	fmt.Fprintf(&b, "net.ipv4.tcp_max_orphans=%d\n", orphans)
	fmt.Fprintf(&b, "net.ipv4.tcp_max_tw_buckets=%d\n", tw)
	fmt.Fprintf(&b, "net.ipv4.tcp_early_retrans=3\n")
	fmt.Fprintf(&b, "net.ipv4.tcp_ecn=2\n")
	fmt.Fprintf(&b, "net.ipv4.tcp_ecn_fallback=1\n")
	fmt.Fprintf(&b, "net.ipv4.tcp_moderate_rcvbuf=1\n")
	fmt.Fprintf(&b, "net.ipv4.tcp_window_scaling=1\n")
	fmt.Fprintf(&b, "net.ipv4.tcp_slow_start_after_idle=0\n")
	fmt.Fprintf(&b, "net.ipv4.tcp_mtu_probing=1\n")
	fmt.Fprintf(&b, "net.ipv4.tcp_base_mss=1024\n")
	fmt.Fprintf(&b, "net.ipv4.tcp_min_snd_mss=536\n")
	fmt.Fprintf(&b, "net.ipv4.tcp_notsent_lowat=131072\n")
	fmt.Fprintf(&b, "net.ipv4.tcp_limit_output_bytes=3276800\n")
	fmt.Fprintf(&b, "net.ipv4.ip_local_port_range=1024 65535\n")
	fmt.Fprintf(&b, "net.ipv4.ip_no_pmtu_disc=0\n")
	if totalMemMiB > 0 && totalMemMiB <= 512 {
		fmt.Fprintf(&b, "net.ipv4.tcp_shrink_window=1\n")
	}

	uniqPorts := map[int]bool{}
	var sortedPorts []int
	for _, p := range reservePorts {
		if p >= 1 && p <= 65535 && !uniqPorts[p] {
			uniqPorts[p] = true
			sortedPorts = append(sortedPorts, p)
		}
	}
	if len(sortedPorts) > 0 {
		sort.Ints(sortedPorts)
		parts := make([]string, len(sortedPorts))
		for i, p := range sortedPorts {
			parts[i] = strconv.Itoa(p)
		}
		fmt.Fprintf(&b, "net.ipv4.ip_local_reserved_ports=%s\n", strings.Join(parts, ","))
	}

	fmt.Fprintf(&b, "net.core.default_qdisc=fq\n")
	if bbrAvailable {
		fmt.Fprintf(&b, "net.ipv4.tcp_congestion_control=bbr\n")
	} else {
		b.WriteString("# skipped unavailable congestion control: net.ipv4.tcp_congestion_control=bbr\n")
	}
	return b.String()
}

func pickDiskScheduler(devName string, availSchedulers string, rotational string) string {
	has := func(name string) bool {
		for _, tok := range strings.Fields(availSchedulers) {
			clean := strings.Trim(tok, "[]")
			if clean == name {
				return true
			}
		}
		return false
	}
	if strings.HasPrefix(devName, "nvme") {
		if has("none") {
			return "none"
		}
		return ""
	}
	if rotational == "0" {
		if has("kyber") {
			return "kyber"
		}
		if has("mq-deadline") {
			return "mq-deadline"
		}
		return ""
	}
	if has("mq-deadline") {
		return "mq-deadline"
	}
	return ""
}

// ApplySeedboxSystemTuning writes kernel sysctl parameters and configures disk I/O schedulers.
func ApplySeedboxSystemTuning(savePath string, host SeedboxHostInfo, resolvedProfile string, totalMemMiB uint64, reservePorts []int, appendLog func(string)) error {
	if appendLog == nil {
		appendLog = func(string) {}
	}
	storageClass := storageClassFromProfile(resolvedProfile, host.StorageKind)
	if runtime.GOOS != "linux" {
		appendLog(fmt.Sprintf("[win-mock] Applied Seedbox sysctl & disk scheduler tuning (profile=%s, storage=%s, link=%dMbps)\n", resolvedProfile, storageClass, host.LinkMbps))
		return nil
	}

	_ = exec.Command("modprobe", "tcp_bbr").Run()
	bbrAvailable := false
	if availBytes, err := os.ReadFile("/proc/sys/net/ipv4/tcp_available_congestion_control"); err == nil {
		for _, tok := range strings.Fields(string(availBytes)) {
			if tok == "bbr" {
				bbrAvailable = true
				break
			}
		}
	}

	sysctlText := RenderSeedboxSysctl(totalMemMiB, host.LinkMbps, storageClass, bbrAvailable, reservePorts)
	if err := os.MkdirAll(filepath.Dir(seedboxSysctlPath), 0o755); err != nil {
		return fmt.Errorf("create sysctl.d: %w", err)
	}
	if err := os.WriteFile(seedboxSysctlPath, []byte(sysctlText), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", seedboxSysctlPath, err)
	}
	appendLog(fmt.Sprintf("Wrote %s (storage=%s, link=%dMbps, bbr=%v)\n", seedboxSysctlPath, storageClass, host.LinkMbps, bbrAvailable))

	applied, skipped := 0, 0
	for _, rawLine := range strings.Split(sysctlText, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
			continue
		}
		if out, err := exec.Command("sysctl", "-w", line).CombinedOutput(); err != nil {
			skipped++
			appendLog(fmt.Sprintf("Warning: sysctl skipped %s (%s)\n", line, strings.TrimSpace(string(out))))
		} else {
			applied++
		}
	}
	appendLog(fmt.Sprintf("Applied %d sysctl keys (%d skipped by kernel)\n", applied, skipped))

	disks := host.DiskDevices
	if len(disks) == 0 {
		if entries, err := os.ReadDir("/sys/block"); err == nil {
			for _, e := range entries {
				if isPhysicalDiskName(e.Name()) {
					disks = append(disks, e.Name())
				}
			}
			sort.Strings(disks)
		}
	}

	var udevRules strings.Builder
	udevRules.WriteString("# Managed by Panel (Seedbox disk I/O scheduler)\n")
	rulesWritten := 0
	for _, d := range disks {
		schedPath := filepath.Join("/sys/block", d, "queue", "scheduler")
		availBytes, err := os.ReadFile(schedPath)
		if err != nil {
			continue
		}
		rota := "1"
		if rb, rerr := os.ReadFile(filepath.Join("/sys/block", d, "queue", "rotational")); rerr == nil {
			rota = strings.TrimSpace(string(rb))
		}
		targetSched := pickDiskScheduler(d, string(availBytes), rota)
		if targetSched == "" {
			continue
		}
		if err := os.WriteFile(schedPath, []byte(targetSched), 0o644); err != nil {
			appendLog(fmt.Sprintf("Warning: failed setting scheduler %s on /dev/%s: %v\n", targetSched, d, err))
			continue
		}
		appendLog(fmt.Sprintf("Set disk scheduler /dev/%s -> %s\n", d, targetSched))
		fmt.Fprintf(&udevRules, `ACTION=="add|change", KERNEL=="%s", ATTR{queue/scheduler}="%s"`+"\n", d, targetSched)
		rulesWritten++
	}
	if rulesWritten > 0 {
		if err := os.MkdirAll(filepath.Dir(seedboxUdevRulePath), 0o755); err == nil {
			_ = os.WriteFile(seedboxUdevRulePath, []byte(udevRules.String()), 0o644)
			appendLog(fmt.Sprintf("Persisted %d disk scheduler udev rule(s) -> %s\n", rulesWritten, seedboxUdevRulePath))
		}
	}
	return nil
}
