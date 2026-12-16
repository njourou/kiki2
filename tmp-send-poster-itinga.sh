#!/bin/bash
set -euo pipefail
set -a
# shellcheck disable=SC1091
. /srv/kiki2/secrets/kiki2.env
set +a

PHONE='+254725090695'
POSTER_SRC=/srv/kiki2/workspaces/u_254725548525/docs/BURBLES_poster_IG.jpg
WS=/srv/kiki2/workspaces/u_254725090695
mkdir -p "$WS/docs" "$WS/inbox"
install -m 0640 -o kiki2 -g kiki2 "$POSTER_SRC" "$WS/docs/BURBLES_poster_IG.jpg"
install -m 0640 -o kiki2 -g kiki2 "$POSTER_SRC" "$WS/inbox/BURBLES_poster_IG.jpg"

DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
USER_ID=$(psql "$DBURL" -tA -c "SELECT id FROM users WHERE phone_e164='$PHONE' LIMIT 1;" | tr -d '[:space:]')
echo "user_id=$USER_ID phone=$PHONE"
export USER_ID

# Redis outbox — match gateway REDIS_URL / REDIS_KEY_PREFIX
python3 - <<'PY'
import json, os, time, redis
url = os.environ.get("REDIS_URL") or "redis://127.0.0.1:6379/9"
r = redis.from_url(url, decode_responses=True)
r.ping()
prefix = os.environ.get("REDIS_KEY_PREFIX") or os.environ.get("KIKI2_REDIS_PREFIX") or "kiki2:"
if not prefix.endswith(":"):
    prefix += ":"
msg = {
    "id": str(time.time_ns()),
    "user_id": os.environ.get("USER_ID") or "",
    "phone": "+254725090695",
    "body": "Phyll Collections — BURBLES textured bedside mat poster.\nMEDIA:/workspace/docs/BURBLES_poster_IG.jpg\nphyllcollections.co.ke",
    "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
}
key = prefix + "outbox"
r.rpush(key, json.dumps(msg))
print("enqueued", key, msg["id"], "llen", r.llen(key))
PY

if [ -n "$USER_ID" ]; then
  psql "$DBURL" -v ON_ERROR_STOP=1 -c "INSERT INTO messages (user_id, direction, provider_msg_id, body) VALUES ('$USER_ID'::uuid, 'out', '', \$\$Phyll Collections — BURBLES poster
MEDIA:/workspace/docs/BURBLES_poster_IG.jpg
phyllcollections.co.ke\$\$);" || true
fi

sleep 4
echo "=== wa logs ==="
journalctl -u kiki2-wa --since '3 min ago' --no-pager 2>/dev/null | grep -iE 'outbound|725090695|delivered|media' | tail -15 || true
echo OK
