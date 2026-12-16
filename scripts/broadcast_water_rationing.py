#!/usr/bin/env python3
"""Broadcast Nairobi water rationing outreach to all non-group Kiki users.

Uses only stdlib + `psql` + `redis-cli` (no pip deps).
"""
from __future__ import annotations

import json
import os
import subprocess
import sys
import time
import uuid
from pathlib import Path

MSG = """Nairobi Water just dropped the Dec 9 equitable distribution schedule — taps on a timetable again 💧

If you tell me your estate / road (e.g. Kileleshwa, Umoja Innercore, Karen Hardy), I’ll watch the roster and ping you before your supply window so you can fill up in time.

Reply with your area whenever you’re ready — I’ve got the notice."""

MEMORY = (
    "OUTREACH 2026-12-08: We WhatsApp’d this user about Nairobi Water’s Equitable Water Distribution "
    "Programme starting 9 Dec 2026. Asked them to share estate/road so Kiki can alert them before their "
    "supply windows. Official notice: NCWSC schedule. Toll-free 0800 724 366. When they share a location, "
    "look up /workspace/docs/nairobi_water_rationing_dec2026.md (and notice images) and set a reminder for "
    "their next supply window. Do not claim we already know their estate until they tell us."
)

NOTE = (
    "Follow up: Nairobi water rationing (from 9 Dec 2026). Waiting for their estate/road so we can "
    "alert them on supply days. Outreach message already sent."
)

SCHEDULE_MD = """# Nairobi Water — Equitable Water Distribution Programme
Effective: **9 December 2026**
Source: Nairobi City Water and Sewerage Company Ltd (official notice)
Toll-free: **0800 724 366**

When a user shares an estate/road, match the closest row and tell them their **Day and Time** supply window.
Offer to set a reminder a few hours before their next window.

## How to answer
1. Ask for estate + nearest road if unclear.
2. Quote their window in plain language (e.g. "You are on Tue 8am–8pm").
3. Offer: "Want me to ping you an hour before?"
4. If 24/7 on the notice, say so.

## Regions on the official notice
Dagoretti (Riverside, Lavington, Kileleshwa), Kilimani, Langata (Ngong Rd / Kibera / Jamuhuri, Langata, Karen),
Central (CBD), Upper/Lower Embakasi, Roysambu, Kasarani, Westlands (Loresho/Kyuna/Lower Kabete, etc.).

## Sample windows (verify against notice images if unsure)
- Pangani / Juja Road: Fri 8am → Mon 8am
- Zimmerman / Githurai 44: Mon 8am–5pm and Tue 10am–8pm
- Loresho / Kyuna / Lower Kabete: Sun 10am → Mon 10am
- Umoja / Innercore / Tena: often Fri 8am–8pm or Wed 9am–8pm by sector
- CBD: Mon 8am → Thu 4pm and Sun 8am–8pm (low pressure)
- Some critical sites (Mater Hospital, Kamiti Prison, EPZ, UoN/Mamlaka line): 24/7

Full page scans: `nairobi_water_notice_1.jpg`, `nairobi_water_notice_2.jpg`.
"""


def load_env(path: str) -> None:
    p = Path(path)
    if not p.is_file():
        return
    for line in p.read_text(encoding="utf-8", errors="replace").splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        k, v = line.split("=", 1)
        os.environ.setdefault(k.strip(), v.strip().strip('"').strip("'"))


def dq(tag: str, s: str) -> str:
    while f"${tag}$" in s:
        tag += "x"
    return f"${tag}${s}${tag}$"


def psql_c(dsn: str, sql: str) -> None:
    subprocess.check_call(
        ["psql", dsn, "-v", "ON_ERROR_STOP=1", "-q", "-c", sql],
        stdout=subprocess.DEVNULL,
    )


def psql_t(dsn: str, sql: str) -> str:
    return subprocess.check_output(["psql", dsn, "-tAc", sql], text=True)


