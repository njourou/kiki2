#!/usr/bin/env python3
"""Enable Hermes vision for api_server + seed Phyll 08:00/19:00 daily reminders."""
from __future__ import annotations

import re
import subprocess
from datetime import datetime, timedelta
from pathlib import Path
from zoneinfo import ZoneInfo

CFG = Path("/srv/kiki2/.hermes/config.yaml")
ENV = Path("/srv/kiki2/secrets/kiki2.env")
EAT = ZoneInfo("Africa/Nairobi")


def next_local(hour: int, minute: int = 0) -> datetime:
    now = datetime.now(EAT)
    candidate = now.replace(hour=hour, minute=minute, second=0, microsecond=0)
    if candidate <= now:
        candidate += timedelta(days=1)
    return candidate


def patch_config() -> None:
    text = CFG.read_text(encoding="utf-8")
    bak = CFG.with_suffix(CFG.suffix + f".bak-pre-vision-{datetime.now().strftime('%Y%m%d-%H%M%S')}")
    bak.write_text(text, encoding="utf-8")
    print("backed up", bak)

    # Ensure vision is on api_server toolset.
    def repl_api(m: re.Match[str]) -> str:
        indent, body = m.group(1), m.group(2)
        items = [x.strip() for x in body.split(",") if x.strip()]
        if "vision" not in items:
            items.append("vision")
        return f"{indent}api_server: [" + ", ".join(items) + "]"

    new, n = re.subn(
        r"(?m)^(\s*)api_server:\s*\[([^\]]*)\]",
        repl_api,
        text,
        count=1,
    )
    if n != 1:
        raise SystemExit(f"failed to patch api_server toolset (matches={n})")
    text = new

    # Ensure auxiliary.vision uses main/deepseek (no OpenRouter required).
    aux_block = (
        "auxiliary:\n"
        "  vision:\n"
        '    provider: "main"\n'
        '    model: "deepseek-flash"\n'
        "    timeout: 60\n"
        "    download_timeout: 30\n"
        '    reasoning_effort: "none"\n'
    )
    if re.search(r"(?m)^auxiliary:\s*$", text):
        # already present — leave unless vision missing
        if not re.search(r"(?m)^auxiliary:\n(?:  .*\n)*?  vision:", text):
            text = re.sub(r"(?m)^auxiliary:\s*$", aux_block.rstrip(), text, count=1)
            print("inserted vision under existing auxiliary")
        else:
            print("auxiliary.vision already present — leaving")
    else:
        # Insert before platform_toolsets
        if "platform_toolsets:" not in text:
            raise SystemExit("platform_toolsets not found")
        text = text.replace("platform_toolsets:", aux_block + "\nplatform_toolsets:", 1)
        print("inserted auxiliary.vision block")

    CFG.write_text(text, encoding="utf-8")
    # verify
    hit = re.search(r"(?m)^\s*api_server:\s*\[([^\]]*)\]", CFG.read_text(encoding="utf-8"))
    print("api_server now:", hit.group(0).strip() if hit else "MISSING")


def seed_phyll() -> None:
    db = [
        l.split("=", 1)[1].strip().strip('"').strip("'")
        for l in ENV.read_text(encoding="utf-8").splitlines()
        if l.startswith("DATABASE_URL=")
    ][0]
    user_id = "441a87fc-2205-410e-8430-932adadab2e0"
    phone = "+254725548525"
    jobs = [
        (
            "Morning Phyll check-in — pick today's post (08:00 EAT).",
            next_local(8, 0),
        ),
        (
            "Evening Phyll check-in — wrap / evening post (19:00 EAT).",
            next_local(19, 0),
        ),
    ]
    subprocess.check_call(
        [
            "psql",
            db,
            "-v",
            "ON_ERROR_STOP=1",
            "-c",
            f"""
UPDATE reminders SET status='cancelled'
WHERE user_id='{user_id}'::uuid AND status='pending'
  AND recurrence='daily'
  AND (
    body ILIKE '%08:00%' OR body ILIKE '%19:00%' OR body ILIKE '%Morning Phyll%' OR body ILIKE '%Evening Phyll%'
  );
""",
        ]
    )
    for body, fire_at in jobs:
        sql = f"""
INSERT INTO reminders (user_id, phone_e164, body, fire_at, timezone, recurrence, status)
VALUES (
  '{user_id}'::uuid,
  '{phone}',
  $${body}$$,
  '{fire_at.isoformat()}',
  'Africa/Nairobi',
  'daily',
  'pending'
)
RETURNING id::text, fire_at, recurrence, body;
"""
        out = subprocess.check_output(["psql", db, "-v", "ON_ERROR_STOP=1", "-c", sql], text=True)
        print(out)

    out = subprocess.check_output(
        [
            "psql",
            db,
            "-c",
            f"""
SELECT id::text, fire_at AT TIME ZONE 'Africa/Nairobi' AS eat, recurrence, status, left(body,70)
FROM reminders
WHERE user_id='{user_id}'::uuid AND status='pending'
ORDER BY fire_at;
""",
        ],
        text=True,
    )
    print("pending Phyll reminders:\n", out)


if __name__ == "__main__":
    patch_config()
    seed_phyll()
