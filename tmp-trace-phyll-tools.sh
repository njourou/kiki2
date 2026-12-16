#!/bin/bash
set -euo pipefail

echo "=== agent.log around deny times (Nairobi ~17:22, 20:06, 20:13 / UTC -3) ==="
# server likely UTC
grep -nE 'phyll_|composio|instagram|facebook|run_action|connection_status|u_254725548525|kiki2-u_254725548525|tool' \
  /srv/kiki2/.hermes/logs/agent.log 2>/dev/null | tail -120 || true

echo "=== errors.log tail ==="
tail -80 /srv/kiki2/.hermes/logs/errors.log 2>/dev/null || true

echo "=== gateway around 14:22 UTC / 17:22 EAT ==="
grep -E '2026-11-27T1[4-7]:|2026-11-27 1[4-7]:' /srv/kiki2/.hermes/logs/gateway.log 2>/dev/null | grep -iE 'phyll|tool|error|254725548525|session' | tail -80 || true

echo "=== process-results listing ==="
ls -lt /srv/kiki2/.hermes/logs/process-results 2>/dev/null | head -20 || true

echo "=== hermes session files for phyll ==="
find /srv/kiki2/.hermes -iname '*254725*' -o -iname '*phyll*' -o -iname '*u_2547*' 2>/dev/null | head -40
find /srv/kiki2/.hermes -type d -name 'sessions' 2>/dev/null | head
find /srv/kiki2/var -iname '*2547*' 2>/dev/null | head

echo "=== search agent.log for 'checked twice' / attached / publishing ==="
grep -nE 'no publishing|not attached|working route|phyll_run_action|phyll_connection|Still blocked|tools available|tool_calls' \
  /srv/kiki2/.hermes/logs/agent.log 2>/dev/null | tail -80 || true

# larger scrape: last 2000 lines mentioning session
python3 - <<'PY'
from pathlib import Path
p=Path('/srv/kiki2/.hermes/logs/agent.log')
if not p.exists():
  print('no agent.log'); raise SystemExit
# find lines with session id
keys=('kiki2-u_254725548525','phyll_','COMPOSIO','instagram','facebook','tool')
hits=[]
with p.open('r', errors='ignore') as f:
  for i,line in enumerate(f,1):
    low=line.lower()
    if 'u_254725548525' in low or 'phyll_' in low or '725548525' in low:
      hits.append((i,line.rstrip()[:400]))
print('direct hits', len(hits))
for i,l in hits[-60:]:
  print(f'{i}:{l}')
PY
