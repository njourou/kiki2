#!/bin/bash
set -euo pipefail
echo "=== startup lines with kiki2-phyll ==="
grep -n 'kiki2-phyll\|provides_tools\|registered .*tool' /srv/kiki2/.hermes/logs/agent.log | tail -40

echo "=== PluginManifest provides_tools ==="
sed -n '1,120p' /srv/kiki2/.hermes/hermes-agent/hermes_cli/plugins.py | head -5
# find class PluginManifest
python3 - <<'PY'
from pathlib import Path
t=Path('/srv/kiki2/.hermes/hermes-agent/hermes_cli/plugins.py').read_text()
i=t.find('class PluginManifest')
print(t[i:i+1200])
print('====')
i=t.find('provides_tools')
print(t[max(0,i-200):i+400])
PY

echo "=== a2a plugin.yaml for comparison ==="
find /srv/kiki2/.hermes/hermes-agent/plugins -name 'plugin.yaml' | head -20 | while read f; do
  if grep -q provides_tools "$f" 2>/dev/null; then
    echo "FILE $f"; cat "$f"; echo '---'
  fi
done

echo "=== loader section ==="
sed -n '420,510p' /srv/kiki2/.hermes/hermes-agent/hermes_cli/plugins_loader.py

echo "=== validate our plugin.yaml via hermes if possible ==="
sudo -u kiki2 -E HOME=/srv/kiki2 HERMES_HOME=/srv/kiki2/.hermes \
  /srv/kiki2/.local/bin/hermes 2>/dev/null | head -1 || true
# look for hermes binary
ls /srv/kiki2/.local/bin/hermes /srv/kiki2/.hermes/bin/hermes 2>/dev/null || true
which hermes || true
