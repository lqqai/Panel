[中文](CLI-Rescue) | **English**

# CLI Rescue Commands

The installer creates the symlink `/usr/local/bin/panel` → `/opt/panel/panel-server`. When the `panel-server` binary is invoked with a subcommand it **does not start the server**; it reads and writes the panel database directly to perform the rescue action, so it works even when you cannot log in to the web UI.

> Run these as **root** on the server. The data directory is located through the `PANEL_DATA_DIR` environment variable: for root the default is `/opt/panel/data`, for non-root it is `./data` in the current directory. If you installed with a custom `--data-dir`, your shell does not have the environment variables of the systemd unit, so pass it explicitly:
> ```bash
> PANEL_DATA_DIR=/your/data/dir panel info
> ```

## Command reference

| Command | What it does |
|---|---|
| `panel info` | Shows version and build time, data directory, Web / Agent Hub ports, secret entrance, network region, IP whitelist and the number of currently active IP blacklist entries |
| `panel version` | Shows only the version, OS / architecture and build time |
| `panel reset-password [new-password]` | Resets the `admin` password; without an argument it generates a random one and prints it. It also **clears the IP blacklist, resets failure counters / locks and signs out all sessions** |
| `panel reset-2fa` | Emergency-disables two-factor authentication for `admin` (clears the TOTP secret) |
| `panel reset-entrance [code]` | Sets the secret entrance to `code`; with no argument it **clears** the entrance |
| `panel reset-whitelist` | Clears the IP whitelist (sets `ip_whitelist` to `[]`) |
| `panel reset-blacklist [ip]` (alias `panel unban [ip]`) | With an IP: unbans just that IP; without: clears the whole blacklist and resets failure counters and locks of all users |
| `panel reset-https` | Clears the custom HTTPS certificate settings and deletes the `panel-tls.*` and `panel-acme.*` files; **a self-signed certificate is regenerated after restarting `panel-server`** (production Linux always enforces HTTPS) |
| `panel update [--url <url>] [--repo <owner/repo>] [--file <local file>]` | Update to a new version; see [Install and Ports](Install-and-Ports.en) |
| `panel uninstall [--yes\|-y] [--keep-data]` | Uninstall; see [Install and Ports](Install-and-Ports.en) |

An unknown subcommand prints a usage line listing the available commands.

## Common scenarios

**Forgot the password, or blocked by the 24-hour blacklist**

```bash
panel reset-password            # random new password, printed in the terminal
# or choose one:
panel reset-password 'N3w-Str0ng-Pass'
```

A password given on the command line stays in your shell history, so change it afterwards and clean the history. If you are only IP-banned and still know the password: `panel reset-blacklist <your IP>`.

**Lost the 2FA device and have no recovery codes**

```bash
panel reset-2fa
```

Then log in with the password and enable 2FA again.

**Forgot the secret entrance / want to turn it off**

```bash
panel info                # look at the "Entrance" line
panel reset-entrance      # clear it
panel reset-entrance my-secret-path   # set a new one
```

**A bad whitelist locked you out**

```bash
panel reset-whitelist
```

**A broken HTTPS certificate or expired domain certificate stops browsers / agents from connecting**

```bash
panel reset-https
systemctl restart panel-server
```

## Docker deployment

```bash
docker exec -it panel-server panel info
docker exec -it panel-server panel reset-password
```

The container image also provides `/usr/local/bin/panel`, and the data directory comes from `PANEL_DATA_DIR=/opt/panel/data`.

## `panel-agent` on remote nodes

`panel-agent` on a remote node offers the same rescue subcommands: `info`, `update`, `reset-password`, `reset-2fa`, `reset-whitelist`, `reset-blacklist` (`unban`), `reset-entrance`, `reset-https` and `version`. They operate on **that agent's own data directory** (`/opt/panel/agent-data` for root); `reset-password` additionally enables `local_auth_override` so the agent's built-in Web UI uses the local password.

---

**Sources**: `runRescueCLI` in `cmd/panel-server/main.go` (the `case` and behavior of every subcommand: `reset-password` clearing blacklist and sessions, `reset-blacklist` / `unban`, `reset-entrance`, files removed by `reset-https`, `info` output fields, `defaultDataDir`), `runAgentRescueCLI` in `cmd/panel-agent/main.go`, `scripts/install.sh` (`/usr/local/bin/panel` symlink), `Dockerfile`, `README.md` ("Update, uninstall and rescue commands"). Every command listed here was verified to exist in the source.
