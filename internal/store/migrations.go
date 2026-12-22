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
