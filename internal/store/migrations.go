package store

import (
	"database/sql"
	"fmt"
	"strings"
)

// Migration defines one atomic, versioned SQLite schema migration step.
type Migration struct {
	Version int
	Name    string
	Up      func(tx *sql.Tx) error
}

// schemaMigrations lists all versioned migrations in ascending order.
// Never mutate a released migration; always append a new version.
var schemaMigrations = []Migration{
	{
		Version: 2,
		Name:    "legacy_columns_v2",
		Up: func(tx *sql.Tx) error {
			cols := []struct{ table, col, ddl string }{
				{"users", "role", "TEXT NOT NULL DEFAULT 'admin'"},
				{"users", "totp_pending_secret_enc", "TEXT NOT NULL DEFAULT ''"},
				{"users", "totp_recovery_codes_json", "TEXT NOT NULL DEFAULT '[]'"},
				{"users", "totp_last_step", "INTEGER NOT NULL DEFAULT 0"},
				{"nodes", "agent_secret_hash", "TEXT NOT NULL DEFAULT ''"},
				{"nodes", "sort_order", "INTEGER NOT NULL DEFAULT 0"},
				{"websites", "security_json", "TEXT NOT NULL DEFAULT '{}'"},
				{"websites", "extra_conf", "TEXT NOT NULL DEFAULT ''"},
				{"websites", "extra_conf_path", "TEXT NOT NULL DEFAULT ''"},
				{"websites", "options_json", "TEXT NOT NULL DEFAULT '{}'"},
				{"db_servers", "image", "TEXT NOT NULL DEFAULT ''"},
				{"db_servers", "config_json", "TEXT NOT NULL DEFAULT '{}'"},
				{"db_servers", "service_name", "TEXT NOT NULL DEFAULT ''"},
				{"db_servers", "conf_path", "TEXT NOT NULL DEFAULT ''"},
				{"config_snapshots", "sha256", "TEXT DEFAULT ''"},
				{"forward_rules", "target_port", "INTEGER NOT NULL DEFAULT 0"},
				{"forward_rules", "bind_addr", "TEXT NOT NULL DEFAULT ''"},
				{"forward_rules", "runtime_status", "TEXT NOT NULL DEFAULT 'active'"},
				{"forward_rules", "runtime_error", "TEXT DEFAULT ''"},
				{"uptime_monitors", "cert_days", "INTEGER NOT NULL DEFAULT -1"},
				{"uptime_monitors", "method", "TEXT NOT NULL DEFAULT 'GET'"},
				{"uptime_monitors", "headers_json", "TEXT NOT NULL DEFAULT '{}'"},
				{"uptime_monitors", "body", "TEXT NOT NULL DEFAULT ''"},
				{"uptime_monitors", "expect_codes", "TEXT NOT NULL DEFAULT ''"},
				{"uptime_monitors", "probe_node_id", "TEXT NOT NULL DEFAULT 'local'"},
				{"certificates", "issue_node_id", "TEXT NOT NULL DEFAULT 'local'"},
			}
			for _, c := range cols {
				if err := ensureColumnTx(tx, c.table, c.col, c.ddl); err != nil {
					return fmt.Errorf("%s.%s: %w", c.table, c.col, err)
				}
			}
			return nil
		},
	},
	{
		Version: 3,
		Name:    "roadmap_assets_appstore_ai_rbac_deploy",
		Up: func(tx *sql.Tx) error {
			cols := []struct{ table, col, ddl string }{
				// Node asset management
				{"nodes", "provider", "TEXT NOT NULL DEFAULT ''"},
				{"nodes", "node_group", "TEXT NOT NULL DEFAULT ''"},
				{"nodes", "expire_at", "INTEGER NOT NULL DEFAULT 0"},
				{"nodes", "billing_cycle", "TEXT NOT NULL DEFAULT 'monthly'"},
				{"nodes", "renew_price", "REAL NOT NULL DEFAULT 0"},
				{"nodes", "currency", "TEXT NOT NULL DEFAULT 'CNY'"},
				{"nodes", "traffic_limit_gb", "REAL NOT NULL DEFAULT 0"},
				{"nodes", "traffic_reset_day", "INTEGER NOT NULL DEFAULT 1"},
				{"nodes", "traffic_mode", "TEXT NOT NULL DEFAULT 'both'"},
				{"nodes", "asset_notes", "TEXT NOT NULL DEFAULT ''"},
				// AI alert analysis
				{"alert_events", "ai_analysis", "TEXT NOT NULL DEFAULT ''"},
				// Fine-grained RBAC grants
				{"users", "node_grants_json", `TEXT NOT NULL DEFAULT '["*"]'`},
				{"users", "container_grants_json", `TEXT NOT NULL DEFAULT '{}'`},
				// Rich app store metadata
				{"app_templates", "description", "TEXT NOT NULL DEFAULT ''"},
				{"app_templates", "icon", "TEXT NOT NULL DEFAULT ''"},
				{"app_templates", "homepage", "TEXT NOT NULL DEFAULT ''"},
				{"app_templates", "tags_json", "TEXT NOT NULL DEFAULT '[]'"},
				{"app_templates", "post_install", "TEXT NOT NULL DEFAULT ''"},
				{"app_templates", "backup_paths_json", "TEXT NOT NULL DEFAULT '[]'"},
				{"app_templates", "upgrade_strategy", "TEXT NOT NULL DEFAULT 'recreate'"},
			}
			for _, c := range cols {
				if err := ensureColumnTx(tx, c.table, c.col, c.ddl); err != nil {
					return fmt.Errorf("%s.%s: %w", c.table, c.col, err)
				}
			}

			stmts := []string{
				`CREATE TABLE IF NOT EXISTS installed_apps (
					id               TEXT PRIMARY KEY,
					node_id          TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
					name             TEXT NOT NULL,
					template_slug    TEXT NOT NULL,
					template_version TEXT NOT NULL,
					work_dir         TEXT NOT NULL,
					values_enc       TEXT NOT NULL DEFAULT '',
					compose_yaml     TEXT NOT NULL,
					status           TEXT NOT NULL DEFAULT 'stopped',
					created_at       INTEGER NOT NULL,
					updated_at       INTEGER NOT NULL,
					UNIQUE(node_id, name)
				)`,
				`CREATE INDEX IF NOT EXISTS idx_installed_apps_node ON installed_apps(node_id)`,
				`CREATE TABLE IF NOT EXISTS roles (
					id               TEXT PRIMARY KEY,
					name             TEXT NOT NULL UNIQUE,
					description      TEXT NOT NULL DEFAULT '',
					permissions_json TEXT NOT NULL DEFAULT '{}',
					is_builtin       INTEGER NOT NULL DEFAULT 0,
					created_at       INTEGER NOT NULL,
					updated_at       INTEGER NOT NULL
				)`,
				`CREATE TABLE IF NOT EXISTS deploy_projects (
					id                 TEXT PRIMARY KEY,
					node_id            TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
					name               TEXT NOT NULL,
					repo_url           TEXT NOT NULL,
					branch             TEXT NOT NULL DEFAULT 'main',
					auth_type          TEXT NOT NULL DEFAULT 'none',
					token_enc          TEXT NOT NULL DEFAULT '',
					deploy_key_enc     TEXT NOT NULL DEFAULT '',
					deploy_pub_key     TEXT NOT NULL DEFAULT '',
					runtime            TEXT NOT NULL DEFAULT 'node',
					runtime_version    TEXT NOT NULL DEFAULT '',
					root_dir           TEXT NOT NULL DEFAULT '',
					install_cmd        TEXT NOT NULL DEFAULT '',
					build_cmd          TEXT NOT NULL DEFAULT '',
					start_cmd          TEXT NOT NULL DEFAULT '',
					env_enc            TEXT NOT NULL DEFAULT '',
					listen_port        INTEGER NOT NULL DEFAULT 0,
					health_path        TEXT NOT NULL DEFAULT '',
					keep_releases      INTEGER NOT NULL DEFAULT 5,
					webhook_secret_enc TEXT NOT NULL DEFAULT '',
					website_id         TEXT NOT NULL DEFAULT '',
					current_release_id TEXT NOT NULL DEFAULT '',
					status             TEXT NOT NULL DEFAULT 'idle',
					last_deploy_at     INTEGER NOT NULL DEFAULT 0,
					last_error         TEXT NOT NULL DEFAULT '',
					created_at         INTEGER NOT NULL,
					updated_at         INTEGER NOT NULL,
					UNIQUE(node_id, name)
				)`,
				`CREATE INDEX IF NOT EXISTS idx_deploy_projects_node ON deploy_projects(node_id)`,
				`CREATE TABLE IF NOT EXISTS deploy_releases (
					id          TEXT PRIMARY KEY,
					project_id  TEXT NOT NULL REFERENCES deploy_projects(id) ON DELETE CASCADE,
					version     TEXT NOT NULL,
					commit_sha  TEXT NOT NULL DEFAULT '',
					commit_msg  TEXT NOT NULL DEFAULT '',
					status      TEXT NOT NULL DEFAULT 'running',
					log_text    TEXT NOT NULL DEFAULT '',
					release_dir TEXT NOT NULL DEFAULT '',
					started_at  INTEGER NOT NULL,
					finished_at INTEGER NOT NULL DEFAULT 0
				)`,
				`CREATE INDEX IF NOT EXISTS idx_deploy_releases_proj ON deploy_releases(project_id, started_at DESC)`,
				`CREATE INDEX IF NOT EXISTS idx_nodes_group ON nodes(node_group)`,
				`CREATE INDEX IF NOT EXISTS idx_nodes_expire ON nodes(expire_at)`,
			}
			for _, q := range stmts {
				if _, err := tx.Exec(q); err != nil {
					return err
				}
			}
			return nil
		},
	},
	{
		Version: 4,
		Name:    "fleet_latency_points",
		Up: func(tx *sql.Tx) error {
			stmts := []string{
				`CREATE TABLE IF NOT EXISTS node_ping_points (
					id          INTEGER PRIMARY KEY AUTOINCREMENT,
					node_id     TEXT NOT NULL,
					target_name TEXT NOT NULL,
					target_host TEXT NOT NULL,
					latency_ms  REAL NOT NULL DEFAULT 0,
					loss_pct    REAL NOT NULL DEFAULT 0,
					ts          INTEGER NOT NULL
				)`,
				`CREATE INDEX IF NOT EXISTS idx_node_ping_ts ON node_ping_points(node_id, target_name, ts DESC)`,
			}
			for _, q := range stmts {
				if _, err := tx.Exec(q); err != nil {
					return err
				}
			}
			return nil
		},
	},
	{
		Version: 5,
		Name:    "status_pages_probe_nodes",
		Up: func(tx *sql.Tx) error {
			if err := ensureColumnTx(tx, "status_pages", "show_nodes", "INTEGER NOT NULL DEFAULT 1"); err != nil {
				return fmt.Errorf("status_pages.show_nodes: %w", err)
			}
			if err := ensureColumnTx(tx, "status_pages", "node_ids_json", "TEXT NOT NULL DEFAULT '[]'"); err != nil {
				return fmt.Errorf("status_pages.node_ids_json: %w", err)
			}
			return nil
		},
	},
	{
		Version: 6,
		Name:    "nodes_agent_commit",
		Up: func(tx *sql.Tx) error {
			if err := ensureColumnTx(tx, "nodes", "agent_commit", "TEXT NOT NULL DEFAULT ''"); err != nil {
				return fmt.Errorf("nodes.agent_commit: %w", err)
			}
			return nil
		},
	},
	{
		Version: 7,
		Name:    "product_enhancements_v7",
		Up: func(tx *sql.Tx) error {
			if err := ensureColumnTx(tx, "certificates", "sync_nodes_json", "TEXT NOT NULL DEFAULT '[]'"); err != nil {
				return fmt.Errorf("certificates.sync_nodes_json: %w", err)
			}
			if err := ensureColumnTx(tx, "status_pages", "show_latency", "INTEGER NOT NULL DEFAULT 1"); err != nil {
				return fmt.Errorf("status_pages.show_latency: %w", err)
			}
			stmts := []string{
				`CREATE TABLE IF NOT EXISTS container_watch_policies (
					id              TEXT PRIMARY KEY,
					node_id         TEXT NOT NULL DEFAULT 'local',
					container_name  TEXT NOT NULL,
					mode            TEXT NOT NULL DEFAULT 'notify',
					last_checked_at INTEGER NOT NULL DEFAULT 0,
					last_status     TEXT NOT NULL DEFAULT '',
					last_message    TEXT NOT NULL DEFAULT '',
					rollback_image  TEXT NOT NULL DEFAULT '',
					updated_at      INTEGER NOT NULL DEFAULT 0,
					UNIQUE(node_id, container_name)
				)`,
				`CREATE INDEX IF NOT EXISTS idx_cwatch_node ON container_watch_policies(node_id)`,
				`CREATE TABLE IF NOT EXISTS alert_silences (
					id         TEXT PRIMARY KEY,
					node_id    TEXT NOT NULL DEFAULT '*',
					reason     TEXT NOT NULL DEFAULT '',
					expires_at INTEGER NOT NULL,
					created_at INTEGER NOT NULL
				)`,
				`CREATE INDEX IF NOT EXISTS idx_alert_silences_exp ON alert_silences(expires_at)`,
			}
			for _, q := range stmts {
				if _, err := tx.Exec(q); err != nil {
					return err
				}
			}
			return nil
		},
	},
	{
		Version: 8,
		Name:    "full_platform_v8",
		Up: func(tx *sql.Tx) error {
			cols := []struct{ table, col, ddl string }{
				{"notify_channels", "route_filter_json", "TEXT NOT NULL DEFAULT '{}'"},
				{"alert_silences", "recur_weekdays", "TEXT NOT NULL DEFAULT ''"},
				{"alert_silences", "recur_start_hm", "TEXT NOT NULL DEFAULT ''"},
				{"alert_silences", "recur_end_hm", "TEXT NOT NULL DEFAULT ''"},
				{"certificates", "acme_directory_url", "TEXT NOT NULL DEFAULT ''"},
				{"certificates", "post_hook_cmd", "TEXT NOT NULL DEFAULT ''"},
				{"certificates", "post_hook_webhook", "TEXT NOT NULL DEFAULT ''"},
				{"wg_networks", "cidr_v6", "TEXT NOT NULL DEFAULT ''"},
				{"wg_peers", "overlay_ipv6", "TEXT NOT NULL DEFAULT ''"},
				{"backup_records", "verified_at", "INTEGER NOT NULL DEFAULT 0"},
				{"backup_records", "verify_status", "TEXT NOT NULL DEFAULT ''"},
				{"backup_records", "verify_msg", "TEXT NOT NULL DEFAULT ''"},
				{"deploy_projects", "env_group_id", "TEXT NOT NULL DEFAULT ''"},
				{"deploy_projects", "dockerfile_path", "TEXT NOT NULL DEFAULT 'Dockerfile'"},
				{"deploy_projects", "compose_file", "TEXT NOT NULL DEFAULT 'docker-compose.yml'"},
				{"app_templates", "requires_db", "TEXT NOT NULL DEFAULT ''"},
			}
			for _, c := range cols {
				if err := ensureColumnTx(tx, c.table, c.col, c.ddl); err != nil {
					return fmt.Errorf("%s.%s: %w", c.table, c.col, err)
				}
			}

			stmts := []string{
				// Fallback tables introduced in v1.0.12
				`CREATE TABLE IF NOT EXISTS webauthn_credentials (
					id              TEXT PRIMARY KEY,
					user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					name            TEXT NOT NULL,
					credential_id   TEXT NOT NULL UNIQUE,
					public_key_pem  TEXT NOT NULL,
					alg             INTEGER NOT NULL DEFAULT -7,
					sign_count      INTEGER NOT NULL DEFAULT 0,
					transports_json TEXT NOT NULL DEFAULT '[]',
					created_at      INTEGER NOT NULL,
					last_used_at    INTEGER NOT NULL DEFAULT 0
				)`,
				`CREATE INDEX IF NOT EXISTS idx_webauthn_user ON webauthn_credentials(user_id)`,
				`CREATE TABLE IF NOT EXISTS file_shares (
					id             TEXT PRIMARY KEY,
					token          TEXT NOT NULL UNIQUE,
					node_id        TEXT NOT NULL DEFAULT 'local',
					file_path      TEXT NOT NULL,
					file_name      TEXT NOT NULL,
					size_bytes     INTEGER NOT NULL DEFAULT 0,
					password_hash  TEXT NOT NULL DEFAULT '',
					max_downloads  INTEGER NOT NULL DEFAULT 0,
					download_count INTEGER NOT NULL DEFAULT 0,
					expires_at     INTEGER NOT NULL DEFAULT 0,
					created_by     TEXT NOT NULL DEFAULT 'admin',
					created_at     INTEGER NOT NULL
				)`,
				`CREATE INDEX IF NOT EXISTS idx_file_shares_token ON file_shares(token)`,
				`CREATE TABLE IF NOT EXISTS ssh_recordings (
					id           TEXT PRIMARY KEY,
					node_id      TEXT NOT NULL DEFAULT 'local',
					username     TEXT NOT NULL,
					target       TEXT NOT NULL,
					client_ip    TEXT NOT NULL DEFAULT '',
					cols         INTEGER NOT NULL DEFAULT 80,
					rows         INTEGER NOT NULL DEFAULT 24,
					duration_ms  INTEGER NOT NULL DEFAULT 0,
					size_bytes   INTEGER NOT NULL DEFAULT 0,
					commands_txt TEXT NOT NULL DEFAULT '',
					file_path    TEXT NOT NULL,
					started_at   INTEGER NOT NULL,
					ended_at     INTEGER NOT NULL DEFAULT 0
				)`,
				`CREATE INDEX IF NOT EXISTS idx_ssh_recordings_started ON ssh_recordings(started_at DESC)`,
				// Automation rules & run history
				`CREATE TABLE IF NOT EXISTS automation_rules (
					id                  TEXT PRIMARY KEY,
					name                TEXT NOT NULL,
					node_id             TEXT NOT NULL DEFAULT '*',
					trigger_type        TEXT NOT NULL,
					trigger_config_json TEXT NOT NULL DEFAULT '{}',
					action_type         TEXT NOT NULL,
					action_config_json  TEXT NOT NULL DEFAULT '{}',
					cooldown_sec        INTEGER NOT NULL DEFAULT 600,
					enabled             INTEGER NOT NULL DEFAULT 1,
					last_triggered_at   INTEGER NOT NULL DEFAULT 0,
					created_at          INTEGER NOT NULL,
					updated_at          INTEGER NOT NULL
				)`,
				`CREATE TABLE IF NOT EXISTS automation_runs (
					id              TEXT PRIMARY KEY,
					rule_id         TEXT NOT NULL,
					node_id         TEXT NOT NULL DEFAULT 'local',
					trigger_summary TEXT NOT NULL DEFAULT '',
					action_result   TEXT NOT NULL DEFAULT '',
					status          TEXT NOT NULL DEFAULT 'ok',
					output_log      TEXT NOT NULL DEFAULT '',
					created_at      INTEGER NOT NULL
				)`,
				`CREATE INDEX IF NOT EXISTS idx_automation_runs_created ON automation_runs(created_at DESC)`,
				// Log saved queries & alert rules
				`CREATE TABLE IF NOT EXISTS log_saved_queries (
					id         TEXT PRIMARY KEY,
					name       TEXT NOT NULL,
					query_json TEXT NOT NULL DEFAULT '{}',
					created_by TEXT NOT NULL DEFAULT '',
					created_at INTEGER NOT NULL
				)`,
				`CREATE TABLE IF NOT EXISTS log_alert_rules (
					id                TEXT PRIMARY KEY,
					name              TEXT NOT NULL,
					node_id           TEXT NOT NULL DEFAULT '*',
					sources_json      TEXT NOT NULL DEFAULT '[]',
					pattern           TEXT NOT NULL,
					is_regex          INTEGER NOT NULL DEFAULT 0,
					level_filter      TEXT NOT NULL DEFAULT '',
					threshold_count   INTEGER NOT NULL DEFAULT 1,
					window_sec        INTEGER NOT NULL DEFAULT 300,
					cooldown_sec      INTEGER NOT NULL DEFAULT 900,
					enabled           INTEGER NOT NULL DEFAULT 1,
					last_triggered_at INTEGER NOT NULL DEFAULT 0,
					created_at        INTEGER NOT NULL
				)`,
				// Domain WHOIS monitors
				`CREATE TABLE IF NOT EXISTS domain_monitors (
					id              TEXT PRIMARY KEY,
					domain          TEXT NOT NULL UNIQUE,
					registrar       TEXT NOT NULL DEFAULT '',
					expires_at      INTEGER NOT NULL DEFAULT 0,
					days_left       INTEGER NOT NULL DEFAULT -1,
					warn_days       INTEGER NOT NULL DEFAULT 30,
					last_checked_at INTEGER NOT NULL DEFAULT 0,
					last_error      TEXT NOT NULL DEFAULT '',
					enabled         INTEGER NOT NULL DEFAULT 1,
					created_at      INTEGER NOT NULL,
					updated_at      INTEGER NOT NULL
				)`,
				// Container metric history
				`CREATE TABLE IF NOT EXISTS container_metric_points (
					id              INTEGER PRIMARY KEY AUTOINCREMENT,
					node_id         TEXT NOT NULL DEFAULT 'local',
					container_id    TEXT NOT NULL,
					container_name  TEXT NOT NULL DEFAULT '',
					cpu_pct         REAL NOT NULL DEFAULT 0,
					mem_used_bytes  INTEGER NOT NULL DEFAULT 0,
					mem_limit_bytes INTEGER NOT NULL DEFAULT 0,
					mem_pct         REAL NOT NULL DEFAULT 0,
					net_rx_bytes    INTEGER NOT NULL DEFAULT 0,
					net_tx_bytes    INTEGER NOT NULL DEFAULT 0,
					ts              INTEGER NOT NULL
				)`,
				`CREATE INDEX IF NOT EXISTS idx_cmp_node_cid_ts ON container_metric_points(node_id, container_id, ts DESC)`,
				// Nginx stream (L4 TCP/UDP/SNI) proxies
				`CREATE TABLE IF NOT EXISTS stream_proxies (
					id             TEXT PRIMARY KEY,
					node_id        TEXT NOT NULL DEFAULT 'local',
					name           TEXT NOT NULL,
					listen_port    INTEGER NOT NULL,
					protocol       TEXT NOT NULL DEFAULT 'tcp',
					sni_host       TEXT NOT NULL DEFAULT '',
					upstreams_json TEXT NOT NULL DEFAULT '[]',
					lb_method      TEXT NOT NULL DEFAULT 'round_robin',
					proxy_protocol INTEGER NOT NULL DEFAULT 0,
					enabled        INTEGER NOT NULL DEFAULT 1,
					conf_path      TEXT NOT NULL DEFAULT '',
					created_at     INTEGER NOT NULL,
					updated_at     INTEGER NOT NULL
				)`,
				// WireGuard peer traffic history
				`CREATE TABLE IF NOT EXISTS wg_traffic_points (
					id       INTEGER PRIMARY KEY AUTOINCREMENT,
					peer_id  TEXT NOT NULL,
					rx_bytes INTEGER NOT NULL DEFAULT 0,
					tx_bytes INTEGER NOT NULL DEFAULT 0,
					rx_bps   INTEGER NOT NULL DEFAULT 0,
					tx_bps   INTEGER NOT NULL DEFAULT 0,
					ts       INTEGER NOT NULL
				)`,
				`CREATE INDEX IF NOT EXISTS idx_wg_tp_peer_ts ON wg_traffic_points(peer_id, ts DESC)`,
				// OIDC / LDAP SSO
				`CREATE TABLE IF NOT EXISTS sso_providers (
					id                 TEXT PRIMARY KEY,
					name               TEXT NOT NULL,
					protocol           TEXT NOT NULL,
					issuer_url         TEXT NOT NULL DEFAULT '',
					client_id          TEXT NOT NULL DEFAULT '',
					client_secret_enc  TEXT NOT NULL DEFAULT '',
					scopes             TEXT NOT NULL DEFAULT 'openid profile email',
					ldap_url           TEXT NOT NULL DEFAULT '',
					ldap_bind_dn       TEXT NOT NULL DEFAULT '',
					ldap_bind_pass_enc TEXT NOT NULL DEFAULT '',
					ldap_base_dn       TEXT NOT NULL DEFAULT '',
					ldap_user_filter   TEXT NOT NULL DEFAULT '(uid=%s)',
					default_role       TEXT NOT NULL DEFAULT 'viewer',
					auto_create        INTEGER NOT NULL DEFAULT 1,
					enabled            INTEGER NOT NULL DEFAULT 1,
					created_at         INTEGER NOT NULL,
					updated_at         INTEGER NOT NULL
				)`,
				`CREATE TABLE IF NOT EXISTS user_identities (
					id          TEXT PRIMARY KEY,
					user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					provider_id TEXT NOT NULL REFERENCES sso_providers(id) ON DELETE CASCADE,
					subject     TEXT NOT NULL,
					email       TEXT NOT NULL DEFAULT '',
					created_at  INTEGER NOT NULL,
					UNIQUE(provider_id, subject)
				)`,
				// AI inspection playbooks
				`CREATE TABLE IF NOT EXISTS ai_playbooks (
					id              TEXT PRIMARY KEY,
					name            TEXT NOT NULL,
					description     TEXT NOT NULL DEFAULT '',
					scope           TEXT NOT NULL DEFAULT 'fleet',
					prompt_template TEXT NOT NULL,
					checks_json     TEXT NOT NULL DEFAULT '[]',
					schedule        TEXT NOT NULL DEFAULT '',
					enabled         INTEGER NOT NULL DEFAULT 1,
					last_run_at     INTEGER NOT NULL DEFAULT 0,
					last_report     TEXT NOT NULL DEFAULT '',
					created_at      INTEGER NOT NULL,
					updated_at      INTEGER NOT NULL
				)`,
				// Incremental backup repositories (restic / kopia)
				`CREATE TABLE IF NOT EXISTS incremental_repos (
					id               TEXT PRIMARY KEY,
					name             TEXT NOT NULL UNIQUE,
					engine           TEXT NOT NULL,
					repo_uri         TEXT NOT NULL,
					password_enc     TEXT NOT NULL DEFAULT '',
					env_enc          TEXT NOT NULL DEFAULT '',
					storage_id       TEXT NOT NULL DEFAULT '',
					retention_json   TEXT NOT NULL DEFAULT '{}',
					last_snapshot_at INTEGER NOT NULL DEFAULT 0,
					status           TEXT NOT NULL DEFAULT 'unknown',
					created_at       INTEGER NOT NULL,
					updated_at       INTEGER NOT NULL
				)`,
				// Mobile push notification tokens
				`CREATE TABLE IF NOT EXISTS mobile_push_tokens (
					id           TEXT PRIMARY KEY,
					user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					platform     TEXT NOT NULL,
					device_name  TEXT NOT NULL DEFAULT '',
					token        TEXT NOT NULL,
					endpoint_url TEXT NOT NULL DEFAULT '',
					enabled      INTEGER NOT NULL DEFAULT 1,
					created_at   INTEGER NOT NULL,
					updated_at   INTEGER NOT NULL
				)`,
				`CREATE INDEX IF NOT EXISTS idx_mobile_push_user ON mobile_push_tokens(user_id)`,
				// Shared env groups for GitOps / Compose
				`CREATE TABLE IF NOT EXISTS env_groups (
					id          TEXT PRIMARY KEY,
					name        TEXT NOT NULL UNIQUE,
					description TEXT NOT NULL DEFAULT '',
					vars_enc    TEXT NOT NULL DEFAULT '',
					created_at  INTEGER NOT NULL,
					updated_at  INTEGER NOT NULL
				)`,
			}
			for _, q := range stmts {
				if _, err := tx.Exec(q); err != nil {
					return err
				}
			}
			return nil
		},
	},
	{
		Version: 9,
		Name:    "v2_plugins_zerotrust_pve_aigw_gitops",
		Up: func(tx *sql.Tx) error {
			cols := []struct{ table, col, ddl string }{
				{"compose_stacks", "git_repo_url", "TEXT NOT NULL DEFAULT ''"},
				{"compose_stacks", "git_branch", "TEXT NOT NULL DEFAULT 'main'"},
				{"compose_stacks", "git_path", "TEXT NOT NULL DEFAULT 'docker-compose.yml'"},
				{"compose_stacks", "git_token_enc", "TEXT NOT NULL DEFAULT ''"},
				{"deploy_projects", "preview_enabled", "INTEGER NOT NULL DEFAULT 0"},
			}
			for _, c := range cols {
				if err := ensureColumnTx(tx, c.table, c.col, c.ddl); err != nil {
					return fmt.Errorf("%s.%s: %w", c.table, c.col, err)
				}
			}
			stmts := []string{
				`CREATE TABLE IF NOT EXISTS external_plugins (
					id           TEXT PRIMARY KEY,
					name         TEXT NOT NULL,
					category     TEXT NOT NULL DEFAULT 'general',
					description  TEXT NOT NULL DEFAULT '',
					endpoint_url TEXT NOT NULL,
					token_enc    TEXT NOT NULL DEFAULT '',
					enabled      INTEGER NOT NULL DEFAULT 1,
					created_at   INTEGER NOT NULL,
					updated_at   INTEGER NOT NULL
				)`,
				`CREATE TABLE IF NOT EXISTS zerotrust_policies (
					id                 TEXT PRIMARY KEY,
					site_id            TEXT NOT NULL DEFAULT '',
					domain             TEXT NOT NULL UNIQUE,
					enabled            INTEGER NOT NULL DEFAULT 1,
					allowed_roles_json TEXT NOT NULL DEFAULT '["admin","operator","viewer"]',
					allowed_users_json TEXT NOT NULL DEFAULT '[]',
					bypass_cidrs_json  TEXT NOT NULL DEFAULT '[]',
					require_2fa        INTEGER NOT NULL DEFAULT 0,
					session_ttl_sec    INTEGER NOT NULL DEFAULT 86400,
					created_at         INTEGER NOT NULL,
					updated_at         INTEGER NOT NULL
				)`,
				`CREATE TABLE IF NOT EXISTS zerotrust_tunnels (
					id           TEXT PRIMARY KEY,
					name         TEXT NOT NULL,
					token_hash   TEXT NOT NULL UNIQUE,
					local_port   INTEGER NOT NULL UNIQUE,
					target_addr  TEXT NOT NULL DEFAULT '',
					status       TEXT NOT NULL DEFAULT 'offline',
					last_seen_at INTEGER NOT NULL DEFAULT 0,
					created_at   INTEGER NOT NULL
				)`,
				`CREATE TABLE IF NOT EXISTS pve_clusters (
					id               TEXT PRIMARY KEY,
					name             TEXT NOT NULL,
					api_url          TEXT NOT NULL,
					token_id         TEXT NOT NULL,
					token_secret_enc TEXT NOT NULL DEFAULT '',
					insecure_tls     INTEGER NOT NULL DEFAULT 0,
					enabled          INTEGER NOT NULL DEFAULT 1,
					created_at       INTEGER NOT NULL,
					updated_at       INTEGER NOT NULL
				)`,
				`CREATE TABLE IF NOT EXISTS ai_gateway_keys (
					id                  TEXT PRIMARY KEY,
					name                TEXT NOT NULL,
					key_prefix          TEXT NOT NULL,
					key_hash            TEXT NOT NULL UNIQUE,
					allowed_models_json TEXT NOT NULL DEFAULT '["*"]',
					daily_req_limit     INTEGER NOT NULL DEFAULT 0,
					req_today           INTEGER NOT NULL DEFAULT 0,
					total_reqs          INTEGER NOT NULL DEFAULT 0,
					total_tokens        INTEGER NOT NULL DEFAULT 0,
					last_reset_day      TEXT NOT NULL DEFAULT '',
					enabled             INTEGER NOT NULL DEFAULT 1,
					created_at          INTEGER NOT NULL,
					updated_at          INTEGER NOT NULL
				)`,
			}
			for _, q := range stmts {
				if _, err := tx.Exec(q); err != nil {
					return err
				}
			}
			return nil
		},
	},
	{
		Version: 10,
		Name:    "v10_probe_webhooks_toolpacks",
		Up: func(tx *sql.Tx) error {
			cols := []struct{ table, col, ddl string }{
				{"container_watch_policies", "prev_digest", "TEXT NOT NULL DEFAULT ''"},
				{"container_watch_policies", "strategy", "TEXT NOT NULL DEFAULT 'rolling'"},
				{"container_watch_policies", "health_url", "TEXT NOT NULL DEFAULT ''"},
				{"external_plugins", "webhook_events_json", "TEXT NOT NULL DEFAULT '[]'"},
				{"external_plugins", "ui_mount", "TEXT NOT NULL DEFAULT ''"},
				{"external_plugins", "last_ping_ok", "INTEGER NOT NULL DEFAULT 0"},
				{"external_plugins", "last_ping_at", "INTEGER NOT NULL DEFAULT 0"},
				{"external_plugins", "last_ping_ms", "INTEGER NOT NULL DEFAULT 0"},
			}
			for _, c := range cols {
				if err := ensureColumnTx(tx, c.table, c.col, c.ddl); err != nil {
					return fmt.Errorf("%s.%s: %w", c.table, c.col, err)
				}
			}
			stmts := []string{
				`CREATE TABLE IF NOT EXISTS container_webhooks (
					id                TEXT PRIMARY KEY,
					node_id           TEXT NOT NULL DEFAULT 'local',
					name              TEXT NOT NULL,
					container_name    TEXT NOT NULL,
					image_match       TEXT NOT NULL DEFAULT '',
					token             TEXT NOT NULL UNIQUE,
					secret_enc        TEXT NOT NULL DEFAULT '',
					strategy          TEXT NOT NULL DEFAULT 'rolling',
					health_url        TEXT NOT NULL DEFAULT '',
					health_timeout    INTEGER NOT NULL DEFAULT 30,
					auto_rollback     INTEGER NOT NULL DEFAULT 1,
					website_id        TEXT NOT NULL DEFAULT '',
					enabled           INTEGER NOT NULL DEFAULT 1,
					last_triggered_at INTEGER NOT NULL DEFAULT 0,
					last_status       TEXT NOT NULL DEFAULT '',
					last_message      TEXT NOT NULL DEFAULT '',
					prev_digest       TEXT NOT NULL DEFAULT '',
					created_at        INTEGER NOT NULL,
					updated_at        INTEGER NOT NULL
				)`,
				`CREATE TABLE IF NOT EXISTS plugin_market_installed (
					id           TEXT PRIMARY KEY,
					kind         TEXT NOT NULL DEFAULT 'tool-pack',
					version      TEXT NOT NULL DEFAULT '',
					source_url   TEXT NOT NULL DEFAULT '',
					config_json  TEXT NOT NULL DEFAULT '{}',
					status       TEXT NOT NULL DEFAULT 'installed',
					installed_at INTEGER NOT NULL,
					updated_at   INTEGER NOT NULL
				)`,
			}
			for _, q := range stmts {
				if _, err := tx.Exec(q); err != nil {
					return err
				}
			}
			return nil
		},
	},
}

// runMigrations executes all pending migrations strictly in version order, each wrapped in a SQL transaction.
func runMigrations(db *sql.DB, currentVer int, migrations []Migration) error {
	for _, m := range migrations {
		if m.Version <= currentVer {
			continue
		}
		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration v%d (%s): %w", m.Version, m.Name, err)
		}
		if err := m.Up(tx); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration v%d (%s) failed: %w", m.Version, m.Name, err)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, m.Version)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("bump user_version to v%d (%s): %w", m.Version, m.Name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration v%d (%s): %w", m.Version, m.Name, err)
		}
		currentVer = m.Version
	}
	return nil
}

func ensureColumnTx(tx *sql.Tx, table, col, ddl string) error {
	rows, err := tx.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err == nil && strings.EqualFold(name, col) {
			found = true
			break
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if found {
		return nil
	}
	_, err = tx.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, col, ddl))
	return err
}
