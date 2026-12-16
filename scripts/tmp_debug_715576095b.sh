#!/bin/bash
set -a; source /srv/kiki2/secrets/kiki2.env; set +a
PHONE='+254715576095'
USER_ID=$(psql "$DATABASE_URL" -tAc "select id::text from users where phone_e164='$PHONE'")
echo "user_id=$USER_ID"
psql "$DATABASE_URL" -c "select direction, left(body,200) as body, created_at from messages where user_id='$USER_ID'::uuid order by created_at desc limit 20;"
psql "$DATABASE_URL" -c "select count(*) as msg_count from messages where user_id='$USER_ID'::uuid;"
# any phone match in bodies
psql "$DATABASE_URL" -c "select u.phone_e164, m.direction, left(m.body,180), m.created_at from messages m join users u on u.id=m.user_id where m.body ilike '%715576095%' or m.body ilike '%can''t text%' or m.body ilike '%cannot text%' order by m.created_at desc limit 20;"
# terms gate?
grep -RIn 'accepted_terms\|Terms\|pending' /srv/kiki2/app/internal/gateway/*.go /srv/kiki2/app/internal/job/*.go 2>/dev/null | head -30
# cloud undelivered / inbound
ls /srv/kiki2/var/wacloud 2>/dev/null
journalctl -u kiki2-gateway --since '6 hours ago' --no-pager 2>/dev/null | grep -E '715576095|715 576 095' | tail -50
# last inbound any
journalctl -u kiki2-gateway --since '3 hours ago' --no-pager 2>/dev/null | grep -iE 'inbound|Accept|debit|budget|allowance|used up' | tail -40
# hermes session?
ls /srv/kiki2/workspaces/u_254715576095 2>/dev/null | head
find /srv/kiki2 -name '*254715576095*' 2>/dev/null | head
# what number are users told to use?
grep -RIn 'wa.me|752254402|747090699|181675145' /srv/kiki2/web /srv/kiki2/app/templates /srv/kiki2/workspaces/u_254715576095 2>/dev/null | head -20
