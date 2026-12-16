#!/bin/bash
set -euo pipefail
set -a; source /srv/kiki2/secrets/kiki2.env; set +a
PHONE='+254715576095'
USER_ID=$(psql "$DATABASE_URL" -tAc "select id::text from users where phone_e164='$PHONE'")
echo "user=$USER_ID"
psql "$DATABASE_URL" -c "\d recharge_sessions" 2>/dev/null | head -30
psql "$DATABASE_URL" -c "select * from recharge_sessions where user_id='$USER_ID'::uuid;" 2>/dev/null || true
psql "$DATABASE_URL" -c "delete from recharge_sessions where user_id='$USER_ID'::uuid;" 2>/dev/null || true
# also confirm budget
psql "$DATABASE_URL" -c "update users set daily_token_budget=-1, free_messages_total=greatest(free_messages_total, free_messages_used+500), updated_at=now() where phone_e164='$PHONE' returning phone_e164, daily_token_budget, free_messages_total, free_messages_used;"
# ping them that they're unblocked
MSG=$'You\'re good 🙂 Free week is on until 18 Dec — text me anything, no top-up needed.'
python3 - <<PY
import json, time, uuid, subprocess, os
uid = "$USER_ID"
phone = "$PHONE"
msg = """$MSG"""
payload = {
  "id": "promo-ok-" + uuid.uuid4().hex[:10],
  "user_id": uid,
  "phone": phone,
  "body": msg,
  "line": "cloud",
  "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
}
db = os.environ.get("KIKI2_REDIS_DB", "9")
subprocess.check_call(["redis-cli", "-n", str(db), "RPUSH", "kiki2:outbox", json.dumps(payload, ensure_ascii=False)])
print("queued unblock ping")
PY
psql "$DATABASE_URL" -c "insert into messages (user_id, direction, provider_msg_id, body) values ('$USER_ID'::uuid, 'out', 'promo-ok-$(date +%s)', \$msg\$$MSG\$msg\$) on conflict do nothing;"
sleep 2
journalctl -u kiki2-gateway --since '30 sec ago' --no-pager | grep -iE '715576095|UNDELIVERED|promo-ok|outbound' | tail -15 || true
