package store

// SchemaSQL defines the core SQLite tables for Panel.
const SchemaSQL = `
CREATE TABLE IF NOT EXISTS users (
    id                       TEXT PRIMARY KEY,
    username                 TEXT NOT NULL UNIQUE,
    password_hash            TEXT NOT NULL,
    role                     TEXT NOT NULL DEFAULT 'admin',
    node_grants_json         TEXT NOT NULL DEFAULT '["*"]',
    container_grants_json    TEXT NOT NULL DEFAULT '{}',
    totp_secret_enc          TEXT DEFAULT '',
    totp_pending_secret_enc  TEXT NOT NULL DEFAULT '',
    totp_recovery_codes_json TEXT NOT NULL DEFAULT '[]',
    totp_last_step           INTEGER NOT NULL DEFAULT 0,
    totp_enabled             INTEGER NOT NULL DEFAULT 0,
    failed_attempts          INTEGER NOT NULL DEFAULT 0,
    locked_until             INTEGER NOT NULL DEFAULT 0,
    last_login_at            INTEGER NOT NULL DEFAULT 0,
    last_login_ip            TEXT DEFAULT '',
    created_at               INTEGER NOT NULL,
    updated_at               INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   TEXT NOT NULL UNIQUE,
    ip           TEXT NOT NULL,
    user_agent   TEXT DEFAULT '',
    expires_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    created_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);

CREATE TABLE IF NOT EXISTS settings (
    key          TEXT PRIMARY KEY,
    value        TEXT NOT NULL,
    is_encrypted INTEGER NOT NULL DEFAULT 0,
    updated_at   INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS api_tokens (
    id               TEXT PRIMARY KEY,
    user_id          TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    token_prefix     TEXT NOT NULL,
    token_hash       TEXT NOT NULL UNIQUE,
    scopes_json      TEXT NOT NULL DEFAULT '["*"]',
    allowed_ips_json TEXT NOT NULL DEFAULT '[]',
    expires_at       INTEGER NOT NULL DEFAULT 0,
    last_used_at     INTEGER NOT NULL DEFAULT 0,
    created_at       INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS nodes (
    id                TEXT PRIMARY KEY,
    name              TEXT NOT NULL UNIQUE,
    is_local          INTEGER NOT NULL DEFAULT 0,
    public_ip         TEXT DEFAULT '',
    agent_port        INTEGER NOT NULL DEFAULT 0,
    region_mode       TEXT NOT NULL DEFAULT 'inherit',
    os                TEXT DEFAULT '',
    arch              TEXT DEFAULT '',
    kernel_version    TEXT DEFAULT '',
    agent_version     TEXT DEFAULT '',
    enroll_token_hash TEXT DEFAULT '',
    agent_secret_hash TEXT NOT NULL DEFAULT '',
    cert_serial       TEXT DEFAULT '',
    cert_fingerprint  TEXT DEFAULT '',
    status            TEXT NOT NULL DEFAULT 'offline',
    latency_ms        INTEGER NOT NULL DEFAULT 0,
    tags_json         TEXT DEFAULT '[]',
    sort_order        INTEGER NOT NULL DEFAULT 0,
    provider          TEXT NOT NULL DEFAULT '',
    node_group        TEXT NOT NULL DEFAULT '',
    expire_at         INTEGER NOT NULL DEFAULT 0,
    billing_cycle     TEXT NOT NULL DEFAULT 'monthly',
    renew_price       REAL NOT NULL DEFAULT 0,
    currency          TEXT NOT NULL DEFAULT 'CNY',
    traffic_limit_gb  REAL NOT NULL DEFAULT 0,
    traffic_reset_day INTEGER NOT NULL DEFAULT 1,
    traffic_mode      TEXT NOT NULL DEFAULT 'both',
    asset_notes       TEXT NOT NULL DEFAULT '',
    last_seen_at      INTEGER NOT NULL DEFAULT 0,
    created_at        INTEGER NOT NULL,
    updated_at        INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS metric_points (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    node_id         TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    ts              INTEGER NOT NULL,
    cpu_pct         REAL NOT NULL,
    mem_pct         REAL NOT NULL,
    mem_used_bytes  INTEGER NOT NULL,
    mem_total_bytes INTEGER NOT NULL,
    load1           REAL NOT NULL,
    load5           REAL NOT NULL,
    load15          REAL NOT NULL,
    net_rx_bps      INTEGER NOT NULL,
    net_tx_bps      INTEGER NOT NULL,
    disk_read_bps   INTEGER NOT NULL,
    disk_write_bps  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_metrics_node_ts ON metric_points(node_id, ts);

CREATE TABLE IF NOT EXISTS app_templates (
    id              TEXT PRIMARY KEY,
    slug            TEXT NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    category        TEXT NOT NULL,
    version         TEXT NOT NULL,
    compose_yaml    TEXT NOT NULL,
    env_schema_json  TEXT NOT NULL DEFAULT '[]',
    description      TEXT NOT NULL DEFAULT '',
    icon             TEXT NOT NULL DEFAULT '',
    homepage         TEXT NOT NULL DEFAULT '',
    tags_json        TEXT NOT NULL DEFAULT '[]',
    post_install     TEXT NOT NULL DEFAULT '',
    backup_paths_json TEXT NOT NULL DEFAULT '[]',
    upgrade_strategy TEXT NOT NULL DEFAULT 'recreate',
    is_builtin       INTEGER NOT NULL DEFAULT 0,
    source_url      TEXT DEFAULT '',
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS compose_stacks (
    id            TEXT PRIMARY KEY,
    node_id       TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    work_dir      TEXT NOT NULL,
    template_slug TEXT DEFAULT '',
    compose_yaml  TEXT NOT NULL,
    env_enc       TEXT DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'stopped',
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    UNIQUE(node_id, name)
);

CREATE TABLE IF NOT EXISTS dns_accounts (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    provider        TEXT NOT NULL,
    credentials_enc TEXT NOT NULL,
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS acme_accounts (
    id                TEXT PRIMARY KEY,
    email             TEXT NOT NULL,
    ca_provider       TEXT NOT NULL,
    private_key_enc   TEXT NOT NULL,
    registration_json TEXT NOT NULL,
    eab_kid           TEXT DEFAULT '',
    created_at        INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS certificates (
    id              TEXT PRIMARY KEY,
    primary_domain  TEXT NOT NULL,
    domains_json    TEXT NOT NULL,
    source          TEXT NOT NULL,
    challenge_type  TEXT NOT NULL,
    issue_node_id   TEXT NOT NULL DEFAULT 'local',
    acme_account_id TEXT REFERENCES acme_accounts(id) ON DELETE SET NULL,
    dns_account_id  TEXT REFERENCES dns_accounts(id) ON DELETE SET NULL,
    cert_pem        TEXT NOT NULL,
    key_pem_enc     TEXT NOT NULL,
    issuer          TEXT DEFAULT '',
    not_before      INTEGER NOT NULL DEFAULT 0,
    not_after       INTEGER NOT NULL DEFAULT 0,
    auto_renew      INTEGER NOT NULL DEFAULT 1,
    renew_status    TEXT NOT NULL DEFAULT 'ok',
    renew_error     TEXT DEFAULT '',
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS websites (
    id                 TEXT PRIMARY KEY,
    node_id            TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    name               TEXT NOT NULL,
    domains_json       TEXT NOT NULL,
    engine             TEXT NOT NULL DEFAULT 'openresty',
    site_type          TEXT NOT NULL,
    listen_ports_json  TEXT NOT NULL DEFAULT '[80]',
    root_dir           TEXT DEFAULT '',
    proxy_target       TEXT DEFAULT '',
    websocket_enabled  INTEGER NOT NULL DEFAULT 1,
    cert_id            TEXT REFERENCES certificates(id) ON DELETE SET NULL,
    https_enabled      INTEGER NOT NULL DEFAULT 0,
    force_https        INTEGER NOT NULL DEFAULT 0,
    http2_enabled      INTEGER NOT NULL DEFAULT 1,
    http3_enabled      INTEGER NOT NULL DEFAULT 0,
    access_log_enabled INTEGER NOT NULL DEFAULT 1,
    custom_conf        TEXT DEFAULT '',
    vhost_path         TEXT NOT NULL,
    extra_conf         TEXT NOT NULL DEFAULT '',
    extra_conf_path    TEXT NOT NULL DEFAULT '',
    options_json       TEXT NOT NULL DEFAULT '{}',
    security_json      TEXT NOT NULL DEFAULT '{}',
    enabled            INTEGER NOT NULL DEFAULT 1,
    status             TEXT NOT NULL DEFAULT 'active',
    created_at         INTEGER NOT NULL,
    updated_at         INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS db_servers (
    id                 TEXT PRIMARY KEY,
    node_id            TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    name               TEXT NOT NULL,
    engine             TEXT NOT NULL,
    deploy_mode        TEXT NOT NULL,
    container_id       TEXT DEFAULT '',
    host               TEXT NOT NULL,
    port               INTEGER NOT NULL,
    admin_user         TEXT DEFAULT '',
    admin_password_enc TEXT DEFAULT '',
    image              TEXT NOT NULL DEFAULT '',
    config_json        TEXT NOT NULL DEFAULT '{}',
    service_name       TEXT NOT NULL DEFAULT '',
    conf_path          TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL DEFAULT 'unknown',
    created_at         INTEGER NOT NULL,
    updated_at         INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS db_databases (
    id           TEXT PRIMARY KEY,
    server_id    TEXT NOT NULL REFERENCES db_servers(id) ON DELETE CASCADE,
    db_name      TEXT NOT NULL,
    username     TEXT DEFAULT '',
    password_enc TEXT DEFAULT '',
    charset      TEXT DEFAULT 'utf8mb4',
    remark       TEXT DEFAULT '',
    created_at   INTEGER NOT NULL,
    UNIQUE(server_id, db_name)
);

CREATE TABLE IF NOT EXISTS storage_targets (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    type       TEXT NOT NULL,
    config_enc TEXT NOT NULL,
    is_default INTEGER NOT NULL DEFAULT 0,
    status     TEXT NOT NULL DEFAULT 'unknown',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS backup_records (
    id           TEXT PRIMARY KEY,
    node_id      TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    category     TEXT NOT NULL,
    source_id    TEXT DEFAULT '',
    source_name  TEXT NOT NULL,
    storage_id   TEXT NOT NULL REFERENCES storage_targets(id) ON DELETE RESTRICT,
    object_path  TEXT NOT NULL,
    size_bytes   INTEGER NOT NULL DEFAULT 0,
    sha256       TEXT DEFAULT '',
    is_encrypted INTEGER NOT NULL DEFAULT 0,
    status       TEXT NOT NULL,
    error_msg    TEXT DEFAULT '',
    started_at   INTEGER NOT NULL,
    finished_at  INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_backups_cat_time ON backup_records(category, created_at DESC);

CREATE TABLE IF NOT EXISTS forward_rules (
    id             TEXT PRIMARY KEY,
    entry_node_id  TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    listen_port    INTEGER NOT NULL,
    protocol       TEXT NOT NULL,
    target_node_id TEXT REFERENCES nodes(id) ON DELETE CASCADE,
    target_addr    TEXT NOT NULL,
    target_port    INTEGER NOT NULL DEFAULT 0,
    bind_addr      TEXT NOT NULL DEFAULT '',
    auto_firewall  INTEGER NOT NULL DEFAULT 1,
    enabled        INTEGER NOT NULL DEFAULT 1,
    runtime_status TEXT NOT NULL DEFAULT 'active',
    runtime_error  TEXT DEFAULT '',
    rx_bytes       INTEGER NOT NULL DEFAULT 0,
    tx_bytes       INTEGER NOT NULL DEFAULT 0,
    remark         TEXT DEFAULT '',
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL,
    UNIQUE(entry_node_id, protocol, listen_port)
);

CREATE TABLE IF NOT EXISTS runtime_venvs (
    id         TEXT PRIMARY KEY,
    node_id    TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    lang       TEXT NOT NULL DEFAULT 'python',
    venv_path  TEXT NOT NULL,
    version    TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    UNIQUE(node_id, venv_path)
);

CREATE TABLE IF NOT EXISTS ssh_keys (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL UNIQUE,
    algorithm       TEXT NOT NULL,
    public_key      TEXT NOT NULL,
    private_key_enc TEXT NOT NULL,
    passphrase_enc  TEXT DEFAULT '',
    fingerprint     TEXT NOT NULL,
    created_at      INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS ssh_hosts (
    id                TEXT PRIMARY KEY,
    name              TEXT NOT NULL,
    group_name        TEXT DEFAULT 'default',
    host              TEXT NOT NULL,
    port              INTEGER NOT NULL DEFAULT 22,
    username          TEXT NOT NULL DEFAULT 'root',
    auth_type         TEXT NOT NULL,
    ssh_key_id        TEXT REFERENCES ssh_keys(id) ON DELETE SET NULL,
    password_enc      TEXT DEFAULT '',
    last_connected_at INTEGER NOT NULL DEFAULT 0,
    remark            TEXT DEFAULT '',
    created_at        INTEGER NOT NULL,
    updated_at        INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS file_trash (
    id            TEXT PRIMARY KEY,
    node_id       TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    original_path TEXT NOT NULL,
    trash_token   TEXT NOT NULL UNIQUE,
    is_dir        INTEGER NOT NULL DEFAULT 0,
    size_bytes    INTEGER NOT NULL DEFAULT 0,
    deleted_by    TEXT NOT NULL,
    deleted_at    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_trash_node_time ON file_trash(node_id, deleted_at DESC);

CREATE TABLE IF NOT EXISTS wg_networks (
    id             TEXT PRIMARY KEY,
    interface_name TEXT NOT NULL DEFAULT 'wg0',
    cidr           TEXT NOT NULL DEFAULT '10.66.0.0/24',
    listen_port    INTEGER NOT NULL DEFAULT 51820,
    hub_node_id    TEXT NOT NULL REFERENCES nodes(id) ON DELETE RESTRICT,
    mtu            INTEGER NOT NULL DEFAULT 1420,
    auto_firewall  INTEGER NOT NULL DEFAULT 1,
    enabled        INTEGER NOT NULL DEFAULT 1,
    updated_at     INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS wg_peers (
    id                TEXT PRIMARY KEY,
    network_id        TEXT NOT NULL REFERENCES wg_networks(id) ON DELETE CASCADE,
    peer_type         TEXT NOT NULL,
    node_id           TEXT REFERENCES nodes(id) ON DELETE CASCADE,
    name              TEXT NOT NULL,
    overlay_ip        TEXT NOT NULL UNIQUE,
    public_key        TEXT NOT NULL,
    private_key_enc   TEXT NOT NULL,
    preshared_key_enc TEXT DEFAULT '',
    endpoint          TEXT DEFAULT '',
    is_nat            INTEGER NOT NULL DEFAULT 0,
    keepalive_sec     INTEGER NOT NULL DEFAULT 25,
    allowed_ips_json  TEXT NOT NULL DEFAULT '[]',
    rx_bytes          INTEGER NOT NULL DEFAULT 0,
    tx_bytes          INTEGER NOT NULL DEFAULT 0,
    last_handshake_at INTEGER NOT NULL DEFAULT 0,
    enabled           INTEGER NOT NULL DEFAULT 1,
    created_at        INTEGER NOT NULL,
    updated_at        INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS cron_jobs (
    id              TEXT PRIMARY KEY,
    node_id         TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    job_type        TEXT NOT NULL,
    cron_expr       TEXT NOT NULL,
    payload_json    TEXT NOT NULL,
    storage_id      TEXT REFERENCES storage_targets(id) ON DELETE SET NULL,
    retention_count INTEGER NOT NULL DEFAULT 7,
    timeout_sec     INTEGER NOT NULL DEFAULT 1800,
    alert_on_fail   INTEGER NOT NULL DEFAULT 1,
    enabled         INTEGER NOT NULL DEFAULT 1,
    last_run_at     INTEGER NOT NULL DEFAULT 0,
    last_status     TEXT DEFAULT '',
    next_run_at     INTEGER NOT NULL DEFAULT 0,
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS cron_job_runs (
    id           TEXT PRIMARY KEY,
    job_id       TEXT NOT NULL REFERENCES cron_jobs(id) ON DELETE CASCADE,
    trigger_type TEXT NOT NULL,
    started_at   INTEGER NOT NULL,
    finished_at  INTEGER NOT NULL DEFAULT 0,
    duration_ms  INTEGER NOT NULL DEFAULT 0,
    exit_code    INTEGER NOT NULL DEFAULT 0,
    status       TEXT NOT NULL,
    output_log   TEXT DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_job_runs ON cron_job_runs(job_id, started_at DESC);

CREATE TABLE IF NOT EXISTS notify_channels (
    id                     TEXT PRIMARY KEY,
    name                   TEXT NOT NULL,
    channel_type           TEXT NOT NULL,
    config_enc             TEXT NOT NULL,
    subscribed_events_json TEXT NOT NULL,
    enabled                INTEGER NOT NULL DEFAULT 1,
    created_at             INTEGER NOT NULL,
    updated_at             INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS alert_rules (
    id                TEXT PRIMARY KEY,
    node_id           TEXT NOT NULL,
    metric_type       TEXT NOT NULL,
    threshold         REAL NOT NULL,
    duration_sec      INTEGER NOT NULL DEFAULT 60,
    cooldown_sec      INTEGER NOT NULL DEFAULT 1800,
    enabled           INTEGER NOT NULL DEFAULT 1,
    last_triggered_at INTEGER NOT NULL DEFAULT 0,
    created_at        INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_logs (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     TEXT DEFAULT '',
    username    TEXT DEFAULT '',
    category    TEXT NOT NULL,
    node_id     TEXT DEFAULT '',
    module      TEXT NOT NULL,
    action      TEXT NOT NULL,
    target      TEXT DEFAULT '',
    ip          TEXT NOT NULL,
    user_agent  TEXT DEFAULT '',
    status_code INTEGER NOT NULL,
    latency_ms  INTEGER NOT NULL,
    detail_json TEXT DEFAULT '{}',
    created_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_created ON audit_logs(created_at DESC);

CREATE TABLE IF NOT EXISTS async_tasks (
    id          TEXT PRIMARY KEY,
    node_id     TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    task_type   TEXT NOT NULL,
    title       TEXT NOT NULL,
    status      TEXT NOT NULL,
    log_text    TEXT DEFAULT '',
    started_at  INTEGER NOT NULL,
    finished_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS config_snapshots (
    id          TEXT PRIMARY KEY,
    node_id     TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    target_path TEXT NOT NULL,
    content     TEXT NOT NULL,
    created_by  TEXT NOT NULL,
    created_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_snap_node_path ON config_snapshots(node_id, target_path, created_at DESC);

CREATE TABLE IF NOT EXISTS docker_registries (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL UNIQUE,
    registry_url TEXT NOT NULL,
    username     TEXT DEFAULT '',
    password_enc TEXT DEFAULT '',
    is_mirror    INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS cve_scans (
    id             TEXT PRIMARY KEY,
    node_id        TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    scope          TEXT NOT NULL,
    total_packages INTEGER NOT NULL DEFAULT 0,
    vuln_count     INTEGER NOT NULL DEFAULT 0,
    high_count     INTEGER NOT NULL DEFAULT 0,
    findings_json  TEXT NOT NULL DEFAULT '[]',
    scanned_at     INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS ai_providers (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    base_url    TEXT NOT NULL,
    api_key_enc TEXT NOT NULL,
    model       TEXT NOT NULL,
    is_default  INTEGER NOT NULL DEFAULT 0,
    enabled     INTEGER NOT NULL DEFAULT 1,
    updated_at  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS ip_blacklist (
    ip              TEXT PRIMARY KEY,
    failed_attempts INTEGER NOT NULL DEFAULT 0,
    banned_until    INTEGER NOT NULL DEFAULT 0,
    reason          TEXT DEFAULT '',
    last_attempt_at INTEGER NOT NULL DEFAULT 0,
    created_at      INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ip_blacklist_until ON ip_blacklist(banned_until);

CREATE TABLE IF NOT EXISTS node_quality_runs (
    id              TEXT PRIMARY KEY,
    task_id         TEXT DEFAULT '',
    target_type     TEXT NOT NULL,
    target_id       TEXT DEFAULT '',
    target_name     TEXT NOT NULL,
    target_host     TEXT DEFAULT '',
    options_json    TEXT NOT NULL DEFAULT '{}',
    status          TEXT NOT NULL DEFAULT 'running',
    progress_json   TEXT NOT NULL DEFAULT '{}',
    summary_json    TEXT NOT NULL DEFAULT '{}',
    report_json     TEXT NOT NULL DEFAULT '{}',
    markdown_report TEXT NOT NULL DEFAULT '',
    log_text        TEXT NOT NULL DEFAULT '',
    error_msg       TEXT DEFAULT '',
    started_at      INTEGER NOT NULL,
    finished_at     INTEGER NOT NULL DEFAULT 0,
    duration_sec    INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_nq_runs_started ON node_quality_runs(started_at DESC);

CREATE TABLE IF NOT EXISTS iperf3_runs (
    id           TEXT PRIMARY KEY,
    task_id      TEXT DEFAULT '',
    source_type  TEXT NOT NULL,
    source_id    TEXT DEFAULT '',
    source_name  TEXT NOT NULL,
    source_host  TEXT DEFAULT '',
    peer_type    TEXT NOT NULL,
    peer_id      TEXT DEFAULT '',
    peer_name    TEXT NOT NULL,
    peer_host    TEXT NOT NULL,
    peer_port    INTEGER NOT NULL DEFAULT 5201,
    options_json TEXT NOT NULL DEFAULT '{}',
    status       TEXT NOT NULL DEFAULT 'running',
    summary_json TEXT NOT NULL DEFAULT '{}',
    result_json  TEXT NOT NULL DEFAULT '{}',
    log_text     TEXT NOT NULL DEFAULT '',
    error_msg    TEXT DEFAULT '',
    started_at   INTEGER NOT NULL,
    finished_at  INTEGER NOT NULL DEFAULT 0,
    duration_sec INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_iperf3_runs_started ON iperf3_runs(started_at DESC);

CREATE TABLE IF NOT EXISTS ssh_known_hosts (
    host_port     TEXT PRIMARY KEY,
    key_type      TEXT NOT NULL,
    fingerprint   TEXT NOT NULL,
    first_seen_at INTEGER NOT NULL,
    last_seen_at  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS traffic_daily (
    node_id    TEXT NOT NULL DEFAULT 'local',
    day_date   TEXT NOT NULL,
    rx_bytes   INTEGER NOT NULL DEFAULT 0,
    tx_bytes   INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY(node_id, day_date)
);

CREATE TABLE IF NOT EXISTS ssh_bans (
    ip           TEXT PRIMARY KEY,
    fail_count   INTEGER NOT NULL DEFAULT 0,
    target_user  TEXT DEFAULT '',
    reason       TEXT DEFAULT '',
    banned_at    INTEGER NOT NULL,
    banned_until INTEGER NOT NULL DEFAULT 0,
    fw_rule_note TEXT DEFAULT ''
);

CREATE TABLE IF NOT EXISTS remote_mounts (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    mount_type  TEXT NOT NULL,
    source_uri  TEXT NOT NULL,
    mount_point TEXT NOT NULL UNIQUE,
    options_enc TEXT DEFAULT '',
    auto_mount  INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS uptime_monitors (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    monitor_type    TEXT NOT NULL,
    probe_node_id   TEXT NOT NULL DEFAULT 'local',
    target          TEXT NOT NULL,
    interval_sec    INTEGER NOT NULL DEFAULT 60,
    timeout_sec     INTEGER NOT NULL DEFAULT 10,
    expect_code     INTEGER NOT NULL DEFAULT 200,
    expect_codes    TEXT NOT NULL DEFAULT '',
    expect_keyword  TEXT DEFAULT '',
    method          TEXT NOT NULL DEFAULT 'GET',
    headers_json    TEXT NOT NULL DEFAULT '{}',
    body            TEXT NOT NULL DEFAULT '',
    cert_days       INTEGER NOT NULL DEFAULT -1,
    enabled         INTEGER NOT NULL DEFAULT 1,
    last_status     TEXT NOT NULL DEFAULT 'unknown',
    last_latency_ms INTEGER NOT NULL DEFAULT 0,
    last_error      TEXT DEFAULT '',
    last_checked_at INTEGER NOT NULL DEFAULT 0,
    total_checks    INTEGER NOT NULL DEFAULT 0,
    success_checks  INTEGER NOT NULL DEFAULT 0,
    consec_fails    INTEGER NOT NULL DEFAULT 0,
    alert_firing    INTEGER NOT NULL DEFAULT 0,
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS monitor_checks (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    monitor_id  TEXT NOT NULL REFERENCES uptime_monitors(id) ON DELETE CASCADE,
    status      TEXT NOT NULL,
    latency_ms  INTEGER NOT NULL DEFAULT 0,
    status_code INTEGER NOT NULL DEFAULT 0,
    error_msg   TEXT DEFAULT '',
    checked_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_monitor_checks_mon_ts ON monitor_checks(monitor_id, checked_at DESC);

CREATE TABLE IF NOT EXISTS alert_events (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    node_id    TEXT NOT NULL DEFAULT 'local',
    category   TEXT NOT NULL,
    level      TEXT NOT NULL DEFAULT 'warn',
    title      TEXT NOT NULL,
    message     TEXT NOT NULL,
    ai_analysis TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_alert_events_created ON alert_events(created_at DESC);

CREATE TABLE IF NOT EXISTS ddns_tasks (
    id             TEXT PRIMARY KEY,
    name           TEXT NOT NULL,
    dns_account_id TEXT NOT NULL REFERENCES dns_accounts(id) ON DELETE CASCADE,
    domain         TEXT NOT NULL,
    record_name    TEXT NOT NULL DEFAULT '@',
    record_type    TEXT NOT NULL DEFAULT 'A',
    ip_source      TEXT NOT NULL DEFAULT 'public_v4',
    interval_sec   INTEGER NOT NULL DEFAULT 300,
    ttl            INTEGER NOT NULL DEFAULT 600,
    proxied        INTEGER NOT NULL DEFAULT 0,
    enabled        INTEGER NOT NULL DEFAULT 1,
    last_ip        TEXT DEFAULT '',
    last_status    TEXT NOT NULL DEFAULT 'pending',
    last_error     TEXT DEFAULT '',
    last_run_at    INTEGER NOT NULL DEFAULT 0,
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS script_snippets (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    category    TEXT NOT NULL DEFAULT 'general',
    description TEXT DEFAULT '',
    content     TEXT NOT NULL,
    tags_json   TEXT NOT NULL DEFAULT '[]',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS status_pages (
    id               TEXT PRIMARY KEY,
    slug             TEXT NOT NULL UNIQUE,
    title            TEXT NOT NULL,
    description      TEXT DEFAULT '',
    monitor_ids_json TEXT NOT NULL DEFAULT '[]',
    enabled          INTEGER NOT NULL DEFAULT 1,
    show_targets     INTEGER NOT NULL DEFAULT 0,
    show_nodes       INTEGER NOT NULL DEFAULT 1,
    node_ids_json    TEXT NOT NULL DEFAULT '[]',
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL
);

-- App Store installed instances
CREATE TABLE IF NOT EXISTS installed_apps (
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
);
CREATE INDEX IF NOT EXISTS idx_installed_apps_node ON installed_apps(node_id);

-- RBAC custom roles
CREATE TABLE IF NOT EXISTS roles (
    id               TEXT PRIMARY KEY,
    name             TEXT NOT NULL UNIQUE,
    description      TEXT NOT NULL DEFAULT '',
    permissions_json TEXT NOT NULL DEFAULT '{}',
    is_builtin       INTEGER NOT NULL DEFAULT 0,
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL
);

-- Git deploy pipeline projects & releases
CREATE TABLE IF NOT EXISTS deploy_projects (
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
);
CREATE INDEX IF NOT EXISTS idx_deploy_projects_node ON deploy_projects(node_id);

CREATE TABLE IF NOT EXISTS deploy_releases (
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
);
CREATE INDEX IF NOT EXISTS idx_deploy_releases_proj ON deploy_releases(project_id, started_at DESC);

-- Multi-node latency / packet-loss history (SmokePing style)
CREATE TABLE IF NOT EXISTS node_ping_points (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    node_id     TEXT NOT NULL,
    target_name TEXT NOT NULL,
    target_host TEXT NOT NULL,
    latency_ms  REAL NOT NULL DEFAULT 0,
    loss_pct    REAL NOT NULL DEFAULT 0,
    ts          INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_node_ping_ts ON node_ping_points(node_id, target_name, ts DESC);

-- WebAuthn / Passkey credentials (Face ID / Touch ID / Security Keys)
CREATE TABLE IF NOT EXISTS webauthn_credentials (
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
);
CREATE INDEX IF NOT EXISTS idx_webauthn_user ON webauthn_credentials(user_id);

-- Temporary file share links
CREATE TABLE IF NOT EXISTS file_shares (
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
);
CREATE INDEX IF NOT EXISTS idx_file_shares_token ON file_shares(token);

-- WebSSH session recordings (Asciicast v2)
CREATE TABLE IF NOT EXISTS ssh_recordings (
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
);
CREATE INDEX IF NOT EXISTS idx_ssh_recordings_started ON ssh_recordings(started_at DESC);

CREATE TABLE IF NOT EXISTS automation_rules (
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
);

CREATE TABLE IF NOT EXISTS automation_runs (
    id              TEXT PRIMARY KEY,
    rule_id         TEXT NOT NULL,
    node_id         TEXT NOT NULL DEFAULT 'local',
    trigger_summary TEXT NOT NULL DEFAULT '',
    action_result   TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'ok',
    output_log      TEXT NOT NULL DEFAULT '',
    created_at      INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_automation_runs_created ON automation_runs(created_at DESC);

CREATE TABLE IF NOT EXISTS log_saved_queries (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    query_json TEXT NOT NULL DEFAULT '{}',
    created_by TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS log_alert_rules (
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
);

CREATE TABLE IF NOT EXISTS domain_monitors (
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
);

CREATE TABLE IF NOT EXISTS container_metric_points (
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
);
CREATE INDEX IF NOT EXISTS idx_cmp_node_cid_ts ON container_metric_points(node_id, container_id, ts DESC);

CREATE TABLE IF NOT EXISTS stream_proxies (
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
);

CREATE TABLE IF NOT EXISTS wg_traffic_points (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    peer_id  TEXT NOT NULL,
    rx_bytes INTEGER NOT NULL DEFAULT 0,
    tx_bytes INTEGER NOT NULL DEFAULT 0,
    rx_bps   INTEGER NOT NULL DEFAULT 0,
    tx_bps   INTEGER NOT NULL DEFAULT 0,
    ts       INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_wg_tp_peer_ts ON wg_traffic_points(peer_id, ts DESC);

CREATE TABLE IF NOT EXISTS sso_providers (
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
);

CREATE TABLE IF NOT EXISTS user_identities (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider_id TEXT NOT NULL REFERENCES sso_providers(id) ON DELETE CASCADE,
    subject     TEXT NOT NULL,
    email       TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    UNIQUE(provider_id, subject)
);

CREATE TABLE IF NOT EXISTS ai_playbooks (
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
);

CREATE TABLE IF NOT EXISTS incremental_repos (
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
);

CREATE TABLE IF NOT EXISTS mobile_push_tokens (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    platform     TEXT NOT NULL,
    device_name  TEXT NOT NULL DEFAULT '',
    token        TEXT NOT NULL,
    endpoint_url TEXT NOT NULL DEFAULT '',
    enabled      INTEGER NOT NULL DEFAULT 1,
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_mobile_push_user ON mobile_push_tokens(user_id);

CREATE TABLE IF NOT EXISTS env_groups (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    vars_enc    TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS external_plugins (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    category     TEXT NOT NULL DEFAULT 'general',
    description  TEXT NOT NULL DEFAULT '',
    endpoint_url TEXT NOT NULL,
    token_enc    TEXT NOT NULL DEFAULT '',
    enabled      INTEGER NOT NULL DEFAULT 1,
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS zerotrust_policies (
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
);

CREATE TABLE IF NOT EXISTS zerotrust_tunnels (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    local_port   INTEGER NOT NULL UNIQUE,
    target_addr  TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT 'offline',
    last_seen_at INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS pve_clusters (
    id               TEXT PRIMARY KEY,
    name             TEXT NOT NULL,
    api_url          TEXT NOT NULL,
    token_id         TEXT NOT NULL,
    token_secret_enc TEXT NOT NULL DEFAULT '',
    insecure_tls     INTEGER NOT NULL DEFAULT 0,
    enabled          INTEGER NOT NULL DEFAULT 1,
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS ai_gateway_keys (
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
);
`
