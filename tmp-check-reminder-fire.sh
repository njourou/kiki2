#!/bin/bash
set -euo pipefail
set -a
# shellcheck disable=SC1091
. /srv/kiki2/secrets/kiki2.env
set +a
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
psql "$DBURL" -c "SELECT status, body, fire_at, fired_at FROM reminders WHERE body LIKE '%smoke%' ORDER BY created_at DESC LIMIT 5;"
journalctl -u kiki2-worker --since '3 minutes ago' --no-pager | grep -iE 'remind|enqueue' | tail -15 || true
systemctl is-active kiki2-worker
