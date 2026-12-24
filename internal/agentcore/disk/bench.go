package disk

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	gdisk "github.com/shirou/gopsutil/v4/disk"
)

type BenchRequest struct {
	Path   string `json:"path"`
	SizeMB int    `json:"size_mb"`
}

type BenchResult struct {
	Path            string  `json:"path"`
	Engine          string  `json:"engine"`
	SizeMB          int     `json:"size_mb"`
	DurationMs      int64   `json:"duration_ms"`
	SeqWriteMBs     float64 `json:"seq_write_mbs"`
	SeqReadMBs      float64 `json:"seq_read_mbs"`
	Rand4kReadMBs   float64 `json:"rand4k_read_mbs"`
	Rand4kReadIOPS  float64 `json:"rand4k_read_iops"`
	Rand4kWriteMBs  float64 `json:"rand4k_write_mbs"`
	Rand4kWriteIOPS float64 `json:"rand4k_write_iops"`
	Avg4kReadLatMs  float64 `json:"avg4k_read_lat_ms"`
	Avg4kWriteLatMs float64 `json:"avg4k_write_lat_ms"`
	TestedAt        int64   `json:"tested_at"`
}

var benchMu sync.Mutex

func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return math.Round(v*100) / 100
}

func round1(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return math.Round(v*10) / 10
}

