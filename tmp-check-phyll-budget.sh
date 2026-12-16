#!/bin/bash
set -euo pipefail
set -a
# shellcheck disable=SC1091
source /srv/kiki2/secrets/kiki2.env
set +a
# Phyll user budget from postgres
psql "$DATABASE_URL" -Atc "SELECT phone_e164, daily_token_budget, COALESCE(tokens_used_today::text,'?'), COALESCE(budget_reset_at::text,'?') FROM users WHERE phone_e164 LIKE '%725548525%' OR workspace_id='u_254725548525' LIMIT 5;" 2>/dev/null \
  || psql "$KIKI2_DATABASE_URL" -Atc "SELECT phone_e164, daily_token_budget FROM users WHERE phone_e164 LIKE '%725548525%' LIMIT 5;" 2>/dev/null \
  || python3 - <<'PY'
import os,re
env=open('/srv/kiki2/secrets/kiki2.env').read()
url=None
for line in env.splitlines():
    if line.startswith('DATABASE_URL=') or line.startswith('KIKI2_DATABASE_URL='):
        url=line.split('=',1)[1].strip().strip('"')
print('URL_SET', bool(url))
try:
    import psycopg2
    c=psycopg2.connect(url); cur=c.cursor()
    cur.execute("""SELECT column_name FROM information_schema.columns WHERE table_name='users' AND column_name ILIKE '%token%' OR (table_name='users' AND column_name ILIKE '%budget%') ORDER BY 1""")
    print('cols', cur.fetchall())
    cur.execute("SELECT * FROM users WHERE phone_e164 LIKE '%725548525%' LIMIT 1")
    cols=[d[0] for d in cur.description]
    row=cur.fetchone()
    print(dict(zip(cols,row)) if row else 'none')
except Exception as e:
    print('ERR', type(e).__name__, e)
PY
