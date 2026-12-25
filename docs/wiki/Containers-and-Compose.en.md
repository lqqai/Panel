[中文](Containers-and-Compose) | **English**

# Containers and Compose

Panel manages containers through the Docker Engine Unix socket (`/var/run/docker.sock`) and `docker compose`. Docker is not pre-installed: on the Apps / Containers page you can install it with one click (`POST /api/v1/docker/install`) or adopt an existing setup.

## Containers

- **Lifecycle**: create, start, stop, restart, pause / unpause and delete (deletion requires the `X-Confirm-Action: true` confirmation and can optionally remove volumes).
- **Three ways to create**: the structured form; paste a `docker run ...` command and have it parsed into the form; or write Compose YAML directly.
- **Form ↔ Compose YAML switch**: when creating, editing or reusing a container you can switch losslessly between "Form" and "Compose YAML" (ports, mounts, static network IP / MAC, environment, labels, resource limits, `cap_add`, `devices`, `deploy.resources.limits`, and more), with formatting and copy support. Multi-service YAML can jump straight to the Compose orchestration page.
- **Logs and terminal**: live logs (`/ws/v1/docker/containers/{id}/logs`) and an interactive Exec terminal (`/bin/sh` or `/bin/bash`).
- **Instant status refresh**: after an action the list refreshes again after about 1 s / 3 s / 6 s, and there is a manual refresh button.
- **Domain linkage**: the container list shows bound website domains in reverse, and warns you to update the website upstream when you change a port.

## Image update detection and upgrades

- **Detection**: `POST /api/v1/docker/containers/check-updates` compares against Docker Hub / GHCR / private registries (Bearer auth, multi-arch manifest-list comparison to avoid false positives).
- **One-click upgrade**: pulls the new image and recreates the container (`POST /api/v1/docker/containers/{id}/upgrade`); a rollback tag is created first so you can **roll back** with one click (`.../rollback`).
- **Scheduled policy**: `/api/v1/docker/watch-policies` lets you set "notify only" or "auto-upgrade + rollback on failure" per container.

## Compose orchestration

- **Stacks**: create / edit Compose stacks (YAML plus an encrypted `.env`) and run actions such as `up` / `down` / `restart` / `pull`; deletion needs confirmation.
- **Aggregated logs**: `/ws/v1/docker/stacks/{id}/logs` streams the logs of the whole stack.
- **Auto-discovery and adoption**: `GET /api/v1/docker/stacks/discovered` scans the host for external projects carrying Compose labels, and `POST /api/v1/docker/stacks/adopt` adopts one — ownership of `config_files` is strictly validated, and `docker-compose.yml` plus the sibling `.env` are read.
- **Multi-node**: Compose files can be pushed to many nodes per group (see [Multi-Node Agent](Multi-Node-Agent.en)).
- Compose environment variables are treated as secrets and stored encrypted by the vault; the `viewer` role sees `compose_yaml` and container environment variables redacted.

## Images, volumes, networks and registries

Images (pull, delete, import / export), volumes, custom networks (bridge / macvlan), one-click cleanup (`docker prune`: dangling images, unused networks and build cache), and **registry mirrors and private-registry credentials** (mirrors are written to `daemon.json`; registry passwords are stored encrypted) all live on the same page. With the network region set to "domestic (cn)", Docker installation and registry mirrors automatically switch to mainland-China mirrors.

## Permissions

RBAC can grant access per node and even per **individual container**, for example to share one machine or one container with a friend or co-tenant. See [Security Hardening](Security-Hardening.en).

## Limitation

When the master runs from the Docker Compose deployment it lives inside a container; to manage containers on the host you must mount `/var/run/docker.sock`. See [Install and Ports](Install-and-Ports.en).

> Further "container orchestration" capabilities are under development; see [Roadmap and New Features](Roadmap-and-New-Features.en) (the CHANGELOG is authoritative).

---

**Sources**: `internal/server/api/server_routes.go` (full `/api/v1/docker/*` route table), `docs/ARCHITECTURE.md` (`ContainerCreateSpec`, `docker run` parsing, Compose stacks, WebSocket logs / Exec, regional mirror policy), `CHANGELOG.md` (v1.0.0 Compose two-way editing / image update detection; v1.0.1 discovery and adoption; v1.0.7 update policies / rollback / domain linkage; v1.0.0 no-cache and instant refresh), `README.md`, `docker-compose.yml` (`docker.sock` note).
