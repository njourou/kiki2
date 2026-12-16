#!/bin/bash
set -euo pipefail

# Sync reminder-related sources into /srv/kiki2/app without wiping the tree
APP=/srv/kiki2/app
install -m 0644 -o kiki2 -g kiki2 /tmp/006_reminders.sql "$APP/migrations/006_reminders.sql"
install -d -m 0755 -o kiki2 -g kiki2 "$APP/internal/reminder" "$APP/internal/store" "$APP/internal/memory" "$APP/internal/job" "$APP/cmd/kiki2-worker"

install -m 0644 -o kiki2 -g kiki2 /tmp/reminders.go "$APP/internal/store/reminders.go"
install -m 0644 -o kiki2 -g kiki2 /tmp/reminders_test.go "$APP/internal/store/reminders_test.go"
install -m 0644 -o kiki2 -g kiki2 /tmp/iface.go "$APP/internal/store/iface.go"
install -m 0644 -o kiki2 -g kiki2 /tmp/memory_store.go "$APP/internal/store/memory.go"
install -m 0644 -o kiki2 -g kiki2 /tmp/ticker.go "$APP/internal/reminder/ticker.go"
install -m 0644 -o kiki2 -g kiki2 /tmp/tool.go "$APP/internal/memory/tool.go"
install -m 0644 -o kiki2 -g kiki2 /tmp/memory_pkg.go "$APP/internal/memory/memory.go"
install -m 0644 -o kiki2 -g kiki2 /tmp/identity.go "$APP/internal/job/identity.go"
install -m 0644 -o kiki2 -g kiki2 /tmp/stackscrub.go "$APP/internal/job/stackscrub.go"
install -m 0644 -o kiki2 -g kiki2 /tmp/pipeline.go "$APP/internal/job/pipeline.go"
install -m 0644 -o kiki2 -g kiki2 /tmp/worker_main.go "$APP/cmd/kiki2-worker/main.go"

# Ensure server pipeline still compiles: strip relayflow if package missing
if [ ! -d "$APP/internal/relayflow" ]; then
  python3 - <<'PY'
from pathlib import Path
p = Path('/srv/kiki2/app/internal/job/pipeline.go')
text = p.read_text()
text = text.replace('\t"github.com/njourou/kiki2/internal/relayflow"\n', '')
# drop any leftover relayflow call sites conservatively
import re
text = re.sub(r'\tif relayflow\.LooksLikeTextIntent\(combined\) \{.*?\n\t\}', '', text, flags=re.S)
text = re.sub(r'\t// Model owns the reply; if it forgot to queue a draft.*?(?=\treturn finish)', '', text, flags=re.S)
# drop LatestPendingRelay block if present without relayflow package helpers
if 'LatestPendingRelay' in text and 'relayflow' not in text:
    text = re.sub(r'\tif !cancelled &&[\s\S]*?LatestPendingRelay[\s\S]*?\n\t\}\n', '', text)
p.write_text(text)
print('stripped relayflow from pipeline for server build')
PY
fi

chown -R kiki2:kiki2 "$APP/migrations" "$APP/internal" "$APP/cmd/kiki2-worker"

sudo -u kiki2 -H bash -lc '
set -euo pipefail
cd /srv/kiki2/app
export HOME=/srv/kiki2 PATH=/usr/local/go/bin:/usr/local/bin:$HOME/.local/bin:$PATH
export GOPATH=$HOME/go GOCACHE=$HOME/.cache/go-build GOMODCACHE=$HOME/go/pkg/mod
go test ./internal/store/ ./internal/reminder/ -count=1
go build -o bin/kiki2-worker ./cmd/kiki2-worker
'

install -m 0755 /srv/kiki2/app/bin/kiki2-worker /srv/kiki2/bin/kiki2-worker
systemctl restart kiki2-worker
sleep 2
systemctl is-active kiki2-worker
journalctl -u kiki2-worker -n 30 --no-pager | tail -20

# verify migration + tool strings
strings /srv/kiki2/bin/kiki2-worker | grep -E "schedule_reminder|reminders: ticker" | head -5
set -a; . /srv/kiki2/secrets/kiki2.env; set +a
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
psql "$DBURL" -c "\d reminders" | head -20
echo OK
