#!/bin/bash
set -a; source /srv/kiki2/secrets/kiki2.env; set +a
psql "$DATABASE_URL" -c "
SELECT
  (SELECT count(*) FROM legacy_roster) AS legacy_total,
  (SELECT count(*) FROM legacy_roster lr
     JOIN users u ON u.phone_e164 = lr.phone_e164) AS already_in_kiki2,
  (SELECT count(*) FROM legacy_roster lr
     WHERE NOT EXISTS (SELECT 1 FROM users u WHERE u.phone_e164 = lr.phone_e164)) AS missing_from_kiki2,
  (SELECT count(*) FROM legacy_roster lr
     JOIN users u ON u.phone_e164 = lr.phone_e164
     WHERE EXISTS (SELECT 1 FROM messages m WHERE m.user_id=u.id AND m.provider_msg_id LIKE 'broadcast-water-%')) AS already_got_water;
"
echo '--- sample missing ---'
psql "$DATABASE_URL" -c "
SELECT phone_e164, legacy_name, source
FROM legacy_roster lr
WHERE NOT EXISTS (SELECT 1 FROM users u WHERE u.phone_e164 = lr.phone_e164)
ORDER BY legacy_name, phone_e164
LIMIT 20;
"
# allowlist hint
grep -n 'legacy\|allow\|Allow' /etc/systemd/system/kiki2-wa.service /srv/kiki2/secrets/kiki2.env 2>/dev/null | head -30
