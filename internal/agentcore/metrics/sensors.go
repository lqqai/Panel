package metrics

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// SensorReading represents a CPU/motherboard/NVMe temperature reading.
type SensorReading struct {
	Label string  `json:"label"`
	Chip  string  `json:"chip"`
	TempC float64 `json:"temp_c"`
}

// GPUInfo represents a GPU utilization and memory snapshot.
type GPUInfo struct {
	Index      int     `json:"index"`
	Name       string  `json:"name"`
	UtilPct    float64 `json:"util_pct"`
	MemUsedMB  float64 `json:"mem_used_mb"`
	MemTotalMB float64 `json:"mem_total_mb"`
	TempC      float64 `json:"temp_c"`
	PowerW     float64 `json:"power_w"`
}

// HardwareSnapshot bundles temperature sensors and GPU readings.
type HardwareSnapshot struct {
	Sensors []SensorReading `json:"sensors"`
	GPUs    []GPUInfo       `json:"gpus"`
	MaxTemp float64         `json:"max_temp_c"`
}

// CollectHardwareSnapshot gathers hwmon/thermal temperatures and NVIDIA/AMD GPU stats (Linux only, safe no-op otherwise).
func CollectHardwareSnapshot() HardwareSnapshot {
	snap := HardwareSnapshot{
		Sensors: []SensorReading{},
		GPUs:    []GPUInfo{},
	}
	if runtime.GOOS != "linux" {
		return snap
	}
	snap.Sensors = readLinuxSensors()
	snap.GPUs = readNvidiaGPUs()
	for _, s := range snap.Sensors {
		if s.TempC > snap.MaxTemp {
			snap.MaxTemp = s.TempC
		}
	}
	for _, g := range snap.GPUs {
		if g.TempC > snap.MaxTemp {
			snap.MaxTemp = g.TempC
		}
	}
	return snap
}

func readLinuxSensors() []SensorReading {
	out := make([]SensorReading, 0)
	hwmonDirs, _ := filepath.Glob("/sys/class/hwmon/hwmon*")
	for _, dir := range hwmonDirs {
		chipBytes, _ := os.ReadFile(filepath.Join(dir, "name"))
		chip := strings.TrimSpace(string(chipBytes))
		inputs, _ := filepath.Glob(filepath.Join(dir, "temp*_input"))
		for _, inp := range inputs {
			raw, err := os.ReadFile(inp)
			if err != nil {
				continue
			}
			mv, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
			if err != nil || mv <= 0 {
				continue
			}
			lblPath := strings.TrimSuffix(inp, "_input") + "_label"
			lblBytes, _ := os.ReadFile(lblPath)
			lbl := strings.TrimSpace(string(lblBytes))
			if lbl == "" {
				lbl = filepath.Base(inp)
			}
			out = append(out, SensorReading{
				Label: lbl,
				Chip:  chip,
				TempC: round1(mv / 1000.0),
			})
			if len(out) >= 24 {
				return out
			}
		}
	}
	if len(out) == 0 {
		zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
		for _, z := range zones {
			raw, err := os.ReadFile(filepath.Join(z, "temp"))
			if err != nil {
				continue
			}
			mv, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
			if err != nil || mv <= 0 {
				continue
			}
			typB, _ := os.ReadFile(filepath.Join(z, "type"))
			out = append(out, SensorReading{
				Label: strings.TrimSpace(string(typB)),
				Chip:  filepath.Base(z),
				TempC: round1(mv / 1000.0),
			})
		}
	}
	return out
}

func readNvidiaGPUs() []GPUInfo {
	if _, err := exec.LookPath("nvidia-smi"); err != nil {
		return []GPUInfo{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=index,name,utilization.gpu,memory.used,memory.total,temperature.gpu,power.draw", "--format=csv,noheader,nounits").Output()
	if err != nil {
		return []GPUInfo{}
	}
	return ParseNvidiaSMI(string(out))
}

// ParseNvidiaSMI parses CSV output from nvidia-smi.
func ParseNvidiaSMI(raw string) []GPUInfo {
	res := make([]GPUInfo, 0)
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cols := strings.Split(line, ",")
		if len(cols) < 6 {
			continue
		}
		idx, _ := strconv.Atoi(strings.TrimSpace(cols[0]))
		util, _ := strconv.ParseFloat(strings.TrimSpace(cols[2]), 64)
		memU, _ := strconv.ParseFloat(strings.TrimSpace(cols[3]), 64)
		memT, _ := strconv.ParseFloat(strings.TrimSpace(cols[4]), 64)
		temp, _ := strconv.ParseFloat(strings.TrimSpace(cols[5]), 64)
		var power float64
		if len(cols) >= 7 {
			power, _ = strconv.ParseFloat(strings.TrimSpace(cols[6]), 64)
		}
		res = append(res, GPUInfo{
			Index:      idx,
			Name:       strings.TrimSpace(cols[1]),
			UtilPct:    round1(util),
			MemUsedMB:  round1(memU),
			MemTotalMB: round1(memT),
			TempC:      round1(temp),
			PowerW:     round1(power),
		})
	}
	return res
}
