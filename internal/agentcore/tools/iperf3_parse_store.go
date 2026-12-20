package tools

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type rawIperf3JSON struct {
	Error     string `json:"error"`
	Intervals []struct {
		Sum struct {
			Start         float64 `json:"start"`
			End           float64 `json:"end"`
			Seconds       float64 `json:"seconds"`
			Bytes         uint64  `json:"bytes"`
			BitsPerSecond float64 `json:"bits_per_second"`
			Retransmits   int     `json:"retransmits"`
			JitterMs      float64 `json:"jitter_ms"`
			LostPackets   int     `json:"lost_packets"`
			Packets       int     `json:"packets"`
			LostPercent   float64 `json:"lost_percent"`
		} `json:"sum"`
	} `json:"intervals"`
	End struct {
		SumSent *struct {
			Seconds       float64 `json:"seconds"`
			Bytes         uint64  `json:"bytes"`
			BitsPerSecond float64 `json:"bits_per_second"`
			Retransmits   int     `json:"retransmits"`
			JitterMs      float64 `json:"jitter_ms"`
			LostPackets   int     `json:"lost_packets"`
			Packets       int     `json:"packets"`
			LostPercent   float64 `json:"lost_percent"`
		} `json:"sum_sent"`
		SumReceived *struct {
			Seconds       float64 `json:"seconds"`
			Bytes         uint64  `json:"bytes"`
			BitsPerSecond float64 `json:"bits_per_second"`
			JitterMs      float64 `json:"jitter_ms"`
			LostPackets   int     `json:"lost_packets"`
			Packets       int     `json:"packets"`
			LostPercent   float64 `json:"lost_percent"`
		} `json:"sum_received"`
		Sum *struct {
			Seconds       float64 `json:"seconds"`
			Bytes         uint64  `json:"bytes"`
			BitsPerSecond float64 `json:"bits_per_second"`
			Retransmits   int     `json:"retransmits"`
			JitterMs      float64 `json:"jitter_ms"`
			LostPackets   int     `json:"lost_packets"`
			Packets       int     `json:"packets"`
			LostPercent   float64 `json:"lost_percent"`
		} `json:"sum"`
	} `json:"end"`
}

func friendlyIperf3Error(errMsg string) string {
	low := strings.ToLower(errMsg)
	switch {
	case strings.Contains(low, "unable to connect") || strings.Contains(low, "connection refused") || strings.Contains(low, "no route to host") || strings.Contains(low, "timed out"):
		return errMsg + "（请确认对端已开启 iperf3 服务且防火墙放行对应端口）"
	default:
		return errMsg
	}
}

// ParseIperf3PhaseJSON parses the JSON output produced by `iperf3 -J`.
func ParseIperf3PhaseJSON(phase, protocol string, raw []byte) Iperf3PhaseResult {
	res := Iperf3PhaseResult{
		Phase:    phase,
		Protocol: protocol,
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		res.Error = "iperf3 returned empty JSON output"
		return res
	}
	var doc rawIperf3JSON
	if err := json.Unmarshal(trimmed, &doc); err != nil {
		res.Error = fmt.Sprintf("invalid iperf3 JSON output: %v", err)
		return res
	}
	if strings.TrimSpace(doc.Error) != "" {
		res.Error = friendlyIperf3Error(strings.TrimSpace(doc.Error))
		return res
	}

	if len(doc.Intervals) > 0 {
		res.Intervals = make([]Iperf3Interval, 0, len(doc.Intervals))
		for _, iv := range doc.Intervals {
			res.Intervals = append(res.Intervals, Iperf3Interval{
				Start:         iv.Sum.Start,
				End:           iv.Sum.End,
				Seconds:       iv.Sum.Seconds,
				Bytes:         iv.Sum.Bytes,
				BitsPerSecond: iv.Sum.BitsPerSecond,
				Retransmits:   iv.Sum.Retransmits,
				JitterMs:      iv.Sum.JitterMs,
				LostPackets:   iv.Sum.LostPackets,
				Packets:       iv.Sum.Packets,
				LostPercent:   iv.Sum.LostPercent,
			})
		}
	}

	if doc.End.SumSent != nil {
		res.SenderBPS = doc.End.SumSent.BitsPerSecond
		res.Bytes = doc.End.SumSent.Bytes
		res.DurationSec = doc.End.SumSent.Seconds
		res.Retransmits = doc.End.SumSent.Retransmits
		if doc.End.SumSent.Packets > 0 {
			res.JitterMs = doc.End.SumSent.JitterMs
			res.LostPackets = doc.End.SumSent.LostPackets
			res.Packets = doc.End.SumSent.Packets
			res.LostPercent = doc.End.SumSent.LostPercent
		}
	}
	if doc.End.SumReceived != nil {
		res.ReceiverBPS = doc.End.SumReceived.BitsPerSecond
		if doc.End.SumReceived.Bytes > 0 {
			res.Bytes = doc.End.SumReceived.Bytes
		}
		if doc.End.SumReceived.Seconds > 0 {
			res.DurationSec = doc.End.SumReceived.Seconds
		}
		if doc.End.SumReceived.Packets > 0 || doc.End.SumReceived.JitterMs > 0 {
			res.JitterMs = doc.End.SumReceived.JitterMs
			res.LostPackets = doc.End.SumReceived.LostPackets
			res.Packets = doc.End.SumReceived.Packets
			res.LostPercent = doc.End.SumReceived.LostPercent
		}
	}
	if doc.End.Sum != nil {
		if res.SenderBPS == 0 {
			res.SenderBPS = doc.End.Sum.BitsPerSecond
		}
		if res.ReceiverBPS == 0 {
			res.ReceiverBPS = doc.End.Sum.BitsPerSecond
		}
		if res.Bytes == 0 {
			res.Bytes = doc.End.Sum.Bytes
		}
		if res.DurationSec == 0 {
			res.DurationSec = doc.End.Sum.Seconds
		}
		if res.Retransmits == 0 {
			res.Retransmits = doc.End.Sum.Retransmits
		}
		if res.Packets == 0 && (doc.End.Sum.Packets > 0 || doc.End.Sum.JitterMs > 0) {
			res.JitterMs = doc.End.Sum.JitterMs
			res.LostPackets = doc.End.Sum.LostPackets
			res.Packets = doc.End.Sum.Packets
			res.LostPercent = doc.End.Sum.LostPercent
		}
	}
	return res
}

