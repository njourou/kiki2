#!/bin/bash
set -euo pipefail
DEST=/srv/kiki2/workspaces/u_254725548525/skills/phyll-poster
install -m 0640 -o kiki2 -g kiki2 /tmp/SKILL.md "$DEST/SKILL.md"
install -m 0755 -o kiki2 -g kiki2 /tmp/make_poster.py "$DEST/scripts/make_poster.py"
install -m 0755 -o kiki2 -g kiki2 /tmp/make_collage.py "$DEST/scripts/make_collage.py"
install -m 0755 -o kiki2 -g kiki2 /tmp/make_reel.py "$DEST/scripts/make_reel.py"
chown -R kiki2:kiki2 "$DEST"

INBOX=/srv/kiki2/workspaces/u_254725548525/inbox
HERO=$(ls -t "$INBOX"/image-*.jpg | head -1)
mapfile -t STRIP < <(ls -t "$INBOX"/image-*.jpg | sed -n '2,7p')
STRIP_CSV=$(IFS=,; echo "${STRIP[*]}")

python3 "$DEST/scripts/make_poster.py" \
  --image "$HERO" \
  --title "FLUFFY FAUX BEDSIDE MAT" \
  --subtitle "Generic soft · wavy shape · non-slip" \
  --chips "Generic soft,Wavy shape,Non-slip backing,In stock" \
  --price "KES 2,200" \
  --strip "$STRIP_CSV" \
  --out /srv/kiki2/workspaces/u_254725548525/docs/smoke_design1_poster.jpg

ls -la /srv/kiki2/workspaces/u_254725548525/docs/smoke_design1_poster.jpg
chown kiki2:kiki2 /srv/kiki2/workspaces/u_254725548525/docs/smoke_design1_poster.jpg
wc -c "$DEST/SKILL.md"
echo OK
