#!/bin/bash
set -euo pipefail
echo "=== env flags ==="
grep -E 'PHYLL|COMPOSIO' /srv/kiki2/secrets/kiki2.env | sed 's/=.*/=***/' || true
echo "PHYLL_LIVE raw:"
grep -E '^PHYLL_LIVE=' /srv/kiki2/secrets/kiki2.env || echo '(unset)'
echo "=== services ==="
systemctl is-active kiki2-gateway kiki2-worker || true
echo "=== composio file ==="
ls -la /srv/kiki2/secrets/composio_user_data.json 2>/dev/null || echo missing
echo "=== phyll workspace ==="
ls -la /srv/kiki2/workspaces/u_254725548525/ 2>/dev/null || true
ls -la /srv/kiki2/workspaces/u_254725548525/docs /srv/kiki2/workspaces/u_254725548525/skills 2>/dev/null || true
echo "=== recent worker logs ==="
journalctl -u kiki2-worker --since '6 hours ago' --no-pager 2>/dev/null | grep -iE 'phyll|instagram|facebook|composio|PHYLL_LIVE' | tail -50 || true
echo "=== phyll-status if present ==="
if [ -x /srv/kiki2/bin/kiki2-phyll-status ] || [ -x /srv/kiki2/app/bin/kiki2-phyll-status ]; then
  BIN=$(ls /srv/kiki2/bin/kiki2-phyll-status /srv/kiki2/app/bin/kiki2-phyll-status 2>/dev/null | head -1)
  set -a; . /srv/kiki2/secrets/kiki2.env; set +a
  "$BIN" 2>&1 | head -80
fi
echo OK
