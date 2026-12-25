[中文](Backup-and-Restore) | **English**

# Backup and Restore

The backup center (Operations → Backups) backs up panel data, databases, websites and arbitrary directories to local or off-site storage, with scheduling, retention, encryption and one-click restore. Settings → Migration handles full-machine migration.

## Storage targets

| Type | Notes |
|---|---|
| Local | Default target; files are kept in `<data dir>/backups/` (`/opt/panel/data/backups/` by default) |
| S3 | S3-compatible object storage (endpoint / bucket / access key / secret key / path) |
| WebDAV | A WebDAV service |
| SFTP | Pure-Go SFTP v3 |

Storage credentials are stored encrypted by the credential vault (AES-256-GCM); after creating a target you can run "Test connection" (`POST /api/v1/storages/{id}/test`).

## What can be backed up (category)

- **Panel itself** (`panel`): the default source is `panel.db`;
- **Databases**: PostgreSQL / MySQL / MariaDB / Redis instances (a database server must be selected), exported as `.sql.gz`;
- **Websites**: per site;
- **Directories**: any directory (a source path is required).

Apps from the App Store can also be backed up to the backup center in one click; see [App Store](App-Store.en).

## Running, encryption and retention

- Backups run as asynchronous tasks; check the log or cancel from the task drawer. Each record stores size, SHA-256, encryption flag and status.
- **Optional encryption**: when enabled, data is encrypted in AES-256-GCM chunks and the object name ends with `.enc`.
- **Retention**: keep-N policy, default `7`; cleanup is strictly isolated by `node_id`, so nodes never affect each other.
- **Remote nodes**: backup-type scheduled jobs are scheduled by the master; the agent packages the data and streams it back to the master, which writes it to storage. Failures are reported through agent events and raise alerts.
- Create scheduled backups under **Cron Jobs**. Job types are `shell`, `db_backup`, `site_backup`, `dir_backup`, `url_check`, `disk_clean` and `log_rotate`; failures can notify you (see [Alerts and Notifications](Alerts-and-Notifications.en)).

## Restoring

Select a record in the backup list and restore it (`POST /api/v1/backups/{id}/restore`), or download the file. Safety measures:

- Directory restore **refuses** `/` as the target and copies into an isolated staging directory first;
- Before restoring panel data, the backup's `PRAGMA user_version` (schema version) is checked and a `backups/pre-restore-<timestamp>/` backup is created automatically;
- High-risk restores (databases, websites, and so on) require the matching RBAC permission.

## Full-migration bundle

The Settings page exports and imports migration bundles (`POST /api/v1/settings/migration/export|import`):

- A bundle is a `.pmig` file that is **always passphrase-encrypted** (`PNLMIG1` format + Argon2id key derivation + AES-256-GCM);
- The schema version is checked before import and the current data is backed up automatically;
- Use it when changing machines or reinstalling the OS. After migrating, double-check ports, certificates and node connections.

## Other automatic backups

- Before a database schema upgrade: `backups/pre-migrate-vN-<timestamp>.db`;
- Before an update via `panel update`: `backups/pre-update-<timestamp>.db` (the latest 10 are kept).

> Follow the 3-2-1 rule: keep at least one off-site, preferably encrypted, copy and rehearse restores regularly.

---

**Sources**: `internal/server/api/handlers_backups.go` (`category` branches, default `panel.db`, default retention 7, `.enc` suffix, `backups/` directory), `internal/server/api/server_routes.go` (`/api/v1/storages*`, `/api/v1/backups*`, `/api/v1/settings/migration/*`, `/api/v1/crons*`), `docs/ARCHITECTURE.md` (`storage_targets` types, `backup_records`, `cron_jobs.job_type`), `CHANGELOG.md` (v1.0.0 backup encryption / retention / `PNLMIG1` bundles / `pre-restore`, remote-node backup scheduling), `scripts/update.sh`, `internal/store/store.go`.
