#!/bin/bash
set -euo pipefail
set -a
# shellcheck disable=SC1091
. /srv/kiki2/secrets/kiki2.env
set +a

DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
USER_ID=$(psql "$DBURL" -tA -c "SELECT id FROM users WHERE phone_e164 LIKE '%725548525%' LIMIT 1;" | tr -d '[:space:]')
echo "uid=$USER_ID"
CONTENT='When she forwards several product photos and asks for a video/reel, use skills/phyll-poster make_reel.py (cream-card slideshow — her approved WA look). Prefers reels/video over stills.'
# avoid duplicates
EXISTS=$(psql "$DBURL" -tA -c "SELECT count(*) FROM memories WHERE user_id='$USER_ID' AND content ILIKE '%make_reel.py%';" | tr -d '[:space:]')
if [ "$EXISTS" = "0" ]; then
  psql "$DBURL" -v ON_ERROR_STOP=1 -c "INSERT INTO memories (user_id, kind, content) VALUES ('$USER_ID', 'preference', \$\$ $CONTENT \$\$);"
  echo memory_inserted
else
  echo memory_exists
fi
# show skill + script present
ls -la /srv/kiki2/workspaces/u_254725548525/skills/phyll-poster/scripts/make_reel.py
grep -n make_reel /srv/kiki2/workspaces/u_254725548525/skills/phyll-poster/SKILL.md | head -5
systemctl is-active kiki2-worker
echo OK
