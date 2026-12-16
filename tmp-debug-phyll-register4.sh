#!/bin/bash
set -euo pipefail
echo '=== a2a plugin.yaml ==='
cat /srv/kiki2/.hermes/hermes-agent/plugins/platforms/a2a/plugin.yaml
echo '=== google_meet ==='
cat /srv/kiki2/.hermes/hermes-agent/plugins/google_meet/plugin.yaml
echo '=== data-saver catalog ==='
head -40 /srv/kiki2/.hermes/hermes-agent/plugin-catalog/data-saver.yaml

echo '=== find PluginManifest ==='
grep -Rnl 'class PluginManifest' /srv/kiki2/.hermes/hermes-agent --include='*.py' | grep -v node_modules | head
grep -Rnl 'provides_tools' /srv/kiki2/.hermes/hermes-agent/hermes_cli --include='*.py' | head
python3 <<'PY'
from pathlib import Path
for p in Path('/srv/kiki2/.hermes/hermes-agent/hermes_cli').rglob('*.py'):
    t=p.read_text(errors='ignore')
    if 'provides_tools' in t or 'class PluginManifest' in t:
        print('FILE', p)
        for i,l in enumerate(t.splitlines(),1):
            if 'provides_tools' in l or 'class PluginManifest' in l or 'provides_hooks' in l:
                print(f'  {i}:{l[:180]}')
PY

echo '=== when is register_tools invoked relative to register() ==='
grep -n 'register_tools\|provides_tools\|_load_tools\|load_plugin' /srv/kiki2/.hermes/hermes-agent/hermes_cli/plugins_loader.py | head -40
