#!/bin/bash
set -euo pipefail
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
echo "=== match Itinga ==="
psql "$DBURL" -c "SELECT phone_e164, display_name FROM users WHERE display_name ILIKE '%itinga%' OR phone_e164 ILIKE '%itinga%' ORDER BY updated_at DESC NULLS LAST LIMIT 10;"
psql "$DBURL" -c "SELECT phone_e164, display_name FROM users WHERE phone_e164 NOT LIKE 'g:%' ORDER BY display_name;"
echo "=== poster exists ==="
ls -la /srv/kiki2/workspaces/u_254725548525/docs/BURBLES_poster_IG.jpg
