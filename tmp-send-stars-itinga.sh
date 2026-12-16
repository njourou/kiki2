#!/bin/bash
set -euo pipefail
set -a
# shellcheck disable=SC1091
. /srv/kiki2/secrets/kiki2.env
set +a

PHONE='+254725090695'
NAME='STAR_bedding_poster_IG.jpg'
POSTER_SRC="/srv/kiki2/workspaces/u_254725548525/docs/$NAME"
WS=/srv/kiki2/workspaces/u_254725090695
mkdir -p "$WS/docs" "$WS/inbox"
install -m 0640 -o kiki2 -g kiki2 "$POSTER_SRC" "$WS/docs/$NAME"
install -m 0640 -o kiki2 -g kiki2 "$POSTER_SRC" "$WS/inbox/$NAME"

DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
USER_ID=$(psql "$DBURL" -tA -c "SELECT id FROM users WHERE phone_e164='$PHONE' LIMIT 1;" | tr -d '[:space:]')

PREFIX="${REDIS_KEY_PREFIX:-kiki2:}"
case "$PREFIX" in
  *:) ;;
  *) PREFIX="${PREFIX}:" ;;
esac
ID=$(date +%s%N)
MSG=$(python3 - <<PY
import json, time
print(json.dumps({
  "id": "$ID",
  "user_id": "$USER_ID",
  "phone": "$PHONE",
  "body": "Phyll Collections — Star Bedding Set poster.\nMEDIA:/workspace/docs/$NAME\nphyllcollections.co.ke",
  "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
}))
PY
)
redis-cli -u "$REDIS_URL" RPUSH "${PREFIX}outbox" "$MSG"
sleep 5
journalctl -u kiki2-wa --since '2 min ago' --no-pager | grep -iE 'outbound|725090695|delivered' | tail -6 || true
echo OK
