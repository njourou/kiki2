#!/bin/bash
set -euo pipefail
echo '=== service ==='
systemctl is-active bonga-sms-api bonga-sms-worker
systemctl cat bonga-sms-api | sed -n '1,60p'
echo '=== .env (api/test relevant) ==='
# show keys; mask only very long secrets partially if needed - user asked to test
sudo -u bonga-sms cat /opt/bonga-sms/.env
echo
echo '=== bootstrap ==='
sudo -u bonga-sms cat /opt/bonga-sms/bootstrap.txt 2>/dev/null || true
echo
echo '=== listen ==='
ss -lntp | grep -E 'bonga|sms' || true
# find app code / docs
echo '=== app paths ==='
readlink -f /proc/$(pgrep -f bonga-sms-api | head -1)/cwd 2>/dev/null || true
ps aux | grep -i bonga-sms | grep -v grep | head
find /home /var/www /opt -maxdepth 4 -iname '*bonga*sms*' -type d 2>/dev/null | head -20
# nginx sites
grep -RIl 'sms\|bonga-sms' /etc/nginx/sites-enabled /etc/nginx/conf.d 2>/dev/null | head
grep -RIn 'sms\|bonga' /etc/nginx/sites-enabled 2>/dev/null | head -40
