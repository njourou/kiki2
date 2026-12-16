#!/bin/bash
set -euo pipefail
DEST=/srv/kiki2/workspaces/u_254725548525/skills/phyll-poster
mkdir -p "$DEST/scripts" "$DEST/assets/fonts"

install -m 0640 -o kiki2 -g kiki2 /tmp/phyll-poster-SKILL.md "$DEST/SKILL.md"
install -m 0755 -o kiki2 -g kiki2 /tmp/make_poster.py "$DEST/scripts/make_poster.py"
# SCP keeps local basename (tmp-phyll-logo.jpg)
LOGO_SRC=/tmp/tmp-phyll-logo.jpg
[ -f "$LOGO_SRC" ] || LOGO_SRC=/tmp/phyll-logo.jpg
install -m 0640 -o kiki2 -g kiki2 "$LOGO_SRC" "$DEST/assets/phyll-logo.jpg"
install -m 0640 -o kiki2 -g kiki2 /tmp/Montserrat-Regular.ttf "$DEST/assets/fonts/Montserrat-Regular.ttf"
install -m 0640 -o kiki2 -g kiki2 /tmp/Montserrat-Bold.ttf "$DEST/assets/fonts/Montserrat-Bold.ttf"
install -m 0640 -o kiki2 -g kiki2 /tmp/Montserrat-SemiBold.ttf "$DEST/assets/fonts/Montserrat-SemiBold.ttf"

# Ensure Pillow for the runtime python Hermes uses
python3 -c "from PIL import Image" 2>/dev/null || pip3 install --quiet Pillow

# Smoke test
python3 "$DEST/scripts/make_poster.py" \
  --image /srv/kiki2/workspaces/u_254725548525/inbox/image-9f5b72.jpg \
  --title "BURBLES" \
  --subtitle "Textured Bedside Mat · 60 × 180 cm" \
  --chips "Faux rabbit fur,Non-slip,In stock" \
  --price "KES 2,200" \
  --out /srv/kiki2/workspaces/u_254725548525/docs/skill_smoke_poster.jpg

# library index tip
IDX=/srv/kiki2/workspaces/u_254725548525/library/INDEX.md
if [ -f "$IDX" ] && ! grep -q phyll-poster "$IDX"; then
  printf '\n- skills/phyll-poster/SKILL.md — IG product posters (mandatory layout)\n' >> "$IDX"
  chown kiki2:kiki2 "$IDX"
fi

# Update shop skill pointer
SHOP=/srv/kiki2/workspaces/u_254725548525/skills/phyll-shop/SKILL.md
if [ -f "$SHOP" ] && ! grep -q phyll-poster "$SHOP"; then
  printf '\n7. Posters / IG graphics: ALWAYS use /workspace/skills/phyll-poster/ (see that SKILL.md). Never freestyle layout.\n' >> "$SHOP"
fi

chown -R kiki2:kiki2 "$DEST"
ls -laR "$DEST" | head -40
echo OK
