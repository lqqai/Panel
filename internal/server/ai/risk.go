package ai

import (
	"regexp"
	"strings"
)

// CommandRisk describes the server-side risk assessment for an AI-proposed shell command.
type CommandRisk struct {
	Level            string   `json:"level"` // read_only | modifying | dangerous
	Reasons          []string `json:"reasons"`
	BlockedByDefault bool     `json:"blocked_by_default"`
}

var dangerousPatterns = []struct {
	re     *regexp.Regexp
	reason string
}{
	{regexp.MustCompile(`(?i)\brm\s+(?:-[a-z]*[rf][a-z]*\s+)+(/|/\*|~|\$HOME|/etc|/usr|/var|/boot|/bin|/sbin|/lib)(\s|$|/)`), "递归删除系统关键目录"},
	{regexp.MustCompile(`(?i)\bmkfs(\.[a-z0-9]+)?\b`), "格式化文件系统"},
	{regexp.MustCompile(`(?i)\bdd\b.*\bof=/dev/`), "直接写入块设备"},
	{regexp.MustCompile(`(?i)\b(shutdown|reboot|poweroff|halt|init\s+[06])\b`), "重启或关闭主机"},
	{regexp.MustCompile(`(?i)\b(iptables|ip6tables)\s+(-F|--flush)\b|\bnft\s+flush\s+ruleset\b|\bufw\s+disable\b`), "清空防火墙规则或关闭防火墙"},
	{regexp.MustCompile(`(?i)\bchmod\s+(-R\s+)?777\s+/(\s|$)`), "全局开放根目录权限"},
	{regexp.MustCompile(`(?i)\b(curl|wget)\b[^|]*\|\s*(sudo\s+)?(sh|bash|zsh|python|python3)\b`), "直接下载并执行远程脚本"},
	{regexp.MustCompile(`:\s*\(\s*\)\s*\{\s*:\s*\|\s*:\s*&\s*\}\s*;\s*:`), "Fork 炸弹"},
	{regexp.MustCompile(`>\s*/dev/(sd[a-z]|nvme\d|vd[a-z]|hd[a-z])`), "重定向覆盖磁盘设备"},
	{regexp.MustCompile(`(?i)\b(passwd|chpasswd|userdel|usermod\s+-L)\b`), "修改系统账户密码或删除用户"},
	{regexp.MustCompile(`(?i)\bsystemctl\s+(stop|disable|mask)\s+(sshd|ssh|panel-server|panel-agent|networking|systemd-networkd)\b`), "停止或禁用核心管理/网络服务"},
	{regexp.MustCompile(`(?i)\b(fdisk|parted|wipefs|lvremove|vgremove)\b`), "磁盘分区或卷管理破坏性操作"},
}

var readOnlyCmds = map[string]bool{
	"ls": true, "ll": true, "la": true, "cat": true, "head": true, "tail": true,
	"less": true, "more": true, "grep": true, "egrep": true, "fgrep": true, "awk": true,
	"sed": true, "cut": true, "sort": true, "uniq": true, "wc": true, "tr": true,
	"ps": true, "top": true, "htop": true, "free": true, "df": true, "du": true,
	"uptime": true, "uname": true, "hostname": true, "whoami": true, "id": true, "date": true,
	"env": true, "printenv": true, "pwd": true, "which": true, "whereis": true, "stat": true,
	"find": true, "lsblk": true, "blkid": true, "lscpu": true, "lsof": true, "ss": true,
	"netstat": true, "ip": true, "ping": true, "traceroute": true, "mtr": true, "dig": true,
	"nslookup": true, "curl": true, "journalctl": true, "dmesg": true, "echo": true, "printf": true,
	"test": true, "true": true, "false": true, "nproc": true, "vmstat": true, "iostat": true,
	"sar": true, "iotop": true, "pidstat": true, "mpstat": true, "findmnt": true, "swapon": true,
	"lsmod": true, "who": true, "w": true, "last": true, "file": true, "readlink": true,
}

var modifyingKeywords = regexp.MustCompile(`(?i)\b(systemctl\s+(start|stop|restart|reload|enable|disable)|service\s+\S+\s+(start|stop|restart|reload)|docker\s+(rm|rmi|stop|start|restart|kill|prune|pull|run|exec|compose)|apt|apt-get|yum|dnf|apk|pip|npm|pnpm|mv|cp|rm|mkdir|touch|chmod|chown|ln|tee|kill|pkill|killall|nginx\s+-s|crontab|iptables|sysctl\s+-w|mount|umount)\b`)

