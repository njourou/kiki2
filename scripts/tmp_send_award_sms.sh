#!/bin/bash
set -euo pipefail
MSG='Hi — you'\''ve been awarded 1 free week on Kiki (unlimited until 18 Dec). Text her on WhatsApp: https://wa.me/254752254402'
MOBILE='254715576095'
# Live TextSMS creds + helper (not the stale /opt/bonga-sms/.env key)
cd /home/ubuntu/sms
python3 textsms_send.py --to "$MOBILE" --key "kiki-award-${MOBILE}-$(date +%Y%m%d)" --tag kiki-award "$MSG"
