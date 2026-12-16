#!/bin/bash
set -euo pipefail
date -u
echo "outbox=$(redis-cli -n 9 llen kiki2:outbox)"
redis-cli -n 9 lrange kiki2:sent 0 30 > /tmp/kiki2_sent_tail.txt
python3 - <<'PY'
import json
from pathlib import Path
for l in Path('/tmp/kiki2_sent_tail.txt').read_text().splitlines():
    l=l.strip()
    if not l:
        continue
    try:
        d=json.loads(l)
    except Exception:
        continue
    blob=json.dumps(d)
    if '725548525' in blob or str(d.get('id','')).startswith('phyll-reconn'):
        print(d.get('id'), d.get('phone'), d.get('status') or d.get('state'), (d.get('body') or '')[:100])
PY
journalctl -u kiki2-gateway --since '5 min ago' --no-pager | grep -iE '725548525|phyll-reconn|UNDELIVER' | tail -30 || true
