#!/bin/bash
set -a
source /srv/kiki2/secrets/kiki2.env
set +a
echo "KIKI2_REDIS_PREFIX=${KIKI2_REDIS_PREFIX-<unset>}"
echo "REDIS_PREFIX=${REDIS_PREFIX-<unset>}"
echo "DATABASE_URL set=$([ -n "${DATABASE_URL:-}" ] && echo yes || echo no)"
redis-cli keys '*outbox*' | head
redis-cli keys 'kiki2:*' | head -20
# prefer redis via redis-cli for broadcast if no python redis
python3 -m pip install --user redis psycopg2-binary -q
python3 -c 'import redis,psycopg2; print("pyok")'
