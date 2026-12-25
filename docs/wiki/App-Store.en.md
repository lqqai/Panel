[中文](App-Store) | **English**

# App Store

The App Store packages popular self-hosted software as **Docker Compose templates**: you fill in a form and Panel generates and starts the Compose project. It ships with **32 built-in templates**, supports remote online sync, and falls back to an offline built-in index.

## Built-in templates (`appstore/index.json`)

`openresty`, `nginx`, `caddy`, `postgres`, `mysql`, `redis`, `minio`, `vaultwarden`, `uptime-kuma`, `gitea`, `memos`, `alist`, `qbittorrent`, `transmission`, `jellyfin`, `navidrome`, `nezha`, `sing-box`, `xray`, `n8n`, `wordpress`, `halo`, `syncthing`, `adguard-home`, `freshrss`, `portainer`, `nextcloud`, `paperless-ngx`, `beszel`, `immich`, `npm`, `pgvector`.

> Need PHP / WordPress? Install the `wordpress` template (WordPress + MariaDB) and bind a reverse proxy — Panel itself has no native PHP-FPM.

## Installing an app

1. Open **Apps** → **App Store** and pick a template.
2. Fill in the form:
   - fields marked as random (for example database passwords) are **generated server-side**;
   - ports are checked for **conflicts on the host**;
   - fields can carry Chinese / English help text (`help_zh` / `help_en`).
3. Optional: **bind a domain during install** — Panel creates the reverse-proxy site and requests an HTTPS certificate through HTTP-01 (see [Websites and Certificates](Websites-and-Certs.en)).
4. When the install finishes, the template's `post_install` notes are shown (default account, reverse-proxy hints, and so on). The app then appears under **My Apps** with open-app, bind-domain and upgrade actions.

## Managing installed apps

The related endpoints live under `/api/v1/apps/installed/*`:

- **Upgrade**: one click, with an **automatic backup before the upgrade and automatic rollback on failure**; the template upgrade strategy defaults to `recreate`.
- **Backup**: one-click backup into the [backup center](Backup-and-Restore.en) (a template's `backup_paths` lists the suggested data paths).
- **Start / stop / restart**: via the action endpoint.
- **Uninstall**: you can choose whether to keep the data.

## Template sources and import

- **Remote sync**: `POST /api/v1/apps/templates/sync` pulls a JSON index from the configured sources, which are managed through `GET/PUT /api/v1/apps/sources`. When the remote is unreachable, the built-in offline index is used.
- **Import**: **CasaOS / 1Panel / plain Compose** files can be imported and converted into a form (`POST /api/v1/apps/templates/import-compose`).
- **Custom templates**: you can also add and delete your own templates.

## Contributing a template

Templates live in `appstore/apps/<slug>/` in the repository:

```text
appstore/
  index.json                    # aggregated index
  apps/<slug>/
    app.json                    # metadata and form fields
    docker-compose.yml          # variables use ${VAR:-default}
```

Highlights (see `appstore/README.md` in the repository for the full guide):

- `<slug>` may contain only lowercase letters, digits and hyphens.
- Pin image versions instead of using bare `latest`; bind web ports to `127.0.0.1:${PORT:-xxxx}:yyyy` by default and use relative data paths (for example `./data:/data`) so automatic backup and rollback work.
- `app.json` requires `slug` / `name` / `category` / `description` / `version`; `fields` supports `text`, `password`, `number`, `port`, `select`, `bool` and `path`, and `"random": true` lets the server generate a random value.
- After adding or changing a template, update both `appstore/index.json` and `internal/server/appstore/builtin_index.json`, then run `go test -v -count=1 ./internal/server/appstore/`.

---

**Sources**: `appstore/index.json` (32 slugs), `appstore/README.md` (layout, fields, validation command), `internal/server/api/handlers_appstore.go` (`/api/v1/apps/*` routes), `README.md` (App Store highlights, WordPress note), `CHANGELOG.md` (v1.0.0 one-click upgrade / backup / random secrets / port-conflict detection / import).
