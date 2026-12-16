#!/bin/bash
set -a
source /srv/kiki2/secrets/kiki2.env
set +a
psql "$DATABASE_URL" -c '\d memories'
redis-cli -n "${KIKI2_REDIS_DB:-9}" llen kiki2:outbox
redis-cli -n "${KIKI2_REDIS_DB:-9}" keys 'kiki2:*' | head