// FormatBitrate formats bits-per-second into a readable Gbps/Mbps/Kbps/bps string.
func FormatBitrate(bps float64) string {
	if bps <= 0 {
		return "0 bps"
	}
	switch {
	case bps >= 1e9:
		return fmt.Sprintf("%.2f Gbps", bps/1e9)
	case bps >= 1e6:
		return fmt.Sprintf("%.2f Mbps", bps/1e6)
	case bps >= 1e3:
		return fmt.Sprintf("%.1f Kbps", bps/1e3)
	default:
		return fmt.Sprintf("%.0f bps", bps)
	}
}

func phaseBestBPS(p *Iperf3PhaseResult) float64 {
	if p == nil {
		return 0
	}
	if p.ReceiverBPS > 0 {
		return p.ReceiverBPS
	}
	return p.SenderBPS
}

// BuildIperf3Result parses all bundled phase artifacts and builds summary + status.
func BuildIperf3Result(opts Iperf3Options, files map[string][]byte, cancelled bool) (status string, summary Iperf3Summary, result Iperf3Result, errMsg string) {
	summary = Iperf3Summary{
		Protocol:  opts.Protocol,
		Direction: opts.Direction,
	}

	parsePhase := func(phase string) *Iperf3PhaseResult {
		rawJSON := files[phase+".json"]
		rawErr := strings.TrimSpace(CleanTerminalText(string(files[phase+".err"])))
		var parsed Iperf3PhaseResult
		if len(bytes.TrimSpace(rawJSON)) > 0 {
			parsed = ParseIperf3PhaseJSON(phase, opts.Protocol, rawJSON)
		} else if rawErr != "" {
			parsed = Iperf3PhaseResult{
				Phase:    phase,
				Protocol: opts.Protocol,
				Error:    friendlyIperf3Error(rawErr),
			}
		} else {
			parsed = Iperf3PhaseResult{
				Phase:    phase,
				Protocol: opts.Protocol,
				Error:    phase + " produced no output",
			}
		}
		if parsed.Error != "" {
			if result.RawErrors == nil {
				result.RawErrors = make(map[string]string)
			}
			result.RawErrors[phase] = parsed.Error
		}
		return &parsed
	}

	var okPhases int
	var totalPhases int
	var phaseErrs []string

	if opts.Direction == "upload" || opts.Direction == "both" {
		totalPhases++
		up := parsePhase("upload")
		result.Upload = up
		if up.Error == "" {
			okPhases++
			summary.UploadBPS = phaseBestBPS(up)
			summary.UploadBytes = up.Bytes
			summary.Retransmits += up.Retransmits
			summary.JitterMs = up.JitterMs
			summary.LostPercent = up.LostPercent
		} else {
			phaseErrs = append(phaseErrs, "上行: "+up.Error)
		}
	}

	if opts.Direction == "download" || opts.Direction == "both" {
		totalPhases++
		down := parsePhase("download")
		result.Download = down
		if down.Error == "" {
			okPhases++
			summary.DownloadBPS = phaseBestBPS(down)
			summary.DownloadBytes = down.Bytes
			summary.Retransmits += down.Retransmits
			if down.JitterMs > summary.JitterMs {
				summary.JitterMs = down.JitterMs
			}
			if down.LostPercent > summary.LostPercent {
				summary.LostPercent = down.LostPercent
			}
		} else {
			phaseErrs = append(phaseErrs, "下行: "+down.Error)
		}
	}

	switch {
	case cancelled:
		status = "cancelled"
		errMsg = "已手动停止测试"
	case okPhases == 0:
		status = "failed"
		if len(phaseErrs) > 0 {
			errMsg = strings.Join(phaseErrs, "; ")
		} else {
			errMsg = "iperf3 test failed"
		}
	case okPhases < totalPhases:
		status = "partial"
		errMsg = strings.Join(phaseErrs, "; ")
	default:
		status = "done"
	}

	var parts []string
	if summary.UploadBPS > 0 {
		parts = append(parts, "↑ "+FormatBitrate(summary.UploadBPS))
	}
	if summary.DownloadBPS > 0 {
		parts = append(parts, "↓ "+FormatBitrate(summary.DownloadBPS))
	}
	if len(parts) > 0 {
		summary.Headline = strings.Join(parts, " · ")
	} else if cancelled {
		summary.Headline = "已取消"
	} else {
		summary.Headline = "测试失败"
	}
	return status, summary, result, errMsg
}

