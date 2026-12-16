#!/bin/bash
set -euo pipefail

# Pull context around Phyll tool_search completions
echo "=== 09:57 tool_search context ==="
sed -n '13170,13220p' /srv/kiki2/.hermes/logs/agent.log

echo "=== 17:22 tool_search context ==="
sed -n '15590,15610p' /srv/kiki2/.hermes/logs/agent.log

# Find tool_search implementation and what it returns for API-passed tools
python3 - <<'PY'
from pathlib import Path
root=Path('/srv/kiki2/.hermes/hermes-agent')
hits=[]
for p in root.rglob('*tool_search*'):
  print('path', p)
for p in root.rglob('*.py'):
  try: t=p.read_text(errors='ignore')
  except: continue
  if 'core/visible tools kept' in t:
    print('SOURCE', p)
    lines=t.splitlines()
    for i,l in enumerate(lines):
      if 'core/visible tools kept' in l or 'def ' in l and 'tool_search' in l.lower() or 'DEFERRED' in l or 'core_tools' in l.lower() or 'visible' in l and 'tool' in l:
        if i>0: print(f'{i}:{lines[i-1][:180]}')
        print(f'{i+1}:{l[:180]}')
        if i+1 < len(lines): print(f'{i+2}:{lines[i+1][:180]}')
        print('---')
PY

# process-results may capture tool outputs
ls /srv/kiki2/.hermes/logs/process-results 2>/dev/null | tail -5
find /srv/kiki2/.hermes -name '*254725548525*' 2>/dev/null | head
# session transcript?
find /srv/kiki2/.hermes -type f \( -name '*u_254725548525*' -o -name '*254725548525*.json*' \) 2>/dev/null | head -20
