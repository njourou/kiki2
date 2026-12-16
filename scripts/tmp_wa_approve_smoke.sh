#!/bin/bash
set -euo pipefail
set -a
source /srv/kiki2/secrets/kiki2.env
set +a
TOKEN="${KIKI2_DASHBOARD_TOKEN:?}"
PHONE=$(psql "$DATABASE_URL" -tAc "select phone_e164 from users where display_name ilike '%leslie%' order by updated_at desc nulls last limit 1;" | tr -d '[:space:]')
echo "phone=$PHONE"
curl -sS "http://127.0.0.1:8090/dashboard/api/session/wa-pending?phone=$PHONE" \
  -H "Authorization: Bearer $TOKEN" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("pending_ok", d.get("count"))'
curl -sS -X POST "http://127.0.0.1:8090/dashboard/api/session/chat" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"phone\":\"$PHONE\",\"input\":\"Draft a one-line WhatsApp good afternoon for your user. Do not claim it was sent.\"}" \
  > /tmp/wa_chat.json
python3 - <<'PY'
import json
d=json.load(open("/tmp/wa_chat.json"))
ops=d.get("ops") or {}
print("pending_flag", ops.get("whatsapp_pending"), "sent", ops.get("whatsapp_sent"), "count", ops.get("pending_count"))
print("preview", (ops.get("whatsapp_preview") or "")[:120])
print("id", ops.get("whatsapp_draft_id"))
open("/tmp/wa_draft_id.txt","w").write(ops.get("whatsapp_draft_id") or "")
PY
ID=$(cat /tmp/wa_draft_id.txt)
curl -sS -X POST "http://127.0.0.1:8090/dashboard/api/session/wa-discard" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"phone\":\"$PHONE\",\"id\":\"$ID\"}" | python3 -c 'import sys,json; d=json.load(sys.stdin); print("discarded", d.get("count"))'
