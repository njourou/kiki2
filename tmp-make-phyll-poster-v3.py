#!/usr/bin/env python3
"""Full-bleed Phyll poster: logo top-left, Montserrat, detail tile bottom-right."""
from pathlib import Path
from PIL import Image, ImageDraw, ImageFont, ImageFilter, ImageEnhance

ROOT = Path(__file__).resolve().parent
SRC = ROOT / "tmp-phyll-src2.jpg"
LOGO = ROOT / "tmp-phyll-logo.jpg"
OUT = ROOT / "tmp-phyll-burbles-poster.jpg"
FONT_DIR = ROOT / "tmp-fonts"
W, H = 1080, 1350

CREAM = (246, 241, 233)
INK = (28, 24, 22)
MOCHA = (96, 74, 58)
GOLD = (196, 154, 74)
MUTED = (90, 78, 68)
SAND = (214, 198, 176)


def font(size, weight="regular"):
    names = {
        "regular": "Montserrat-Regular.ttf",
        "semibold": "Montserrat-SemiBold.ttf",
        "bold": "Montserrat-Bold.ttf",
    }
    path = FONT_DIR / names.get(weight, names["regular"])
    return ImageFont.truetype(str(path), size)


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

    # Soft vignettes: top-left for logo, bottom-right for tile
    fade = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    fd = ImageDraw.Draw(fade)
    for y in range(260):
        a = int(120 * (1 - y / 259) ** 1.4)
        fd.line([(0, y), (W, y)], fill=(16, 12, 10, a))
    for x in range(420):
        a = int(70 * (1 - x / 419))
        fd.line([(x, 0), (x, 280)], fill=(16, 12, 10, a))
    canvas = Image.alpha_composite(canvas, fade)

    corner = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    blob = Image.new("RGBA", (760, 560), (0, 0, 0, 0))
    bd = ImageDraw.Draw(blob)
    for y in range(560):
        for x in range(0, 760, 4):
            dx = 1 - (x / 759)
            dy = y / 559
            a = int(100 * dx * (dy ** 0.65))
            if a > 0:
                bd.line([(x, y), (min(759, x + 3), y)], fill=(18, 14, 12, a))
    # mirror blob to right side
    blob = blob.transpose(Image.Transpose.FLIP_LEFT_RIGHT)
    corner.paste(blob, (W - 760, H - 560), blob)
    canvas = Image.alpha_composite(canvas, corner)

    # --- Logo top-left ---
    logo = Image.open(LOGO).convert("RGBA")
    logo_w = 168
    lw, lh = logo.size
    logo = logo.resize((logo_w, max(1, int(lh * logo_w / lw))), Image.Resampling.LANCZOS)
    plate_r = 96
    plate = Image.new("RGBA", (plate_r * 2, plate_r * 2), (0, 0, 0, 0))
    pd = ImageDraw.Draw(plate)
    pd.ellipse([0, 0, plate_r * 2 - 1, plate_r * 2 - 1], fill=(12, 10, 9, 220))
    pd.ellipse([3, 3, plate_r * 2 - 4, plate_r * 2 - 4], outline=(*GOLD, 230), width=3)
    px, py = 36, 36
    canvas.paste(plate, (px, py), plate)
    lx = px + (plate_r * 2 - logo.size[0]) // 2
    ly = py + (plate_r * 2 - logo.size[1]) // 2
    canvas.paste(logo, (lx, ly), logo)

    # --- Bottom-right details tile ---
    tile_w, tile_h = 620, 430
    margin = 40
    tx0 = W - tile_w - margin
    ty0 = H - tile_h - margin
    tx1, ty1 = tx0 + tile_w, ty0 + tile_h
    canvas = drop_shadow(canvas, (tx0, ty0, tx1, ty1), radius=28, blur=22, opacity=120)

    tile = Image.new("RGBA", (tile_w, tile_h), (0, 0, 0, 0))
    td = ImageDraw.Draw(tile)
    td.rounded_rectangle([0, 0, tile_w - 1, tile_h - 1], radius=28, fill=(*CREAM, 238))
    # right-side gold accent (tile is on the right)
    td.rounded_rectangle([tile_w - 10, 28, tile_w - 2, tile_h - 28], radius=4, fill=(*GOLD, 255))

    f_title = font(42, "bold")
    f_sub = font(20, "regular")
    f_body = font(19, "regular")
    f_price = font(32, "bold")
    f_cta = font(20, "semibold")
    f_small = font(17, "regular")

    x, y = 28, 26
    td.text((x, y), "BURBLES", font=f_title, fill=INK)
    y += 50
    td.text((x, y), "Textured Bedside Mat  ·  60 × 180 cm", font=f_sub, fill=MOCHA)
    y += 38

    chips = ["Faux rabbit fur", "Non-slip", "In stock"]
    cx = x
    for chip in chips:
        tw = td.textlength(chip, font=f_small)
        box = [cx, y, cx + tw + 22, y + 28]
        td.rounded_rectangle(box, radius=14, fill=(*SAND, 255))
        td.text((cx + 11, y + 4), chip, font=f_small, fill=INK)
        cx = box[2] + 8

    y += 46
    td.text((x, y), "KES 2,200", font=f_price, fill=MOCHA)
    y += 46
    td.line([(x, y), (tile_w - 28, y)], fill=(*SAND, 255), width=2)
    y += 18

    td.text((x, y), "Call or WhatsApp 0725 548 525", font=f_cta, fill=INK)
    y += 32
    td.multiline_text(
        (x, y),
        "Nairobi CBD, Tsavo Road,\nMaximum Business Centre, 2nd floor M38G",
        font=f_body,
        fill=MUTED,
        spacing=5,
    )
    y += 56
    td.text((x, y), "phyllcollections.co.ke", font=f_small, fill=GOLD)

    mask = round_mask((tile_w, tile_h), 28)
    canvas.paste(tile, (tx0, ty0), mask)

    out = ImageEnhance.Sharpness(canvas.convert("RGB")).enhance(1.06)
    out.save(OUT, "JPEG", quality=93, optimize=True)
    print("saved", OUT, out.size)


if __name__ == "__main__":
    main()
