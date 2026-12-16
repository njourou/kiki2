#!/bin/bash
set -euo pipefail
DEST=/srv/kiki2/workspaces/u_254725548525
python3 "$DEST/skills/phyll-poster/scripts/make_reel.py" \
  --images "$DEST/inbox/image-9f5b72.jpg,$DEST/inbox/image-c70c05.jpg,$DEST/inbox/image-39c27e.jpg" \
  --title "Tufted Duvet Cover Set" \
  --subtitle "1 bedsheet | 4 pillowcases" \
  --price "KSh 3500" \
  --tagline "Cosy bedding, sorted." \
  --hold 1.0 \
  --end-hold 1.5 \
  --out "$DEST/docs/smoke_duvet_reel.mp4"
ls -la "$DEST/docs/smoke_duvet_reel.mp4"
ffprobe -v error -show_entries format=duration,size -show_entries stream=width,height,codec_name -of default=nw=1 "$DEST/docs/smoke_duvet_reel.mp4"
chown kiki2:kiki2 "$DEST/docs/smoke_duvet_reel.mp4"
# extract 3 stills for visual check
mkdir -p /tmp/smoke_reel_frames
ffmpeg -y -i "$DEST/docs/smoke_duvet_reel.mp4" -vf "select=eq(n\,0)+eq(n\,60)+eq(n\,120)" -vsync vfr /tmp/smoke_reel_frames/f_%02d.jpg
ls -la /tmp/smoke_reel_frames
echo OK
