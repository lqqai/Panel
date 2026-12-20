package tools

import (
	"strings"
	"testing"
)

func TestRecommendedQBCacheMiB(t *testing.T) {
	cases := []struct {
		ramMiB uint64
		want   int
	}{
		{0, 512},
		{512, 256},
		{1024, 256},
		{2048, 512},
		{3900, 1024},
		{7800, 2048},
		{15800, 4096},
		{31800, 8192},
		{63800, 16384},
		{131072, 16384},
	}
	for _, tc := range cases {
		if got := RecommendedQBCacheMiB(tc.ramMiB); got != tc.want {
			t.Fatalf("RecommendedQBCacheMiB(%d) = %d, want %d", tc.ramMiB, got, tc.want)
		}
	}
}

func TestNormalizeQBTuningProfile(t *testing.T) {
	if got, err := NormalizeQBTuningProfile(""); err != nil || got != "auto" {
		t.Fatalf("empty -> got=%q err=%v", got, err)
	}
	if got, err := NormalizeQBTuningProfile(" 10G-NVMe "); err != nil || got != "over1g-nvme" {
		t.Fatalf("10G-NVMe -> got=%q err=%v", got, err)
	}
	if _, err := NormalizeQBTuningProfile("invalid-tier"); err == nil {
		t.Fatalf("expected error for invalid tuning profile")
	}
}

func TestResolveQBTuningParams(t *testing.T) {
	hostNVMe10G := SeedboxHostInfo{StorageKind: "nvme", LinkMbps: 10000, DetectedProfile: "over1g-nvme"}

	// 4.3.9 + v1.2.20: no lt2 keys, no ConnectionSpeed, no DiskQueueSize, no ZeroSocketBuffers
	p43 := ResolveQBTuningParams("1g-hdd", "4.3.9", "v1.2.20", 32768, hostNVMe10G)
	if p43.AsyncIOThreads != 4 || p43.SendBufferLowWatermark != 3072 || p43.SendBufferWatermark != 10240 || p43.SendBufferWatermarkFactor != 150 {
		t.Fatalf("unexpected 1g-hdd params: %+v", p43)
	}
	if p43.DiskIOType != "" || p43.ConnectionSpeed != 0 || p43.DiskQueueSize != 0 || p43.ZeroSocketBuffers {
		t.Fatalf("unexpected extra params for 4.3.9/v1.2.20: %+v", p43)
	}

	// 4.6.7 + v2.0.16 on ceph: SimplePreadPwrite downgrades to Posix below 5.0.1
	p46 := ResolveQBTuningParams("1g-ceph", "4.6.7", "v2.0.16", 16384, hostNVMe10G)
	if p46.DiskIOType != "Posix" || p46.HashingThreads != 2 || p46.ConnectionSpeed != 500 || !p46.ZeroSocketBuffers {
		t.Fatalf("unexpected 4.6.7 ceph params: %+v", p46)
	}
	if p46.DiskQueueSize != 1024*1024*1024 || p46.RequestQueueSize != 4000 {
		t.Fatalf("unexpected 4.6.7 queue params: %+v", p46)
	}

	// 5.0.5 + v2.0.16 on over1g-ceph: keeps SimplePreadPwrite and caps RequestQueueSize at 10000
	p50 := ResolveQBTuningParams("over1g-ceph", "5.0.5", "v2.0.16", 16384, hostNVMe10G)
	if p50.DiskIOType != "SimplePreadPwrite" || p50.HashingThreads != 4 || p50.RequestQueueSize != 10000 {
		t.Fatalf("unexpected 5.0.5 over1g-ceph params: %+v", p50)
	}

	// Auto resolves to host NVMe 10G + 32G RAM
	pAuto := ResolveQBTuningParams("auto", "5.3.1", "v1.2.20", 32768, hostNVMe10G)
	if pAuto.ResolvedProfile != "over1g-nvme" || pAuto.AsyncIOThreads != 32 || pAuto.DiskQueueSize != 1024*1024*1024 || pAuto.RequestQueueSize != 10000 {
		t.Fatalf("unexpected auto over1g-nvme params: %+v", pAuto)
	}
	if pAuto.DiskIOType != "" {
		t.Fatalf("expected no lt2 DiskIOType for v1.2.20: %+v", pAuto)
	}

	// HDD DiskQueueSize cap is 512 MiB
	pHDD := ResolveQBTuningParams("over1g-hdd", "5.0.5", "v2.0.16", 32768, hostNVMe10G)
	if pHDD.DiskQueueSize != 512*1024*1024 {
		t.Fatalf("expected 512 MiB HDD disk queue cap, got %d", pHDD.DiskQueueSize)
	}
}

