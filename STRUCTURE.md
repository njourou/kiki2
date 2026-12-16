# Kiki v2 — Structure

Multi-user WhatsApp AI control plane (Go). Isolated from v1 (`amani`).  
**Live host:** `201.58.225.117` (jump `206.189.3.32`) · home `/srv/kiki2`

---

## Runtime flow

```
User (WhatsApp)
    │
    ├─ Cloud API  ──┐
    └─ Baileys WA ──┼──► kiki2-gateway (:8090)
                    │         │
                    │         ├─ identify user (Postgres)
                    │         ├─ enqueue turn (Redis DB 9, prefix kiki2:)
                    │         └─ outbox → WhatsApp reply
                    │
                    ▼
              kiki2-worker
                    │
                    ├─ memory / tools / quotas / reminders
                    ├─ sandboxd + workspace /srv/kiki2/workspaces/<user_id>/
                    └─ Hermes (:19642) + plugins (e.g. kiki2-phyll)
```

---

## Systemd services (new server)

| Unit | Role |
|------|------|
| `kiki2-gateway` | WhatsApp ingress/egress, dashboard API, outbox drain |
| `kiki2-worker` | Per-user job pipeline → Hermes |
| `kiki2-hermes` | Agent runtime (loopback) |
| `kiki2-hermes-dashboard` | Hermes web UI (loopback) |
| `kiki2-wa` | Baileys adapter (QR / owner allowlist) |
| `kiki2-sandboxd` | Isolated workspace exec |
| `kiki2-inbox` | Next.js inbox UI |
| `kiki2-failwatch` | Friendly failure msgs + owner alerts |
| `mpesa-quota` | Daraja STK top-up callbacks |

---

## Repo layout

```
kiki2/
├── cmd/                      # binaries
│   ├── kiki2-gateway/        # WA in/out, dashboard, ops
│   ├── kiki2-worker/         # queue consumer + Hermes runner
│   ├── kiki2-sandboxd/       # sandbox daemon
│   ├── kiki2-consolidate/    # memory consolidate job
│   ├── seed-phyll/           # Phyll workspace seed
│   ├── seed-ayuma/
│   ├── phyll-status/
│   ├── import-legacy-roster/
│   ├── import-legacy-groups/
│   └── migrate-smoke/
│
├── internal/
│   ├── config/               # env (no secrets logged)
│   ├── db/                   # Postgres pool
│   ├── migrate/              # migration runner
│   ├── store/                # users, messages, memories, quota, recharge, groups
│   ├── memory/               # retrieval + tool surface (notes, Phyll, sendfile…)
│   ├── queue/                # Redis per-user lanes (debounce / inject / cancel)
│   ├── workspace/            # sandbox paths + library INDEX
│   ├── hermes/               # Hermes OpenAI-compatible HTTP client
│   ├── gateway/              # HTTP server, WA adapters, ops pending WA, dashboard
│   ├── job/                  # turn pipeline + stack scrub / identity
│   ├── outbox/               # Redis → WA outbound
│   ├── reminder/             # reminder ticker
│   ├── recharge/             # top-up flow
│   ├── mpesa/                # Daraja
│   ├── relayflow/            # relay bridge
│   ├── sandbox/              # sandbox helpers
│   └── phyll/                # Phyll Composio IG/FB + shop admin client
│
├── migrations/               # 001_init … 008_reminder_recurrence
├── templates/                # SOUL.md + workspace seed files
├── hermes-plugins/
│   └── kiki2-phyll/          # Phyll-only Composio tools (IG/FB + catalog)
├── skills/
│   └── phyll-poster/         # poster / collage / reel scripts
├── wa/                       # Baileys Node adapter (index.mjs)
├── web/
│   └── kiki-inbox/           # Next.js inbox dashboard
├── deploy/                   # systemd units + bwrap helper
├── scripts/                  # ops / one-shot helpers
├── assets/                   # mascot images
├── go.mod / go.sum
└── README.md
```

