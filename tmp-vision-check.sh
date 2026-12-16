#!/bin/bash
set -euo pipefail
echo "=== hermes config vision bits ==="
grep -nE 'vision|auxiliary|multimodal|image' /srv/kiki2/.hermes/config.yaml 2>/dev/null | head -40 || true
echo "=== SOUL photos ==="
grep -nE -i 'photo|image|vision|inbox' /srv/kiki2/app/templates/SOUL.md /srv/kiki2/.hermes/SOUL.md 2>/dev/null | head -40 || true
echo "=== env ==="
grep -E 'VISION|OPENAI|DEEPSEEK|HERMES|AUX' /srv/kiki2/secrets/kiki2.env 2>/dev/null | sed 's/=.*/=***/' || true
echo "=== recent can't-see claims ==="
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
psql "$DBURL" -c "SELECT phone_e164, left(m.body,160), m.created_at FROM messages m JOIN users u ON u.id=m.user_id WHERE m.direction='out' AND m.created_at > NOW() - INTERVAL '2 days' AND (m.body ILIKE '%can''t see%' OR m.body ILIKE '%cannot see%' OR m.body ILIKE '%not able to see%' OR m.body ILIKE '%files only%' OR m.body ILIKE '%blank%' OR m.body ILIKE '%unable to see%') ORDER BY m.created_at DESC LIMIT 15;"
echo OK