func stripCommentLines(cmd string) string {
	lines := strings.Split(cmd, "\n")
	kept := make([]string, 0, len(lines))
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		kept = append(kept, ln)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// ClassifyCommand performs heuristic server-side risk classification for shell commands.
func ClassifyCommand(cmd string) CommandRisk {
	trimmed := stripCommentLines(cmd)
	if trimmed == "" {
		return CommandRisk{Level: "read_only", Reasons: []string{"空命令"}}
	}
	var reasons []string
	for _, dp := range dangerousPatterns {
		if dp.re.MatchString(trimmed) {
			reasons = append(reasons, dp.reason)
		}
	}
	if len(reasons) > 0 {
		return CommandRisk{Level: "dangerous", Reasons: reasons, BlockedByDefault: true}
	}
	// Subshells / command substitution must never be treated as auto-run read-only.
	if strings.Contains(trimmed, "$(") || strings.Contains(trimmed, "`") || strings.Contains(trimmed, "<(") || strings.Contains(trimmed, ">(") {
		return CommandRisk{Level: "modifying", Reasons: []string{"包含子 shell 或命令替换，请确认后执行"}}
	}
	// Redirection to files or modifying keywords elevate to modifying.
	if strings.Contains(trimmed, ">") || modifyingKeywords.MatchString(trimmed) {
		// Permit safe stderr redirection like 2>/dev/null or 2>&1 when no other modifying tokens appear.
		stripped := strings.ReplaceAll(strings.ReplaceAll(trimmed, "2>/dev/null", ""), "2>&1", "")
		if strings.Contains(stripped, ">") || modifyingKeywords.MatchString(trimmed) {
			return CommandRisk{Level: "modifying", Reasons: []string{"可能修改系统状态、文件或服务"}}
		}
	}
	// Verify every pipeline / chained segment starts with a known read-only command.
	segments := regexp.MustCompile(`[|;&\n]+`).Split(trimmed, -1)
	allReadOnly := true
	for _, seg := range segments {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		fields := strings.Fields(seg)
		base := fields[0]
		if base == "sudo" && len(fields) > 1 {
			base = fields[1]
		}
		if base == "docker" && len(fields) > 1 {
			sub := fields[1]
			if sub == "ps" || sub == "logs" || sub == "inspect" || sub == "stats" || sub == "images" || sub == "info" || sub == "version" {
				continue
			}
			allReadOnly = false
			break
		}
		if base == "systemctl" && len(fields) > 1 {
			sub := fields[1]
			if sub == "status" || sub == "list-units" || sub == "is-active" || sub == "show" || sub == "cat" {
				continue
			}
			allReadOnly = false
			break
		}
		if base == "nginx" && len(fields) > 1 {
			sub := fields[1]
			if sub == "-t" || sub == "-T" || sub == "-v" || sub == "-V" {
				continue
			}
			allReadOnly = false
			break
		}
		if base == "ufw" {
			if len(fields) > 1 && fields[1] == "status" {
				continue
			}
			allReadOnly = false
			break
		}
		if base == "sysctl" && !strings.Contains(seg, " -w") && !strings.Contains(seg, "=") {
			continue
		}
		if base == "sed" && (strings.Contains(seg, " -i") || strings.Contains(seg, "--in-place")) {
			allReadOnly = false
			break
		}
		if base == "curl" && (strings.Contains(seg, " -X") || strings.Contains(seg, " -d") || strings.Contains(seg, " --data") || strings.Contains(seg, " -o ") || strings.Contains(seg, " -O")) {
			allReadOnly = false
			break
		}
		if base == "find" && (strings.Contains(seg, "-delete") || strings.Contains(seg, "-exec")) {
			allReadOnly = false
			break
		}
		if !readOnlyCmds[base] {
			allReadOnly = false
			break
		}
	}
	if allReadOnly {
		return CommandRisk{Level: "read_only", Reasons: []string{"只读诊断/查看命令"}}
	}
	return CommandRisk{Level: "modifying", Reasons: []string{"未在只读白名单中的命令，请确认后执行"}}
}
