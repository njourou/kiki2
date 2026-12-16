#!/bin/bash
set -euo pipefail

DEST=/srv/kiki2/workspaces/u_254725548525/skills/phyll-poster
mkdir -p "$DEST/scripts" "$DEST/assets/fonts"

install -m 0640 -o kiki2 -g kiki2 /tmp/SKILL.md "$DEST/SKILL.md"
install -m 0755 -o kiki2 -g kiki2 /tmp/make_poster.py "$DEST/scripts/make_poster.py"

LOGO_SRC=/tmp/tmp-phyll-logo.jpg
[ -f "$LOGO_SRC" ] || LOGO_SRC=/tmp/phyll-logo.jpg
install -m 0640 -o kiki2 -g kiki2 "$LOGO_SRC" "$DEST/assets/phyll-logo.jpg"
install -m 0640 -o kiki2 -g kiki2 /tmp/Montserrat-Regular.ttf "$DEST/assets/fonts/Montserrat-Regular.ttf"
install -m 0640 -o kiki2 -g kiki2 /tmp/Montserrat-Bold.ttf "$DEST/assets/fonts/Montserrat-Bold.ttf"
install -m 0640 -o kiki2 -g kiki2 /tmp/Montserrat-SemiBold.ttf "$DEST/assets/fonts/Montserrat-SemiBold.ttf"

# Prefer existing Hermes/kiki2 python with Pillow; else apt; else break-system-packages
PY=python3
if [ -x /srv/kiki2/.local/bin/python3 ]; then
  PY=/srv/kiki2/.local/bin/python3
fi
if ! "$PY" -c "from PIL import Image" 2>/dev/null; then
  if command -v apt-get >/dev/null; then
    apt-get install -y -qq python3-pil >/dev/null || true
  fi
fi
if ! python3 -c "from PIL import Image" 2>/dev/null; then
  pip3 install --break-system-packages --quiet Pillow
fi
python3 -c "from PIL import Image; print('PIL_OK', Image.__version__)"

IMG=$(ls -t /srv/kiki2/workspaces/u_254725548525/inbox/*.{jpg,jpeg,png,webp} 2>/dev/null | head -1 || true)
if [ -z "${IMG:-}" ]; then
  echo "NO_INBOX_IMAGE" >&2
  exit 1
fi
echo "SMOKE_IMG=$IMG"
python3 "$DEST/scripts/make_poster.py" \
  --image "$IMG" \
  --title "BURBLES" \
  --subtitle "Textured Bedside Mat · 60 × 180 cm" \
  --chips "Faux rabbit fur,Non-slip,In stock" \
  --price "KES 2,200" \
  --out /srv/kiki2/workspaces/u_254725548525/docs/skill_smoke_poster.jpg

ls -la "$DEST/SKILL.md" "$DEST/scripts/make_poster.py" "$DEST/assets/phyll-logo.jpg" \
  "$DEST/assets/fonts/Montserrat-Regular.ttf" \
  /srv/kiki2/workspaces/u_254725548525/docs/skill_smoke_poster.jpg

IDX=/srv/kiki2/workspaces/u_254725548525/library/INDEX.md
if [ -f "$IDX" ] && ! grep -q phyll-poster "$IDX"; then
  printf '\n- skills/phyll-poster/SKILL.md — IG product posters (mandatory layout)\n' >> "$IDX"
  chown kiki2:kiki2 "$IDX"
fi

SHOP=/srv/kiki2/workspaces/u_254725548525/skills/phyll-shop/SKILL.md
if [ -f "$SHOP" ] && ! grep -q phyll-poster "$SHOP"; then
  printf '\n7. Posters / IG graphics: ALWAYS use /workspace/skills/phyll-poster/ (see that SKILL.md). Never freestyle layout.\n' >> "$SHOP"
fi

chown -R kiki2:kiki2 "$DEST"
test -s "$DEST/SKILL.md"
systemctl is-active kiki2-worker
# confirm binary embeds mandatory prompt
if strings /srv/kiki2/bin/kiki2-worker | grep -q "Phyll poster skill (mandatory)"; then
  echo BINARY_HAS_POSTER_PROMPT=yes
else
  echo BINARY_HAS_POSTER_PROMPT=no
fi
echo OK
