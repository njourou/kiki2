#!/bin/bash
set -euo pipefail
cat /etc/systemd/system/kiki2-gateway.service
echo '---'
python3 - <<'PY'
try:
    import redis, psycopg2
    print('pyok', redis.__version__)
except Exception as e:
    print('pymiss', e)
PY
grep -E 'Environment|EnvironmentFile' /etc/systemd/system/kiki2-gateway.service /etc/systemd/system/kiki2-worker.service 2>/dev/null || true
# redis ping
redis-cli ping || true
redis-cli llen kiki2:outbox || true
