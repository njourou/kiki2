#!/bin/bash
set -euo pipefail
set -a
source /srv/kiki2/secrets/kiki2.env
set +a
echo '=== tables ==='
psql "$DATABASE_URL" -c "\dt *legacy*"
psql "$DATABASE_URL" -c "\dt *user*"
echo '=== legacy roster counts ==='
psql "$DATABASE_URL" -c "select count(*) from legacy_roster;" 2>/dev/null || true
psql "$DATABASE_URL" -c "select count(*) from legacy_users;" 2>/dev/null || true
psql "$DATABASE_URL" -c "\d legacy_roster" 2>/dev/null || true
psql "$DATABASE_URL" -c "\d legacy_users" 2>/dev/null || true
# discover
psql "$DATABASE_URL" -c "select tablename from pg_tables where schemaname='public' and tablename ilike '%legac%' or tablename ilike '%roster%' or tablename ilike '%amani%';"
echo '=== overlap: legacy phones not in users (non-group) ==='
# try common shapes
psql "$DATABASE_URL" <<'SQL' || true
SELECT
  (SELECT count(*) FROM users WHERE phone_e164 NOT LIKE 'g:%') AS kiki2_users,
  (SELECT count(*) FROM legacy_roster) AS legacy_roster
;
SQL
# show columns if exists
for t in legacy_roster legacy_users kiki1_users; do
  psql "$DATABASE_URL" -c "select * from $t limit 2;" 2>/dev/null || true
done
# also check amani DB if any
ls /srv/amani 2>/dev/null | head
ls /opt/amani 2>/dev/null | head
docker ps --format '{{.Names}}' 2>/dev/null | head
# look for dump files
find /srv/kiki2 -maxdepth 3 -iname '*legacy*' 2>/dev/null | head -30
grep -n legacy /srv/kiki2/app/migrations/*.sql | head -40
