#!/bin/bash
set -euo pipefail
DEST=/srv/kiki2/workspaces/u_254725548525/skills/phyll-poster
install -m 0640 -o kiki2 -g kiki2 /tmp/SKILL.md "$DEST/SKILL.md"
install -m 0755 -o kiki2 -g kiki2 /tmp/make_collage.py "$DEST/scripts/make_collage.py"
chown -R kiki2:kiki2 "$DEST"

INBOX=/srv/kiki2/workspaces/u_254725548525/inbox
mapfile -t PHOTOS < <(ls -t "$INBOX"/image-*.jpg | head -8)
IMGS=$(IFS=,; echo "${PHOTOS[*]}")
N=${#PHOTOS[@]}
COLORS="Blue,Grey,White,Yellow,Charcoal,Sage,Teal,Dusty rose"
COLORS=$(echo "$COLORS" | cut -d, -f1-"$N")

python3 "$DEST/scripts/make_collage.py" \
  --images "$IMGS" \
  --colors "$COLORS" \
  --title "Cable knit throw" \
  --details "Sherpa lined. ${N} colours" \
  --price "" \
  --out /srv/kiki2/workspaces/u_254725548525/docs/smoke_design2_collage.jpg

ls -la /srv/kiki2/workspaces/u_254725548525/docs/smoke_design2_collage.jpg
chown kiki2:kiki2 /srv/kiki2/workspaces/u_254725548525/docs/smoke_design2_collage.jpg
echo OK
