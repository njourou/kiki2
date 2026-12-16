#!/usr/bin/env python3
"""Phyll Collections IG poster from a real product photo."""
from pathlib import Path
from PIL import Image, ImageDraw, ImageFont, ImageFilter, ImageEnhance

ROOT = Path(__file__).resolve().parent
SRC = ROOT / "tmp-phyll-src2.jpg"  # warm beige BURBLES lifestyle
OUT = ROOT / "tmp-phyll-burbles-poster.jpg"
W, H = 1080, 1350

# Brand from Phyll site / recent colour work: cream · sand · taupe · mocha · charcoal
CREAM = (246, 241, 233)
SAND = (214, 198, 176)
TAUPE = (168, 148, 128)
MOCHA = (110, 88, 70)
CHARCOAL = (42, 36, 32)
WHITE = (255, 255, 255)


def font(size, bold=False):
    candidates = [
        r"C:\Windows\Fonts\segoeuib.ttf" if bold else r"C:\Windows\Fonts\segoeui.ttf",
        r"C:\Windows\Fonts\arialbd.ttf" if bold else r"C:\Windows\Fonts\arial.ttf",
        r"C:\Windows\Fonts\calibrib.ttf" if bold else r"C:\Windows\Fonts\calibri.ttf",
    ]
    for p in candidates:
        if Path(p).exists():
            return ImageFont.truetype(p, size)
    return ImageFont.load_default()


def cover_crop(im, tw, th):
    im = im.convert("RGB")
    sw, sh = im.size
    scale = max(tw / sw, th / sh)
    nw, nh = int(sw * scale), int(sh * scale)
    im = im.resize((nw, nh), Image.Resampling.LANCZOS)
    left = (nw - tw) // 2
    top = max(0, (nh - th) // 2 - nh // 20)  # slight bias up to keep mat in frame
    return im.crop((left, top, left + tw, top + th))


def rounded_rect(draw, box, radius, fill):
    draw.rounded_rectangle(box, radius=radius, fill=fill)


def main():
    photo = Image.open(SRC)
    # Soften contrast a touch for print-like feel
    photo = ImageEnhance.Color(photo).enhance(1.05)
    photo = ImageEnhance.Contrast(photo).enhance(1.04)

    canvas = Image.new("RGB", (W, H), CREAM)
    hero_h = 820
    hero = cover_crop(photo, W, hero_h)

    # Gentle vignette at bottom of hero so text panel blends
    hero_rgba = hero.convert("RGBA")
    fade = Image.new("RGBA", (W, hero_h), (0, 0, 0, 0))
    fd = ImageDraw.Draw(fade)
    for y in range(140):
        a = int(180 * (y / 139) ** 1.4)
        fd.line([(0, hero_h - 1 - y), (W, hero_h - 1 - y)], fill=(42, 36, 32, a))
    hero = Image.alpha_composite(hero_rgba, fade).convert("RGB")
    canvas.paste(hero, (0, 0))

    draw = ImageDraw.Draw(canvas)

    # Top brand bar
    draw.rectangle([0, 0, W, 72], fill=(255, 255, 255, ))
    # recreate with cream translucent strip via overlay
    top = Image.new("RGBA", (W, 88), (*CREAM, 210))
    canvas_rgba = canvas.convert("RGBA")
    canvas_rgba.paste(top, (0, 0), top)
    canvas = canvas_rgba.convert("RGB")
    draw = ImageDraw.Draw(canvas)

    brand = font(28, bold=True)
    rule_y = 54
    tw = draw.textlength("PHYLL COLLECTION", font=brand)
    bx = (W - tw) / 2
    draw.text((bx, 18), "PHYLL COLLECTION", font=brand, fill=CHARCOAL)
    # sand rule under wordmark
    draw.rectangle([bx, rule_y, bx + tw, rule_y + 3], fill=SAND)

    # Bottom panel
    panel_top = 780
    draw.rectangle([0, panel_top, W, H], fill=CREAM)
    # soft shadow line
    for i, a in enumerate(range(40, 0, -4)):
        overlay = Image.new("RGBA", (W, 1), (42, 36, 32, a))
        c2 = canvas.convert("RGBA")
        c2.paste(overlay, (0, panel_top - 10 + i), overlay)
        canvas = c2.convert("RGB")
    draw = ImageDraw.Draw(canvas)

    title = font(52, bold=True)
    sub = font(26, bold=False)
    body = font(24, bold=False)
    price_f = font(40, bold=True)
    cta_f = font(26, bold=True)
    url_f = font(22, bold=False)

    y = panel_top + 36
    draw.text((64, y), "BURBLES", font=title, fill=CHARCOAL)
    y += 62
    draw.text((64, y), "Textured Bedside Mat", font=sub, fill=MOCHA)
    y += 48

    # Feature chips
    chips = ["Soft faux rabbit fur", "Non-slip grip", "60 × 180 cm", "In stock"]
    x = 64
    chip_font = font(20, bold=False)
    for chip in chips:
        pad_x, pad_y = 18, 10
        tw = draw.textlength(chip, font=chip_font)
        box = [x, y, x + tw + pad_x * 2, y + 36]
        rounded_rect(draw, box, 18, SAND)
        draw.text((x + pad_x, y + pad_y - 1), chip, font=chip_font, fill=CHARCOAL)
        x = box[2] + 12
        if x > W - 200:
            break

    y += 64
    draw.text((64, y), "KES 2,200", font=price_f, fill=MOCHA)
    y += 56

    # CTA pill
    cta = "Order on WhatsApp"
    ctw = draw.textlength(cta, font=cta_f)
    cta_box = [64, y, 64 + ctw + 56, y + 56]
    rounded_rect(draw, cta_box, 28, CHARCOAL)
    draw.text((64 + 28, y + 14), cta, font=cta_f, fill=CREAM)

    y = H - 78
    draw.rectangle([64, y - 18, W - 64, y - 16], fill=SAND)
    draw.text((64, y), "phyllcollections.co.ke", font=url_f, fill=TAUPE)
    wa = "wa.me/254725548525"
    ww = draw.textlength(wa, font=url_f)
    draw.text((W - 64 - ww, y), wa, font=url_f, fill=TAUPE)

    # subtle side margin accent
    draw.rectangle([0, panel_top, 8, H], fill=SAND)

    canvas = ImageEnhance.Sharpness(canvas).enhance(1.08)
    canvas.save(OUT, "JPEG", quality=92, optimize=True)
    print("saved", OUT, canvas.size)


if __name__ == "__main__":
    main()