def main() -> int:
    dry = "--dry-run" in sys.argv
    limit = None
    for a in sys.argv[1:]:
        if a.startswith("--limit="):
            limit = int(a.split("=", 1)[1])

    load_env("/srv/kiki2/secrets/kiki2.env")
    dsn = os.environ.get("DATABASE_URL") or os.environ.get("KIKI2_DATABASE_URL")
    if not dsn:
        print("DATABASE_URL missing", file=sys.stderr)
        return 1

    redis_db = os.environ.get("KIKI2_REDIS_DB") or os.environ.get("REDIS_DB") or "9"
    prefix = os.environ.get("KIKI2_REDIS_PREFIX") or os.environ.get("REDIS_KEY_PREFIX") or "kiki2:"
    if not prefix.endswith(":"):
        prefix += ":"
    outbox = prefix + "outbox"

    shared = Path("/srv/kiki2/shared/docs")
    shared.mkdir(parents=True, exist_ok=True)
    (shared / "nairobi_water_rationing_dec2026.md").write_text(SCHEDULE_MD, encoding="utf-8")
    for name in ("nairobi_water_notice_1.jpg", "nairobi_water_notice_2.jpg"):
        src = Path("/tmp") / name
        if src.is_file():
            (shared / name).write_bytes(src.read_bytes())

    sql = """
SELECT id::text || E'\\t' || phone_e164 || E'\\t' || COALESCE(workspace_id,'')
FROM users
WHERE phone_e164 NOT LIKE 'g:%'
  AND phone_e164 <> ''
  AND COALESCE(status,'active') <> 'disabled'
ORDER BY created_at NULLS LAST, phone_e164
"""
    if limit is not None:
        sql += f" LIMIT {int(limit)}"
    rows = [ln for ln in psql_t(dsn, sql).splitlines() if ln.strip()]
    print(f"targets={len(rows)} dry_run={dry} redis_db={redis_db} outbox={outbox}")

    sent = 0
    for line in rows:
        parts = line.split("\t")
        if len(parts) < 2:
            continue
        uid, phone = parts[0], parts[1]
        ws = parts[2] if len(parts) > 2 else ""

        if ws:
            ws_docs = Path("/srv/kiki2/workspaces") / ws / "docs"
            try:
                ws_docs.mkdir(parents=True, exist_ok=True)
                (ws_docs / "nairobi_water_rationing_dec2026.md").write_text(SCHEDULE_MD, encoding="utf-8")
                for name in ("nairobi_water_notice_1.jpg", "nairobi_water_notice_2.jpg"):
                    src = shared / name
                    if src.is_file():
                        (ws_docs / name).write_bytes(src.read_bytes())
            except OSError as e:
                print(f"ws_docs skip {ws}: {e}")

        if dry:
            print(f"DRY {phone}")
            continue

        pmid = f"broadcast-water-{int(time.time())}-{uuid.uuid4().hex[:8]}"
        sql_write = f"""
INSERT INTO memories (user_id, kind, content, source)
VALUES ('{uid}'::uuid, 'fact', {dq('m', MEMORY)}, 'conversation');
INSERT INTO working_notes (user_id, kind, content, status)
VALUES ('{uid}'::uuid, 'open_task', {dq('n', NOTE)}, 'open');
INSERT INTO messages (user_id, direction, provider_msg_id, body)
VALUES ('{uid}'::uuid, 'out', {dq('p', pmid)}, {dq('b', MSG)})
ON CONFLICT (user_id, provider_msg_id) DO NOTHING;
"""
        psql_c(dsn, sql_write)

        payload = json.dumps(
            {
                "id": "water-" + uuid.uuid4().hex[:12],
                "user_id": uid,
                "phone": phone,
                "body": MSG,
                "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
            },
            ensure_ascii=False,
        )
        subprocess.check_call(
            ["redis-cli", "-n", str(redis_db), "RPUSH", outbox, payload],
            stdout=subprocess.DEVNULL,
        )
        sent += 1
        print(f"queued {phone}")

    remaining = subprocess.check_output(
        ["redis-cli", "-n", str(redis_db), "LLEN", outbox], text=True
    ).strip()
    print(f"done sent={sent} outbox_len={remaining}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
