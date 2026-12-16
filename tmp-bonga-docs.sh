#!/bin/bash
set -euo pipefail
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
psql "$DBURL" -c "SELECT slug, left(coalesce(prompt_text,''),400) AS prompt, left(coalesce(memory_text,''),1000) AS memory FROM legacy_groups WHERE slug='bonganasi';"
