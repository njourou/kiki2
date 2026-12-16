#!/bin/bash
set -a; source /srv/kiki2/secrets/kiki2.env; set +a
psql "$DATABASE_URL" -c "
SELECT
  (SELECT count(*) FROM legacy_roster) AS legacy_total,
  (SELECT count(*) FROM legacy_roster lr
     JOIN users u ON u.phone_e164 = lr.phone_e164
     WHERE EXISTS (SELECT 1 FROM messages m WHERE m.user_id=u.id AND m.provider_msg_id LIKE 'broadcast-water-%')) AS legacy_got_water,
  (SELECT count(*) FROM users WHERE phone_e164 NOT LIKE 'g:%') AS kiki2_users_now,
  (SELECT count(DISTINCT user_id) FROM messages WHERE provider_msg_id LIKE 'broadcast-water-%') AS anyone_got_water;
"
redis-cli -n "${KIKI2_REDIS_DB:-9}" llen kiki2:outbox
journalctl -u kiki2-wa --since '3 min ago' --no-pager | tail -15
journalctl -u kiki2-gateway --since '3 min ago' --no-pager | grep -iE 'UNDELIVERED|outbound' | tail -15