// AcquireIperf3ServerLock prevents concurrent server toggle commands against the same target node.
func (m *Manager) AcquireIperf3ServerLock(targetKey string) (func(), bool) {
	m.ipfMu.Lock()
	defer m.ipfMu.Unlock()
	if m.ipfSrvBusy == nil {
		m.ipfSrvBusy = make(map[string]bool)
	}
	if m.ipfSrvBusy[targetKey] {
		return nil, false
	}
	m.ipfSrvBusy[targetKey] = true
	return func() {
		m.ipfMu.Lock()
		delete(m.ipfSrvBusy, targetKey)
		m.ipfMu.Unlock()
	}, true
}

// MarkInterruptedIperf3Runs marks stale running records from a previous process as failed.
func (m *Manager) MarkInterruptedIperf3Runs() {
	if m == nil || m.st == nil || m.st.DB == nil {
		return
	}
	now := time.Now().Unix()
	_, _ = m.st.DB.Exec(
		`UPDATE iperf3_runs SET status='failed', error_msg=CASE WHEN error_msg='' THEN 'interrupted by restart' ELSE error_msg END, finished_at=CASE WHEN finished_at=0 THEN ? ELSE finished_at END WHERE status='running'`,
		now,
	)
}

func (m *Manager) RegisterIperf3Cancel(runID, sourceKey string, cancel context.CancelFunc) bool {
	m.ipfMu.Lock()
	defer m.ipfMu.Unlock()
	for _, sk := range m.ipfSources {
		if sk == sourceKey {
			return false
		}
	}
	m.ipfCancels[runID] = cancel
	m.ipfSources[runID] = sourceKey
	return true
}

func (m *Manager) UnregisterIperf3Cancel(runID string) {
	m.ipfMu.Lock()
	defer m.ipfMu.Unlock()
	delete(m.ipfCancels, runID)
	delete(m.ipfSources, runID)
}

func (m *Manager) CancelIperf3Run(runID string) error {
	m.ipfMu.Lock()
	cancel, ok := m.ipfCancels[runID]
	m.ipfMu.Unlock()
	if !ok {
		var status string
		err := m.st.DB.QueryRow(`SELECT status FROM iperf3_runs WHERE id=?`, runID).Scan(&status)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrIperf3NotFound
		}
		if err != nil {
			return err
		}
		return errors.New("iperf3 test run is not currently running")
	}
	cancel()
	return nil
}

