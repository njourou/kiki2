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
echo "user_id=$USER_ID"

PREFIX="${REDIS_KEY_PREFIX:-kiki2:}"
case "$PREFIX" in
  *:) ;;
  *) PREFIX="${PREFIX}:" ;;
esac
ID=$(date +%s%N)
# Build JSON carefully
MSG=$(python3 - <<PY
import json, time
print(json.dumps({
  "id": "$ID",
  "user_id": "$USER_ID",
  "phone": "$PHONE",
  "body": "Phyll Collections — BURBLES textured bedside mat poster.\nMEDIA:/workspace/docs/BURBLES_poster_IG.jpg\nphyllcollections.co.ke",
  "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
}))
PY
)

# redis-cli against REDIS_URL
if command -v redis-cli >/dev/null; then
  if [[ "${REDIS_URL:-}" == redis://* ]]; then
    # redis-cli -u
    redis-cli -u "$REDIS_URL" RPUSH "${PREFIX}outbox" "$MSG"
    echo "llen=$(redis-cli -u "$REDIS_URL" LLEN "${PREFIX}outbox")"
  else
    redis-cli -n 9 RPUSH "${PREFIX}outbox" "$MSG"
    echo "llen=$(redis-cli -n 9 LLEN "${PREFIX}outbox")"
  fi
else
  echo "no redis-cli"; exit 1
fi

psql "$DBURL" -c "INSERT INTO messages (user_id, direction, provider_msg_id, body) VALUES ('$USER_ID'::uuid, 'out', '', \$\$Phyll Collections — BURBLES poster
MEDIA:/workspace/docs/BURBLES_poster_IG.jpg
phyllcollections.co.ke\$\$);" || true

sleep 5
echo "=== wa ==="
journalctl -u kiki2-wa --since '3 min ago' --no-pager | grep -iE 'outbound|725090695|delivered|skipped' | tail -20 || true
echo OK
