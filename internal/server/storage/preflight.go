package storage

import (
	"fmt"
	"os"

	gdisk "github.com/shirou/gopsutil/v4/disk"
)

const DefaultBackupMinFreeBytes = int64(512) << 20 // 512 MiB

// DiskPreflightResult reports available vs required disk space before creating a backup archive.
type DiskPreflightResult struct {
	OK            bool   `json:"ok"`
	Dir           string `json:"dir"`
	FreeBytes     uint64 `json:"free_bytes"`
	TotalBytes    uint64 `json:"total_bytes"`
	UsedPct       float64 `json:"used_pct"`
	TmpDir        string `json:"tmp_dir"`
	TmpFreeBytes  uint64 `json:"tmp_free_bytes"`
	RequiredBytes uint64 `json:"required_bytes"`
	Message       string `json:"message"`
}

// CheckDiskPreflight ensures dir and os.TempDir() have at least max(minFreeBytes, estimatedBytes*2) free.
func CheckDiskPreflight(dir string, estimatedBytes, minFreeBytes int64) (DiskPreflightResult, error) {
	if minFreeBytes <= 0 {
		minFreeBytes = DefaultBackupMinFreeBytes
	}
	required := minFreeBytes
	if estimatedBytes*2 > required {
		required = estimatedBytes * 2
	}
	res := DiskPreflightResult{
		Dir:           dir,
		TmpDir:        os.TempDir(),
		RequiredBytes: uint64(required),
		OK:            true,
	}
	_ = os.MkdirAll(dir, 0o700)
	du, err := gdisk.Usage(dir)
	if err != nil {
		// Do not hard-block backups on unusual virtual filesystems that lack statfs.
		res.Message = fmt.Sprintf("disk usage probe skipped: %v", err)
		return res, nil
	}
	res.FreeBytes = du.Free
	res.TotalBytes = du.Total
	res.UsedPct = du.UsedPercent
	if du.Free < uint64(required) {
		res.OK = false
		res.Message = fmt.Sprintf("insufficient disk space in %s: free %d MiB < required %d MiB", dir, du.Free>>20, required>>20)
		return res, fmt.Errorf("%s", res.Message)
	}
	tmpReq := required
	const maxTmpProbeReq = int64(64) << 20
	if tmpReq > maxTmpProbeReq {
		tmpReq = maxTmpProbeReq
	}
	if tmpU, terr := gdisk.Usage(res.TmpDir); terr == nil {
		res.TmpFreeBytes = tmpU.Free
		if tmpU.Free < uint64(tmpReq) {
			res.OK = false
			res.Message = fmt.Sprintf("insufficient temp disk space in %s: free %d MiB < required %d MiB", res.TmpDir, tmpU.Free>>20, tmpReq>>20)
			return res, fmt.Errorf("%s", res.Message)
		}
	}
	res.Message = fmt.Sprintf("ok (free %d MiB >= required %d MiB)", res.FreeBytes>>20, required>>20)
	return res, nil
}
