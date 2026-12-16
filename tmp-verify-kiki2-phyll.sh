#!/bin/bash
set -euo pipefail

echo "=== hermes status ==="
systemctl is-active kiki2-hermes || true
systemctl status kiki2-hermes --no-pager | head -25 || true

for i in 1 2 3 4 5 6 7 8 9 10; do
  if curl -sf http://127.0.0.1:19642/v1/models >/dev/null 2>&1; then
    echo "api up after ${i}s-ish"
    break
  fi
  sleep 3
done

echo "=== config snippets ==="
grep -n 'kiki2-phyll\|tool_search\|api_server:' /srv/kiki2/.hermes/config.yaml | head -40

echo "=== /v1/toolsets ==="
curl -sS http://127.0.0.1:19642/v1/toolsets | python3 - <<'PY'
import sys, json
raw=sys.stdin.read()
print(raw[:1500])
try:
  d=json.loads(raw)
except Exception as e:
  print('parse err', e); raise SystemExit(1)
items=d.get('toolsets') if isinstance(d, dict) else d
if isinstance(d, dict) and not items:
  items=d.get('data') or d
print('TYPE', type(items))
if isinstance(items, list):
  for it in items:
    name=(it or {}).get('name') if isinstance(it, dict) else str(it)
    tools=(it or {}).get('tools') if isinstance(it, dict) else []
    if 'phyll' in str(name).lower() or 'phyll' in str(tools).lower() or name in ('terminal','skills','clarify','todo','web'):
      print(json.dumps(it)[:500])
PY

echo "=== plugin load logs ==="
journalctl -u kiki2-hermes --since '5 minutes ago' --no-pager | grep -iE 'kiki2-phyll|provides_tools|register_tool|Error|Traceback|failed' | tail -50 || true
grep -iE 'kiki2-phyll|phyll_connection|phyll_run' /srv/kiki2/.hermes/logs/agent.log | tail -30 || true
grep -iE 'kiki2-phyll|phyll_' /srv/kiki2/.hermes/logs/errors.log | tail -30 || true