---

## Server layout (`/srv/kiki2`)

```
/srv/kiki2/
├── app/                      # checked-out / deployed source (mirrors repo)
├── bin/                      # live binaries (gateway, worker, sandboxd, seeds…)
├── secrets/
│   ├── kiki2.env             # main env (DB, Redis, allowlists, keys)
│   ├── wacloud.env           # Meta Cloud API
│   └── composio_user_data.json
├── workspaces/               # one sandbox per user  u_<phone>/ or uuid/
│   └── <user>/
│       ├── library/INDEX.md          # create-once (user-owned)
│       ├── docs/WORKSPACE.md         # managed seed (hash-synced)
│       ├── tmp/ inbox/
│       └── skills/                   # personal extras only
├── skills/ → /skills                 # shared RO mount (KIKI2_SKILLS_ROOT)
├── .hermes/                  # Hermes home (sessions, plugins, skills, logs)
├── wa/ · wa2/                # Baileys runtime dirs
├── wa-auth*/                 # Baileys session state (sensitive)
├── var/                      # runtime state (wacloud, gmail, tmp, caches)
├── web/                      # inbox build / static
├── sandbox/                  # sandbox helper bits
├── shared/docs/              # shared read-only docs
└── backups/
```

### Data stores

| Store | Use |
|-------|-----|
| **Postgres** (`kiki2`) | users, messages, memories, notes, quotas, recharge, reminders, groups |
| **Redis DB 9** (`kiki2:`) | job queues, outbox, waline, debounce / inject keys |
| **Workspaces** | per-user files Hermes can read/write under sandbox |

---

## Internal packages (what talks to what)

| Package | Talks to |
|---------|----------|
| `gateway` | WA Cloud / Baileys, Redis outbox, Postgres users, dashboard |
| `queue` | Redis job lanes |
| `job` | memory → Hermes → reply; capability prompt from tools; session pin hash |
| `memory` + `store` | Postgres (+ `user_profiles`) + workspace notes |
| `hermes` | `http://127.0.0.1:19642` |
| `phyll` / plugin | Composio (`phyll-instagram`, `phyll-facebook`) + Phyll catalog API |
| `mpesa` / `recharge` | Daraja STK + quota rows |
| `reminder` | Postgres reminders → outbox |

---

## Migrations

| File | Adds |
|------|------|
| `001_init.sql` | core schema |
| `002_legacy_roster.sql` | v1 roster import |
| `003_legacy_groups.sql` | groups |
| `004_relay_bridge.sql` | relay |
| `005_token_recharge.sql` | M-Pesa / tokens |
| `006_reminders.sql` | reminders |
| `007_message_quota.sql` | free messages / budgets |
| `008_reminder_recurrence.sql` | recurring reminders |
| `009_user_profiles.sql` | language + preferences digest |

---

## Notable identities / scopes

| Item | Value |
|------|--------|
| Owner | `KIKI2_OWNER_PHONE` (full access) |
| Phyll WA | `+254725548525` → workspace `u_254725548525` |
| Phyll Composio | `phyll-instagram`, `phyll-facebook` |
| Redis | DB `9`, prefix `kiki2:` |
| Hermes | `127.0.0.1:19642` |
| Gateway | `127.0.0.1:8090` |

---

## `internal/job` — turn pipeline

Worker entry for one user turn: workspace → quota → memory → Hermes tool loop → scrub → reply.

```
internal/job/
├── pipeline.go / pipeline_host.go   # Pipeline.Run / RunWithInject (host build = richer scrub + errands)
├── stackscrub.go / stackscrub_host.go
├── identity.go                      # compact SOUL / lore injection when needed
├── sharedcontact.go                 # parse WA shared contacts → memory
├── hermes_mem_scrub.go              # scrub Hermes memory leakage
└── *_test.go
```

### Types

