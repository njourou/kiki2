#!/usr/bin/env python3
"""Read-only dump of Kiki1 phones → JSON for import-legacy-roster. Never writes amani."""
from __future__ import annotations

import json
import re
import sqlite3
import sys
from pathlib import Path

try:
    import yaml
except ImportError:
    yaml = None

QUOTA = Path("/home/ubuntu/mpesa-quota/quota.yaml")
STATE = Path("/home/ubuntu/.hermes/profiles/amani/state.db")


def digits(s: str) -> str:
    return re.sub(r"\D+", "", s or "")


def norm(phone: str) -> str | None:
    d = digits(phone)
    if d.startswith("0") and len(d) == 10:
        d = "254" + d[1:]
    if len(d) < 9 or len(d) > 15:
        return None
    # Skip WhatsApp LID-shaped ids stored as "phone" in quota (not real MSISDNs).
    if not d.startswith("254"):
        return None
    if len(d) != 12:  # 254 + 9 national digits
        return None
    if d[3] not in "17":
        return None
    return "+" + d


def from_quota() -> dict[str, dict]:
    out: dict[str, dict] = {}
    if not QUOTA.exists():
        return out
    text = QUOTA.read_text(encoding="utf-8", errors="replace")
    data = None
    if yaml is not None:
        try:
            data = yaml.safe_load(text)
        except Exception:
            data = None
    if isinstance(data, dict):
        customers = data.get("customers") or {}
        if isinstance(customers, dict):
            for key, c in customers.items():
                if not isinstance(c, dict):
                    continue
                phone = norm(str(c.get("phone") or c.get("Phone") or ""))
                if not phone:
                    continue
                name = str(c.get("name") or c.get("Name") or "").strip()
                out[phone] = {
                    "phone": phone,
                    "name": name,
                    "username": str(key),
                    "source": "quota",
                }
            return out
    # Regex fallback: phone lines near keys
    cur = None
    for line in text.splitlines():
        mkey = re.match(r"^  ([A-Za-z0-9_-]+):\s*$", line)
        if mkey:
            cur = mkey.group(1)
            continue
        if cur is None:
            continue
        mph = re.match(r"^\s+phone:\s*['\"]?(\+?\d[\d\s-]{7,})['\"]?", line, re.I)
        if mph:
            phone = norm(mph.group(1))
            if phone:
                out[phone] = {
                    "phone": phone,
                    "name": "",
                    "username": cur,
                    "source": "quota",
                }
        mn = re.match(r"^\s+name:\s*['\"]?(.+?)['\"]?\s*$", line, re.I)
        if mn and cur:
            # attach to last phone with this username
            for p, row in out.items():
                if row.get("username") == cur and not row.get("name"):
                    row["name"] = mn.group(1).strip()
    return out


def from_sessions(existing: dict[str, dict]) -> dict[str, dict]:
    if not STATE.exists():
        return existing
    con = sqlite3.connect(f"file:{STATE}?mode=ro", uri=True)
    con.row_factory = sqlite3.Row
    rows = con.execute(
        """
        SELECT session_key, display_name, chat_id
        FROM sessions
        WHERE session_key LIKE '%whatsapp:dm:%'
        """
    ).fetchall()
    con.close()
    for r in rows:
        sk = r["session_key"] or ""
        m = re.search(r"whatsapp:dm:(\d{8,15})\b", sk)
        if not m:
            continue
        phone = norm(m.group(1))
        if not phone:
            continue
        dn = (r["display_name"] or "").strip()
        if phone not in existing:
            existing[phone] = {
                "phone": phone,
                "name": dn,
                "username": "",
                "source": "session",
            }
        else:
            if dn and not existing[phone].get("name"):
                existing[phone]["name"] = dn
            if existing[phone].get("source") == "session":
                pass
            else:
                # keep quota source; fill name if empty
                if dn and not existing[phone].get("name"):
                    existing[phone]["name"] = dn
    return existing


def main() -> int:
    roster = from_quota()
    roster = from_sessions(roster)
    # Owner already on v2 — still include for allowlist completeness; ack skipped in worker.
    items = sorted(roster.values(), key=lambda x: x["phone"])
    json.dump(items, sys.stdout, ensure_ascii=False, indent=2)
    sys.stdout.write("\n")
    print(f"dumped {len(items)} phones", file=sys.stderr)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
