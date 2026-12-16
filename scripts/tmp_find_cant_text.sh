#!/bin/bash
set -a; source /srv/kiki2/secrets/kiki2.env; set +a
# recent outs mentioning can't / allowance / text
psql "$DATABASE_URL" -c "
select u.phone_e164, m.direction, left(m.body,220) as body, m.created_at
from messages m join users u on u.id=m.user_id
where m.created_at > now() - interval '24 hours'
  and (
    m.body ilike '%can''t text%'
    or m.body ilike '%cannot text%'
    or m.body ilike '%can''t send%'
    or m.body ilike '%allowance%'
    or m.body ilike '%used up%'
    or m.body ilike '%715576095%'
    or m.body ilike '%free week%'
  )
order by m.created_at desc limit 30;
"
# owner recent
psql "$DATABASE_URL" -c "
select direction, left(body,200), created_at from messages
where user_id=(select id from users where phone_e164='+254796225259')
order by created_at desc limit 15;
"
# cloud undelivered
python3 - <<'PY'
import json,os
from pathlib import Path
p=Path('/srv/kiki2/var/wacloud')
print('wacloud files', list(p.glob('*'))[:20])
for f in p.rglob('*'):
  if f.is_file() and f.stat().st_size < 2_000_000:
    try:
      t=f.read_text(errors='ignore')
    except Exception:
      continue
    if '715576095' in t:
      print('HIT', f, t[:300])
PY
# try status
curl -sS "http://127.0.0.1:8090/wacloud/status" 2>/dev/null | head -c 1500; echo
# check if gateway has alternate status path
grep -n 'StatusPath\|status' /srv/kiki2/app/internal/wacloud/config.go /srv/kiki2/app/cmd/kiki2-gateway/main.go 2>/dev/null | head
