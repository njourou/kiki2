#!/bin/bash
set -euo pipefail
echo "=== index mention gate ==="
grep -n "groupAddressesKiki\|group-gate\|groupNoMention" /srv/kiki2/wa/index.mjs || echo "MISSING from index.mjs"
echo "=== status ==="
python3 -c "import json; d=json.load(open('/srv/kiki2/var/wa/status.json')); print({k:d.get(k) for k in ('conn','paired','ignored','at')})"
echo "=== group prompts ==="
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
psql "$DBURL" -c "SELECT slug, position('Every message' in prompt_text) > 0 AS every_msg, position('@-tags' in prompt_text) > 0 AS mention_cue FROM legacy_groups ORDER BY slug;"
