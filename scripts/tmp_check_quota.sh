#!/bin/bash
set -a; source /srv/kiki2/secrets/kiki2.env; set +a
psql "$DATABASE_URL" -c "\d users" | head -60
psql "$DATABASE_URL" -c "select column_name, data_type from information_schema.columns where table_name='users' order by ordinal_position;"
psql "$DATABASE_URL" -c "select phone_e164, display_name, role, status, daily_token_budget, free_messages_total, free_messages_used from users where phone_e164 in ('+254715576095','+254796225259','+254725548525','+254723880313') order by phone_e164;"
# look for trial/expiry columns
psql "$DATABASE_URL" -c "select tablename from pg_tables where schemaname='public' and (tablename ilike '%quota%' or tablename ilike '%trial%' or tablename ilike '%plan%' or tablename ilike '%sub%');"
grep -RIn 'free_messages\|FreeWeek\|trial\|unlimited\|daily_token' /srv/kiki2/app/internal/store /srv/kiki2/app/internal/recharge /srv/kiki2/app/migrations 2>/dev/null | head -40
