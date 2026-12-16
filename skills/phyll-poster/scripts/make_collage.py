#!/usr/bin/env python3
"""Phyll Design 2 — colour collage (approved cable-knit throw layout)."""
from __future__ import annotations

import argparse
import math
from pathlib import Path

from PIL import Image, ImageDraw, ImageEnhance, ImageFont

W, H = 1080, 1350
# Match approved collage: warm off-white / beige
CREAM = (249, 245, 240)
INK = (28, 32, 44)
MUTED = (130, 130, 136)
GOLD = (196, 170, 120)
FRAME = (236, 230, 222)

BRAND = "PHYLL COLLECTIONS"
CONTACT = "Call or WhatsApp 0725 548 525"
ADDRESS = "Nairobi CBD, Tsavo Road, Maximum Business Centre, 2nd floor M38G"

ROOT = Path(__file__).resolve().parents[1]
FONTS = ROOT / "assets" / "fonts"
HOST_ROOT = Path("/srv/kiki2/workspaces/u_254725548525")


def font(size: int, weight: str = "regular") -> ImageFont.FreeTypeFont:
    names = {
        "regular": "Montserrat-Regular.ttf",
        "semibold": "Montserrat-SemiBold.ttf",
        "bold": "Montserrat-Bold.ttf",
    }
    path = FONTS / names.get(weight, names["regular"])
    if not path.exists():
        return ImageFont.load_default()
    return ImageFont.truetype(str(path), size)


def resolve_workspace_path(p: str) -> Path:
    raw = Path(p)
    if raw.exists():
        return raw
    s = str(p)
    if s.startswith("/workspace/"):
        host = HOST_ROOT / s[len("/workspace/") :]
        if host.exists():
            return host
    raise FileNotFoundError(p)


def to_host_out(out: Path) -> Path:
    s = str(out)
    if s.startswith("/workspace/") and HOST_ROOT.parent.exists():
        return HOST_ROOT / s[len("/workspace/") :]
    return out


def media_path(path: Path) -> Path:
    try:
        return Path("/workspace") / path.relative_to(HOST_ROOT)
    except Exception:
        return path


def cover(im: Image.Image, tw: int, th: int) -> Image.Image:
    im = im.convert("RGB")
    sw, sh = im.size
    scale = max(tw / sw, th / sh)
    nw, nh = max(1, int(sw * scale + 0.5)), max(1, int(sh * scale + 0.5))
    im = im.resize((nw, nh), Image.Resampling.LANCZOS)
    left = (nw - tw) // 2
    top = (nh - th) // 2
    return im.crop((left, top, left + tw, top + th))


def grid_cols(n: int) -> int:
    if n <= 1:
        return 1
    if n == 2:
        return 2
    if n == 3:
        return 3
    if n == 4:
        return 2
    if n <= 6:
        return 3
    if n <= 8:
        return 4
    if n <= 9:
        return 3
    return 4


def text_w(draw: ImageDraw.ImageDraw, s: str, f) -> int:
    b = draw.textbbox((0, 0), s, font=f)
    return b[2] - b[0]


def text_h(draw: ImageDraw.ImageDraw, s: str, f) -> int:
    b = draw.textbbox((0, 0), s, font=f)
    return b[3] - b[1]


