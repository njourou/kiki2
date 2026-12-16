#!/bin/bash
set -euo pipefail
pid=$(systemctl show -p MainPID --value kiki2-worker)
echo "PID=$pid"
tr '\0' '\n' < "/proc/$pid/environ" | grep -E 'PHYLL|COMPOSIO' || true
# live probe with env loaded like worker
set -a
# shellcheck disable=SC1091
source /srv/kiki2/secrets/kiki2.env
set +a
if [ -x /srv/kiki2/bin/phyll-status ]; then
  /srv/kiki2/bin/phyll-status
elif [ -x /srv/kiki2/bin/kiki2-phyll-status ]; then
  /srv/kiki2/bin/kiki2-phyll-status
else
  echo "no phyll-status binary"
fi
