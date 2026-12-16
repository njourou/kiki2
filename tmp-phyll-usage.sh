#!/bin/bash
set -euo pipefail
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
psql "$DBURL" -c "SELECT day, prompt_tokens, completion_tokens, tool_loops, messages_in, messages_out FROM usage_daily WHERE user_id=(SELECT id FROM users WHERE phone_e164='+254725548525') ORDER BY day DESC LIMIT 5;"
# look for hermes run logs
find /srv/kiki2 -name '*.log' 2>/dev/null | head -20
ls /srv/kiki2/.hermes/logs 2>/dev/null || true
ls /tmp/hermes* 2>/dev/null || true
journalctl -u kiki2-worker -n 200 --no-pager | tail -80