def center_text(draw, cx: int, y: int, s: str, f, fill) -> int:
    tw = text_w(draw, s, f)
    th = text_h(draw, s, f)
    draw.text((cx - tw // 2, y), s, font=f, fill=fill)
    return y + th


def render_collage(
    items: list[tuple[Path, str]],
    title: str,
    details: str,
    price: str,
) -> Image.Image:
    """Design 2 — cream colour grid matching her approved throw collage."""
    n = len(items)
    if n < 1:
        raise ValueError("need at least one colour image")
    if n > 12:
        items = items[:12]
        n = 12

    cols = grid_cols(n)
    rows = math.ceil(n / cols)

    canvas = Image.new("RGB", (W, H), CREAM)
    draw = ImageDraw.Draw(canvas)
    cx = W // 2
    y = 48

    # Brand — plain caps + short gold underline (reference)
    f_brand = font(22, "semibold")
    y = center_text(draw, cx, y, BRAND, f_brand, INK) + 10
    brand_tw = text_w(draw, BRAND, f_brand)
    # underline sits under "COLLECTIONS" area — short centered gold tick
    tick = max(56, brand_tw // 5)
    draw.rectangle([cx - tick // 2, y, cx + tick // 2, y + 3], fill=GOLD)
    y += 28

    # Title
    title_size = 58 if len(title) < 22 else (48 if len(title) < 32 else 40)
    f_title = font(title_size, "bold")
    y = center_text(draw, cx, y, title, f_title, INK) + 12

    # Details
    if details:
        f_det = font(24, "regular")
        y = center_text(draw, cx, y, details, f_det, MUTED) + 8

    # Optional price (not on the reference still, but keep when she gives one)
    if price:
        f_price = font(30, "bold")
        y = center_text(draw, cx, y, price, f_price, INK) + 16
    else:
        y += 18

    # Grid — thin light frames, colour labels under each
    footer_h = 130
    avail_bottom = H - footer_h
    frame = 5
    label_h = 34
    gap_x = 22
    gap_y = 28
    side = 48
    grid_w = W - side * 2
    cell_w = (grid_w - gap_x * (cols - 1)) // cols
    cell_h = cell_w
    grid_h = rows * (cell_h + label_h) + gap_y * (rows - 1)
    while y + grid_h > avail_bottom and cell_h > 110:
        cell_h -= 6
        grid_h = rows * (cell_h + label_h) + gap_y * (rows - 1)

    f_label = font(20, "bold")
    for i, (img_path, colour) in enumerate(items):
        r, c = divmod(i, cols)
        row_count = cols if r < rows - 1 else (n - r * cols)
        row_w = row_count * cell_w + gap_x * (row_count - 1)
        row_left = (W - row_w) // 2
        x0 = row_left + c * (cell_w + gap_x)
        y0 = y + r * (cell_h + label_h + gap_y)

        photo = ImageEnhance.Color(Image.open(img_path)).enhance(1.03)
        photo = ImageEnhance.Contrast(photo).enhance(1.02)
        inner_w = cell_w - frame * 2
        inner_h = cell_h - frame * 2
        tile = cover(photo, inner_w, inner_h)

        # thin light frame (approved collage look)
        draw.rectangle([x0, y0, x0 + cell_w - 1, y0 + cell_h - 1], fill=FRAME)
        canvas.paste(tile, (x0 + frame, y0 + frame))

        label = (colour or f"Colour {i + 1}").strip()
        f_lab = font(17, "bold") if text_w(draw, label, f_label) > cell_w - 4 else f_label
        lw = text_w(draw, label, f_lab)
        draw.text((x0 + (cell_w - lw) // 2, y0 + cell_h + 8), label, font=f_lab, fill=INK)

    # Footer rule + contact
    fy = H - 110
    rule_w = 520
    draw.rectangle([cx - rule_w // 2, fy, cx + rule_w // 2, fy + 3], fill=GOLD)
    fy += 20
    center_text(draw, cx, fy, CONTACT, font(26, "bold"), INK)
    fy += 34
    center_text(draw, cx, fy, ADDRESS, font(18, "regular"), MUTED)
    return canvas


def build(
    items: list[tuple[Path, str]],
    title: str,
    details: str,
    price: str,
    out: Path,
) -> Path:
    canvas = render_collage(items, title, details, price)
    out.parent.mkdir(parents=True, exist_ok=True)
    canvas.save(out, "JPEG", quality=93, optimize=True)
    return out


def parse_pairs(images: str, colors: str) -> list[tuple[Path, str]]:
    imgs = [resolve_workspace_path(x.strip()) for x in images.split(",") if x.strip()]
    cols = [c.strip() for c in colors.split(",") if c.strip()] if colors.strip() else []
    if cols and len(cols) != len(imgs):
        while len(cols) < len(imgs):
            cols.append(f"Colour {len(cols) + 1}")
        cols = cols[: len(imgs)]
    if not cols:
        cols = [f"Colour {i + 1}" for i in range(len(imgs))]
    return list(zip(imgs, cols))


def main() -> None:
    ap = argparse.ArgumentParser(description="Phyll Design 2 — colour collage")
    ap.add_argument("--images", required=True, help="Comma-separated colour photos")
    ap.add_argument("--colors", default="", help="Comma-separated colour names (same order as images)")
    ap.add_argument("--title", required=True)
    ap.add_argument("--details", default="", help="e.g. Sherpa lined. 8 colours")
    ap.add_argument("--price", default="")
    ap.add_argument("--out", required=True)
    args = ap.parse_args()

    items = parse_pairs(args.images, args.colors)
    details = args.details.strip()
    if items and "colour" not in details.lower() and "color" not in details.lower():
        n = len(items)
        word = "colour" if n == 1 else "colours"
        details = f"{details}. {n} {word}".strip(". ").replace("..", ".")
        if details.startswith(". "):
            details = details[2:]

    out = to_host_out(Path(args.out))
    path = build(items, args.title, details, args.price, out)
    print(f"OK MEDIA:{media_path(path)}")


if __name__ == "__main__":
    main()
