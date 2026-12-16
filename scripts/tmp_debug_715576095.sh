#!/bin/bash
set -a; source /srv/kiki2/secrets/kiki2.env; set +a
PHONE='+254715576095'
echo '=== user row ==='
psql "$DATABASE_URL" -c "select id, phone_e164, display_name, role, status, daily_token_budget, free_messages_total, free_messages_used, accepted_terms_at, created_at from users where phone_e164='$PHONE';"
UID=$(psql "$DATABASE_URL" -tAc "select id::text from users where phone_e164='$PHONE'")
echo "uid=$UID"
echo '=== credits ==='
psql "$DATABASE_URL" -c "select * from token_credits where user_id='$UID'::uuid;"
echo '=== recent messages ==='
psql "$DATABASE_URL" -c "select direction, left(body,160), created_at from messages where user_id='$UID'::uuid order by created_at desc limit 15;"
echo '=== allowlist ==='
grep -E '715576095|ALLOW_ALL|ALLOWLIST' /srv/kiki2/secrets/kiki2.env | sed -E 's/(TOKEN|SECRET|KEY|PASSWORD)=.*/\1=***/' | head -5
echo '=== wa status ==='
cat /srv/kiki2/var/wa/status.json 2>/dev/null | head -c 500; echo
echo '=== recent gateway/worker logs for phone ==='
journalctl -u kiki2-gateway -u kiki2-worker -u kiki2-wa --since '2 hours ago' --no-pager 2>/dev/null | grep -E '715576095|715576095' | tail -40
journalctl -u kiki2-gateway -u kiki2-worker --since '2 hours ago' --no-pager 2>/dev/null | grep -iE 'quota|debit|blocked|not allowed|recharge|unlimited|free' | tail -30
echo '=== last outbound to them ==='
redis-cli -n "${KIKI2_REDIS_DB:-9}" lrange kiki2:sent 0 50 | python3 -c '
import sys,json
for line in sys.stdin:
  line=line.strip()
  if not line: continue
  try: d=json.loads(line)
  except: continue
  if "715576095" in str(d.get("phone","")):
    print(d.get("id"), d.get("line"), (d.get("body") or "")[:120])
'
