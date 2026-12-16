#!/bin/bash
set -euo pipefail
DEST=/srv/kiki2/workspaces/u_254725548525/skills/phyll-poster
install -m 0640 -o kiki2 -g kiki2 /tmp/SKILL.md "$DEST/SKILL.md"
install -m 0755 -o kiki2 -g kiki2 /tmp/make_reel.py "$DEST/scripts/make_reel.py"
# keep collage in sync for opener
if [ -f /tmp/make_collage.py ]; then
  install -m 0755 -o kiki2 -g kiki2 /tmp/make_collage.py "$DEST/scripts/make_collage.py"
fi
chown -R kiki2:kiki2 "$DEST"

INBOX=/srv/kiki2/workspaces/u_254725548525/inbox
mapfile -t PHOTOS < <(ls -t "$INBOX"/image-*.jpg | head -4)
IMGS=$(IFS=,; echo "${PHOTOS[*]}")

python3 "$DEST/scripts/make_reel.py" \
  --images "$IMGS" \
  --colors "White,Pink,Beige,Brown" \
  --title "Fluffy faux bedside mat" \
  --subtitle "60 x 180 cm" \
  --price "KES 2,200" \
  --tagline "Cosy bedding, sorted." \
  --hold 0.9 \
  --collage-hold 1.8 \
  --end-hold 1.2 \
  --out /srv/kiki2/workspaces/u_254725548525/docs/smoke_reel_colours.mp4

ls -la /srv/kiki2/workspaces/u_254725548525/docs/smoke_reel_colours.mp4
ffprobe -v error -show_entries format=duration -of default=nw=1 \
  /srv/kiki2/workspaces/u_254725548525/docs/smoke_reel_colours.mp4
mkdir -p /tmp/reel_col_frames
ffmpeg -y -i /srv/kiki2/workspaces/u_254725548525/docs/smoke_reel_colours.mp4 \
  -vf "select=eq(n\,0)+eq(n\,55)+eq(n\,100)" -vsync vfr /tmp/reel_col_frames/f_%02d.jpg
chown kiki2:kiki2 /srv/kiki2/workspaces/u_254725548525/docs/smoke_reel_colours.mp4
ls /tmp/reel_col_frames
echo OK
