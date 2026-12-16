#!/bin/bash
set -euo pipefail
set -a
# shellcheck disable=SC1091
source /srv/kiki2/secrets/kiki2.env
set +a
TOKEN="${KIKI2_DASHBOARD_TOKEN:?}"
PHONE=$(psql "$DATABASE_URL" -tAc "select phone_e164 from users where display_name ilike '%leslie%' order by updated_at desc nulls last limit 1;" | tr -d '[:space:]')
if [[ -z "$PHONE" ]]; then
  PHONE=$(psql "$DATABASE_URL" -tAc "select phone_e164 from users where display_name ilike '%phyll%' order by updated_at desc nulls last limit 1;" | tr -d '[:space:]')
fi
echo "phone=$PHONE"
RESP=$(curl -sS -X POST "http://127.0.0.1:8090/dashboard/api/session/chat" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"phone\":\"$PHONE\",\"input\":\"Text your user a short good morning on WhatsApp. Just say good morning warmly. Do not send files.\"}")
echo "$RESP" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("delivery", d.get("ops")); print("content", (d.get("message") or {}).get("content","")[:500])'
