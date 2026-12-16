#!/bin/bash
set -euo pipefail
echo "=== plugin load warnings ==="
grep -iE 'kiki2-phyll|provides_tools|tools.py|register_tools' /srv/kiki2/.hermes/logs/agent.log /srv/kiki2/.hermes/logs/errors.log /srv/kiki2/.hermes/logs/gateway.log 2>/dev/null | tail -50

echo "=== try register_tools manually ==="
sudo -u kiki2 env HOME=/srv/kiki2 HERMES_HOME=/srv/kiki2/.hermes \
  COMPOSIO_USER_DATA=/srv/kiki2/secrets/composio_user_data.json PHYLL_LIVE=1 \
  /srv/kiki2/.hermes/tools/python-3.14.9+20261021-linux-x64/bin/python3 - <<'PY'
import os, sys, traceback
sys.path.insert(0, '/srv/kiki2/.hermes/hermes-agent')
os.environ['HERMES_HOME'] = '/srv/kiki2/.hermes'
os.environ['HOME'] = '/srv/kiki2'
try:
    from hermes_cli.plugins import PluginContext, PluginManifest, get_plugin_manager
    from pathlib import Path
    import importlib.util
    # parse manifest
    import yaml
    raw = yaml.safe_load(Path('/srv/kiki2/.hermes/plugins/kiki2-phyll/plugin.yaml').read_text())
    print('manifest raw', raw)
    # load tools module
    spec = importlib.util.spec_from_file_location('kiki2_phyll_tools', '/srv/kiki2/.hermes/plugins/kiki2-phyll/tools.py')
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    print('has register_tools', hasattr(mod, 'register_tools'))
    # try via plugin manager
    pm = get_plugin_manager()
    print('pm', pm)
    # find loaded plugin
    for name in dir(pm):
        if 'plugin' in name.lower():
            pass
    # register
    from hermes_cli.plugins_loader import discover_plugins
except Exception:
    traceback.print_exc()

# Inspect PluginManifest fields for provides_tools
from hermes_cli.plugins import PluginManifest
import inspect
print('PluginManifest fields', getattr(PluginManifest, '__annotations__', None) or PluginManifest)
src = inspect.getsource(PluginManifest)
print(src[:1500])
PY

echo "=== plugins_loader provides_tools path ==="
sed -n '420,510p' /srv/kiki2/.hermes/hermes-agent/hermes_cli/plugins_loader.py
