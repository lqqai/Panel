package api

// ==================== ONBOARDING CHECKLIST ====================
//
// A lightweight, read-mostly endpoint that powers the first-login checklist on
// the dashboard. Every step is auto-detected from existing state so the user
// never has to tick boxes manually:
//
//   password_changed  – settings["password_changed:<uid>"] (written by handleChangePassword)
//   totp_enabled      – users.totp_enabled for the current user
//   notify_channels   – COUNT(notify_channels WHERE enabled=1)
//   remote_nodes      – COUNT(nodes WHERE is_local=0)
//   backup_jobs       – COUNT(cron_jobs WHERE enabled=1 AND job_type IN backup types)
//   https             – panel TLS enabled and NOT self-signed
//
// Dismissal is persisted server-side per user in settings["onboarding_dismissed:<uid>"].
// These keys are not part of allowedSettingKeys, so they cannot be forged through
// the generic settings API.

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"panel/internal/auth"
)

const (
	onboardingDismissKeyPrefix   = "onboarding_dismissed:"
	onboardingPasswordKeyPrefix  = "password_changed:"
	onboardingMaxUserIDKeyLength = 128
)

// backupCronJobTypes mirrors cron.IsBackupJobType so the count can be done in SQL.
var backupCronJobTypes = []string{"db_backup", "site_backup", "dir_backup", "panel_backup", "backup"}

type onboardingStep struct {
	Key      string `json:"key"`
	Done     bool   `json:"done"`
	Optional bool   `json:"optional"`
	// AdminOnly steps are hidden for viewer accounts (they cannot act on them).
	AdminOnly bool `json:"admin_only"`
}

type onboardingStatus struct {
	PasswordChanged bool             `json:"password_changed"`
	TOTPEnabled     bool             `json:"totp_enabled"`
	NotifyChannels  int              `json:"notify_channels"`
	RemoteNodes     int              `json:"remote_nodes"`
	BackupJobs      int              `json:"backup_jobs"`
	HTTPSEnabled    bool             `json:"https_enabled"`
	HTTPSTrusted    bool             `json:"https_trusted"`
	Dismissed       bool             `json:"dismissed"`
	DismissedAt     int64            `json:"dismissed_at"`
	Steps           []onboardingStep `json:"steps"`
	Completed       int              `json:"completed"`
	Total           int              `json:"total"`
}

func (s *Server) registerOnboardingRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/onboarding/status", s.handleOnboardingStatus)
	reg("POST /api/v1/onboarding/dismiss", s.handleOnboardingDismiss)
}

// onboardingUserKey builds a per-user settings key; returns "" for unusable IDs.
func onboardingUserKey(prefix, userID string) string {
	userID = strings.TrimSpace(userID)
	if userID == "" || len(userID) > onboardingMaxUserIDKeyLength {
		return ""
	}
	return prefix + userID
}

// markPasswordChanged records that the given user has changed their password at least once.
func (s *Server) markPasswordChanged(userID string) {
	if key := onboardingUserKey(onboardingPasswordKeyPrefix, userID); key != "" {
		_ = s.st.SetSetting(key, strconv.FormatInt(time.Now().Unix(), 10), false)
	}
}

func (s *Server) countRows(query string, args ...any) int {
	var n int
	if err := s.st.DB.QueryRow(query, args...).Scan(&n); err != nil {
		return 0
	}
	return n
}

