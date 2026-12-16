#!/bin/bash
set -a; source /srv/kiki2/secrets/kiki2.env; set +a
echo '=== cloud display / phone ids ==='
grep -E 'WA_CLOUD|DISPLAY_PHONE|PHONE_NUMBER|DEAD_LINES|DEFAULT_LINE|WA2' /srv/kiki2/secrets/kiki2.env | sed -E 's/(TOKEN|SECRET|KEY|PASSWORD)=.*/\1=***/'
echo '=== baileys creds / me ==='
# common baileys creds.json locations
for d in /srv/kiki2/wa-auth /srv/kiki2/wa-auth-2 /srv/kiki2/var/wa-auth*; do
  [[ -e "$d" ]] || continue
  echo "-- $d"
  find "$d" -maxdepth 2 -name 'creds.json' 2>/dev/null | while read -r f; do
    python3 - "$f" <<'PY'
import json,sys
p=sys.argv[1]
try:
  d=json.load(open(p))
except Exception as e:
  print('bad',p,e); raise SystemExit
me=d.get('me') or {}
print(p, 'id=', me.get('id'), 'lid=', me.get('lid'), 'name=', me.get('name') or me.get('verifiedName'))
PY
  done
done
echo '=== unpaired dirs (suggest removed sessions) ==='
ls -ld /srv/kiki2/wa-auth* /srv/kiki2/var/wa-auth* 2>/dev/null
echo '=== kiki2-wa service env ==='
systemctl cat kiki2-wa.service | sed -E 's/(TOKEN|SECRET|KEY|PASSWORD)=.*/\1=***/'
# any 747 in whole kiki tree configs
grep -RIn --exclude-dir=node_modules --exclude-dir=.hermes --exclude-dir=workspaces '747' /srv/kiki2/secrets /srv/kiki2/app/deploy /etc/systemd/system 2>/dev/null | grep -iE 'phone|wa_|254|display|number' | head -30
grep -RIn '254747\|0747\|752254' /srv/kiki2/secrets /etc/systemd/system 2>/dev/null | sed -E 's/(TOKEN|SECRET|KEY)=.*/\1=***/' | head -20