func isVirtualBenchPath(cleanPath string) bool {
	p := filepath.ToSlash(cleanPath)
	if !strings.HasSuffix(p, "/") {
		p += "/"
	}
	for _, prefix := range []string{"/proc/", "/sys/", "/dev/", "/run/", "/snap/"} {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

func fillPseudoRandom(buf []byte, seed uint64) uint64 {
	x := seed
	if x == 0 {
		x = 0x9e3779b97f4a7c15
	}
	i := 0
	for ; i+8 <= len(buf); i += 8 {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		binary.LittleEndian.PutUint64(buf[i:i+8], x)
	}
	for ; i < len(buf); i++ {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		buf[i] = byte(x)
	}
	return x
}

func randHexShort() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func RunBenchmark(ctx context.Context, req BenchRequest) (BenchResult, error) {
	return runBenchmarkWithMin(ctx, req, 64)
}

func runBenchmarkWithMin(ctx context.Context, req BenchRequest, minSizeMB int) (BenchResult, error) {
	if !benchMu.TryLock() {
		return BenchResult{}, errors.New("a disk benchmark is already running on this node")
	}
	defer benchMu.Unlock()

	target := strings.TrimSpace(req.Path)
	if target == "" {
		target = "/"
	}
	target = filepath.Clean(target)
	if isVirtualBenchPath(target) {
		return BenchResult{}, fmt.Errorf("benchmark is not allowed on virtual filesystem path %q", target)
	}
	info, err := os.Stat(target)
	if err != nil {
		return BenchResult{}, fmt.Errorf("invalid benchmark path %q: %w", target, err)
	}
	if !info.IsDir() {
		return BenchResult{}, fmt.Errorf("benchmark path %q must be a directory", target)
	}

	sizeMB := req.SizeMB
	if sizeMB <= 0 {
		sizeMB = 256
	}
	if sizeMB < minSizeMB {
		sizeMB = minSizeMB
	}
	if sizeMB > 1024 {
		sizeMB = 1024
	}

	const reserveBytes = uint64(256 * 1024 * 1024)
	needBytes := uint64(sizeMB)*2*1024*1024 + reserveBytes
	if usage, uerr := gdisk.Usage(target); uerr == nil && usage.Free > 0 && usage.Free < needBytes {
		return BenchResult{}, fmt.Errorf("insufficient free disk space on %s (need at least %d MB free)", target, needBytes/(1024*1024))
	}

	tmpPath := filepath.Join(target, ".panel-disk-bench-"+randHexShort()+".tmp")
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		return BenchResult{}, fmt.Errorf("cannot create temp file in %s: %w", target, err)
	}
	defer func() {
		_ = f.Close()
		_ = os.Remove(tmpPath)
	}()

	startAll := time.Now()
	const blockSize = 1024 * 1024 // 1 MiB
	seqBuf := make([]byte, blockSize)
	seed := uint64(time.Now().UnixNano())
	seed = fillPseudoRandom(seqBuf, seed)

	// Phase 1: Sequential Write (1 MiB blocks + fsync)
	t0 := time.Now()
	for i := 0; i < sizeMB; i++ {
		if ctx.Err() != nil {
			return BenchResult{}, ctx.Err()
		}
		if _, err := f.Write(seqBuf); err != nil {
			return BenchResult{}, fmt.Errorf("sequential write failed: %w", err)
		}
	}
	if err := f.Sync(); err != nil {
		return BenchResult{}, fmt.Errorf("fsync after sequential write failed: %w", err)
	}
	seqWriteDur := time.Since(t0).Seconds()
	seqWriteMBs := float64(sizeMB) / math.Max(seqWriteDur, 0.0001)

	// Drop OS page cache before sequential read
	dropFilePageCache(f)

	// Phase 2: Sequential Read (1 MiB blocks)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return BenchResult{}, err
	}
	t0 = time.Now()
	var readBytes int64
	for {
		if ctx.Err() != nil {
			return BenchResult{}, ctx.Err()
		}
		n, rerr := f.Read(seqBuf)
		readBytes += int64(n)
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return BenchResult{}, fmt.Errorf("sequential read failed: %w", rerr)
		}
	}
	seqReadDur := time.Since(t0).Seconds()
	seqReadMBs := (float64(readBytes) / (1024 * 1024)) / math.Max(seqReadDur, 0.0001)

	// Drop OS page cache again before random 4K read
	dropFilePageCache(f)

	const block4k = 4096
	totalBlocks := int64(sizeMB) * 1024 * 1024 / block4k
	if totalBlocks < 1 {
		totalBlocks = 1
	}
	buf4k := make([]byte, block4k)
	seed = fillPseudoRandom(buf4k, seed)

	nextOffset := func() int64 {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		idx := int64(seed % uint64(totalBlocks))
		return idx * block4k
	}

	// Phase 3: Random 4K Read (up to 4096 ops or 2s, min 64 ops)
	const maxRandReadOps = 4096
	const minRandReadOps = 64
	t0 = time.Now()
	randReadOps := 0
	for randReadOps < maxRandReadOps {
		if ctx.Err() != nil {
			return BenchResult{}, ctx.Err()
		}
		if _, rerr := f.ReadAt(buf4k, nextOffset()); rerr != nil && rerr != io.EOF {
			return BenchResult{}, fmt.Errorf("random 4k read failed: %w", rerr)
		}
		randReadOps++
		if randReadOps >= minRandReadOps && time.Since(t0) >= 2*time.Second {
			break
		}
	}
	randReadDur := time.Since(t0).Seconds()
	rand4kReadIOPS := float64(randReadOps) / math.Max(randReadDur, 0.0001)
	rand4kReadMBs := (rand4kReadIOPS * block4k) / (1024 * 1024)
	avg4kReadLatMs := (randReadDur * 1000) / float64(randReadOps)

	// Phase 4: Random 4K Write (up to 512 ops or 2s, min 32 ops; fsync every 8 ops + final)
	const maxRandWriteOps = 512
	const minRandWriteOps = 32
	t0 = time.Now()
	randWriteOps := 0
	for randWriteOps < maxRandWriteOps {
		if ctx.Err() != nil {
			return BenchResult{}, ctx.Err()
		}
		if _, werr := f.WriteAt(buf4k, nextOffset()); werr != nil {
			return BenchResult{}, fmt.Errorf("random 4k write failed: %w", werr)
		}
		randWriteOps++
		if randWriteOps%8 == 0 {
			_ = f.Sync()
		}
		if randWriteOps >= minRandWriteOps && time.Since(t0) >= 2*time.Second {
			break
		}
	}
	_ = f.Sync()
	randWriteDur := time.Since(t0).Seconds()
	rand4kWriteIOPS := float64(randWriteOps) / math.Max(randWriteDur, 0.0001)
	rand4kWriteMBs := (rand4kWriteIOPS * block4k) / (1024 * 1024)
	avg4kWriteLatMs := (randWriteDur * 1000) / float64(randWriteOps)

	return BenchResult{
		Path:            target,
		Engine:          "builtin",
		SizeMB:          sizeMB,
		DurationMs:      time.Since(startAll).Milliseconds(),
		SeqWriteMBs:     round2(seqWriteMBs),
		SeqReadMBs:      round2(seqReadMBs),
		Rand4kReadMBs:   round2(rand4kReadMBs),
		Rand4kReadIOPS:  round1(rand4kReadIOPS),
		Rand4kWriteMBs:  round2(rand4kWriteMBs),
		Rand4kWriteIOPS: round1(rand4kWriteIOPS),
		Avg4kReadLatMs:  round2(avg4kReadLatMs),
		Avg4kWriteLatMs: round2(avg4kWriteLatMs),
		TestedAt:        time.Now().Unix(),
	}, nil
}