func (s *Server) computeOnboardingStatus(userID, role string) onboardingStatus {
	st := onboardingStatus{}

	if key := onboardingUserKey(onboardingPasswordKeyPrefix, userID); key != "" {
		st.PasswordChanged = strings.TrimSpace(s.st.GetSetting(key)) != ""
	}
	var totp int
	if err := s.st.DB.QueryRow(`SELECT totp_enabled FROM users WHERE id=?`, userID).Scan(&totp); err == nil {
		st.TOTPEnabled = totp == 1
	}

	st.NotifyChannels = s.countRows(`SELECT COUNT(1) FROM notify_channels WHERE enabled=1`)
	st.RemoteNodes = s.countRows(`SELECT COUNT(1) FROM nodes WHERE is_local=0`)

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(backupCronJobTypes)), ",")
	args := make([]any, 0, len(backupCronJobTypes))
	for _, jt := range backupCronJobTypes {
		args = append(args, jt)
	}
	st.BackupJobs = s.countRows(`SELECT COUNT(1) FROM cron_jobs WHERE enabled=1 AND LOWER(TRIM(job_type)) IN (`+placeholders+`)`, args...)

	tlsEnabled, selfSigned, _ := s.tlsInfo()
	st.HTTPSEnabled = tlsEnabled
	st.HTTPSTrusted = tlsEnabled && !selfSigned

	if key := onboardingUserKey(onboardingDismissKeyPrefix, userID); key != "" {
		if raw := strings.TrimSpace(s.st.GetSetting(key)); raw != "" {
			st.Dismissed = true
			st.DismissedAt, _ = strconv.ParseInt(raw, 10, 64)
		}
	}

	st.Steps = []onboardingStep{
		{Key: "password", Done: st.PasswordChanged},
		{Key: "totp", Done: st.TOTPEnabled},
		{Key: "notify", Done: st.NotifyChannels > 0, AdminOnly: true},
		{Key: "node", Done: st.RemoteNodes > 0, AdminOnly: true},
		{Key: "backup", Done: st.BackupJobs > 0, AdminOnly: true},
		{Key: "https", Done: st.HTTPSTrusted, Optional: true, AdminOnly: true},
	}
	isViewer := auth.NormalizeRole(role) == "viewer"
	for _, step := range st.Steps {
		if (isViewer && step.AdminOnly) || step.Optional {
			continue
		}
		st.Total++
		if step.Done {
			st.Completed++
		}
	}
	return st
}

func (s *Server) handleOnboardingStatus(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.GetPrincipal(r)
	if !ok || p == nil || strings.TrimSpace(p.UserID) == "" {
		auth.WriteJSON(w, http.StatusUnauthorized, 40101, nil, "authentication required")
		return
	}
	auth.WriteJSON(w, http.StatusOK, 0, s.computeOnboardingStatus(p.UserID, p.Role), "ok")
}

func (s *Server) handleOnboardingDismiss(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.GetPrincipal(r)
	if !ok || p == nil {
		auth.WriteJSON(w, http.StatusUnauthorized, 40101, nil, "authentication required")
		return
	}
	key := onboardingUserKey(onboardingDismissKeyPrefix, p.UserID)
	if key == "" {
		auth.WriteJSON(w, http.StatusBadRequest, 40001, nil, "invalid user")
		return
	}
	var req struct {
		// Dismissed=false re-opens the checklist (e.g. from the user menu).
		Dismissed *bool `json:"dismissed"`
	}
	if r.ContentLength != 0 {
		if err := decodeBody(r, &req); err != nil {
			auth.WriteJSON(w, http.StatusBadRequest, 40001, nil, err.Error())
			return
		}
	}
	dismiss := req.Dismissed == nil || *req.Dismissed
	var err error
	if dismiss {
		err = s.st.SetSetting(key, strconv.FormatInt(time.Now().Unix(), 10), false)
	} else {
		_, err = s.st.DB.Exec(`DELETE FROM settings WHERE key=?`, key)
	}
	if err != nil {
		auth.WriteJSON(w, http.StatusInternalServerError, 50001, nil, "persist onboarding state failed")
		return
	}
	uid, uname := s.actor(r)
	action := "onboarding_dismiss"
	if !dismiss {
		action = "onboarding_reopen"
	}
	s.st.WriteAudit(uid, uname, "operation", "local", "onboarding", action, p.UserID, s.authSvc.ClientIP(r), r.UserAgent(), http.StatusOK, 0, "")
	auth.WriteJSON(w, http.StatusOK, 0, map[string]any{"dismissed": dismiss}, "ok")
}
