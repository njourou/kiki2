#!/bin/bash
set -euo pipefail

DEST=/srv/kiki2/workspaces/u_254725548525/skills/phyll-poster
install -m 0640 -o kiki2 -g kiki2 /tmp/SKILL.md "$DEST/SKILL.md"
install -m 0755 -o kiki2 -g kiki2 /tmp/make_reel.py "$DEST/scripts/make_reel.py"
mkdir -p /srv/kiki2/app/skills/phyll-poster/scripts
install -m 0640 -o kiki2 -g kiki2 /tmp/SKILL.md /srv/kiki2/app/skills/phyll-poster/SKILL.md
install -m 0755 -o kiki2 -g kiki2 /tmp/make_reel.py /srv/kiki2/app/skills/phyll-poster/scripts/make_reel.py

python3 /tmp/tmp-patch-pipeline-norelay.py
chown kiki2:kiki2 /srv/kiki2/app/internal/job/pipeline.go
rm -rf /srv/kiki2/app/internal/relayflow

sudo -u kiki2 -H bash -lc '
set -euo pipefail
cd /srv/kiki2/app
export HOME=/srv/kiki2 PATH=/usr/local/go/bin:/usr/local/bin:$HOME/.local/bin:$PATH
export GOPATH=$HOME/go GOCACHE=$HOME/.cache/go-build GOMODCACHE=$HOME/go/pkg/mod
go build -o bin/kiki2-worker ./cmd/kiki2-worker
'
install -m 0755 /srv/kiki2/app/bin/kiki2-worker /srv/kiki2/bin/kiki2-worker
systemctl restart kiki2-worker
sleep 1
systemctl is-active kiki2-worker
strings /srv/kiki2/bin/kiki2-worker | grep -F "make_reel.py" | head -2

python3 "$DEST/scripts/make_reel.py" \
  --images /srv/kiki2/workspaces/u_254725548525/inbox/image-9f5b72.jpg,/srv/kiki2/workspaces/u_254725548525/inbox/image-c70c05.jpg,/srv/kiki2/workspaces/u_254725548525/inbox/image-39c27e.jpg \
  --title "Tufted Duvet Cover Set" \
  --subtitle "1 bedsheet | 4 pillowcases" \
  --price "KSh 3,500" \
  --tagline "Cosy bedding, sorted." \
  --hold 1.0 \
  --end-hold 1.5 \
  --out /srv/kiki2/workspaces/u_254725548525/docs/smoke_duvet_reel.mp4

ls -la /srv/kiki2/workspaces/u_254725548525/docs/smoke_duvet_reel.mp4
ffprobe -v error -show_entries format=duration,size -show_entries stream=width,height -of json \
  /srv/kiki2/workspaces/u_254725548525/docs/smoke_duvet_reel.mp4
chown kiki2:kiki2 /srv/kiki2/workspaces/u_254725548525/docs/smoke_duvet_reel.mp4
echo OK
