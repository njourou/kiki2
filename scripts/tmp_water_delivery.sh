#!/bin/bash
set -a; source /srv/kiki2/secrets/kiki2.env; set +a
echo '--- recent water in sent log ---'
redis-cli -n "${KIKI2_REDIS_DB:-9}" lrange kiki2:sent 0 80 | python3 -c '
import sys,json
n=c=m=0
for line in sys.stdin:
    line=line.strip()
    if not line: continue
    try: d=json.loads(line)
    except: continue
    if "water-" not in str(d.get("id","")) and "Nairobi Water" not in str(d.get("body","")):
        continue
    n+=1
    ln=d.get("line") or "?"
    if ln=="cloud": c+=1
    if ln=="main": m+=1
    print(d.get("phone"), "line="+ln, "id="+str(d.get("id")))
print(f"TOTAL_WATER={n} cloud={c} main={m}")
'
echo '--- undelivered ---'
journalctl -u kiki2-gateway --since '10 min ago' --no-pager | grep -c 'UNDELIVERED' || true
journalctl -u kiki2-gateway --since '10 min ago' --no-pager | grep 'UNDELIVERED' | tail -20
echo '--- processes ---'
ps aux | grep -iE 'baileys|wa-bridge|wacloud|whatsapp' | grep -v grep | head