func TestRenderQBConfigTuned(t *testing.T) {
	opts := QBInstallOpts{
		WebPort:      18080,
		IncomingPort: 45000,
		Username:     "admin",
		DownloadDir:  "/opt/qbittorrent/downloads",
		CacheMiB:     4096,
		LTVersion:    "v1.2.20",
	}
	host := SeedboxHostInfo{StorageKind: "ssd", LinkMbps: 10000, DetectedProfile: "over1g-ssd"}

	c41 := RenderQBConfigTuned("legacy_41", "4.1.9.1", opts, `WebUI\Password_ha1=@ByteArray(abc)`,
		ResolveQBTuningParams("over1g-ssd", "4.1.9.1", "1_1_14", 16384, host))
	for _, want := range []string{
		"[BitTorrent]",
		`Session\AsyncIOThreadsCount=16`,
		`Session\SendBufferWatermark=32768`,
		`Downloads\DiskWriteCacheSize=4096`,
		`Queueing\QueueingEnabled=false`,
		`WebUI\CSRFProtection=false`,
		`WebUI\AuthSubnetWhitelist=127.0.0.1/32, 172.16.0.0/12`,
		`WebUI\AuthSubnetWhitelistEnabled=true`,
	} {
		if !strings.Contains(c41, want) {
			t.Fatalf("4.1.9.1 missing %q in:\n%s", want, c41)
		}
	}

	c43 := RenderQBConfigTuned("classic_pbkdf2", "4.3.9", opts, `WebUI\Password_PBKDF2="@ByteArray(x:y)"`,
		ResolveQBTuningParams("1g-hdd", "4.3.9", "v1.2.20", 32768, host))
	for _, want := range []string{
		`Session\AsyncIOThreadsCount=4`,
		`Session\SendBufferLowWatermark=3072`,
		`Session\SendBufferWatermark=10240`,
		`Session\SendBufferWatermarkFactor=150`,
		`Downloads\DiskWriteCacheSize=4096`,
		`Queueing\QueueingEnabled=false`,
		`WebUI\AuthSubnetWhitelistEnabled=true`,
	} {
		if !strings.Contains(c43, want) {
			t.Fatalf("4.3.9 missing %q in:\n%s", want, c43)
		}
	}

	c52 := RenderQBConfigTuned("modern_pbkdf2", "5.2.4", opts, `WebUI\Password_PBKDF2="@ByteArray(x:y)"`,
		ResolveQBTuningParams("over1g-nvme", "5.2.4", "v2.0.16", 32768, host))
	for _, want := range []string{
		"MemoryWorkingSetLimit=4096",
		`Session\DiskCacheSize=4096`,
		`Session\QueueingSystemEnabled=false`,
		`Session\HashingThreadsCount=16`,
		`Session\DiskIOType=MMap`,
		`Session\ConnectionSpeed=500`,
		`Session\SocketSendBufferSize=0`,
		`Session\SocketReceiveBufferSize=0`,
		`WebUI\AuthSubnetWhitelist=127.0.0.1/32, 172.16.0.0/12`,
	} {
		if !strings.Contains(c52, want) {
			t.Fatalf("5.2.4 missing %q in:\n%s", want, c52)
		}
	}

	c53 := RenderQBConfigTuned("modern_pbkdf2", "5.3.1", opts, `WebUI\Password_PBKDF2="@ByteArray(x:y)"`,
		ResolveQBTuningParams("over1g-ssd", "5.3.1", "v1.2.20", 32768, host))
	for _, want := range []string{
		"[WebUI]\nEnabled=true\nPort=18080\nUsername=admin\nPassword_PBKDF2=",
		"CSRFProtection=false",
		"AuthSubnetWhitelist=127.0.0.1/32, 172.16.0.0/12",
		"AuthSubnetWhitelistEnabled=true",
		`Session\DiskCacheSize=4096`,
	} {
		if !strings.Contains(c53, want) {
			t.Fatalf("5.3.1 missing %q in:\n%s", want, c53)
		}
	}
}

func TestRenderSeedboxSysctl(t *testing.T) {
	hdd := RenderSeedboxSysctl(32768, 1000, "hdd", true, []int{18080, 45000, 18080})
	for _, want := range []string{
		"vm.dirty_background_ratio=5",
		"vm.dirty_ratio=30",
		"vm.dirty_expire_centisecs=1000",
		"vm.dirty_writeback_centisecs=100",
		"vm.swappiness=10",
		"net.core.rmem_max=33554432",
		"net.core.netdev_max_backlog=16384",
		"net.ipv4.ip_local_reserved_ports=18080,45000",
		"net.core.default_qdisc=fq",
		"net.ipv4.tcp_congestion_control=bbr",
	} {
		if !strings.Contains(hdd, want) {
			t.Fatalf("HDD sysctl missing %q in:\n%s", want, hdd)
		}
	}

	nvme := RenderSeedboxSysctl(32768, 10000, "nvme", false, nil)
	for _, want := range []string{
		"vm.dirty_background_ratio=10",
		"vm.dirty_expire_centisecs=2000",
		"net.core.rmem_max=67108864",
		"net.core.netdev_max_backlog=32768",
		"# skipped unavailable congestion control: net.ipv4.tcp_congestion_control=bbr",
	} {
		if !strings.Contains(nvme, want) {
			t.Fatalf("NVMe sysctl missing %q in:\n%s", want, nvme)
		}
	}
}

func TestPickDiskScheduler(t *testing.T) {
	if got := pickDiskScheduler("nvme0n1", "[mq-deadline] kyber none", "0"); got != "none" {
		t.Fatalf("nvme got %q, want none", got)
	}
	if got := pickDiskScheduler("sda", "none [mq-deadline] kyber", "0"); got != "kyber" {
		t.Fatalf("ssd got %q, want kyber", got)
	}
	if got := pickDiskScheduler("sda", "none [mq-deadline]", "0"); got != "mq-deadline" {
		t.Fatalf("ssd fallback got %q, want mq-deadline", got)
	}
	if got := pickDiskScheduler("sdb", "none mq-deadline [bfq]", "1"); got != "mq-deadline" {
		t.Fatalf("hdd got %q, want mq-deadline", got)
	}
}
