#!/bin/bash
set -a; source /srv/kiki2/secrets/kiki2.env; set +a
echo '=== cloud env (masked) ==='
grep -E '^WA_CLOUD_|^KIKI2_WA_CLOUD' /srv/kiki2/secrets/kiki2.env | sed -E 's/(TOKEN|SECRET|KEY|PASSWORD|APP_SECRET)=.*/\1=***/'
echo '=== wa status ==='
cat /srv/kiki2/var/wa/status.json 2>/dev/null | head -c 2000; echo
echo '=== wa auth me? ==='
ls /srv/kiki2/wa-auth 2>/dev/null | head
# try find display number in logs
journalctl -u kiki2-wa --since '2 days ago' --no-pager 2>/dev/null | grep -iE 'connected|me\.|user|jid|2547|logged' | tail -30
journalctl -u kiki2-gateway --since '2 days ago' --no-pager 2>/dev/null | grep -iE 'display_phone|cloud line|254752|phone_number' | tail -20
# website / landing
grep -RIn 'wa.me\|api.whatsapp\|2547' /srv/kiki2/web /srv/kiki2/app/templates 2>/dev/null | head -20
curl -sS https://getkiki.co.ke 2>/dev/null | grep -ioE 'wa\.me/[0-9]+|api\.whatsapp\.com/send\?phone=[0-9]+|254[0-9]{9}' | head -20
curl -sS https://www.getkiki.co.ke 2>/dev/null | grep -ioE 'wa\.me/[0-9]+|api\.whatsapp\.com/send\?phone=[0-9]+|254[0-9]{9}' | head -20
