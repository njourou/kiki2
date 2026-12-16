#!/usr/bin/env python3
"""Send water-rationing outreach to old Kiki (legacy_roster) users not yet covered."""
from __future__ import annotations

import json
import os
import re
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
    "their next supply window. Do not claim we already know their estate until they tell us. "
    "This person is from the old Kiki (v1) roster."
)

NOTE = (
    "Follow up: Nairobi water rationing (from 9 Dec 2026). Waiting for their estate/road so we can "
    "alert them on supply days. Outreach message already sent. (legacy Kiki1 user)"
)

SCHEDULE_MD = Path("/srv/kiki2/shared/docs/nairobi_water_rationing_dec2026.md")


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


def digits_only(s: str) -> str:
    return re.sub(r"\D+", "", s or "")


def workspace_id(phone: str) -> str:
    d = digits_only(phone)
    return f"u_{d}" if d else f"u_{uuid.uuid4().hex[:12]}"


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


def ensure_workspace(ws: str, name: str) -> None:
    root = Path("/srv/kiki2/workspaces") / ws
    docs = root / "docs"
    docs.mkdir(parents=True, exist_ok=True)
    # minimal stubs so Hermes/sandbox don't choke
    for fname, body in {
        "SOUL.md": f"# {name or ws}\n\nLegacy Kiki user workspace.\n",
        "USER.md": f"# User\n\n- name: {name or 'friend'}\n- workspace: {ws}\n",
    }.items():
        p = root / fname
        if not p.exists():
            p.write_text(body, encoding="utf-8")
    if SCHEDULE_MD.is_file():
        (docs / "nairobi_water_rationing_dec2026.md").write_text(
            SCHEDULE_MD.read_text(encoding="utf-8"), encoding="utf-8"
        )
    shared = Path("/srv/kiki2/shared/docs")
    for name_img in ("nairobi_water_notice_1.jpg", "nairobi_water_notice_2.jpg"):
        src = shared / name_img
        if src.is_file():
            (docs / name_img).write_bytes(src.read_bytes())


def main() -> int:
    dry = "--dry-run" in sys.argv
    limit = None
    for a in sys.argv[1:]:
        if a.startswith("--limit="):
            limit = int(a.split("=", 1)[1])

    load_env("/srv/kiki2/secrets/kiki2.env")
    dsn = os.environ["DATABASE_URL"]
    redis_db = os.environ.get("KIKI2_REDIS_DB") or "9"
    prefix = os.environ.get("KIKI2_REDIS_PREFIX") or os.environ.get("REDIS_KEY_PREFIX") or "kiki2:"
    if not prefix.endswith(":"):
        prefix += ":"
    outbox = prefix + "outbox"

    # Legacy phones that have NOT already received the water broadcast
    sql = """
SELECT lr.phone_e164 || E'\\t' || COALESCE(lr.legacy_name,'')
FROM legacy_roster lr
WHERE NOT EXISTS (
  SELECT 1 FROM users u
  JOIN messages m ON m.user_id = u.id
  WHERE u.phone_e164 = lr.phone_e164
    AND m.provider_msg_id LIKE 'broadcast-water-%'
)
ORDER BY lr.phone_e164
"""
    if limit is not None:
        sql += f" LIMIT {int(limit)}"
    rows = [ln for ln in psql_t(dsn, sql).splitlines() if ln.strip()]
    print(f"legacy_targets={len(rows)} dry_run={dry}")

    sent = 0
    created = 0
    for line in rows:
        phone, _, name = line.partition("\t")
        phone = phone.strip()
        name = name.strip()
        if not phone:
            continue
        if dry:
            print(f"DRY {phone} {name!r}")
            continue

        # Upsert user
        ws = workspace_id(phone)
        name_sql = name.replace("'", "''")
        upsert = f"""
INSERT INTO users (phone_e164, display_name, role, status, workspace_id, daily_token_budget)
VALUES ('{phone}', '{name_sql}', 'user', 'active', '{ws}', 0)
ON CONFLICT (phone_e164) DO UPDATE SET
  display_name = CASE
    WHEN EXCLUDED.display_name = '' THEN users.display_name
    ELSE EXCLUDED.display_name
  END,
  updated_at = NOW()
RETURNING id::text, workspace_id;
"""
        out = psql_t(dsn, upsert).strip()
        parts = out.split("|")
        uid = parts[0].strip() if parts else ""
        ws_got = parts[1].strip() if len(parts) > 1 else ws
        if not uid:
            uid = psql_t(dsn, f"SELECT id::text FROM users WHERE phone_e164='{phone}'").strip()
            ws_got = psql_t(dsn, f"SELECT workspace_id FROM users WHERE phone_e164='{phone}'").strip() or ws
        if not uid:
            print(f"FAIL upsert {phone}")
            continue
        created += 1
        ensure_workspace(ws_got, name)

        pmid = f"broadcast-water-{int(time.time())}-{uuid.uuid4().hex[:8]}"
        write = f"""
INSERT INTO memories (user_id, kind, content, source)
VALUES ('{uid}'::uuid, 'fact', {dq('m', MEMORY)}, 'conversation');
INSERT INTO working_notes (user_id, kind, content, status)
VALUES ('{uid}'::uuid, 'open_task', {dq('n', NOTE)}, 'open');
INSERT INTO messages (user_id, direction, provider_msg_id, body)
VALUES ('{uid}'::uuid, 'out', {dq('p', pmid)}, {dq('b', MSG)})
ON CONFLICT (user_id, provider_msg_id) DO NOTHING;
"""
        psql_c(dsn, write)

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
        print(f"queued {phone} ({name or '—'})")

    remaining = subprocess.check_output(
        ["redis-cli", "-n", str(redis_db), "LLEN", outbox], text=True
    ).strip()
    print(f"done upserted_or_touched={created} sent={sent} outbox_len={remaining}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
