#!/bin/bash
set -euo pipefail
set -a
source /srv/kiki2/secrets/kiki2.env
set +a
echo "PREFIX=${KIKI2_REDIS_PREFIX:-} REDIS=${REDIS_ADDR:-${KIKI2_REDIS_ADDR:-}}"
psql "$DATABASE_URL" -c '\d messages'
psql "$DATABASE_URL" -c '\d working_notes'
psql "$DATABASE_URL" -c "select role, count(*) from users group by 1 order by 2 desc;"
psql "$DATABASE_URL" -c "select count(*) as total, count(*) filter (where phone_e164 like 'g:%') as groups, count(*) filter (where phone_e164 like 'b:%') as bsuid, count(*) filter (where phone_e164 ~ '^\+[0-9]+$') as e164 from users;"
