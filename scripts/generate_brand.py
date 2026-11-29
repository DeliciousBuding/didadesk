"""Generate DidaDesk brand SVGs and PNG application icons from assets/mark-mono.svg."""
import argparse
import math
from pathlib import Path
import struct
import xml.etree.ElementTree as ET
import zlib

root = Path(__file__).resolve().parents[1]
source = root / "assets/mark-mono.svg"
namespace = "{http://www.w3.org/2000/svg}"
symbol = ET.parse(source).getroot().find(namespace + "g")
if symbol is None:
    raise SystemExit("assets/mark-mono.svg has no symbol <g> group.")

attributes = dict(symbol.attrib)
shapes = "".join(
    ET.tostring(child, encoding="unicode").replace("ns0:", "").replace(' xmlns:ns0="http://www.w3.org/2000/svg"', "")
    for child in list(symbol)
)

accent_grad = (
    '<defs><linearGradient id="dida-flow" gradientUnits="userSpaceOnUse" '
    'x1="10" y1="10" x2="54" y2="54">'
    '<stop stop-color="#2577F0"/>'
    '<stop offset="1" stop-color="#0B69D6"/>'
    "</linearGradient></defs>"
)


def mark_group(stroke):
    return (
        f'<g fill="{attributes["fill"]}" stroke="{stroke}" '
        f'stroke-width="{attributes["stroke-width"]}" '
        f'stroke-linecap="{attributes["stroke-linecap"]}" '
        f'stroke-linejoin="{attributes["stroke-linejoin"]}">'
        f"{shapes}</g>"
    )


generated_svgs = {
    "assets/mark.svg": (
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" width="64" height="64">'
        f'{accent_grad}{mark_group("url(#dida-flow)")}</svg>\n'
    ),
    "assets/icon.svg": (
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="256" height="256">'
        '<defs><linearGradient id="tile" x1="0" y1="0" x2="1" y2="1">'
        '<stop stop-color="#1E73EA"/><stop offset="1" stop-color="#0B5BC2"/>'
        "</linearGradient></defs>"
        '<rect x="12" y="12" width="232" height="232" rx="56" fill="url(#tile)"/>'
        '<g transform="translate(32 32) scale(3)">'
        f'{mark_group("#FFFFFF")}</g></svg>\n'
    ),
    "assets/wordmark.svg": (
        '<svg xmlns="http://www.w3.org/2000/svg" width="420" height="96" viewBox="0 0 420 96">\n'
        '  <g transform="translate(8 16)">'
        f'{accent_grad}{mark_group("url(#dida-flow)")}</g>\n'
        '  <text x="88" y="62" fill="#0B69D6" '
        'font-family="system-ui,-apple-system,Segoe UI,sans-serif" font-size="44" '
        'font-weight="650" letter-spacing="-1.2">DidaDesk</text>\n'
        "</svg>\n"
    ),
}


def encode_png_rgba(width, height, rgba_bytes):
    def chunk(tag, data):
        crc = zlib.crc32(tag + data) & 0xFFFFFFFF
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", crc)

    raw = bytearray()
    stride = width * 4
    for y in range(height):
        raw.append(0)
        raw.extend(rgba_bytes[y * stride : (y + 1) * stride])
    ihdr = struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0)
    return (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", ihdr)
        + chunk(b"IDAT", zlib.compress(bytes(raw), level=9))
        + chunk(b"IEND", b"")
    )


def dist_segment(px, py, x1, y1, x2, y2):
    dx, dy = x2 - x1, y2 - y1
    length_sq = dx * dx + dy * dy
    if length_sq == 0:
        return math.hypot(px - x1, py - y1)
    t = max(0.0, min(1.0, ((px - x1) * dx + (py - y1) * dy) / length_sq))
    return math.hypot(px - (x1 + t * dx), py - (y1 + t * dy))


def sdf_rounded_rect(px, py, cx, cy, half_w, half_h, radius):
    qx = abs(px - cx) - (half_w - radius)
    qy = abs(py - cy) - (half_h - radius)
    outside = math.hypot(max(qx, 0.0), max(qy, 0.0))
    inside = min(max(qx, qy), 0.0)
    return outside + inside - radius


def render_app_icon_png(size):
    buf = bytearray(size * size * 4)
    scale = size / 256.0
    aa = max(0.75, scale * 1.1)
    for y in range(size):
        py = (y + 0.5) / scale
        for x in range(size):
            px = (x + 0.5) / scale
            # Outer rounded gradient tile: rect 12..244, rx=56
            tile_d = sdf_rounded_rect(px, py, 128.0, 128.0, 116.0, 116.0, 56.0)
            tile_alpha = max(0.0, min(1.0, 0.5 - tile_d / aa))
            if tile_alpha <= 0.0:
                continue
            grad_t = max(0.0, min(1.0, ((px - 12.0) + (py - 12.0)) / 464.0))
            r = 30.0 * (1.0 - grad_t) + 11.0 * grad_t
            g = 115.0 * (1.0 - grad_t) + 91.0 * grad_t
            b = 234.0 * (1.0 - grad_t) + 194.0 * grad_t

            # Inner rounded frame stroke + checkmark in 256-space (transform translate(32,32) scale(3))
            # Rect x=10..54 -> 62..194 (center 128, half=66, rx=39), stroke half-width = 7.5
            frame_d = abs(sdf_rounded_rect(px, py, 128.0, 128.0, 66.0, 66.0, 39.0)) - 7.5
            # Checkmark (21,33)->(28.5,40.5)->(43,24) => (95,131)->(117.5,153.5)->(161,104)
            c1 = dist_segment(px, py, 95.0, 131.0, 117.5, 153.5) - 7.5
            c2 = dist_segment(px, py, 117.5, 153.5, 161.0, 104.0) - 7.5
            fg_d = min(frame_d, c1, c2)
            fg_alpha = max(0.0, min(1.0, 0.5 - fg_d / aa))

            out_r = int(round(r * (1.0 - fg_alpha) + 255.0 * fg_alpha))
            out_g = int(round(g * (1.0 - fg_alpha) + 255.0 * fg_alpha))
            out_b = int(round(b * (1.0 - fg_alpha) + 255.0 * fg_alpha))
            out_a = int(round(tile_alpha * 255.0))
            idx = (y * size + x) * 4
            buf[idx] = out_r
            buf[idx + 1] = out_g
            buf[idx + 2] = out_b
            buf[idx + 3] = out_a
    return encode_png_rgba(size, size, buf)


parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--check", action="store_true", help="verify generated assets match source mark")
args = parser.parse_args()

icon_png = render_app_icon_png(256)

if args.check:
    for rel, content in generated_svgs.items():
        path = root / rel
        if not path.is_file() or path.read_text(encoding="utf-8") != content:
            raise SystemExit(f"{rel} differs; run python scripts/generate_brand.py")
    png_path = root / "assets/icon.png"
    if not png_path.is_file() or png_path.read_bytes() != icon_png:
        raise SystemExit("assets/icon.png differs; run python scripts/generate_brand.py")
    print("Brand SVGs and icon.png match assets/mark-mono.svg.")
else:
    for rel, content in generated_svgs.items():
        path = root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8", newline="\n")
    (root / "assets/icon.png").write_bytes(icon_png)
    print("Generated assets/mark.svg, assets/icon.svg, assets/wordmark.svg and assets/icon.png.")
