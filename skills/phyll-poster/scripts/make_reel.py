#!/usr/bin/env python3
"""Phyll Collections product reel — cream-card slideshow matching her approved WA video."""
from __future__ import annotations

import argparse
import importlib.util
import shutil
import subprocess
import tempfile
from pathlib import Path

from PIL import Image, ImageDraw, ImageEnhance, ImageFilter, ImageFont


def _load_collage():
    path = Path(__file__).resolve().parent / "make_collage.py"
    spec = importlib.util.spec_from_file_location("phyll_make_collage", path)
    mod = importlib.util.module_from_spec(spec)
    assert spec.loader is not None
    spec.loader.exec_module(mod)
    return mod

# 9:16 story / reel
W, H = 1080, 1920
FPS = 30

CREAM = (245, 242, 234)
BLOB = (214, 198, 176)
INK = (26, 32, 44)  # navy
MUTED = (110, 110, 118)
GOLD = (197, 157, 95)
WHITE = (255, 255, 255)

BRAND = "PHYLL COLLECTIONS"
CONTACT = "Call or WhatsApp 0725 548 525"
ADDR1 = "Nairobi CBD, Tsavo Road"
ADDR2 = "Maximum Business Centre, 2nd floor M38G"
CTA = "Message us to order"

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


def contain(im: Image.Image, tw: int, th: int, fill=CREAM) -> Image.Image:
    """Fit whole product; cream letterbox — never crop the item."""
    im = im.convert("RGB")
    sw, sh = im.size
    scale = min(tw / sw, th / sh)
    nw, nh = max(1, int(sw * scale + 0.5)), max(1, int(sh * scale + 0.5))
    im = im.resize((nw, nh), Image.Resampling.LANCZOS)
    canvas = Image.new("RGB", (tw, th), fill)
    canvas.paste(im, ((tw - nw) // 2, (th - nh) // 2))
    return canvas


def round_paste(base: Image.Image, photo: Image.Image, box: tuple[int, int, int, int], radius: int = 36) -> None:
    x0, y0, x1, y1 = box
    tw, th = x1 - x0, y1 - y0
    fitted = contain(photo, tw, th)
    # soft shadow
    sh = Image.new("RGBA", base.size, (0, 0, 0, 0))
    sd = ImageDraw.Draw(sh)
    sd.rounded_rectangle([x0 + 6, y0 + 10, x1 + 6, y1 + 10], radius=radius, fill=(0, 0, 0, 55))
    sh = sh.filter(ImageFilter.GaussianBlur(14))
    base.alpha_composite(sh)
    mask = Image.new("L", (tw, th), 0)
    ImageDraw.Draw(mask).rounded_rectangle([0, 0, tw - 1, th - 1], radius=radius, fill=255)
    base.paste(fitted.convert("RGBA"), (x0, y0), mask)


def paint_blobs(canvas: Image.Image) -> None:
    """Soft tan organic shapes like the approved reel."""
    layer = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    d = ImageDraw.Draw(layer)
    blobs = [
        (-180, -220, 520, 480),
        (W - 420, -160, W + 200, 460),
        (-200, H - 520, 480, H + 180),
        (W - 500, H - 480, W + 220, H + 160),
        (W // 2 - 280, H - 260, W // 2 + 320, H + 200),
    ]
    for b in blobs:
        d.ellipse(b, fill=(*BLOB, 70))
    canvas.alpha_composite(layer.filter(ImageFilter.GaussianBlur(2)))


def pill(draw: ImageDraw.ImageDraw, cx: int, y: int, text: str, fill, text_fill, pad_x=36, pad_y=16, f=None):
    f = f or font(28, "semibold")
    bbox = draw.textbbox((0, 0), text, font=f)
    tw, th = bbox[2] - bbox[0], bbox[3] - bbox[1]
    w, h = tw + pad_x * 2, th + pad_y * 2
    x0 = cx - w // 2
    draw.rounded_rectangle([x0, y, x0 + w, y + h], radius=h // 2, fill=fill)
    draw.text((x0 + pad_x, y + pad_y - 2), text, font=f, fill=text_fill)
    return y + h


def draw_text_block(
    draw: ImageDraw.ImageDraw,
    *,
    title: str,
    subtitle: str,
    price: str,
    y: int,
    tagline: str | None = None,
) -> None:
    cx = W // 2
    if tagline:
        f_tag = font(64, "bold")
        bbox = draw.textbbox((0, 0), tagline, font=f_tag)
        draw.text((cx - (bbox[2] - bbox[0]) // 2, y), tagline, font=f_tag, fill=INK)
        y += (bbox[3] - bbox[1]) + 36
    else:
        f_title = font(52 if len(title) > 22 else 58, "bold")
        bbox = draw.textbbox((0, 0), title, font=f_title)
        draw.text((cx - (bbox[2] - bbox[0]) // 2, y), title, font=f_title, fill=INK)
        y += (bbox[3] - bbox[1]) + 18

    if subtitle:
        f_sub = font(28, "regular")
        bbox = draw.textbbox((0, 0), subtitle, font=f_sub)
        draw.text((cx - (bbox[2] - bbox[0]) // 2, y), subtitle, font=f_sub, fill=MUTED)
        y += (bbox[3] - bbox[1]) + 28

    f_price = font(64, "bold")
    bbox = draw.textbbox((0, 0), price, font=f_price)
    draw.text((cx - (bbox[2] - bbox[0]) // 2, y), price, font=f_price, fill=INK)
    y += (bbox[3] - bbox[1]) + 22

    # gold rule
    rule_w = 120
    draw.rectangle([cx - rule_w // 2, y, cx + rule_w // 2, y + 4], fill=GOLD)
    y += 36

    f_cta = font(30, "semibold")
    bbox = draw.textbbox((0, 0), CONTACT, font=f_cta)
    draw.text((cx - (bbox[2] - bbox[0]) // 2, y), CONTACT, font=f_cta, fill=INK)
    y += (bbox[3] - bbox[1]) + 16

    f_addr = font(26, "regular")
    for line in (ADDR1, ADDR2):
        bbox = draw.textbbox((0, 0), line, font=f_addr)
        draw.text((cx - (bbox[2] - bbox[0]) // 2, y), line, font=f_addr, fill=MUTED)
        y += (bbox[3] - bbox[1]) + 8
    y += 28

    pill(draw, cx, y, CTA, GOLD, INK, pad_x=42, pad_y=20, f=font(30, "semibold"))


def colour_tag(canvas: Image.Image, x: int, y: int, colour: str) -> None:
    """White pill naming the shade — matches her approved reel slides."""
    if not colour:
        return
    draw = ImageDraw.Draw(canvas)
    f = font(28, "semibold")
    label = colour.strip()
    bbox = draw.textbbox((0, 0), label, font=f)
    tw, th = bbox[2] - bbox[0], bbox[3] - bbox[1]
    pad_x, pad_y = 22, 12
    w, h = tw + pad_x * 2, th + pad_y * 2
    draw.rounded_rectangle([x, y, x + w, y + h], radius=h // 2, fill=WHITE)
    draw.text((x + pad_x, y + pad_y - 2), label, font=f, fill=INK)


def render_product_card(
    photo: Image.Image,
    title: str,
    subtitle: str,
    price: str,
    colour: str = "",
) -> Image.Image:
    canvas = Image.new("RGBA", (W, H), (*CREAM, 255))
    paint_blobs(canvas)
    draw = ImageDraw.Draw(canvas)
    y = 56
    # Header row: brand + price badge (video reference)
    y = pill(draw, W // 2, y, BRAND, INK, WHITE, pad_x=36, pad_y=14, f=font(24, "semibold"))
    y += 20
    if price:
        pill(draw, W // 2, y, price, GOLD, WHITE, pad_x=28, pad_y=12, f=font(24, "bold"))
        y += 56
    else:
        y += 16

    # Named shade line
    if colour:
        f_col = font(36, "bold")
        line = colour.strip()
        bbox = draw.textbbox((0, 0), line, font=f_col)
        draw.text(((W - (bbox[2] - bbox[0])) // 2, y), line, font=f_col, fill=INK)
        y += (bbox[3] - bbox[1]) + 18

    margin = 64
    photo_h = 920 if colour else 980
    round_paste(canvas, photo, (margin, y, W - margin, y + photo_h), radius=36)
    if colour:
        colour_tag(canvas, margin + 28, y + 28, colour)
    y += photo_h + 36

    # Compact footer under photo
    cx = W // 2
    f_title = font(36 if len(title) > 24 else 42, "bold")
    bbox = draw.textbbox((0, 0), title, font=f_title)
    draw.text((cx - (bbox[2] - bbox[0]) // 2, y), title, font=f_title, fill=INK)
    y += (bbox[3] - bbox[1]) + 12
    if subtitle:
        f_sub = font(24, "regular")
        bbox = draw.textbbox((0, 0), subtitle, font=f_sub)
        draw.text((cx - (bbox[2] - bbox[0]) // 2, y), subtitle, font=f_sub, fill=MUTED)
        y += (bbox[3] - bbox[1]) + 14
    f_cta = font(26, "semibold")
    bbox = draw.textbbox((0, 0), CONTACT, font=f_cta)
    draw.text((cx - (bbox[2] - bbox[0]) // 2, y), CONTACT, font=f_cta, fill=INK)
    return canvas.convert("RGB")


def render_end_card(
    title: str,
    subtitle: str,
    price: str,
    tagline: str,
    colors: list[str] | None = None,
) -> Image.Image:
    canvas = Image.new("RGBA", (W, H), (*CREAM, 255))
    paint_blobs(canvas)
    draw = ImageDraw.Draw(canvas)
    y = 120
    y = pill(draw, W // 2, y, BRAND, INK, WHITE, pad_x=40, pad_y=18, f=font(26, "semibold"))
    y += 28
    draw.rectangle([W // 2 - 40, y, W // 2 + 40, y + 4], fill=GOLD)
    y += 60
    # Mention colours on the closer
    colour_line = ""
    if colors:
        named = [c.strip() for c in colors if c.strip()]
        if named:
            colour_line = "Available in " + ", ".join(named)
    sub = colour_line or subtitle
    draw_text_block(draw, title=title, subtitle=sub, price=price, y=y, tagline=tagline)
    return canvas.convert("RGB")


def ken_burns_frames(still: Image.Image, seconds: float, zoom_to: float, out_dir: Path, prefix: str) -> list[Path]:
    """Slight zoom-in over the hold — same feel as her approved reel."""
    n = max(1, int(seconds * FPS))
    paths: list[Path] = []
    # render slightly oversized once, then crop with progressive scale
    over = still.resize((int(W * zoom_to) + 2, int(H * zoom_to) + 2), Image.Resampling.LANCZOS)
    for i in range(n):
        t = i / max(1, n - 1)
        z = 1.0 + (zoom_to - 1.0) * t
        cw, ch = int(W * z), int(H * z)
        frame = over.resize((cw, ch), Image.Resampling.BILINEAR)
        left = (cw - W) // 2
        top = (ch - H) // 2
        crop = frame.crop((left, top, left + W, top + H))
        p = out_dir / f"{prefix}_{i:04d}.jpg"
        crop.save(p, "JPEG", quality=90)
        paths.append(p)
    return paths


def encode_mp4(frame_paths: list[Path], out: Path) -> None:
    if not frame_paths:
        raise RuntimeError("no frames")
    ffmpeg = shutil.which("ffmpeg")
    if not ffmpeg:
        raise RuntimeError("ffmpeg not found")
    seq_dir = frame_paths[0].parent / "seq"
    seq_dir.mkdir(exist_ok=True)
    for i, src in enumerate(frame_paths):
        shutil.copy2(src, seq_dir / f"f_{i:05d}.jpg")
    out.parent.mkdir(parents=True, exist_ok=True)
    cmd = [
        ffmpeg,
        "-y",
        "-framerate",
        str(FPS),
        "-i",
        str(seq_dir / "f_%05d.jpg"),
        "-c:v",
        "libx264",
        "-pix_fmt",
        "yuv420p",
        "-movflags",
        "+faststart",
        "-an",
        str(out),
    ]
    proc = subprocess.run(cmd, capture_output=True, text=True)
    if proc.returncode != 0:
        raise RuntimeError(f"ffmpeg failed: {proc.stderr[-2000:]}")


def collage_story_frame(
    images: list[Path],
    colors: list[str],
    title: str,
    details: str,
    price: str,
) -> Image.Image:
    """Design 2 collage first — letterboxed into 9:16, colours named on every tile."""
    collage = _load_collage()
    cols = colors[:] if colors else [f"Colour {i + 1}" for i in range(len(images))]
    while len(cols) < len(images):
        cols.append(f"Colour {len(cols) + 1}")
    cols = cols[: len(images)]
    n = len(images)
    # Force shade count into the collage details line (her approved reel opener)
    base_details = (details or "").strip()
    shade_line = f"AVAILABLE IN {n} SHADES"
    if base_details and "shade" not in base_details.lower() and "colour" not in base_details.lower():
        details_line = f"{shade_line}. {base_details}"
    else:
        details_line = base_details or shade_line
    items = list(zip(images, cols))
    still = collage.render_collage(items, title, details_line, price)  # 1080×1350
    base = Image.new("RGBA", (W, H), (*CREAM, 255))
    paint_blobs(base)
    canvas = base.convert("RGB")
    y = (H - still.size[1]) // 2
    canvas.paste(still, (0, max(0, y)))
    return canvas


def build(
    images: list[Path],
    title: str,
    subtitle: str,
    price: str,
    tagline: str,
    out: Path,
    hold: float,
    end_hold: float,
    colors: list[str] | None = None,
    collage_hold: float = 3.6,
) -> Path:
    cols = colors[:] if colors else []
    while len(cols) < len(images):
        cols.append(f"Colour {len(cols) + 1}")
    cols = cols[: len(images)]

    with tempfile.TemporaryDirectory(prefix="phyll_reel_") as tmp:
        tmp_path = Path(tmp)
        all_frames: list[Path] = []

        # 1) Collage first (always when 2+ images) — names every colour
        if len(images) >= 2:
            opener = collage_story_frame(images, cols, title, subtitle, price)
            all_frames.extend(ken_burns_frames(opener, collage_hold, 1.04, tmp_path, "collage"))

        # 2) One slide per shade — colour named on-screen
        for idx, img in enumerate(images):
            photo = ImageEnhance.Color(Image.open(img)).enhance(1.04)
            photo = ImageEnhance.Contrast(photo).enhance(1.03)
            colour = cols[idx]
            still = render_product_card(photo, title, subtitle, price, colour=colour)
            zoom = 1.06 if idx % 2 == 0 else 1.08
            all_frames.extend(ken_burns_frames(still, hold, zoom, tmp_path, f"s{idx:02d}"))

        # 3) End card — lists all colours
        end = render_end_card(title, subtitle, price, tagline, colors=cols)
        all_frames.extend(ken_burns_frames(end, end_hold, 1.03, tmp_path, "end"))
        encode_mp4(all_frames, out)
    return out


def main() -> None:
    ap = argparse.ArgumentParser(description="Phyll Collections cream-card product reel")
    ap.add_argument("--images", required=True, help="Comma-separated product photos (inbox paths)")
    ap.add_argument("--colors", default="", help="Optional colour names for the opening collage")
    ap.add_argument("--title", required=True)
    ap.add_argument("--subtitle", default="")
    ap.add_argument("--price", default="Order on WhatsApp")
    ap.add_argument("--tagline", default="Cosy bedding, sorted.")
    ap.add_argument("--hold", type=float, default=2.2, help="Seconds per product photo")
    ap.add_argument("--collage-hold", type=float, default=3.6, help="Seconds for opening collage")
    ap.add_argument("--end-hold", type=float, default=2.6, help="Seconds for end card")
    ap.add_argument("--out", required=True, help="Output .mp4 path")
    args = ap.parse_args()

    images = [resolve_workspace_path(x.strip()) for x in args.images.split(",") if x.strip()]
    if not images:
        raise SystemExit("need at least one --images path")
    # Cap very long dumps so WhatsApp stays under ~15–20s unless she wants more
    if len(images) > 8:
        images = images[:8]
    colors = [c.strip() for c in args.colors.split(",") if c.strip()]

    out = to_host_out(Path(args.out))
    if out.suffix.lower() != ".mp4":
        out = out.with_suffix(".mp4")

    path = build(
        images,
        args.title,
        args.subtitle,
        args.price,
        args.tagline,
        out,
        args.hold,
        args.end_hold,
        colors=colors,
        collage_hold=args.collage_hold,
    )
    print(f"OK MEDIA:{media_path(path)}")


if __name__ == "__main__":
    main()
