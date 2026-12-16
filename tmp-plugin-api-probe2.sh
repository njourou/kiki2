#!/bin/bash
set -euo pipefail
sed -n '150,175p' /srv/kiki2/.hermes/hermes-agent/tools/tool_search.py
echo '==== DEFAULT defer list ===='
python3 <<'PY'
from pathlib import Path
for p in Path('/srv/kiki2/.hermes/hermes-agent').rglob('*.py'):
    if 'node_modules' in str(p) or '/tests/' in str(p).replace('\\','/'):
        continue
    try:
        s = p.read_text(errors='ignore')
    except Exception:
        continue
    if 'DEFAULT_CONFIG' in s and 'tool_search' in s and '"defer"' in s.replace("'", '"'):
        i = s.find('tool_search')
        chunk = s[i:i+900]
        if 'defer' in chunk:
            print(p)
            print(chunk)
            print('----')
            break
# also try hermes_constants / defaults yaml
for p in Path('/srv/kiki2/.hermes/hermes-agent').rglob('*defaults*'):
    print('defaults file', p)
PY
echo '==== plugins section in config ===='
grep -n 'plugins:\|entries:\|enabled:\|kiki2\|tool_search\|platform_toolsets\|api_server:' /srv/kiki2/.hermes/config.yaml | head -50
echo '==== composio keys ===='
python3 -c 'import json; d=json.load(open("/srv/kiki2/secrets/composio_user_data.json")); print(list(d.keys())); print("api_key_len", len(str(d.get("api_key",""))))'
echo '==== kiki2-progress register pattern ===='
grep -n 'register\|def register\|provides' /srv/kiki2/.hermes/plugins/kiki2-progress/__init__.py | head -20
grep -n 'HERMES_SESSION\|session_id\|kiki2-u_' /srv/kiki2/.hermes/plugins/kiki2-progress/__init__.py | head -20
