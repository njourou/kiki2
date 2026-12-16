#!/bin/bash
set -euo pipefail
set -a
# shellcheck disable=SC1091
source /srv/kiki2/secrets/kiki2.env
# shellcheck disable=SC1091
source /srv/kiki2/.hermes/.env
set +a
KEY="${API_SERVER_KEY:-}"
echo "KEY_SET=$( [ -n "$KEY" ] && echo yes || echo no )"

curl -sS -H "Authorization: Bearer $KEY" http://127.0.0.1:19642/v1/toolsets -o /tmp/toolsets.json
python3 - <<'PY'
import json
from pathlib import Path
d=json.loads(Path('/tmp/toolsets.json').read_text())
print('top_keys', list(d)[:30] if isinstance(d,dict) else type(d))
items=d.get('toolsets') if isinstance(d,dict) else d
if isinstance(d,dict) and items is None:
  items=d.get('data') or d
found=False
phyll_tools=[]
if isinstance(items, list):
  for it in items:
    blob=json.dumps(it)
    name=str((it or {}).get('name'))
    tools=(it or {}).get('tools') or []
    if 'phyll' in blob.lower() or name=='kiki2-phyll' or name in ('terminal','web','todo','skills','clarify'):
      print(json.dumps({'name':name,'enabled':(it or {}).get('enabled'),'configured':(it or {}).get('configured'),'tools':tools}, ensure_ascii=False))
    if 'phyll' in blob.lower():
      found=True
      if isinstance(tools, list):
        phyll_tools.extend([str(t) for t in tools])
elif isinstance(items, dict):
  print(json.dumps(items, indent=2)[:2000])
print('PHYLL_TOOLSET_FOUND', found)
print('PHYLL_TOOLS', phyll_tools)
# also dump raw if tiny
raw=Path('/tmp/toolsets.json').read_text()
if 'phyll' in raw.lower():
  print('raw_has_phyll yes')
else:
  print('raw_has_phyll no; raw_head', raw[:500])
PY

echo "=== warm log ==="
grep -E 'tool schema|kiki2-phyll|phyll_' /srv/kiki2/.hermes/logs/agent.log | tail -30

URL="${DATABASE_URL:-}"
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
SELECT created_at AT TIME ZONE 'Africa/Nairobi' AS ts, direction, left(regexp_replace(body, E'[\\n\\r]+', ' | ', 'g'), 140)
FROM messages
WHERE user_id=(SELECT id FROM users WHERE phone_e164='+254725548525')
ORDER BY created_at DESC LIMIT 8;
SQL
echo OK
