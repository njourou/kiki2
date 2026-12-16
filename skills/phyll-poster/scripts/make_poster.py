#!/usr/bin/env python3
"""Phyll Collections — Design 1: single-image lifestyle poster (approved hero layout)."""
from __future__ import annotations

import argparse
from pathlib import Path

from PIL import Image, ImageDraw, ImageEnhance, ImageFilter, ImageFont, ImageOps

W, H = 1080, 1350
CREAM = (246, 241, 233)
INK = (28, 24, 22)
MOCHA = (96, 74, 58)
GOLD = (196, 154, 74)
MUTED = (90, 78, 68)
SAND = (214, 198, 176)
FOOTER = (48, 48, 50)

CONTACT_LINE = "Call or WhatsApp 0725 548 525"
ADDRESS = "Nairobi CBD, Tsavo Road,\nMaximum Business Centre, 2nd floor M38G"
SITE = "phyllcollections.co.ke"

ROOT = Path(__file__).resolve().parents[1]
ASSETS = ROOT / "assets"
FONTS = ASSETS / "fonts"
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


def cover(im: Image.Image, tw: int, th: int) -> Image.Image:
    im = im.convert("RGB")
    sw, sh = im.size
    scale = max(tw / sw, th / sh)
    nw, nh = int(sw * scale + 0.5), int(sh * scale + 0.5)
    im = im.resize((nw, nh), Image.Resampling.LANCZOS)
    left = (nw - tw) // 2
    top = (nh - th) // 2
    return im.crop((left, top, left + tw, top + th))


