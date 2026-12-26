package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"panel/internal/agentcore/docker"
	"panel/internal/agentcore/process"
	"panel/internal/agentcore/traffic"
	"panel/internal/server/nodehub"
	"panel/internal/server/proxyhttp"
	"panel/internal/server/tgbot"
)

// initTGBot wires the two-way Telegram bot to Panel services (master mode only).
func (s *Server) initTGBot() {
	s.tgBot = tgbot.NewManager(
		func(timeout time.Duration) *http.Client { return proxyhttp.Client(s.st, timeout) },
		s.loadTGBotConfigs,
		func(c tgbot.Caller, command string, args []string, ok bool, detail string) {
			status := 200
			if !ok {
				status = 400
			}
			d, _ := json.Marshal(map[string]any{"args": args, "chat_id": c.ChatID, "tg_user_id": c.UserID, "error": detail})
			node := "local"
			if n := tgNodeArg(args); n != "" {
				node = n
			}
			s.st.WriteAudit("tg:"+strconv.FormatInt(c.UserID, 10), "telegram "+c.Username, "ops", node, "telegram_bot", "tg_"+command, strings.Join(args, " "), "telegram", "telegram-bot", status, 0, string(d))
		},
	)
	s.tgBot.ActionHandler = s.handleTGAction
	s.tgBot.Register(s.tgCommands()...)
	s.tgBot.Reload()
}