func (m *Manager) CreateIperf3Run(summary Iperf3RunSummary) error {
	optsB, _ := jsonMarshalBytes(summary.Options)
	sumB, _ := jsonMarshalBytes(summary.Summary)
	_, err := m.st.DB.Exec(
		`INSERT INTO iperf3_runs(id, task_id, source_type, source_id, source_name, source_host, peer_type, peer_id, peer_name, peer_host, peer_port, options_json, status, summary_json, started_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		summary.ID, summary.TaskID, summary.SourceType, summary.SourceID, summary.SourceName, summary.SourceHost,
		summary.PeerType, summary.PeerID, summary.PeerName, summary.PeerHost, summary.PeerPort,
		string(optsB), summary.Status, string(sumB), summary.StartedAt,
	)
	return err
}

func (m *Manager) UpdateIperf3TaskID(runID, taskID string) {
	_, _ = m.st.DB.Exec(`UPDATE iperf3_runs SET task_id=? WHERE id=?`, taskID, runID)
}

func (m *Manager) UpdateIperf3Live(runID, logTail string) {
	if len(logTail) > iperf3MaxLogTail {
		logTail = logTail[len(logTail)-iperf3MaxLogTail:]
	}
	_, _ = m.st.DB.Exec(`UPDATE iperf3_runs SET log_text=? WHERE id=? AND status='running'`, logTail, runID)
}

func (m *Manager) FinishIperf3Run(
	runID, status string,
	summary Iperf3Summary,
	res *Iperf3Result,
	logTail, errMsg string,
	finishedAt, durationSec int64,
) error {
	if len(logTail) > iperf3MaxLogTail {
		logTail = logTail[len(logTail)-iperf3MaxLogTail:]
	}
	sumB, _ := jsonMarshalBytes(summary)
	resJSON := "{}"
	if res != nil {
		if b, err := jsonMarshalBytes(res); err == nil {
			resJSON = string(b)
		}
	}
	_, err := m.st.DB.Exec(
		`UPDATE iperf3_runs
		 SET status=?, summary_json=?, result_json=?, log_text=?, error_msg=?, finished_at=?, duration_sec=?
		 WHERE id=?`,
		status, string(sumB), resJSON, logTail, errMsg, finishedAt, durationSec, runID,
	)
	return err
}

func (m *Manager) ListIperf3Runs(limit int) ([]Iperf3RunSummary, error) {
	if limit <= 0 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}
	rows, err := m.st.DB.Query(
		`SELECT id, task_id, source_type, source_id, source_name, source_host, peer_type, peer_id, peer_name, peer_host, peer_port, options_json, status, summary_json, error_msg, started_at, finished_at, duration_sec
		 FROM iperf3_runs ORDER BY started_at DESC LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Iperf3RunSummary, 0)
	for rows.Next() {
		var r Iperf3RunSummary
		var optsRaw, sumRaw string
		if err := rows.Scan(
			&r.ID, &r.TaskID, &r.SourceType, &r.SourceID, &r.SourceName, &r.SourceHost,
			&r.PeerType, &r.PeerID, &r.PeerName, &r.PeerHost, &r.PeerPort,
			&optsRaw, &r.Status, &sumRaw, &r.ErrorMsg, &r.StartedAt, &r.FinishedAt, &r.DurationSec,
		); err != nil {
			continue
		}
		_ = jsonUnmarshalString(optsRaw, &r.Options)
		_ = jsonUnmarshalString(sumRaw, &r.Summary)
		out = append(out, r)
	}
	return out, nil
}

func (m *Manager) GetIperf3Run(id string) (Iperf3RunDetail, error) {
	var d Iperf3RunDetail
	var optsRaw, sumRaw, resRaw string
	err := m.st.DB.QueryRow(
		`SELECT id, task_id, source_type, source_id, source_name, source_host, peer_type, peer_id, peer_name, peer_host, peer_port, options_json, status, summary_json, result_json, log_text, error_msg, started_at, finished_at, duration_sec
		 FROM iperf3_runs WHERE id=?`,
		id,
	).Scan(
		&d.ID, &d.TaskID, &d.SourceType, &d.SourceID, &d.SourceName, &d.SourceHost,
		&d.PeerType, &d.PeerID, &d.PeerName, &d.PeerHost, &d.PeerPort,
		&optsRaw, &d.Status, &sumRaw, &resRaw, &d.LogText, &d.ErrorMsg, &d.StartedAt, &d.FinishedAt, &d.DurationSec,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Iperf3RunDetail{}, ErrIperf3NotFound
		}
		return Iperf3RunDetail{}, err
	}
	_ = jsonUnmarshalString(optsRaw, &d.Options)
	_ = jsonUnmarshalString(sumRaw, &d.Summary)
	if strings.TrimSpace(resRaw) != "" && strings.TrimSpace(resRaw) != "{}" {
		var res Iperf3Result
		if err := jsonUnmarshalString(resRaw, &res); err == nil {
			d.Result = &res
		}
	}
	return d, nil
}

func (m *Manager) DeleteIperf3Run(id string) error {
	var status string
	err := m.st.DB.QueryRow(`SELECT status FROM iperf3_runs WHERE id=?`, id).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrIperf3NotFound
	}
	if err != nil {
		return err
	}
	if status == "running" {
		return ErrIperf3Running
	}
	_, err = m.st.DB.Exec(`DELETE FROM iperf3_runs WHERE id=?`, id)
	return err
}
