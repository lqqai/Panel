package api

import (
	"net/http"
	"strings"
)

// Public status page (/status/{slug}) localisation.
//
// The page is rendered server-side without the SPA, so it carries its own tiny dictionary.
// Language resolution order: ?lang=zh|en (also remembered in a cookie) -> cookie ->
// Accept-Language header -> English.

const statusLangCookie = "panel_status_lang"

// statusPageZH maps the English template strings to Chinese. Keys missing here fall back to English.
var statusPageZH = map[string]string{
	"Status":                 "状态",
	"Nodes":                  "节点",
	"Monitors":               "监控",
	"Nodes Online":           "在线节点",
	"Cluster Bandwidth (RX)": "集群带宽（下行）",
	"Cluster Bandwidth (TX)": "集群带宽（上行）",
	"Service Monitors":       "服务监控",
	"Node Probes":            "节点探针",
	"Online":                 "在线",
	"Up":                     "正常",
	"up":                     "已运行",
	"load":                   "负载",
	"Monthly Traffic":        "月流量",
	"Recent checks":          "最近探测",
	"uptime":                 "可用率",
	"No monitors configured": "尚未配置监控项",
	"Powered by Panel":       "由 Panel 驱动",
	"Auto-refresh 30s":       "每 30 秒自动刷新",
	"Updated":                "更新于",
	"Light":                  "浅色",
	"Dark":                   "深色",
	"operational":            "运行正常",
	"degraded":               "部分异常",
	"outage":                 "服务中断",
}

// statusT translates a template key; English (the key itself) is the default.
func statusT(lang, key string) string {
	if lang == "zh" {
		if v, ok := statusPageZH[key]; ok {
			return v
		}
	}
	return key
}

// statusOtherLangLabel is the label of the language-switch link (it shows the *other* language).
func statusOtherLangLabel(lang string) string {
	if lang == "zh" {
		return "EN"
	}
	return "中文"
}

// statusAcceptLang picks zh or en from an Accept-Language header; unknown languages map to en.
func statusAcceptLang(header string) string {
	for _, part := range strings.Split(header, ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		if tag == "" || tag == "*" {
			continue
		}
		if tag == "zh" || strings.HasPrefix(tag, "zh-") {
			return "zh"
		}
		if tag == "en" || strings.HasPrefix(tag, "en-") {
			return "en"
		}
	}
	return "en"
}

// resolveStatusLang determines the page language and persists an explicit ?lang= choice in a cookie.
func resolveStatusLang(w http.ResponseWriter, r *http.Request) string {
	if q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang"))); q == "zh" || q == "en" {
		http.SetCookie(w, &http.Cookie{
			Name:     statusLangCookie,
			Value:    q,
			Path:     "/status/",
			MaxAge:   365 * 24 * 3600,
			SameSite: http.SameSiteLaxMode,
		})
		return q
	}
	if c, err := r.Cookie(statusLangCookie); err == nil && (c.Value == "zh" || c.Value == "en") {
		return c.Value
	}
	return statusAcceptLang(r.Header.Get("Accept-Language"))
}
