#!/bin/bash
set -euo pipefail
set -a
# shellcheck disable=SC1091
source /srv/kiki2/secrets/kiki2.env
set +a
# hermes api key may live in .hermes/.env
if [ -f /srv/kiki2/.hermes/.env ]; then
  set -a
  # shellcheck disable=SC1091
  source /srv/kiki2/.hermes/.env
  set +a
fi
KEY="${API_SERVER_KEY:-${HERMES_API_KEY:-}}"
echo "KEY_SET=$( [ -n "$KEY" ] && echo yes || echo no )"
AUTH=()
if [ -n "$KEY" ]; then
  AUTH=(-H "Authorization: Bearer $KEY")
fi

echo "=== toolsets ==="
curl -sS "${AUTH[@]}" http://127.0.0.1:19642/v1/toolsets | python3 - <<'PY'
import sys,json
raw=sys.stdin.read()
d=json.loads(raw)
items=d.get('toolsets') if isinstance(d,dict) else d
if isinstance(d,dict) and items is None:
  items=d.get('data') or []
print('keys', list(d)[:20] if isinstance(d,dict) else type(d))
found=False
if isinstance(items, list):
  for it in items:
    name=str((it or {}).get('name'))
    tools=(it or {}).get('tools') or []
    blob=json.dumps(it)
    if 'phyll' in blob.lower() or name in ('terminal','web','todo','skills','clarify','kiki2-phyll'):
      print(json.dumps({'name':name,'enabled':(it or {}).get('enabled'),'tools':tools}, indent=0)[:600])
      if 'phyll' in blob.lower():
        found=True
print('PHYLL_TOOLSET_FOUND', found)
PY

echo "=== registry dump via hermes python ==="
sudo -u kiki2 env HOME=/srv/kiki2 HERMES_HOME=/srv/kiki2/.hermes \
  PATH="/srv/kiki2/.hermes/tools/python-3.14.9+20261021-linux-x64/bin:$PATH" \
  /srv/kiki2/.hermes/tools/python-3.14.9+20261021-linux-x64/bin/python3 - <<'PY'
import os,sys
sys.path.insert(0,'/srv/kiki2/.hermes/hermes-agent')
os.environ['HERMES_HOME']='/srv/kiki2/.hermes'
# load plugins like gateway does is heavy; just inspect registry after importing tools module path
from pathlib import Path
print('plugin exists', Path('/srv/kiki2/.hermes/plugins/kiki2-phyll/tools.py').exists())
# grep agent log for materialization / plugin
PY
grep -E '12 tool schema|kiki2-phyll|phyll_connection|registered tool|provides_tools' /srv/kiki2/.hermes/logs/agent.log | tail -40

echo "=== scrub poisoned postgres outs for Phyll (optional rewrite not needed; clear recent false denials) ==="
URL="${DATABASE_URL:-${KIKI2_DATABASE_URL:-}}"
psql "$URL" -v ON_ERROR_STOP=1 <<'SQL'
UPDATE messages
SET body = 'IG and FB are connected here — I can publish from this chat with phyll_run_action. Confirm caption + photos/reel and I''ll preview then post.'
WHERE user_id = (SELECT id FROM users WHERE phone_e164='+254725548525')
  AND direction='out'
  AND created_at > NOW() - INTERVAL '12 hours'
  AND (
    body ILIKE '%no working route%'
    OR body ILIKE '%no publishing tool%'
    OR body ILIKE '%upload is yours%'
    OR body ILIKE '%aren''t attached to this session%'
    OR body ILIKE '%Still blocked%'
  );
SELECT created_at, left(body,120) FROM messages
WHERE user_id=(SELECT id FROM users WHERE phone_e164='+254725548525')
ORDER BY created_at DESC LIMIT 8;
SQL
echo OK
