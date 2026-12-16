#!/bin/bash
set -a
source /srv/kiki2/secrets/kiki2.env
set +a
echo "WA_CLOUD_DISPLAY_PHONE=${WA_CLOUD_DISPLAY_PHONE-<unset>}"
echo "WA_CLOUD_DISPLAY_PHONE_2=${WA_CLOUD_DISPLAY_PHONE_2-<unset>}"
echo "OWNER_PHONE=${KIKI2_OWNER_PHONE-<unset>} / ${OWNER_PHONE-<unset>}"
# any other phone-ish env
grep -E 'PHONE|WA_|WHATSAPP|DISPLAY' /srv/kiki2/secrets/kiki2.env | sed -E 's/(TOKEN|SECRET|KEY|PASSWORD)=.*/\1=***/' | head -40
# cloud status if any
curl -sS http://127.0.0.1:8090/wacloud/status 2>/dev/null | head -c 1200; echo
# baileys / main number hints
systemctl cat kiki2-wa 2>/dev/null | head -40
ls /srv/kiki2/var/wa* 2>/dev/null | head
grep -RIn '2547\|getkiki\|wa.me\|display_phone' /srv/kiki2/app/internal/wacloud/*.go 2>/dev/null | head -20