func (s *Server) handleTGAction(ctx context.Context, _ tgbot.Caller, data string) (string, error) {
	parts := strings.SplitN(data, ":", 4)
	if len(parts) != 4 || parts[0] != "act" {
		return "", errors.New("无效的快捷操作指令")
	}
	act, nodeID, target := parts[1], parts[2], parts[3]
	if act != "restart" {
		return "", fmt.Errorf("不支持的操作: %s", act)
	}
	n, err := s.resolveTGNode(nodeID)
	if err != nil {
		return "", err
	}
	if n.IsLocal {
		err = s.dm.ContainerAction(target, "restart")
	} else {
		err = s.tgForward(ctx, n.ID, http.MethodPost, "/api/v1/docker/containers/"+url.PathEscape(target)+"/restart", nil)
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("✅ 已在节点「%s」重启容器 %s", n.Name, target), nil
}

func (s *Server) reloadTGBot() {
	if s.tgBot != nil {
		go s.tgBot.Reload()
	}
}

func (s *Server) loadTGBotConfigs() []tgbot.BotConfig {
	chans, err := s.notifySvc.TelegramBotChannels()
	if err != nil {
		return nil
	}
	out := make([]tgbot.BotConfig, 0, len(chans))
	for _, c := range chans {
		out = append(out, tgbot.BotConfig{
			Token:      c.Token,
			Endpoint:   c.Endpoint,
			ChatIDs:    tgbot.ParseIDs(c.ChatID),
			UserIDs:    tgbot.ParseIDs(c.AllowedUserIDs),
			AllowWrite: c.AllowWrite,
		})
	}
	return out
}

// tgNodeArg extracts an "@node" argument if present.
func tgNodeArg(args []string) string {
	for _, a := range args {
		if strings.HasPrefix(a, "@") && len(a) > 1 {
			return a[1:]
		}
	}
	return ""
}

// tgSplitArgs separates positional args from an optional "@node" selector.
func tgSplitArgs(args []string) (pos []string, node string) {
	for _, a := range args {
		if strings.HasPrefix(a, "@") && len(a) > 1 {
			node = a[1:]
			continue
		}
		pos = append(pos, a)
	}
	return pos, node
}

// resolveTGNode maps a node selector (id, name, or 1-based index from /nodes) to a node.
func (s *Server) resolveTGNode(sel string) (nodehub.NodeInfo, error) {
	nodes, err := s.hub.ListNodes()
	if err != nil {
		return nodehub.NodeInfo{}, err
	}
	sel = strings.TrimSpace(sel)
	if sel == "" || strings.EqualFold(sel, "local") {
		for _, n := range nodes {
			if n.IsLocal {
				return n, nil
			}
		}
		return nodehub.NodeInfo{ID: "local", Name: "local", IsLocal: true, Status: "online"}, nil
	}
	if idx, err := strconv.Atoi(sel); err == nil && idx >= 1 && idx <= len(nodes) {
		return nodes[idx-1], nil
	}
	var partial []nodehub.NodeInfo
	for _, n := range nodes {
		if n.ID == sel || strings.EqualFold(n.Name, sel) {
			return n, nil
		}
		if strings.Contains(strings.ToLower(n.Name), strings.ToLower(sel)) {
			partial = append(partial, n)
		}
	}
	if len(partial) == 1 {
		return partial[0], nil
	}
	if len(partial) > 1 {
		return nodehub.NodeInfo{}, fmt.Errorf("节点 %q 匹配到多个，请使用更精确的名称或序号", sel)
	}
	return nodehub.NodeInfo{}, fmt.Errorf("未找到节点 %q（发送 /nodes 查看序号）", sel)
}

// tgForward calls an agent API on a remote node and decodes the standard {code,data,message} envelope.
func (s *Server) tgForward(ctx context.Context, nodeID, method, path string, out any) error {
	resp, err := s.hub.ForwardWithOptions(ctx, nodeID, method, path, nil, nil, 30*time.Second)
	if err != nil {
		return err
	}
	if resp.Error != "" {
		return errors.New(resp.Error)
	}
	var env struct {
		Code    int             `json:"code"`
		Data    json.RawMessage `json:"data"`
		Message string          `json:"message"`
	}
	if err := json.Unmarshal(resp.Body, &env); err != nil {
		if resp.Status >= 400 {
			return fmt.Errorf("节点返回 HTTP %d", resp.Status)
		}
		return err
	}
	if env.Code != 0 || resp.Status >= 400 {
		if env.Message == "" {
			env.Message = fmt.Sprintf("HTTP %d", resp.Status)
		}
		return errors.New(env.Message)
	}
	if out != nil && len(env.Data) > 0 {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}

func tgPct(v float64) string { return strconv.FormatFloat(v, 'f', 0, 64) + "%" }

func tgBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

func tgStatusIcon(status string) string {
	switch status {
	case "online", "running", "up":
		return "🟢"
	case "offline", "exited", "dead", "down":
		return "🔴"
	default:
		return "🟡"
	}
}

func (s *Server) tgCommands() []tgbot.Command {
	containerCmd := func(action, desc string) tgbot.Command {
		return tgbot.Command{
			Name:  action,
			Desc:  desc,
			Usage: "<容器名> [@节点]",
			Write: true,
			Prepare: func(args []string) (string, error) {
				pos, nodeSel := tgSplitArgs(args)
				if len(pos) != 1 {
					return "", errors.New("请指定一个容器名")
				}
				n, err := s.resolveTGNode(nodeSel)
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("在节点「%s」上 %s 容器 %s ?", n.Name, action, pos[0]), nil
			},
			Run: func(ctx context.Context, _ tgbot.Caller, args []string) (string, error) {
				pos, nodeSel := tgSplitArgs(args)
				if len(pos) != 1 {
					return "", errors.New("请指定一个容器名")
				}
				n, err := s.resolveTGNode(nodeSel)
				if err != nil {
					return "", err
				}
				if n.IsLocal {
					err = s.dm.ContainerAction(pos[0], action)
				} else {
					err = s.tgForward(ctx, n.ID, http.MethodPost, "/api/v1/docker/containers/"+url.PathEscape(pos[0])+"/"+action, nil)
				}
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("✅ 节点「%s」容器 %s 已 %s", n.Name, pos[0], action), nil
			},
		}
	}

	return []tgbot.Command{
		{
			Name: "status",
			Desc: "全部节点资源概览",
			Run: func(ctx context.Context, _ tgbot.Caller, _ []string) (string, error) {
				nodes, err := s.hub.ListNodes()
				if err != nil {
					return "", err
				}
				stats := map[string]nodehub.NodeMetricSnapshot{}
				for _, st := range s.hub.NodeStats() {
					stats[st.NodeID] = st
				}
				ov := s.mc.Overview()
				online := 0
				var b strings.Builder
				for _, n := range nodes {
					if n.IsLocal || n.Status == "online" {
						online++
					}
				}
				fmt.Fprintf(&b, "📊 Panel 状态 · 在线 %d/%d\n\n", online, len(nodes))
				for i, n := range nodes {
					if n.IsLocal {
						fmt.Fprintf(&b, "%d. 🟢 %s (本机)\n   CPU %s · 内存 %s · 磁盘 %s · 负载 %.2f · 运行 %s\n",
							i+1, n.Name, tgPct(ov.Latest.CPUPct), tgPct(ov.Latest.MemPct), tgPct(ov.DiskPct), ov.Latest.Load1, ov.UptimeText)
						continue
					}
					st, ok := stats[n.ID]
					if n.Status != "online" || !ok {
						fmt.Fprintf(&b, "%d. %s %s · %s\n", i+1, tgStatusIcon(n.Status), n.Name, n.Status)
						continue
					}
					fmt.Fprintf(&b, "%d. 🟢 %s\n   CPU %s · 内存 %s · 磁盘 %s · 负载 %.2f\n",
						i+1, n.Name, tgPct(st.CPUPct), tgPct(st.MemPct), tgPct(st.DiskPct), st.Load1)
				}
				return b.String(), nil
			},
		},
		{
			Name: "nodes",
			Desc: "节点列表与序号",
			Run: func(ctx context.Context, _ tgbot.Caller, _ []string) (string, error) {
				nodes, err := s.hub.ListNodes()
				if err != nil {
					return "", err
				}
				var b strings.Builder
				b.WriteString("🖥 节点列表（命令中可用 @序号 / @名称 指定节点）\n\n")
				for i, n := range nodes {
					status := n.Status
					if n.IsLocal {
						status = "online"
					}
					extra := ""
					if n.PublicIP != "" {
						extra += " · " + n.PublicIP
					}
					if !n.IsLocal && n.LatencyMs > 0 {
						extra += fmt.Sprintf(" · %dms", n.LatencyMs)
					}
					fmt.Fprintf(&b, "%d. %s %s%s\n", i+1, tgStatusIcon(status), n.Name, extra)
				}
				return b.String(), nil
			},
		},
		{
			Name:  "traffic",
			Desc:  "本周期流量使用",
			Usage: "[@节点]",
			Run: func(ctx context.Context, _ tgbot.Caller, args []string) (string, error) {
				_, nodeSel := tgSplitArgs(args)
				n, err := s.resolveTGNode(nodeSel)
				if err != nil {
					return "", err
				}
				var sum traffic.Summary
				if n.IsLocal {
					sum = s.trf.Summary()
				} else if err := s.tgForward(ctx, n.ID, http.MethodGet, "/api/v1/network/traffic", &sum); err != nil {
					return "", err
				}
				var b strings.Builder
				fmt.Fprintf(&b, "📶 %s 流量 (%s ~ %s)\n", n.Name, sum.CycleStart, sum.CycleEnd)
				fmt.Fprintf(&b, "↓ 入站 %s\n↑ 出站 %s\n计费 %s", tgBytes(sum.RxBytes), tgBytes(sum.TxBytes), tgBytes(sum.CountedBytes))
				if sum.LimitBytes > 0 {
					fmt.Fprintf(&b, " / %s (%.1f%%)", tgBytes(sum.LimitBytes), sum.UsedPct)
					if sum.QuotaExceeded {
						b.WriteString("\n⚠️ 已触发配额保护")
					}
				} else {
					b.WriteString(" / ∞")
				}
				return b.String(), nil
			},
		},
		{
			Name:  "containers",
			Desc:  "容器列表",
			Usage: "[@节点]",
			Run: func(ctx context.Context, _ tgbot.Caller, args []string) (string, error) {
				_, nodeSel := tgSplitArgs(args)
				n, err := s.resolveTGNode(nodeSel)
				if err != nil {
					return "", err
				}
				var list []docker.ContainerSummary
				if n.IsLocal {
					if !s.dm.Available() {
						return "该节点未安装 Docker", nil
					}
					list, err = s.dm.ListContainers()
					if err != nil {
						return "", err
					}
				} else {
					var resp struct {
						Installed bool                      `json:"installed"`
						Items     []docker.ContainerSummary `json:"items"`
					}
					if err := s.tgForward(ctx, n.ID, http.MethodGet, "/api/v1/docker/containers", &resp); err != nil {
						return "", err
					}
					if !resp.Installed {
						return "该节点未安装 Docker", nil
					}
					list = resp.Items
				}
				if len(list) == 0 {
					return "「" + n.Name + "」没有容器", nil
				}
				running := 0
				var b strings.Builder
				for _, c := range list {
					if c.State == "running" {
						running++
					}
				}
				fmt.Fprintf(&b, "🐳 %s 容器 · 运行 %d/%d\n\n", n.Name, running, len(list))
				for _, c := range list {
					fmt.Fprintf(&b, "%s %s · %s\n", tgStatusIcon(c.State), c.Name, c.Status)
				}
				return b.String(), nil
			},
		},
		{
			Name:  "alerts",
			Desc:  "最近告警事件",
			Usage: "[条数, 默认10]",
			Run: func(ctx context.Context, _ tgbot.Caller, args []string) (string, error) {
				limit := 10
				if len(args) > 0 {
					if v, err := strconv.Atoi(args[0]); err == nil && v > 0 && v <= 30 {
						limit = v
					}
				}
				rows, err := s.st.DB.QueryContext(ctx, `SELECT node_id, level, title, created_at FROM alert_events ORDER BY created_at DESC LIMIT ?`, limit)
				if err != nil {
					return "", err
				}
				defer rows.Close()
				var b strings.Builder
				cnt := 0
				for rows.Next() {
					var nodeID, level, title string
					var ts int64
					if rows.Scan(&nodeID, &level, &title, &ts) != nil {
						continue
					}
					icon := "🟡"
					if level == "critical" {
						icon = "🔴"
					} else if level == "info" || level == "recovered" {
						icon = "🟢"
					}
					fmt.Fprintf(&b, "%s %s [%s] %s\n", icon, time.Unix(ts, 0).Format("01-02 15:04"), nodeID, title)
					cnt++
				}
				if cnt == 0 {
					return "✅ 暂无告警事件", nil
				}
				return fmt.Sprintf("🔔 最近 %d 条告警\n\n", cnt) + b.String(), nil
			},
		},
		containerCmd("restart", "重启容器"),
		containerCmd("start", "启动容器"),
		containerCmd("stop", "停止容器"),
		{
			Name:  "service",
			Desc:  "systemd 服务 start/stop/restart",
			Usage: "<start|stop|restart> <服务名> [@节点]",
			Write: true,
			Prepare: func(args []string) (string, error) {
				act, unit, n, err := s.tgServiceArgs(args)
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("在节点「%s」上 %s 服务 %s ?", n.Name, act, unit), nil
			},
			Run: func(ctx context.Context, _ tgbot.Caller, args []string) (string, error) {
				act, unit, n, err := s.tgServiceArgs(args)
				if err != nil {
					return "", err
				}
				if n.IsLocal {
					err = process.RunServiceAction(unit, act)
				} else {
					err = s.tgForward(ctx, n.ID, http.MethodPost, "/api/v1/services/"+url.PathEscape(unit)+"/"+act, nil)
				}
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("✅ 节点「%s」服务 %s 已 %s", n.Name, unit, act), nil
			},
		},
		{
			Name:  "cve",
			Desc:  "查询/触发 CVE 漏洞扫描",
			Usage: "[scan] [@节点]",
			Run: func(ctx context.Context, _ tgbot.Caller, args []string) (string, error) {
				pos, nodeSel := tgSplitArgs(args)
				doScan := len(pos) > 0 && strings.EqualFold(pos[0], "scan")
				n, err := s.resolveTGNode(nodeSel)
				if err != nil {
					return "", err
				}
				type cveSummary struct {
					PanelFindings     []any `json:"panel_findings"`
					OSFindings        []any `json:"os_findings"`
					UnpatchedFindings []any `json:"unpatched_findings"`
					SecurityUpdates   []any `json:"security_updates"`
					ScannedAt         int64 `json:"scanned_at"`
				}
				var sum cveSummary
				if n.IsLocal {
					var raw any
					if doScan {
						raw, err = s.cveSvc.ScanNow()
					} else {
						raw = s.cveSvc.Latest()
					}
					if err != nil {
						return "", err
					}
					b, _ := json.Marshal(raw)
					_ = json.Unmarshal(b, &sum)
				} else {
					method, path := http.MethodGet, "/api/v1/security/cve/latest"
					if doScan {
						method, path = http.MethodPost, "/api/v1/security/cve/scan"
					}
					if err := s.tgForward(ctx, n.ID, method, path, &sum); err != nil {
						return "", err
					}
				}
				when := "未扫描"
				if sum.ScannedAt > 0 {
					when = time.Unix(sum.ScannedAt, 0).Format("2006-01-02 15:04")
				}
				return fmt.Sprintf("🛡 %s CVE 汇总（%s）\n面板可修补: %d\n系统可修补: %d\n安全源待更新: %d\n暂无补丁高危: %d",
					n.Name, when, len(sum.PanelFindings), len(sum.OSFindings), len(sum.SecurityUpdates), len(sum.UnpatchedFindings)), nil
			},
		},
		{
			Name: "certs",
			Desc: "证书列表与到期倒计时",
			Run: func(ctx context.Context, _ tgbot.Caller, _ []string) (string, error) {
				rows, err := s.st.DB.QueryContext(ctx, `SELECT primary_domain, not_after, auto_renew FROM certificates ORDER BY not_after ASC LIMIT 20`)
				if err != nil {
					return "", err
				}
				defer rows.Close()
				now := time.Now().Unix()
				var b strings.Builder
				cnt := 0
				for rows.Next() {
					var dom string
					var na int64
					var ar int
					if rows.Scan(&dom, &na, &ar) != nil {
						continue
					}
					cnt++
					icon := "🟢"
					days := int((na - now) / 86400)
					if na == 0 {
						fmt.Fprintf(&b, "⚪ %s · 未知到期时间\n", dom)
						continue
					}
					if days <= 7 {
						icon = "🔴"
					} else if days <= 14 {
						icon = "🟡"
					}
					renewTag := ""
					if ar == 1 {
						renewTag = " · 自动续签"
					}
					fmt.Fprintf(&b, "%s %s · 剩 %d 天%s\n", icon, dom, days, renewTag)
				}
				if cnt == 0 {
					return "暂无 SSL 证书记录", nil
				}
				return fmt.Sprintf("🔐 SSL 证书 (%d)\n\n", cnt) + b.String(), nil
			},
		},
		{
			Name:  "backup",
			Desc:  "一键备份面板核心数据",
			Usage: "[panel]",
			Write: true,
			Prepare: func(_ []string) (string, error) {
				return "确认立即执行面板核心数据备份（panel.db + 证书）?", nil
			},
			Run: func(_ context.Context, _ tgbot.Caller, _ []string) (string, error) {
				err := s.executeBackup(backupRunReq{
					NodeID:    "local",
					Category:  "panel",
					Source:    "panel.db",
					Retention: 7,
				}, nil)
				if err != nil {
					return "", err
				}
				return "✅ 面板核心数据备份已完成并上传默认存储", nil
			},
		},
		{
			Name:  "ai",
			Desc:  "直接向 Panel AI 提问",
			Usage: "<问题>",
			Run: func(ctx context.Context, _ tgbot.Caller, args []string) (string, error) {
				q := strings.TrimSpace(strings.Join(args, " "))
				if q == "" {
					return "", errors.New("请输入问题，例如 /ai 帮我看下当前节点状态")
				}
				snap := s.buildInspectionSnapshot()
				sysPrompt := "你是 Panel 运维助手，正在通过 Telegram 回复。请基于实时快照用简洁中文回答用户问题。"
				return s.aiSvc.Complete(ctx, "", sysPrompt, snap+"\n用户问题: "+q)
			},
		},
	}
}

// tgServiceArgs validates /service arguments and blocks actions that could lock the operator out.
func (s *Server) tgServiceArgs(args []string) (action, unit string, node nodehub.NodeInfo, err error) {
	pos, nodeSel := tgSplitArgs(args)
	if len(pos) != 2 {
		return "", "", node, errors.New("参数错误")
	}
	action, unit = strings.ToLower(pos[0]), pos[1]
	switch action {
	case "start", "stop", "restart":
	default:
		return "", "", node, errors.New("仅支持 start / stop / restart")
	}
	if err := process.ValidateUnitName(unit); err != nil {
		return "", "", node, err
	}
	if action == "stop" && isLockoutUnit(unit) {
		return "", "", node, fmt.Errorf("为防止失联，禁止通过 Bot 停止 %s", unit)
	}
	node, err = s.resolveTGNode(nodeSel)
	return action, unit, node, err
}

func isLockoutUnit(unit string) bool {
	u := strings.TrimSuffix(strings.ToLower(unit), ".service")
	switch u {
	case "panel-server", "panel-agent", "panel", "sshd", "ssh", "networking", "systemd-networkd", "networkmanager", "docker", "containerd":
		return true
	}
	return false
}
