package disk

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// StoragePool represents a ZFS pool or Btrfs filesystem summary.
type StoragePool struct {
	Type   string `json:"type"` // zfs | btrfs
	Name   string `json:"name"`
	Size   uint64 `json:"size_bytes"`
	Alloc  uint64 `json:"alloc_bytes"`
	Free   uint64 `json:"free_bytes"`
	Health string `json:"health"`
}

// PoolSnapshot represents a ZFS/Btrfs snapshot.
type PoolSnapshot struct {
	Type    string `json:"type"`
	Dataset string `json:"dataset"`
	Name    string `json:"name"`
	Used    string `json:"used"`
	Created string `json:"created"`
}

var rePoolSnapName = regexp.MustCompile(`^[a-zA-Z0-9._:/@-]{1,128}$`)

// ParseZPoolList parses `zpool list -Hp -o name,size,alloc,free,health`.
func ParseZPoolList(raw string) []StoragePool {
	out := make([]StoragePool, 0)
	for _, ln := range strings.Split(strings.TrimSpace(raw), "\n") {
		fields := strings.Split(strings.TrimSpace(ln), "\t")
		if len(fields) < 5 {
			fields = strings.Fields(ln)
		}
		if len(fields) < 5 {
			continue
		}
		sz, _ := strconv.ParseUint(fields[1], 10, 64)
		al, _ := strconv.ParseUint(fields[2], 10, 64)
		fr, _ := strconv.ParseUint(fields[3], 10, 64)
		out = append(out, StoragePool{Type: "zfs", Name: fields[0], Size: sz, Alloc: al, Free: fr, Health: fields[4]})
	}
	return out
}

// ListPoolsAndSnapshots inspects ZFS pools/snapshots and Btrfs filesystems (graceful empty on hosts without them).
func ListPoolsAndSnapshots(ctx context.Context) ([]StoragePool, []PoolSnapshot) {
	pools := make([]StoragePool, 0)
	snaps := make([]PoolSnapshot, 0)
	if _, err := exec.LookPath("zpool"); err == nil {
		if b, zerr := exec.CommandContext(ctx, "zpool", "list", "-Hp", "-o", "name,size,alloc,free,health").Output(); zerr == nil {
			pools = append(pools, ParseZPoolList(string(b))...)
		}
	}
	if _, err := exec.LookPath("zfs"); err == nil {
		if b, serr := exec.CommandContext(ctx, "zfs", "list", "-Hpt", "snapshot", "-o", "name,used,creation").Output(); serr == nil {
			for _, ln := range strings.Split(strings.TrimSpace(string(b)), "\n") {
				f := strings.Split(strings.TrimSpace(ln), "\t")
				if len(f) >= 2 {
					ds, nm := f[0], f[0]
					if idx := strings.IndexByte(f[0], '@'); idx > 0 {
						ds, nm = f[0][:idx], f[0][idx+1:]
					}
					cr := ""
					if len(f) >= 3 {
						cr = f[2]
					}
					snaps = append(snaps, PoolSnapshot{Type: "zfs", Dataset: ds, Name: nm, Used: f[1], Created: cr})
				}
			}
		}
	}
	if _, err := exec.LookPath("btrfs"); err == nil {
		if b, berr := exec.CommandContext(ctx, "btrfs", "filesystem", "show").Output(); berr == nil {
			for _, ln := range strings.Split(string(b), "\n") {
				if strings.Contains(ln, "Label:") {
					pools = append(pools, StoragePool{Type: "btrfs", Name: strings.TrimSpace(ln), Health: "ONLINE"})
				}
			}
		}
	}
	return pools, snaps
}

// CreatePoolSnapshot creates a ZFS or Btrfs snapshot safely without shell interpolation.
func CreatePoolSnapshot(ctx context.Context, poolType, dataset, snapName string) (string, error) {
	if !rePoolSnapName.MatchString(dataset) || !rePoolSnapName.MatchString(snapName) {
		return "", errors.New("invalid dataset or snapshot name")
	}
	switch strings.ToLower(strings.TrimSpace(poolType)) {
	case "zfs":
		b, err := exec.CommandContext(ctx, "zfs", "snapshot", dataset+"@"+snapName).CombinedOutput()
		return string(b), err
	case "btrfs":
		dst := strings.TrimRight(dataset, "/") + "/.snapshots/" + snapName
		b, err := exec.CommandContext(ctx, "btrfs", "subvolume", "snapshot", "-r", dataset, dst).CombinedOutput()
		return string(b), err
	default:
		return "", fmt.Errorf("unsupported pool type: %s", poolType)
	}
}
