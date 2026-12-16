#!/bin/bash
set -euo pipefail

echo "=== tool_search lines for Phyll session ==="
grep -n 'kiki2-u_254725548525' /srv/kiki2/.hermes/logs/agent.log | grep -E 'tool_search|phyll_|Tool|deferred|core/visible' | tail -80

echo "=== broader tool_search samples ==="
grep -n 'tool_search activated' /srv/kiki2/.hermes/logs/agent.log | tail -20

echo "=== any phyll_ tool executions ever ==="
grep -nE 'tool phyll_|phyll_connection_status|phyll_run_action|phyll_products|phyll_product' /srv/kiki2/.hermes/logs/agent.log | tail -40 || echo NONE

echo "=== request dumps for Phyll ==="
ls -lt /srv/kiki2/.hermes/sessions/*254725548525* 2>/dev/null | head -20 || true
ls -lt /srv/kiki2/var/session-ws/kiki2-u_254725548525 2>/dev/null | head

# find hermes tool_search config / core tool list
python3 - <<'PY'
from pathlib import Path
roots=[Path('/srv/kiki2/.hermes/hermes-agent'), Path('/srv/kiki2/.hermes')]
patterns=('tool_search', 'core/visible', 'deferred', 'CORE_TOOLS', 'visible tools')
for root in roots:
  for p in root.rglob('*.py'):
    try:
      t=p.read_text(errors='ignore')
    except Exception:
      continue
    if 'tool_search activated' in t or 'core/visible tools kept' in t:
      print('HIT', p)
      for i,line in enumerate(t.splitlines(),1):
        if 'core/visible' in line or 'tool_search activated' in line or 'deferred' in line and 'tier' in line:
          print(f'  {i}:{line[:200]}')
PY

# Inspect a recent request dump if any for tools array
python3 - <<'PY'
from pathlib import Path
import json
cands=sorted(Path('/srv/kiki2/.hermes/sessions').glob('*254725548525*'), key=lambda p:p.stat().st_mtime, reverse=True)
print('dumps', len(cands))
for p in cands[:5]:
  print('FILE', p.name, p.stat().st_size)
  try:
    data=json.loads(p.read_text())
  except Exception as e:
    print('  parse err', e); continue
  # find tools
  def walk(o, path=''):
    if isinstance(o, dict):
      if 'tools' in o and isinstance(o['tools'], list):
        names=[]
        for t in o['tools']:
          if isinstance(t, dict):
            n=(t.get('function') or {}).get('name') or t.get('name')
            if n: names.append(n)
        if names:
          print(path, 'tools', len(names), names[:40])
      for k,v in o.items():
        walk(v, path+'.'+k)
    elif isinstance(o, list) and len(o)<50:
      for i,v in enumerate(o[:20]):
        walk(v, path+f'[{i}]')
  walk(data)
PY
