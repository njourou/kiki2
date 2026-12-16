#!/bin/bash
set -euo pipefail
set -a
# shellcheck disable=SC1091
. /srv/kiki2/secrets/kiki2.env
set +a
echo "PHYLL_LIVE=$PHYLL_LIVE"
echo "COMPOSIO_USER_DATA=$COMPOSIO_USER_DATA"
echo "worker env:"
systemctl show kiki2-worker -p EnvironmentFiles -p Environment --no-pager || true
tr '\0' '\n' < /proc/$(systemctl show -p MainPID --value kiki2-worker)/environ 2>/dev/null | grep -E 'PHYLL|COMPOSIO' | sed 's/=.*/=***/' || true

# Build/run status if needed
cd /srv/kiki2/app 2>/dev/null || cd /srv/kiki2
if [ -x ./bin/kiki2-phyll-status ]; then
  ./bin/kiki2-phyll-status
elif [ -x /srv/kiki2/bin/kiki2-phyll-status ]; then
  /srv/kiki2/bin/kiki2-phyll-status
else
  # quick python/curl status via composio
  python3 - <<'PY'
import json, os, urllib.request, urllib.parse
path = os.environ.get("COMPOSIO_USER_DATA") or "/srv/kiki2/secrets/composio_user_data.json"
cfg = json.load(open(path))
api = cfg.get("api_key") or cfg.get("apiKey")
org = cfg.get("org_id") or cfg.get("orgId")
print("composio keys present", bool(api), bool(org))
for uid, toolkit in [("phyll-instagram","instagram"),("phyll-facebook","facebook")]:
  q = urllib.parse.urlencode({"user_ids":uid,"toolkit_slugs":toolkit,"statuses":"ACTIVE","limit":"20"})
  req = urllib.request.Request("https://backend.composio.dev/api/v3/connected_accounts?"+q, headers={
    "Content-Type":"application/json","x-user-api-key":api,"x-org-id":org})
  try:
    with urllib.request.urlopen(req, timeout=30) as r:
      d = json.load(r)
    items = d.get("items") or []
    print(uid, toolkit, "ACTIVE_count=", len(items), "ids=", [i.get("id") for i in items[:3]])
  except Exception as e:
    print(uid, "ERR", e)
PY
fi

echo "=== recent messages from Phyll ==="
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
psql "$DBURL" -c "SELECT direction, left(body,180), created_at FROM messages WHERE user_id=(SELECT id FROM users WHERE phone_e164='+254725548525') ORDER BY created_at DESC LIMIT 20;" 2>/dev/null || \
psql "$DBURL" -c "\dt" | head
