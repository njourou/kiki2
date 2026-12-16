#!/bin/bash
set -euo pipefail
set -a
# shellcheck disable=SC1091
source /srv/kiki2/secrets/kiki2.env
set +a

PHONE='+254725548525'
USER_ID=$(psql "$DATABASE_URL" -tAc "select id::text from users where phone_e164='$PHONE'")
echo "phyll user=$USER_ID"

python3 /tmp/tmp_phyll_fb_reconnect.py facebook instagram
FB=$(python3 -c 'import json; print(json.load(open("/tmp/phyll_reconnect_links.json"))["links"].get("facebook",""))')
IG=$(python3 -c 'import json; print(json.load(open("/tmp/phyll_reconnect_links.json"))["links"].get("instagram",""))')
echo "FB=$FB"
echo "IG=$IG"
test -n "$FB"

MSG="Phyll — please reconnect Facebook for posting (page admin must tap this; expires in ~10 min):

$FB"

if [ -n "$IG" ]; then
  MSG="$MSG

Instagram reconnect (optional, same window):
$IG"
fi

python3 - <<PY
import json, time, uuid, subprocess, os
uid = "$USER_ID"
phone = "$PHONE"
msg = """$MSG"""
payload = {
  "id": "phyll-reconn-" + uuid.uuid4().hex[:10],
  "user_id": uid,
  "phone": phone,
  "body": msg,
  "line": "cloud",
  "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
}
db = os.environ.get("KIKI2_REDIS_DB", "9")
subprocess.check_call(["redis-cli", "-n", str(db), "RPUSH", "kiki2:outbox", json.dumps(payload, ensure_ascii=False)])
print("queued", payload["id"])
PY

sleep 3
journalctl -u kiki2-gateway --since '1 min ago' --no-pager | grep -iE '725548525|phyll-reconn|UNDELIVERED|outbound' | tail -20 || true
