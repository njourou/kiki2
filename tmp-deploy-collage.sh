#!/bin/bash
set -euo pipefail

DEST=/srv/kiki2/workspaces/u_254725548525/skills/phyll-poster
install -m 0640 -o kiki2 -g kiki2 /tmp/SKILL.md "$DEST/SKILL.md"
install -m 0755 -o kiki2 -g kiki2 /tmp/make_collage.py "$DEST/scripts/make_collage.py"
mkdir -p /srv/kiki2/app/skills/phyll-poster/scripts
install -m 0640 -o kiki2 -g kiki2 /tmp/SKILL.md /srv/kiki2/app/skills/phyll-poster/SKILL.md
install -m 0755 -o kiki2 -g kiki2 /tmp/make_collage.py /srv/kiki2/app/skills/phyll-poster/scripts/make_collage.py
chown -R kiki2:kiki2 "$DEST"

# Build 8 quick colour tiles if inbox lacks enough distinct shots — prefer real inbox
INBOX=/srv/kiki2/workspaces/u_254725548525/inbox
mapfile -t PHOTOS < <(ls -t "$INBOX"/image-*.jpg 2>/dev/null | head -8)
TMP=/tmp/collage_smoke_src
rm -rf "$TMP"
mkdir -p "$TMP"

if [ "${#PHOTOS[@]}" -ge 4 ]; then
  IMGS=$(IFS=,; echo "${PHOTOS[*]}")
  # default colour names for smoke
  COLORS="Blue,Grey,White,Yellow,Charcoal,Sage,Teal,Dusty rose"
  # trim colors to photo count
  N=${#PHOTOS[@]}
  COLORS=$(echo "$COLORS" | cut -d, -f1-"$N")
else
  python3 - <<'PY'
from PIL import Image, ImageDraw
from pathlib import Path
cols = [
    ("Blue", (70, 110, 180)),
    ("Grey", (140, 140, 145)),
    ("White", (235, 235, 235)),
    ("Yellow", (220, 190, 70)),
    ("Charcoal", (55, 55, 58)),
    ("Sage", (120, 145, 110)),
    ("Teal", (40, 120, 130)),
    ("Dusty rose", (180, 120, 130)),
]
out = Path("/tmp/collage_smoke_src")
out.mkdir(parents=True, exist_ok=True)
for i, (name, rgb) in enumerate(cols):
    im = Image.new("RGB", (600, 600), rgb)
    d = ImageDraw.Draw(im)
    d.rectangle([80, 120, 520, 480], fill=(250, 250, 250))
    d.rectangle([100, 140, 500, 320], fill=rgb)
    im.save(out / f"{i:02d}.jpg", quality=90)
print("synthetic_ok")
PY
  IMGS=$(ls "$TMP"/*.jpg | paste -sd,)
  COLORS="Blue,Grey,White,Yellow,Charcoal,Sage,Teal,Dusty rose"
fi

python3 "$DEST/scripts/make_collage.py" \
  --images "$IMGS" \
  --colors "$COLORS" \
  --title "Cable knit throw" \
  --details "Sherpa lined. 8 colours" \
  --price "KSh 2,500" \
  --out /srv/kiki2/workspaces/u_254725548525/docs/smoke_collage_IG.jpg

ls -la /srv/kiki2/workspaces/u_254725548525/docs/smoke_collage_IG.jpg
chown kiki2:kiki2 /srv/kiki2/workspaces/u_254725548525/docs/smoke_collage_IG.jpg
wc -c "$DEST/SKILL.md"

# preference memory
set -a
# shellcheck disable=SC1091
. /srv/kiki2/secrets/kiki2.env
set +a
DBURL=$(grep -E '^(DATABASE_URL|POSTGRES_URL)=' /srv/kiki2/secrets/kiki2.env | head -1 | cut -d= -f2- | tr -d '"' | tr -d "'")
USER_ID=$(psql "$DBURL" -tA -c "SELECT id FROM users WHERE phone_e164 LIKE '%725548525%' LIMIT 1;" | tr -d '[:space:]')
EXISTS=$(psql "$DBURL" -tA -c "SELECT count(*) FROM memories WHERE user_id='$USER_ID' AND content ILIKE '%make_collage.py%';" | tr -d '[:space:]')
if [ "$EXISTS" = "0" ]; then
  psql "$DBURL" -v ON_ERROR_STOP=1 -c "INSERT INTO memories (user_id, kind, content) VALUES ('$USER_ID', 'preference', \$\$When she forwards colourways / similar variants of one product, use skills/phyll-poster make_collage.py (cream colour grid with dynamic colour names, price, and details).\$\$);"
  echo memory_inserted
else
  echo memory_exists
fi

systemctl is-active kiki2-worker
echo OK
