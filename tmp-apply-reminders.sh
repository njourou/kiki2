#!/bin/bash
set -euo pipefail
APP=/srv/kiki2/app
mkdir -p /tmp/kiki2-bin-keep
cp -a "$APP/bin/"* /tmp/kiki2-bin-keep/ 2>/dev/null || true

# Extract over app (keeps unlisted files like secrets paths out)
tar --warning=no-unknown-keyword -xf /tmp/kiki2-reminders.tar -C "$APP"
mkdir -p "$APP/bin"
cp -a /tmp/kiki2-bin-keep/* "$APP/bin/" 2>/dev/null || true
chown -R kiki2:kiki2 "$APP"
chmod -R u+rwX,g+rX,o-rwx "$APP"

sudo -u kiki2 -H bash -lc '
set -euo pipefail
cd /srv/kiki2/app
export HOME=/srv/kiki2 PATH=/usr/local/go/bin:/usr/local/bin:$HOME/.local/bin:$PATH
export GOPATH=$HOME/go GOCACHE=$HOME/.cache/go-build GOMODCACHE=$HOME/go/pkg/mod
go test ./internal/store/ ./internal/reminder/ ./internal/memory/ -count=1
go build -o bin/kiki2-worker ./cmd/kiki2-worker
'

install -m 0755 "$APP/bin/kiki2-worker" /srv/kiki2/bin/kiki2-worker
systemctl restart kiki2-worker
sleep 2
systemctl is-active kiki2-worker
journalctl -u kiki2-worker -n 40 --no-pager | tail -25

strings /srv/kiki2/bin/kiki2-worker | grep -E "schedule_reminder|reminders: ticker|Phyll poster skill" | head -10

set -a; . /srv/kiki2/secrets/kiki2.env; set +a
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
psql "$DBURL" -c "\d reminders" | head -25

# smoke: schedule a reminder for owner/test user if exists, due in 1 minute
USER_ID=$(psql "$DBURL" -tA -c "SELECT id FROM users WHERE phone_e164 LIKE '%725548525%' LIMIT 1;" | tr -d '[:space:]')
PHONE=$(psql "$DBURL" -tA -c "SELECT phone_e164 FROM users WHERE id='$USER_ID';" | tr -d '[:space:]')
echo "smoke_user=$USER_ID $PHONE"
psql "$DBURL" -v ON_ERROR_STOP=1 -c "INSERT INTO reminders (user_id, phone_e164, body, fire_at, timezone, status) VALUES ('$USER_ID', '$PHONE', 'Reminder system smoke — ignore', NOW() + interval '45 seconds', 'Africa/Nairobi', 'pending');"
echo "pending=$(psql "$DBURL" -tA -c "SELECT count(*) FROM reminders WHERE status='pending' AND user_id='$USER_ID';")"
echo OK
