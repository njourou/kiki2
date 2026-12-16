# Kiki v2

Multi-user WhatsApp AI assistant control plane in Go. Hermes stays the agent runtime at `127.0.0.1:19642`. This repo never touches the v1 (`amani`) instance.

## Architecture

```
User → WhatsApp → kiki2-gateway → Redis queue → kiki2-worker → Hermes
                                     ↕                    ↕
                              Postgres memory     /workspaces/<user>/
```

| Binary | Role |
|--------|------|
| `kiki2-gateway` | Only process that talks to WhatsApp. Identify user → enqueue. Stateless. |
| `kiki2-worker` | Pulls per-user jobs, injects memory, runs Hermes inside that user's sandbox. |

## Layout

```
cmd/kiki2-gateway/   inbound + outbound messaging
cmd/kiki2-worker/    queue consumer + Hermes runner
internal/
  config/            env config (no secrets logged)
  db/                Postgres pool
  migrate/           versioned SQL migrations
  store/             users, messages, notes, memories, relay, usage
  memory/            three-tier retrieval + working-notes tool
  queue/             Redis per-user lanes (debounce, inject, cancel)
  workspace/         sandboxed paths + library/INDEX.md
  hermes/            HTTP client to Hermes OpenAI-compatible API
  gateway/           pluggable adapters (fake, Cloud API later)
  job/               turn pipeline (classify → memory → hermes → reply)
migrations/          001_*.sql
templates/workspace/ seed files for new user sandboxes
deploy/              systemd unit sketches
```

## Workspaces

Each user gets `/srv/kiki2/workspaces/<user_id>/` (configurable root):

```
PROFILE.md
library/
  INDEX.md          # searched BEFORE writing new scripts
  <project>/
docs/
tmp/
skills/             # optional per-user skills
```

Path escape is rejected in Go. On the server, workers should also run under bubblewrap / container so Hermes cannot see outside the workspace.

## Build order (brief)

1. Postgres schema ✅
2. Worker + Redis queue (skeleton)
3. Memory retrieval + working notes
4. Sandboxed workspaces + script library ✅
5. Gateway fake adapter → e2e dummy user
6. WhatsApp adapters
7. Relay, budgets, dashboard, backups
8. Migrate v1 users when stable

## Run locally

```bash
go test ./...
go run ./cmd/kiki2-gateway
go run ./cmd/kiki2-worker
```

## Environment

| Variable | Default | Purpose |
|----------|---------|---------|
| `KIKI2_DATABASE_URL` | | Postgres DSN (`kiki2` db) |
| `KIKI2_REDIS_ADDR` | `127.0.0.1:6379` | Redis |
| `KIKI2_REDIS_DB` | `9` | Redis DB |
| `KIKI2_REDIS_PREFIX` | `kiki2:` | Key prefix |
| `KIKI2_HERMES_URL` | `http://127.0.0.1:19642` | Hermes API |
| `KIKI2_HERMES_API_KEY` | | Hermes API key if required |
| `KIKI2_WORKSPACES_ROOT` | `./var/workspaces` | Sandbox root |
| `KIKI2_GATEWAY_ADDR` | `127.0.0.1:8090` | Gateway listen |
| `KIKI2_DEBOUNCE` | `2s` | Per-user message debounce |
| `KIKI2_OWNER_PHONE` | | Shem — full access exception |
| `KIKI2_DASHBOARD_TOKEN` | | Token for `/dashboard` WhatsApp inbox (required to enable) |

Owner message inbox: open `http://127.0.0.1:8090/dashboard?token=…` (SSH tunnel recommended). Never log DSNs, API keys, or full message bodies.
