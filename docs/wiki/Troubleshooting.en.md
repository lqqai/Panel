[中文](Troubleshooting) | **English**

# Troubleshooting

Collect these three things first and most problems become easy to pin down:

```bash
systemctl status panel-server                 # is the service running?
journalctl -u panel-server -n 200 --no-pager  # recent logs
panel info                                    # ports, secret entrance, whitelist, blacklist count
```

Panel has a built-in health endpoint: `curl -k https://127.0.0.1:18888/api/v1/health` (use your actual Web port). Log level and format are adjustable with the `PANEL_LOG_LEVEL` and `PANEL_LOG_FORMAT=text|json` environment variables (add `Environment=` lines via `systemctl edit panel-server`, then restart the service).

## The web page does not open

| Symptom | Likely cause and fix |
|---|---|
| Connection times out | The cloud security group / server firewall does not allow the Web port (`18888/tcp` by default). The installer only opens ports automatically when `ufw` / `firewalld` is active |
| Connection refused | `panel-server` is not running or the port is wrong: check `systemctl status panel-server` and `panel info` |
| Service restarts repeatedly; logs show `web listen …` / `api listen …` errors | Another process occupies the port. Find it with `ss -lntp`, or reinstall with `--web-port` / `--api-port` to change ports |
| Blank 404 page | The **secret entrance** is enabled. Visit `https://<IP>:<port>/<entrance-code>` (or `/entrance/<entrance-code>`); if you forgot the code, `panel info` shows it |
| Browser warns the certificate is untrusted | Expected with the default self-signed certificate; bind a domain and an ACME certificate to remove the warning. Use `https://`, not `http://` |
| `403 IP not in whitelist` | Your IP is not on the whitelist: `panel reset-whitelist` |
| `403` saying the IP is banned for 24 hours | Triggered by 5 accumulated failures on entrance / login / 2FA: `panel reset-blacklist <IP>`; see [CLI Rescue Commands](CLI-Rescue.en) |

## Login problems

- Forgot the password: `panel reset-password`.
- 2FA codes are rejected: make sure the phone clock is accurate; if the device is lost use `panel reset-2fa`.
- Logged out right after login: server-side sessions last 7 days and can be revoked; after `panel reset-password` all sessions are signed out, so just log in again.

## Install / update failures

| Symptom | Fix |
|---|---|
| `Please run as root` | Run as root or with `sudo bash` |
| `Unsupported arch` | Only `x86_64` / `aarch64` are supported |
| `SHA-256 mismatch` / downloading `checksums.txt` fails | The network is tampering or the mirror is incomplete; retry. Use `PANEL_SKIP_CHECKSUM=1` only for a self-hosted internal mirror |
| Does not start after an update | `update.sh` automatically rolls back the binary and database when the new version fails to start. Backups for a manual restore: `<data dir>/backups/pre-update-<ts>.db` and `/opt/panel/panel-server.bak` |
| Database upgrade failed | A backup is written to `backups/pre-migrate-vN-<ts>.db` before every schema upgrade, and failure already rolls back; you can stop the service and copy that backup over `panel.db` |

## Agents / multi-node

**A node stays offline or cannot enroll**

1. On the node: `systemctl status panel-agent` and `journalctl -u panel-agent -f`, and look at the connection error.
2. Make sure the node can reach the master's Hub port (`19999/tcp` by default): `curl -vk https://<master>:19999/` should at least complete a TLS handshake; the cloud security group must allow it.
3. **Certificate fingerprint mismatch**: when enrolled by IP, the agent's `--tls-sha256` pins the master's self-signed certificate fingerprint. If you ran `panel reset-https` (which regenerates the self-signed certificate) or changed certificates, reinstall the agent with a fresh install command.
4. Agents enrolled through a domain with an ACME certificate do not pin a fingerprint. After the master switches to a domain certificate, agents connecting by raw IP should still receive the stable self-signed certificate (fixed in v1.0.2 — make sure both master and agents run a recent version).
5. If you changed the Hub port or domain: the `--master` in the agent unit was written at install time, so reinstall the agent or edit the unit and restart it.

**Node dropped after an upgrade**: the agent has a 90-second watchdog and an `ExecStopPost` rollback (restoring `panel-agent.bak`); wait a moment, and if it does not recover, check `journalctl -u panel-agent` on the node.

## Containers and websites

- 502 on a reverse-proxy site: confirm the upstream container is running and the port mapping is correct. Panel offers upstream 502 detection and one-click container restart.
- Saving site config fails: Panel runs `nginx -t` after writing and rolls back automatically on failure; the log shows the exact syntax error.
- Certificate request fails: HTTP-01 needs the domain to resolve to this server and port `80` to be reachable from the internet; DNS-01 needs the correct DNS provider account. See [Websites and Certificates](Websites-and-Certs.en).
- A Docker-deployed panel cannot see host containers: mount `/var/run/docker.sock`; see [Install and Ports](Install-and-Ports.en).

## Notifications

- Telegram 409: the same bot token is being polled by another program or has a webhook set; see [Alerts and Notifications](Alerts-and-Notifications.en).
- Nothing arrives: click **Test** on the channel first; then check the channel subscribes to the relevant event category (`alert` / `cert` / `backup` / …) and that no maintenance silence window is active.

## Still stuck?

Open an issue in the repository with the output of `panel info` (redact the secret entrance) and the relevant logs. For security-sensitive problems, report privately as described in [SECURITY.md](https://github.com/lqqai/Panel/blob/main/SECURITY.md).

---

**Sources**: `cmd/panel-server/main.go` (listen error messages, `NewTLSOrRedirectListener`, rescue commands), `internal/auth/auth.go` (failure counting and bans), `internal/auth/middleware.go` / `internal/server/api/handlers_auth.go` (`IP not in whitelist`), `scripts/install.sh`, `scripts/update.sh` (`pre-update-*.db`, `.bak` rollback), `internal/store/store.go` (`pre-migrate`), `internal/server/api/handlers_nodes.go` (agent unit, `--tls-sha256`, `ExecStopPost`), `CHANGELOG.md` (v1.0.2 Hub certificate fix, v1.0.0 agent upgrade watchdog), `internal/logging` (`PANEL_LOG_LEVEL` / `PANEL_LOG_FORMAT`), `Dockerfile` (healthcheck).