```go
type Pipeline struct {
    Store, Memory, Workspaces, Hermes, Outbound, Cancel, OwnerPhone, MaxToolLoops, Embedder, Errands
}
type Result struct {
    Reply, PromptTokens, CompletionTokens, ToolLoops, Cancelled, BudgetBlocked
}
```

### `Pipeline.Run` flow

1. Tag reply line (`waline`) from latest inbound  
2. `Workspaces.Ensure` + `sandbox.ActivateSession`  
3. Quota / debit check (`BudgetBlocked`)  
4. Ingest shared contacts; build memory bundle + tools  
5. Identity / fresh-start / Phyll cues into system prompt  
6. `chat` → Hermes (`Chat` / `ChatTools`); tool loop up to `MaxToolLoops`  
7. Mid-turn cancel via `CancelChecker` → `interruptHermes`  
8. Scrub reply (stack disclosure, false “can’t send”, Phyll unhooked, etc.)  
9. Persist usage / heuristic memories; return `Result.Reply`

`RunWithInject` same path but merges late inbound WA messages mid-turn.

### Scrubbers (`stackscrub*`)

| Helper | Strips / fixes |
|--------|----------------|
| `scrubStackDisclosure` | Hermes / DeepSeek / infra leaks |
| `scrubFalseNoSend` | fake “I can’t send WhatsApp” |
| `scrubFalseNoReminder` | false reminder denials |
| `scrubFalseBlind` | false “I can’t see images” |
| `scrubFalsePhyllUnhooked` | false IG/FB disconnected claims |
| `ReplyDeniesSending` | detect deny-send language |

`*_host.go` = production build with extra patterns (errands, Phyll, creative).

---

## `internal/hermes` — Hermes HTTP client

Thin OpenAI-compatible client to `KIKI2_HERMES_URL` (default `http://127.0.0.1:19642`).

```
internal/hermes/
├── client.go      # Client, Chat / ChatTools, SSE, interrupt, usage
├── iface.go       # Chatter / ToolChatter / Interrupter + test stubs
└── usage_test.go
```

### Interfaces (`iface.go`)

| Interface | Methods |
|-----------|---------|
| `Chatter` | `Chat(ctx, []Message) (TurnResult, error)` |
| `ToolChatter` | `ChatTools(ctx, []Message, []ToolDef)` |
| `Interrupter` | `InterruptActive(ctx)` |

Stubs: `Stub`, `SlowStub` (cancel tests), `LoopStub` (MaxToolLoops tests).

### `Client` (`client.go`)

| Field | Role |
|-------|------|
| `BaseURL` / `APIKey` | Hermes endpoint |
| `SessionID` | `X-Hermes-Session-Id` (per-user history) |
| `MaxTokens` | completion cap |
| `TokenBudget` | interrupt when live usage hits daily remainder |
| `activeRun` | current run id for interrupt / usage fetch |

### API surface

| Method | Does |
|--------|------|
| `Health` | `GET /health` |
| `Chat` / `ChatTools` | `POST` chat completions (stream SSE or JSON) |
| `InterruptActive` | hard-stop in-flight agent turn |
| `FetchRunUsage` / `FetchRunUsageRetry` | prompt/completion tokens for a run |
| `ActiveRunID` | current run tracker |

### Payloads

- `Message` — role/content + optional `tool_calls` / `tool_call_id`  
- `ToolDef` / `ToolCall` — OpenAI function-calling shape  
- `TurnResult` — `Reply`, token counts, `ToolCalls`, `RawAssistant`, `RunID`

`job.Pipeline` depends only on `hermes.Chatter` (+ optional `ToolChatter` / `Interrupter`).

---

## Build / run (local)

```bash
go test ./...
go run ./cmd/kiki2-gateway
go run ./cmd/kiki2-worker
```

Env: see `README.md` (`KIKI2_DATABASE_URL`, `KIKI2_REDIS_*`, `KIKI2_HERMES_URL`, `KIKI2_WORKSPACES_ROOT`, …).
