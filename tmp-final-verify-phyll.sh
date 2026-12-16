#!/bin/bash
set -euo pipefail
systemctl is-active kiki2-hermes kiki2-worker
grep 'tool schema\|kiki2-phyll registered' /srv/kiki2/.hermes/logs/agent.log | tail -8
set -a
# shellcheck disable=SC1091
source /srv/kiki2/.hermes/.env
set +a
curl -sS -H "Authorization: Bearer ${API_SERVER_KEY}" http://127.0.0.1:19642/v1/toolsets -o /tmp/toolsets.json
python3 - <<'PY'
import json
from pathlib import Path
d=json.loads(Path('/tmp/toolsets.json').read_text())
items=d.get('data') or []
print('toolset_count', len(items))
for it in items:
  name=it.get('name')
  tools=it.get('tools') or []
  if name=='kiki2-phyll' or any('phyll' in str(t).lower() for t in tools):
    print(json.dumps(it, indent=2)[:1000])
print('any_phyll', any('phyll' in json.dumps(it).lower() for it in items))
# Also check enabled list includes kiki2-phyll even if not in configurable list
enabled=[it for it in items if it.get('enabled')]
print('enabled_names', [it.get('name') for it in enabled])
PY

# Direct registry probe via a tiny chat completion asking to list tools is heavy.
# Smoke handler again under Phyll session id.
sudo -u kiki2 env HOME=/srv/kiki2 HERMES_HOME=/srv/kiki2/.hermes COMPOSIO_USER_DATA=/srv/kiki2/secrets/composio_user_data.json PHYLL_LIVE=1 \
  python3 - <<'PY'
import sys
sys.path.insert(0,'/srv/kiki2/.hermes/plugins/kiki2-phyll')
import tools as t
print(t.handle_connection_status({}, session_id='kiki2-u_254725548525')[:300])
PY
echo OK
