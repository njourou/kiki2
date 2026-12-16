#!/bin/bash
set -euo pipefail
set -a; source /srv/kiki2/secrets/kiki2.env; source /srv/kiki2/secrets/wacloud.env; set +a
PHONE='+254715576095'
USER_ID=$(psql "$DATABASE_URL" -tAc "select id::text from users where phone_e164='$PHONE'")
echo "user=$USER_ID budget=$(psql "$DATABASE_URL" -tAc "select daily_token_budget from users where phone_e164='$PHONE'")"
cat /srv/kiki2/var/wacloud/status.json 2>/dev/null | python3 -m json.tool 2>/dev/null | head -80
curl -sS "http://127.0.0.1:8090/v1/wacloud/status" | python3 -m json.tool 2>/dev/null | head -100

MSG='Hey — Kiki here 🙂 You’re on a free week (until 18 Dec), so you can message freely. Just text me here anytime.'

# Force cloud line so Baileys dead session is irrelevant
python3 - <<PY
import json, time, uuid, subprocess, os
phone = "$PHONE"
uid = "$USER_ID"
msg = """$MSG"""
payload = {
  "id": "promo-" + uuid.uuid4().hex[:12],
  "user_id": uid,
  "phone": phone,
  "body": msg,
  "line": "cloud",
  "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
}
db = os.environ.get("KIKI2_REDIS_DB", "9")
raw = json.dumps(payload, ensure_ascii=False)
subprocess.check_call(["redis-cli", "-n", db, "RPUSH", "kiki2:outbox", raw])
print("enqueued", raw[:200])
PY

# also stamp last line to cloud so replies go cloud
redis-cli -n "${KIKI2_REDIS_DB:-9}" set "kiki2:waline:last:$USER_ID" cloud
# check key pattern used by waline
python3 - <<'PY'
import os, subprocess
uid=os.popen("psql \"$DATABASE_URL\" -tAc \"select id::text from users where phone_e164='+254715576095'\"").read().strip()
db=os.environ.get('KIKI2_REDIS_DB','9')
# probe keys
out=subprocess.check_output(['redis-cli','-n',db,'keys','*waline*'], text=True)
print('waline keys sample:', '\n'.join(out.splitlines()[:20]))
out2=subprocess.check_output(['redis-cli','-n',db,'keys','*'+uid+'*'], text=True)
print('user keys:', out2[:500])
PY

sleep 3
echo '--- after send ---'
journalctl -u kiki2-gateway --since '1 min ago' --no-pager | grep -iE '715576095|UNDELIVERED|promo-|outbound' | tail -20
redis-cli -n "${KIKI2_REDIS_DB:-9}" lrange kiki2:sent 0 5 | python3 -c 'import sys,json
for l in sys.stdin:
  l=l.strip()
  if not l: continue
  d=json.loads(l)
  if "715576095" in d.get("phone","") or str(d.get("id","")).startswith("promo"):
    print(d)
'
psql "$DATABASE_URL" -c "insert into messages (user_id, direction, provider_msg_id, body) values ('$USER_ID'::uuid, 'out', 'promo-freeweek-$(date +%s)', \$\$ $MSG \$\$) on conflict do nothing;"
