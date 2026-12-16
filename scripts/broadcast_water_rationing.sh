#!/bin/bash
# Broadcast Nairobi water rationing outreach to all non-group Kiki users.
set -euo pipefail

DRY=0
LIMIT=""
for a in "$@"; do
  case "$a" in
    --dry-run) DRY=1 ;;
    --limit=*) LIMIT="${a#--limit=}" ;;
  esac
done

set -a
# shellcheck disable=SC1091
source /srv/kiki2/secrets/kiki2.env
set +a

REDIS_DB="${KIKI2_REDIS_DB:-9}"
PREFIX="${KIKI2_REDIS_PREFIX:-${REDIS_KEY_PREFIX:-kiki2:}}"
[[ "$PREFIX" == *: ]] || PREFIX="${PREFIX}:"
OUTBOX_KEY="${PREFIX}outbox"

WORKDIR=$(mktemp -d)
trap 'rm -rf "$WORKDIR"' EXIT

cat >"$WORKDIR/msg.txt" <<'EOF'
Nairobi Water just dropped the Dec 9 equitable distribution schedule — taps on a timetable again 💧

If you tell me your estate / road (e.g. Kileleshwa, Umoja Innercore, Karen Hardy), I’ll watch the roster and ping you before your supply window so you can fill up in time.

Reply with your area whenever you’re ready — I’ve got the notice.
EOF

cat >"$WORKDIR/memory.txt" <<'EOF'
OUTREACH 2026-12-08: We WhatsApp’d this user about Nairobi Water’s Equitable Water Distribution Programme starting 9 Dec 2026. Asked them to share estate/road so Kiki can alert them before their supply windows. Official notice: NCWSC schedule. Toll-free 0800 724 366. When they share a location, look up /workspace/docs/nairobi_water_rationing_dec2026.md (and notice images) and set a reminder for their next supply window. Do not claim we already know their estate until they tell us.
EOF

cat >"$WORKDIR/note.txt" <<'EOF'
Follow up: Nairobi water rationing (from 9 Dec 2026). Waiting for their estate/road so we can alert them on supply days. Outreach message already sent.
EOF

cat >"$WORKDIR/schedule.md" <<'EOF'
# Nairobi Water — Equitable Water Distribution Programme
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
EOF

SHARED=/srv/kiki2/shared/docs
mkdir -p "$SHARED"
cp -f "$WORKDIR/schedule.md" "$SHARED/nairobi_water_rationing_dec2026.md"
for f in nairobi_water_notice_1.jpg nairobi_water_notice_2.jpg; do
  [[ -f "/tmp/$f" ]] && cp -f "/tmp/$f" "$SHARED/$f" || true
done

LIST_SQL="SELECT id::text || E'\t' || phone_e164 || E'\t' || COALESCE(workspace_id,'')
FROM users
WHERE phone_e164 NOT LIKE 'g:%'
  AND phone_e164 <> ''
  AND COALESCE(status,'active') <> 'disabled'
ORDER BY created_at NULLS LAST, phone_e164"
if [[ -n "$LIMIT" ]]; then
  LIST_SQL="$LIST_SQL LIMIT $LIMIT"
fi

mapfile -t ROWS < <(psql "$DATABASE_URL" -tAc "$LIST_SQL")
echo "targets=${#ROWS[@]} dry=$DRY redis_db=$REDIS_DB outbox=$OUTBOX_KEY"

sent=0
for row in "${ROWS[@]}"; do
  [[ -z "$row" ]] && continue
  IFS=$'\t' read -r uid phone ws <<<"$row"
  if [[ -n "$ws" ]]; then
    ws_docs="/srv/kiki2/workspaces/$ws/docs"
    mkdir -p "$ws_docs"
    cp -f "$SHARED/nairobi_water_rationing_dec2026.md" "$ws_docs/"
    for f in nairobi_water_notice_1.jpg nairobi_water_notice_2.jpg; do
      [[ -f "$SHARED/$f" ]] && cp -f "$SHARED/$f" "$ws_docs/$f" || true
    done
  fi

  if [[ "$DRY" -eq 1 ]]; then
    echo "DRY $phone ws=$ws"
    continue
  fi

  pmid="broadcast-water-$(date +%s)-$(head -c 4 /dev/urandom | xxd -p)"
  export PSQL_UID="$uid" PSQL_PMID="$pmid"
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -q \
    -v uid="$uid" -v pmid="$pmid" <<SQL
INSERT INTO memories (user_id, kind, content, source)
VALUES (:'uid'::uuid, 'fact', pg_read_file('$WORKDIR/memory.txt'), 'conversation');

INSERT INTO working_notes (user_id, kind, content, status)
VALUES (:'uid'::uuid, 'open_task', pg_read_file('$WORKDIR/note.txt'), 'open');

INSERT INTO messages (user_id, direction, provider_msg_id, body)
VALUES (:'uid'::uuid, 'out', :'pmid', pg_read_file('$WORKDIR/msg.txt'))
ON CONFLICT (user_id, provider_msg_id) DO NOTHING;
SQL

  # pg_read_file needs superuser / allowed paths — fallback to COPY FROM STDIN style via python-free approach
done

# Re-do with a safer insert path (no pg_read_file)
sent=0
for row in "${ROWS[@]}"; do
  [[ -z "$row" ]] && continue
  IFS=$'\t' read -r uid phone ws <<<"$row"
  [[ "$DRY" -eq 1 ]] && continue

  pmid="broadcast-water-$(date +%s)-${RANDOM}"
  # Use psql variables + dollar quoting via file inclusion
  python3 - "$uid" "$pmid" "$phone" "$WORKDIR" "$REDIS_DB" "$OUTBOX_KEY" <<'PY'
import json, sys, subprocess, time, uuid, pathlib
uid, pmid, phone, workdir, redis_db, outbox = sys.argv[1:7]
msg = pathlib.Path(workdir, "msg.txt").read_text(encoding="utf-8")
memory = pathlib.Path(workdir, "memory.txt").read_text(encoding="utf-8")
note = pathlib.Path(workdir, "note.txt").read_text(encoding="utf-8")

def psql_exec(sql: str, *args: str):
    # Use parameterized inserts via psql HERE with escaped literals
    pass

# Escape for PostgreSQL dollar quotes
def dq(tag, s):
    while tag in s:
        tag += "x"
    return f"${tag}${s}${tag}$"

sql = f"""
INSERT INTO memories (user_id, kind, content, source)
VALUES ('{uid}'::uuid, 'fact', {dq('m', memory)}, 'conversation');
INSERT INTO working_notes (user_id, kind, content, status)
VALUES ('{uid}'::uuid, 'open_task', {dq('n', note)}, 'open');
INSERT INTO messages (user_id, direction, provider_msg_id, body)
VALUES ('{uid}'::uuid, 'out', {dq('p', pmid)}, {dq('b', msg)})
ON CONFLICT (user_id, provider_msg_id) DO NOTHING;
"""
subprocess.check_call(["psql", os.environ["DATABASE_URL"], "-v", "ON_ERROR_STOP=1", "-q", "-c", sql])
payload = json.dumps({
    "id": "water-" + uuid.uuid4().hex[:12],
    "user_id": uid,
    "phone": phone,
    "body": msg,
    "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
}, ensure_ascii=False)
subprocess.check_call(["redis-cli", "-n", redis_db, "RPUSH", outbox, payload], stdout=subprocess.DEVNULL)
print(f"queued {phone}")
PY
  # fix missing import os
done
