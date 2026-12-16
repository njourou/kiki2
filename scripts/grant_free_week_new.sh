#!/bin/bash
# Grant +254715576095 one free week on the NEW kiki server.
set -euo pipefail
PHONE='+254715576095'
WS='u_254715576095'
UNTIL='2026-12-18'

set -a
source /srv/kiki2/secrets/kiki2.env
set +a

echo "host=$(hostname) gateway=$(systemctl is-active kiki2-gateway) worker=$(systemctl is-active kiki2-worker)"

psql "$DATABASE_URL" -v ON_ERROR_STOP=1 <<SQL
INSERT INTO users (phone_e164, display_name, role, status, workspace_id, daily_token_budget, free_messages_total, free_messages_used)
VALUES ('$PHONE', '', 'user', 'active', '$WS', -1, 500, 0)
ON CONFLICT (phone_e164) DO UPDATE SET
  status = 'active',
  daily_token_budget = -1,
  free_messages_total = GREATEST(users.free_messages_total, users.free_messages_used + 500, 500),
  updated_at = NOW();

INSERT INTO legacy_roster (phone_e164, legacy_name, legacy_username, source)
VALUES ('$PHONE', '', '', 'promo_week')
ON CONFLICT (phone_e164) DO UPDATE SET imported_at = NOW();

INSERT INTO memories (user_id, kind, content, source)
SELECT id, 'fact',
  'PROMO: One free week of unlimited Kiki messages starting 2026-12-11. Trial ends end of day $UNTIL (Africa/Nairobi). After that, revert daily_token_budget to 0 unless they top up. Be helpful; do not nag about payment during the free week.',
  'conversation'
FROM users WHERE phone_e164 = '$PHONE'
  AND NOT EXISTS (
    SELECT 1 FROM memories m WHERE m.user_id = users.id AND m.content LIKE 'PROMO: One free week%'
  );

INSERT INTO working_notes (user_id, kind, content, status)
SELECT id, 'open_task',
  'Ops: free-week promo for $PHONE until $UNTIL. After that set daily_token_budget=0 if still -1.',
  'open'
FROM users WHERE phone_e164 = '$PHONE'
  AND NOT EXISTS (
    SELECT 1 FROM working_notes w WHERE w.user_id = users.id AND w.content LIKE 'Ops: free-week promo for $PHONE%' AND w.status='open'
  );
SQL

mkdir -p "/srv/kiki2/workspaces/$WS/docs" "/srv/kiki2/workspaces/$WS/inbox"
if [[ ! -f "/srv/kiki2/workspaces/$WS/USER.md" ]]; then
  printf '# User\n\n- phone: %s\n- promo: free week until %s\n' "$PHONE" "$UNTIL" > "/srv/kiki2/workspaces/$WS/USER.md"
fi
chown -R kiki2:kiki2 "/srv/kiki2/workspaces/$WS" 2>/dev/null || true

ENVF=/srv/kiki2/secrets/kiki2.env
if grep -q '^KIKI2_WA_ALLOWLIST=' "$ENVF"; then
  if ! grep -E "715576095" "$ENVF" >/dev/null; then
    python3 - <<'PY'
from pathlib import Path
phone = "+254715576095"
p = Path("/srv/kiki2/secrets/kiki2.env")
lines = p.read_text().splitlines(True)
out = []
for line in lines:
    if line.startswith("KIKI2_WA_ALLOWLIST=") and phone not in line:
        line = line.rstrip("\n").rstrip(",") + "," + phone + "\n"
    out.append(line)
p.write_text("".join(out))
print("allowlist updated")
PY
  else
    echo "allowlist already has number"
  fi
fi

echo '--- result ---'
psql "$DATABASE_URL" -c "select phone_e164, role, status, daily_token_budget, free_messages_total, free_messages_used, workspace_id from users where phone_e164='$PHONE';"
USER_ID=$(psql "$DATABASE_URL" -tAc "select id::text from users where phone_e164='$PHONE'")
psql "$DATABASE_URL" -c "select direction, left(body,160), created_at from messages where user_id='$USER_ID'::uuid order by created_at desc limit 10;"
psql "$DATABASE_URL" -c "select left(content,100) from memories where user_id='$USER_ID'::uuid order by created_at desc limit 3;"
