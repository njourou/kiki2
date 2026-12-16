#!/bin/bash
set -euo pipefail
python3 <<'PY'
from pathlib import Path
# PluginManifest dataclass
text = Path('/srv/kiki2/.hermes/hermes-agent/hermes_cli/plugins.py').read_text()
i = text.find('class PluginManifest')
print(text[i:i+2000])
print('\n==== provides_tools occurrences in plugins.py ====\n')
for i,l in enumerate(text.splitlines(),1):
    if 'provides_tools' in l or 'provides_hooks' in l:
        print(f'{i}:{l}')
PY

echo '==== find example provides_tools yaml ===='
grep -Rnl 'provides_tools' /srv/kiki2/.hermes/hermes-agent/plugins /srv/kiki2/.hermes/hermes-agent/plugin-catalog 2>/dev/null | head -20
for f in $(grep -Rnl 'provides_tools' /srv/kiki2/.hermes/hermes-agent/plugins /srv/kiki2/.hermes/hermes-agent/plugin-catalog 2>/dev/null | head -10); do
  echo "FILE $f"
  cat "$f" | head -40
  echo '---'
done

echo '==== plugin_capabilities tools ===='
grep -n 'tools\|provides_tools\|capability' /srv/kiki2/.hermes/hermes-agent/hermes_cli/plugin_capabilities.py | head -40

echo '==== our plugin dir ===='
ls -la /srv/kiki2/.hermes/plugins/kiki2-phyll/
cat /srv/kiki2/.hermes/plugins/kiki2-phyll/plugin.yaml
