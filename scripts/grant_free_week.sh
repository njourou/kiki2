#!/bin/bash
# Grant +254715576095 one free week (unlimited until 2026-12-18).
set -euo pipefail
PHONE='+254715576095'
WS='u_254715576095'
UNTIL='2026-12-18'

set -a
source /srv/kiki2/secrets/kiki2.env
set +a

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
ON CONFLICT (phone_e164) DO UPDATE SET
  source = CASE WHEN legacy_roster.source = '' THEN 'promo_week' ELSE legacy_roster.source END,
  imported_at = NOW();

INSERT INTO memories (user_id, kind, content, source)
SELECT id, 'fact',
  'PROMO: One free week of unlimited Kiki messages starting 2026-12-11. Trial ends end of day $UNTIL (Africa/Nairobi). After that, revert daily_token_budget to 0 unless they top up. Be helpful; do not nag about payment during the free week.',
  'ops_broadcast'
FROM users WHERE phone_e164 = '$PHONE';

INSERT INTO working_notes (user_id, kind, content, status)
SELECT id, 'open_task',
  'Ops: free-week promo for $PHONE until $UNTIL. After that set daily_token_budget=0 if still -1.',
  'open'
FROM users WHERE phone_e164 = '$PHONE';
SQL

# Ensure workspace + schedule docs folder exist
mkdir -p "/srv/kiki2/workspaces/$WS/docs" "/srv/kiki2/workspaces/$WS/inbox"
if [[ ! -f "/srv/kiki2/workspaces/$WS/USER.md" ]]; then
  printf '# User\n\n- phone: %s\n- promo: free week until %s\n' "$PHONE" "$UNTIL" > "/srv/kiki2/workspaces/$WS/USER.md"
fi
chown -R kiki2:kiki2 "/srv/kiki2/workspaces/$WS" 2>/dev/null || true

# Allowlist (idempotent append)
ENVF=/srv/kiki2/secrets/kiki2.env
if grep -q '^KIKI2_WA_ALLOWLIST=' "$ENVF"; then
  if ! grep -E "^KIKI2_WA_ALLOWLIST=.*${PHONE//+/\\+}" "$ENVF" >/dev/null; then
    python3 - <<'PY'
from pathlib import Path
phone = "+254715576095"
p = Path("/srv/kiki2/secrets/kiki2.env")
lines = p.read_text().splitlines(True)
out = []
for line in lines:
    if line.startswith("KIKI2_WA_ALLOWLIST=") and phone not in line:
        line = line.rstrip("\n")
        if line.endswith("=") or line.endswith(",,"):
            line = line.rstrip(",") + phone + "\n"
        else:
            line = line.rstrip(",") + "," + phone + "\n"
    out.append(line)
p.write_text("".join(out))
print("allowlist updated")
PY
  else
    echo "allowlist already has $PHONE"
  fi
else
  echo "KIKI2_WA_ALLOWLIST=$PHONE" >> "$ENVF"
  echo "allowlist created"
fi

echo '--- result ---'
psql "$DATABASE_URL" -c "select phone_e164, role, status, daily_token_budget, free_messages_total, free_messages_used, workspace_id from users where phone_e164='$PHONE';"
psql "$DATABASE_URL" -c "select kind, left(content,120) from memories where user_id=(select id from users where phone_e164='$PHONE') order by created_at desc limit 3;"
grep -E "KIKI2_WA_ALLOWLIST=.*715576095" "$ENVF" >/dev/null && echo "allowlist: ok"
