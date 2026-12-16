#!/bin/bash
set -euo pipefail
# scp -r may land as /tmp/kiki2-phyll-plugin/kiki2-phyll/...
SRC=/tmp/kiki2-phyll-plugin
if [ -d "$SRC/kiki2-phyll" ]; then
  SRC="$SRC/kiki2-phyll"
fi
echo "SRC=$SRC"
ls -la "$SRC"
PLUGIN_DST=/srv/kiki2/.hermes/plugins/kiki2-phyll
mkdir -p "$PLUGIN_DST"
install -m 0644 -o kiki2 -g kiki2 "$SRC/__init__.py" "$PLUGIN_DST/__init__.py"
install -m 0644 -o kiki2 -g kiki2 "$SRC/tools.py" "$PLUGIN_DST/tools.py"
install -m 0644 -o kiki2 -g kiki2 "$SRC/plugin.yaml" "$PLUGIN_DST/plugin.yaml"
chown -R kiki2:kiki2 "$PLUGIN_DST"
echo '--- installed __init__ head ---'
head -30 "$PLUGIN_DST/__init__.py"

systemctl restart kiki2-hermes
for i in $(seq 1 25); do
  if ss -lntp 2>/dev/null | grep -q '127.0.0.1:19642'; then break; fi
  sleep 1
done
sleep 3
systemctl is-active kiki2-hermes

echo "=== load logs ==="
grep -E 'kiki2-phyll|Failed to load plugin .kiki2-phyll|tools registered|phyll_connection' /srv/kiki2/.hermes/logs/agent.log | tail -30
journalctl -u kiki2-hermes --since '2 minutes ago' --no-pager | grep -iE 'kiki2-phyll|Failed to load plugin|tool schema' | tail -40

echo "=== schema count ==="
grep 'tool schema' /srv/kiki2/.hermes/logs/agent.log | tail -3

set -a
# shellcheck disable=SC1091
source /srv/kiki2/.hermes/.env
set +a
curl -sS -H "Authorization: Bearer ${API_SERVER_KEY}" http://127.0.0.1:19642/v1/toolsets -o /tmp/toolsets.json || true
python3 - <<'PY'
import json
from pathlib import Path
p=Path('/tmp/toolsets.json')
if not p.exists() or not p.read_text().strip():
  print('no toolsets json'); raise SystemExit(0)
raw=p.read_text()
print('has_phyll', 'phyll' in raw.lower())
d=json.loads(raw)
for it in (d.get('data') or []):
  if it.get('name')=='kiki2-phyll' or 'phyll' in json.dumps(it).lower():
    print(json.dumps(it)[:700])
PY
echo OK
