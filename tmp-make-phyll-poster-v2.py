#!/usr/bin/env python3
"""Full-bleed Phyll poster: logo top, detail tile bottom-left."""
from pathlib import Path
from PIL import Image, ImageDraw, ImageFont, ImageFilter, ImageEnhance

ROOT = Path(__file__).resolve().parent
SRC = ROOT / "tmp-phyll-src2.jpg"
LOGO = ROOT / "tmp-phyll-logo.jpg"
OUT = ROOT / "tmp-phyll-burbles-poster.jpg"
W, H = 1080, 1350

CREAM = (246, 241, 233)
INK = (28, 24, 22)
MOCHA = (96, 74, 58)
GOLD = (196, 154, 74)
MUTED = (90, 78, 68)


def font(size, bold=False):
    paths = [
        r"C:\Windows\Fonts\segoeuib.ttf" if bold else r"C:\Windows\Fonts\segoeui.ttf",
        r"C:\Windows\Fonts\arialbd.ttf" if bold else r"C:\Windows\Fonts\arial.ttf",
    ]
    for p in paths:
        if Path(p).exists():
            return ImageFont.truetype(p, size)
    return ImageFont.load_default()


def cover(im, tw, th):
    im = im.convert("RGB")
    sw, sh = im.size
    scale = max(tw / sw, th / sh)
    nw, nh = int(sw * scale + 0.5), int(sh * scale + 0.5)
    im = im.resize((nw, nh), Image.Resampling.LANCZOS)
    left = (nw - tw) // 2
    top = max(0, (nh - th) // 2 - nh // 30)
    return im.crop((left, top, left + tw, top + th))


def round_mask(size, radius):
    m = Image.new("L", size, 0)
    d = ImageDraw.Draw(m)
    d.rounded_rectangle([0, 0, size[0] - 1, size[1] - 1], radius=radius, fill=255)
    return m


def drop_shadow(base, box, radius=28, blur=18, opacity=110):
    """Paint a soft shadow under a rounded rect box on RGBA base."""
    x0, y0, x1, y1 = box
    pad = blur * 2
    layer = Image.new("RGBA", base.size, (0, 0, 0, 0))
    sh = Image.new("RGBA", (x1 - x0 + pad * 2, y1 - y0 + pad * 2), (0, 0, 0, 0))
    sd = ImageDraw.Draw(sh)
    sd.rounded_rectangle(
        [pad, pad, pad + (x1 - x0) - 1, pad + (y1 - y0) - 1],
        radius=radius,
        fill=(0, 0, 0, opacity),
    )
    sh = sh.filter(ImageFilter.GaussianBlur(blur))
    layer.paste(sh, (x0 - pad + 4, y0 - pad + 8), sh)
    return Image.alpha_composite(base, layer)


def main():
    photo = ImageEnhance.Color(Image.open(SRC)).enhance(1.06)
    photo = ImageEnhance.Contrast(photo).enhance(1.05)
    canvas = cover(photo, W, H).convert("RGBA")

    # Soft top vignette so logo reads cleanly
    top_fade = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    td = ImageDraw.Draw(top_fade)
    for y in range(210):
        a = int(130 * (1 - y / 209) ** 1.35)
        td.line([(0, y), (W, y)], fill=(20, 16, 14, a))
    canvas = Image.alpha_composite(canvas, top_fade)

    # Soft bottom-left darkening behind tile
    corner = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    cd = ImageDraw.Draw(corner)
    for i in range(520):
        a = int(70 * (1 - i / 519) ** 1.2)
        cd.ellipse([-120 + i // 8, H - 560 + i // 6, 720 - i // 3, H + 80 - i // 8], outline=(0, 0, 0, a))
    # simpler gradient blob
    blob = Image.new("RGBA", (720, 560), (0, 0, 0, 0))
    bd = ImageDraw.Draw(blob)
    for y in range(560):
        for x in range(0, 720, 4):
            dx, dy = x / 720, y / 560
            a = int(95 * (1 - dx) * (dy ** 0.7))
            if a > 0:
                bd.line([(x, y), (min(719, x + 3), y)], fill=(18, 14, 12, a))
    corner.paste(blob, (0, H - 560), blob)
    canvas = Image.alpha_composite(canvas, corner)

    # --- Logo (top center) ---
    logo = Image.open(LOGO).convert("RGBA")
    # trim near-black letterbox if any
    logo_w = 210
    lw, lh = logo.size
    scale = logo_w / lw
    logo = logo.resize((logo_w, max(1, int(lh * scale))), Image.Resampling.LANCZOS)
    # circular cream/black plate behind logo
    plate_r = 118
    plate = Image.new("RGBA", (plate_r * 2, plate_r * 2), (0, 0, 0, 0))
    pd = ImageDraw.Draw(plate)
    pd.ellipse([0, 0, plate_r * 2 - 1, plate_r * 2 - 1], fill=(12, 10, 9, 210))
    # thin gold ring
    pd.ellipse([4, 4, plate_r * 2 - 5, plate_r * 2 - 5], outline=(*GOLD, 220), width=3)
    px = (W - plate_r * 2) // 2
    py = 36
    canvas.paste(plate, (px, py), plate)
    lx = px + (plate_r * 2 - logo.size[0]) // 2
    ly = py + (plate_r * 2 - logo.size[1]) // 2
    canvas.paste(logo, (lx, ly), logo)

    # --- Bottom-left details tile ---
    tile_w, tile_h = 620, 430
    margin = 40
    tx0, ty0 = margin, H - tile_h - margin
    tx1, ty1 = tx0 + tile_w, ty0 + tile_h
    canvas = drop_shadow(canvas, (tx0, ty0, tx1, ty1), radius=28, blur=22, opacity=120)

    tile = Image.new("RGBA", (tile_w, tile_h), (0, 0, 0, 0))
    # frosted cream panel
    td = ImageDraw.Draw(tile)
    td.rounded_rectangle([0, 0, tile_w - 1, tile_h - 1], radius=28, fill=(*CREAM, 235))
    # left gold accent bar
    td.rounded_rectangle([0, 28, 8, tile_h - 28], radius=4, fill=(*GOLD, 255))

    f_title = font(44, bold=True)
    f_sub = font(22, bold=False)
    f_body = font(21, bold=False)
    f_price = font(34, bold=True)
    f_cta = font(22, bold=True)
    f_small = font(18, bold=False)

    x, y = 28, 26
    td.text((x, y), "BURBLES", font=f_title, fill=INK)
    y += 52
    td.text((x, y), "Textured Bedside Mat  ·  60 × 180 cm", font=f_sub, fill=MOCHA)
    y += 40

    # chips row
    chips = ["Faux rabbit fur", "Non-slip", "In stock"]
    cx = x
    for chip in chips:
        tw = td.textlength(chip, font=f_small)
        box = [cx, y, cx + tw + 24, y + 30]
        td.rounded_rectangle(box, radius=15, fill=(214, 198, 176, 255))
        td.text((cx + 12, y + 5), chip, font=f_small, fill=INK)
        cx = box[2] + 8

    y += 48
    td.text((x, y), "KES 2,200", font=f_price, fill=MOCHA)
    y += 48

    # divider
    td.line([(x, y), (tile_w - 28, y)], fill=(214, 198, 176, 255), width=2)
    y += 18

    td.text((x, y), "Call or WhatsApp 0725 548 525", font=f_cta, fill=INK)
    y += 34
    addr = "Nairobi CBD, Tsavo Road,\nMaximum Business Centre, 2nd floor M38G"
    td.multiline_text((x, y), addr, font=f_body, fill=MUTED, spacing=6)
    y += 58
    td.text((x, y), "phyllcollections.co.ke", font=f_small, fill=GOLD)

    mask = round_mask((tile_w, tile_h), 28)
    canvas.paste(tile, (tx0, ty0), mask)

    out = canvas.convert("RGB")
    out = ImageEnhance.Sharpness(out).enhance(1.06)
    out.save(OUT, "JPEG", quality=93, optimize=True)
    print("saved", OUT, out.size)


if __name__ == "__main__":
    main()
