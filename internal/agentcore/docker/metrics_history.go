package docker

import (
	"strconv"
	"strings"
	"time"
)

// ContainerMetricPoint represents a historical resource usage sample for a container.
type ContainerMetricPoint struct {
	TS            int64   `json:"ts"`
	CPUPct        float64 `json:"cpu_pct"`
	MemUsedBytes  int64   `json:"mem_used_bytes"`
	MemLimitBytes int64   `json:"mem_limit_bytes"`
	MemPct        float64 `json:"mem_pct"`
	NetRxBytes    int64   `json:"net_rx_bytes"`
	NetTxBytes    int64   `json:"net_tx_bytes"`
}

func parsePctStr(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "%")), 64)
	return v
}

func parseHumanBytes(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	mult := float64(1)
	units := []struct {
		suf  string
		size float64
	}{
		{"GiB", 1024 * 1024 * 1024}, {"MiB", 1024 * 1024}, {"KiB", 1024},
		{"GB", 1e9}, {"MB", 1e6}, {"KB", 1e3},
		{"G", 1e9}, {"M", 1e6}, {"K", 1e3}, {"B", 1},
	}
	for _, u := range units {
		if strings.HasSuffix(s, u.suf) {
			mult = u.size
			s = strings.TrimSpace(strings.TrimSuffix(s, u.suf))
			break
		}
	}
	v, _ := strconv.ParseFloat(s, 64)
	return int64(v * mult)
}

func parseSlashPair(s string) (int64, int64) {
	parts := strings.SplitN(s, "/", 2)
	if len(parts) != 2 {
		return parseHumanBytes(s), 0
	}
	return parseHumanBytes(parts[0]), parseHumanBytes(parts[1])
}

// RecordContainerMetrics snapshots running container stats into container_metric_points.
func (m *Manager) RecordContainerMetrics(nodeID string) {
	if m == nil || m.st == nil || !m.Available() {
		return
	}
	if nodeID == "" {
		nodeID = "local"
	}
	stats, err := m.ContainerStats()
	if err != nil || len(stats) == 0 {
		return
	}
	now := time.Now().Unix()
	for _, s := range stats {
		cpuPct := parsePctStr(s.CPUPerc)
		memPct := parsePctStr(s.MemPerc)
		memUsed, memLim := parseSlashPair(s.MemUsage)
		netRx, netTx := parseSlashPair(s.NetIO)
		_, _ = m.st.DB.Exec(`INSERT INTO container_metric_points(node_id, container_id, container_name, cpu_pct, mem_used_bytes, mem_limit_bytes, mem_pct, net_rx_bytes, net_tx_bytes, ts) VALUES (?,?,?,?,?,?,?,?,?,?)`,
			nodeID, s.ID, s.Name, cpuPct, memUsed, memLim, memPct, netRx, netTx, now)
	}
}

// QueryContainerMetrics returns historical metrics for container id or name within the last hours.
func (m *Manager) QueryContainerMetrics(nodeID, idOrName string, hours int) ([]ContainerMetricPoint, error) {
	if hours <= 0 || hours > 168 {
		hours = 24
	}
	if nodeID == "" {
		nodeID = "local"
	}
	since := time.Now().Add(-time.Duration(hours) * time.Hour).Unix()
	rows, err := m.st.DB.Query(`SELECT ts, cpu_pct, mem_used_bytes, mem_limit_bytes, mem_pct, net_rx_bytes, net_tx_bytes
		FROM container_metric_points
		WHERE node_id=? AND (container_id=? OR container_name=? OR container_id LIKE ?) AND ts >= ?
		ORDER BY ts ASC LIMIT 720`, nodeID, idOrName, idOrName, idOrName+"%", since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ContainerMetricPoint, 0)
	for rows.Next() {
		var p ContainerMetricPoint
		if rows.Scan(&p.TS, &p.CPUPct, &p.MemUsedBytes, &p.MemLimitBytes, &p.MemPct, &p.NetRxBytes, &p.NetTxBytes) == nil {
			out = append(out, p)
		}
	}
	return out, nil
}