def contain(im: Image.Image, tw: int, th: int) -> Image.Image:
    im = im.convert("RGB")
    sw, sh = im.size
    scale = min(tw / sw, th / sh)
    nw, nh = max(1, int(sw * scale + 0.5)), max(1, int(sh * scale + 0.5))
    im = im.resize((nw, nh), Image.Resampling.LANCZOS)
    canvas = Image.new("RGB", (tw, th), (20, 18, 16))
    canvas.paste(im, ((tw - nw) // 2, (th - nh) // 2))
    return canvas


def round_mask(size: tuple[int, int], radius: int) -> Image.Image:
    m = Image.new("L", size, 0)
    ImageDraw.Draw(m).rounded_rectangle([0, 0, size[0] - 1, size[1] - 1], radius=radius, fill=255)
    return m


def drop_shadow(base: Image.Image, box: tuple[int, int, int, int], radius: int = 28, blur: int = 18, opacity: int = 110) -> Image.Image:
    x0, y0, x1, y1 = box
    pad = blur * 2
    layer = Image.new("RGBA", base.size, (0, 0, 0, 0))
    sh = Image.new("RGBA", (x1 - x0 + pad * 2, y1 - y0 + pad * 2), (0, 0, 0, 0))
    ImageDraw.Draw(sh).rounded_rectangle(
        [pad, pad, pad + (x1 - x0) - 1, pad + (y1 - y0) - 1],
        radius=radius,
        fill=(0, 0, 0, opacity),
    )
    sh = sh.filter(ImageFilter.GaussianBlur(blur))
    layer.paste(sh, (x0 - pad + 4, y0 - pad + 8), sh)
    return Image.alpha_composite(base, layer)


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


def build(
    image: Path,
    title: str,
    subtitle: str,
    chips: list[str],
    price: str,
    out: Path,
    strip: list[str] | None = None,
) -> Path:
    """Design 1 — one hero photo only (not a colour collage)."""
    photo = ImageEnhance.Color(Image.open(image)).enhance(1.04)
    photo = ImageEnhance.Contrast(photo).enhance(1.03)

    footer_h = 150 if strip else 0
    hero_h = H - footer_h

    # Blurred full-bleed backdrop; hero contain so the whole product stays visible
    backdrop = cover(photo, W, hero_h).filter(ImageFilter.GaussianBlur(28))
    backdrop = ImageEnhance.Brightness(backdrop).enhance(0.78)
    canvas = Image.new("RGBA", (W, H), (20, 18, 16, 255))
    canvas.paste(backdrop.convert("RGBA"), (0, 0))

    pad = 28
    frame = 6
    inner_w, inner_h = W - pad * 2, hero_h - pad * 2 - 20
    hero = contain(photo, inner_w - frame * 2, inner_h - frame * 2)
    # thin white border around hero
    framed = Image.new("RGBA", (inner_w, inner_h), (255, 255, 255, 255))
    framed.paste(hero.convert("RGBA"), (frame, frame))
    hx = pad
    hy = pad + 10
    canvas.paste(framed, (hx, hy), framed)

    # top fade for logo readability
    fade = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    fd = ImageDraw.Draw(fade)
    for y in range(220):
        a = int(110 * (1 - y / 219) ** 1.3)
        fd.line([(0, y), (W, y)], fill=(12, 10, 9, a))
    canvas = Image.alpha_composite(canvas, fade)

    # Logo — square black plate (matches approved single-image design)
    logo_path = ASSETS / "phyll-logo.jpg"
    if logo_path.exists():
        logo = Image.open(logo_path).convert("RGB")
        logo = ImageOps.autocontrast(logo, cutoff=1)
        side = 168
        logo = logo.resize((side, side), Image.Resampling.LANCZOS)
        plate = Image.new("RGBA", (side + 16, side + 16), (0, 0, 0, 0))
        pd = ImageDraw.Draw(plate)
        pd.rounded_rectangle([0, 0, side + 15, side + 15], radius=10, fill=(8, 8, 8, 240))
        pd.rounded_rectangle([2, 2, side + 13, side + 13], radius=8, outline=(*GOLD, 200), width=2)
        plate.paste(logo.convert("RGBA"), (8, 8))
        canvas.paste(plate, (36, 36), plate)

    # Cream detail tile — bottom-right over hero
    tile_w, tile_h = 560, 342
    margin = 40
    tx0 = W - tile_w - margin
    ty0 = hero_h - tile_h - margin
    canvas = drop_shadow(canvas, (tx0, ty0, tx0 + tile_w, ty0 + tile_h), radius=28, blur=22, opacity=120)

    tile = Image.new("RGBA", (tile_w, tile_h), (0, 0, 0, 0))
    td = ImageDraw.Draw(tile)
    td.rounded_rectangle([0, 0, tile_w - 1, tile_h - 1], radius=28, fill=(*CREAM, 238))
    td.rounded_rectangle([tile_w - 10, 28, tile_w - 2, tile_h - 28], radius=4, fill=(*GOLD, 255))

    f_title = font(30 if len(title) > 16 else 36, "bold")
    f_sub = font(16, "regular")
    f_body = font(16, "regular")
    f_price = font(26, "bold")
    f_cta = font(17, "semibold")
    f_small = font(14, "regular")

    x, y = 24, 20
    td.text((x, y), title.upper()[:40], font=f_title, fill=INK)
    y += 40
    if subtitle:
        td.text((x, y), subtitle[:60], font=f_sub, fill=MOCHA)
        y += 30

    cx = x
    for chip in chips[:4]:
        chip = chip.strip()
        if not chip:
            continue
        tw = td.textlength(chip, font=f_small)
        box = [cx, y, cx + tw + 18, y + 24]
        if box[2] > tile_w - 22:
            break
        td.rounded_rectangle(box, radius=12, fill=(*SAND, 255))
        td.text((cx + 9, y + 3), chip, font=f_small, fill=INK)
        cx = box[2] + 7

    y += 40
    td.text((x, y), (price or "Order on WhatsApp")[:40], font=f_price, fill=MOCHA)
    y += 38
    td.line([(x, y), (tile_w - 24, y)], fill=(*SAND, 255), width=2)
    y += 16
    td.text((x, y), CONTACT_LINE, font=f_cta, fill=INK)
    y += 28
    td.multiline_text((x, y), ADDRESS, font=f_body, fill=MUTED, spacing=4)
    y += 48
    td.text((x, y), SITE, font=f_small, fill=GOLD)

    canvas.paste(tile, (tx0, ty0), round_mask((tile_w, tile_h), 28))

    # Optional colour strip — still Design 1 (one hero). Not a collage.
    if strip:
        paths = [resolve_workspace_path(p) if not Path(p).exists() else Path(p) for p in strip[:6]]
        bar = Image.new("RGBA", (W, footer_h), (*FOOTER, 255))
        bd = ImageDraw.Draw(bar)
        bd.text((36, 18), "AVAILABLE IN", font=font(18, "semibold"), fill=(255, 255, 255, 255))
        tw_, gap = 88, 12
        sx, sy = 36, 48
        for i, sp in enumerate(paths):
            try:
                th = Image.open(sp).convert("RGB")
            except Exception:
                continue
            w, h = th.size
            sc = max(tw_ / w, tw_ / h)
            th = th.resize((int(w * sc + 0.5), int(h * sc + 0.5)), Image.Resampling.LANCZOS)
            left = (th.size[0] - tw_) // 2
            top = (th.size[1] - tw_) // 2
            th = th.crop((left, top, left + tw_, top + tw_))
            # white frame
            cell = Image.new("RGBA", (tw_ + 4, tw_ + 4), (255, 255, 255, 255))
            cell.paste(th.convert("RGBA"), (2, 2))
            bar.paste(cell, (sx + i * (tw_ + gap), sy))
        canvas.paste(bar, (0, hero_h), bar)

    out_img = ImageEnhance.Sharpness(canvas.convert("RGB")).enhance(1.06)
    out.parent.mkdir(parents=True, exist_ok=True)
    out_img.save(out, "JPEG", quality=93, optimize=True)
    return out


def main() -> None:
    ap = argparse.ArgumentParser(description="Phyll Design 1 — single-image poster")
    ap.add_argument("--image", required=True, help="One hero product photo")
    ap.add_argument("--title", required=True)
    ap.add_argument("--subtitle", default="")
    ap.add_argument("--chips", default="In stock", help="Comma-separated feature chips")
    ap.add_argument("--price", default="Order on WhatsApp")
    ap.add_argument("--out", required=True, help="Output JPEG path")
    ap.add_argument(
        "--strip",
        default="",
        help="Optional colour thumbs for AVAILABLE IN bar (still Design 1 — one hero)",
    )
    args = ap.parse_args()

    image = resolve_workspace_path(args.image)
    out = Path(args.out)
    if str(out).startswith("/workspace/") and HOST_ROOT.parent.exists():
        out = HOST_ROOT / str(out)[len("/workspace/") :]
    chips = [c.strip() for c in args.chips.split(",") if c.strip()]
    strip = [x.strip() for x in args.strip.split(",") if x.strip()]
    path = build(image, args.title, args.subtitle, chips, args.price, out, strip or None)
    rel = path
    try:
        rel = Path("/workspace") / path.relative_to(HOST_ROOT)
    except Exception:
        pass
    print(f"OK MEDIA:{rel}")


if __name__ == "__main__":
    main()
