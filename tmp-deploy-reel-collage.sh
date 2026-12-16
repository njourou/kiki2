#!/bin/bash
set -euo pipefail
DEST=/srv/kiki2/workspaces/u_254725548525/skills/phyll-poster
install -m 0640 -o kiki2 -g kiki2 /tmp/SKILL.md "$DEST/SKILL.md"
install -m 0755 -o kiki2 -g kiki2 /tmp/make_collage.py "$DEST/scripts/make_collage.py"
install -m 0755 -o kiki2 -g kiki2 /tmp/make_reel.py "$DEST/scripts/make_reel.py"
chown -R kiki2:kiki2 "$DEST"

INBOX=/srv/kiki2/workspaces/u_254725548525/inbox
mapfile -t PHOTOS < <(ls -t "$INBOX"/image-*.jpg 2>/dev/null | head -4)
IMGS=$(IFS=,; echo "${PHOTOS[*]}")

python3 "$DEST/scripts/make_reel.py" \
  --images "$IMGS" \
  --colors "Blue,Grey,White,Yellow" \
  --title "Cable knit throw" \
  --subtitle "Sherpa lined. 4 colours" \
  --price "KSh 2500" \
  --tagline "Cosy bedding, sorted." \
  --hold 0.8 \
  --collage-hold 1.6 \
  --end-hold 1.0 \
  --out /srv/kiki2/workspaces/u_254725548525/docs/smoke_reel_collage_first.mp4

ls -la /srv/kiki2/workspaces/u_254725548525/docs/smoke_reel_collage_first.mp4
ffprobe -v error -show_entries format=duration -show_entries stream=width,height -of default=nw=1 \
  /srv/kiki2/workspaces/u_254725548525/docs/smoke_reel_collage_first.mp4

# first frame should be the collage
mkdir -p /tmp/reel_open_frames
ffmpeg -y -i /srv/kiki2/workspaces/u_254725548525/docs/smoke_reel_collage_first.mp4 \
  -vf "select=eq(n\,0)+eq(n\,45)+eq(n\,90)" -vsync vfr /tmp/reel_open_frames/f_%02d.jpg
ls -la /tmp/reel_open_frames
chown kiki2:kiki2 /srv/kiki2/workspaces/u_254725548525/docs/smoke_reel_collage_first.mp4
echo OK
