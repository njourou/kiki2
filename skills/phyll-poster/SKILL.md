---
name: phyll-poster
description: >-
  Three Phyll Collections designs: single-image poster, colour collage, reel.
---

# Phyll — 3 designs only

**Always use this skill** for Phyll (+254725548525). Do not freestyle. Do not mix layouts.

| # | Design | When | Script |
|---|---|---|---|
| **1** | **Single image** — full-bleed hero, logo top-left, cream tile bottom-right, optional AVAILABLE IN strip | One hero photo (or one hero + small colour thumbs) | `make_poster.py` |
| **2** | **Collage** — cream page, equal colour grid with names | Several similar / colour-variant photos as one still | `make_collage.py` |
| **3** | **Video** — opens on Design 2 collage, then cream-card slides, then end card | She asks for video / reel | `make_reel.py` |

Fixed contact on every output: `Call or WhatsApp 0725 548 525` · Nairobi CBD, Tsavo Road, Maximum Business Centre, 2nd floor M38G.

## Design 1 — single image (`make_poster.py`)

Use **only** for one main product photo. Never use this layout for a multi-colour collage.

```bash
python3 /workspace/skills/phyll-poster/scripts/make_poster.py \
  --image /workspace/inbox/<hero>.jpg \
  --title "FLUFFY FAUX BEDSIDE MAT" \
  --subtitle "Generic soft · wavy shape · non-slip" \
  --chips "Generic soft,Wavy shape,Non-slip backing,In stock" \
  --price "KES 2,200" \
  --strip /workspace/inbox/c1.jpg,/workspace/inbox/c2.jpg \
  --out /workspace/docs/<slug>_poster_IG.jpg
```

`--strip` is optional colour thumbs on a dark AVAILABLE IN bar — still Design 1 (one hero).

## Design 2 — collage (`make_collage.py`)

Approved cream throw-collage: `PHYLL COLLECTIONS` + gold tick, title, details, equal framed colour tiles with names, footer contact. Dynamic colour names. Not Design 1.

```bash
python3 /workspace/skills/phyll-poster/scripts/make_collage.py \
  --images /workspace/inbox/a.jpg,/workspace/inbox/b.jpg,/workspace/inbox/c.jpg \
  --colors "Blue,Grey,White" \
  --title "Cable knit throw" --details "Sherpa lined. 3 colours" \
  --price "KSh 2,500" --out /workspace/docs/<slug>_collage_IG.jpg
```

## Design 3 — video (`make_reel.py`)

Order is fixed: **1) Design-2 collage** (AVAILABLE IN N SHADES + colour names under tiles) → **2) one slide per colour** (colour named on-screen) → **3) end card** (lists all colours). Always pass `--colors`.

```bash
python3 /workspace/skills/phyll-poster/scripts/make_reel.py \
  --images /workspace/inbox/a.jpg,/workspace/inbox/b.jpg,/workspace/inbox/c.jpg \
  --colors "White,Pink,Beige" --title "Fluffy faux bedside mat" \
  --subtitle "60 x 180 cm" --price "KES 2,200" \
  --tagline "Cosy bedding, sorted." --out /workspace/docs/<slug>_reel.mp4
```

## Rules
- Newest inbox photos. Unknown price → `Order on WhatsApp`.
- Preview first; IG/FB only after confirm (`phyll_run_action`).
