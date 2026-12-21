"""Regenerate VRAM Live's Windows icon with Python 3 and Pillow (built with 13.0.0).

Run python scripts/branding/build.py from the project root. Go links the checked-in
object automatically, so neither Python nor a resource compiler is needed to
build the application. The icon group ID for LoadImageW is 101.
"""

from io import BytesIO
from pathlib import Path
from struct import pack, pack_into

from PIL import Image, ImageDraw, ImageFilter, ImageOps

SIZES = (16, 20, 24, 28, 32, 40, 48, 56, 64, 80, 96, 128, 256)
ICON_ID = 101


def draw_icon(size):
    """Draw on a 32-unit grid. Snap contacts and edges to final pixel boundaries."""
    n = size * 8
    unit = n / 32
    canvas = Image.new("RGBA", (n, n))
    ramp = Image.linear_gradient("L").resize(canvas.size)
    ramp = Image.blend(ramp, ramp.transpose(Image.Transpose.TRANSPOSE), 0.36)

    def box(x, y, w, h, radius):
        mask = Image.new("L", canvas.size)
        bounds = (round(x * unit), round(y * unit),
                  round((x + w) * unit) - 1, round((y + h) * unit) - 1)
        ImageDraw.Draw(mask).rounded_rectangle(bounds, round(radius * unit), fill=255)
        return mask

    def shade(mask, top, bottom, middle=None):
        colour = ImageOps.colorize(ramp, top, bottom, middle)
        canvas.paste(colour, (0, 0), mask)

    def snap(x):
        return round(x * size / 32) * 32 / size

    edge = 0 if size <= 24 else snap(1)
    die = snap(6.9)
    width = 32 - 2 * die
    # Midnight tile with a narrow illuminated rim.
    shade(box(edge, edge, 32 - 2 * edge, 32 - 2 * edge, 6.7), "#6a9dcc", "#133361")
    rim = edge + (0.29 if size >= 32 else 0.14)
    shade(box(rim, rim, 32 - 2 * rim, 32 - 2 * rim, 6.4), "#254e79", "#06102b", "#0e2245")

    # Gentle shadow, then four contacts on each edge.
    core = box(die, die, width, width, 3.1)
    if size >= 32:
        shadow = box(die, die + 0.8, width, width, 3.1)
        canvas.paste("#000b21", mask=shadow.filter(ImageFilter.GaussianBlur(unit)))
    start = int(3.9 * size / 32) * 32 / size if size <= 24 else snap(3.9)
    pin = snap(2.16)
    contacts = Image.new("L", canvas.size)
    for centre in (10, 14):
        x = int((centre - pin / 2) * size / 32) * 32 / size
        for left in (x, 32 - x - pin):
            for y in (start, 31 - die):
                contact = box(left, y, pin, die + 1 - start, 0.77)
                for mask in (contact, contact.transpose(Image.Transpose.TRANSPOSE)):
                    contacts.paste(255, mask=mask)
    shade(contacts, "#d4fff8", "#2baafa", "#6bf9e7")

    # Bevel, luminous chip and a recessed V with a separate right stroke.
    shade(core, "#ffffff", "#0074dd", "#7fead7")
    b = 0.32 if size >= 32 else 0
    face = box(die + b, die + b, width - 2 * b, width - 3 * b, 3.1 - b)
    shade(face, "#d9fff3", "#0075ff", "#35f6d1")
    letter = Image.new("L", canvas.size)
    draw = ImageDraw.Draw(letter)
    draw.polygon([(round(x * unit), round(y * unit)) for x, y in (
        (9.8, 11), (13.7, 11), (16.1, 17.45), (18.6, 11), (22.3, 11),
        (17.95, 21.35), (14.25, 21.35))], fill=255)
    if size >= 32:
        draw.line([(15.6 * unit, 14.45 * unit), (18.2 * unit, 21.85 * unit)],
                  fill=0, width=round(0.90 * unit))
    shade(letter, "#020e29", "#16457f")
    return canvas.resize((size, size), Image.Resampling.BOX)


def icon_resources():
    # Windows 11 supports RGBA PNG frames in RT_ICON at every scale.
    frames = {}
    group = pack("<HHH", 0, 1, len(SIZES))
    for index, size in enumerate(SIZES, 1):
        buf = BytesIO()
        draw_icon(size).save(buf, "PNG", compress_level=9)
        frames[index] = buf.getvalue()
        dim = size % 256  # Windows uses zero for the 256 px frame.
        group += pack("<BBBBHHIH", dim, dim, 0, 0, 1, 32, len(frames[index]), index)
    return {3: frames, 14: {ICON_ID: group}}


def resource_object(resources):
    """Build a deterministic AMD64 COFF object with one .rsrc section."""
    data = bytearray()
    leaves = []

    def directory(entries):
        # Three numeric levels: resource type, identifier, neutral language.
        offset = len(data)
        data.extend(pack("<12xHH", 0, len(entries)) + bytes(8 * len(entries)))
        for i, (key, value) in enumerate(sorted(entries.items())):
            if isinstance(value, dict):
                child = directory(value)
            else:
                child = len(data)
                data.extend(pack("<12xHHII", 0, 1, 0, child + 24))
                leaves.append((child + 24, value))
                data.extend(bytes(16))
            pack_into("<II", data, offset + 16 + 8 * i, key, 0x80000000 | child)
        return offset

    directory(resources)
    relocations = bytearray()
    for entry, payload in leaves:
        pack_into("<IIII", data, entry, len(data), len(payload), 0, 0)
        data.extend(payload)
        data.extend(bytes(-len(data) % 4))
        # IMAGE_REL_AMD64_ADDR32NB: the linker adds the section's RVA.
        relocations.extend(pack("<IIH", entry, 0, 3))

    reloc_start = 60 + len(data)
    header = pack("<HHIIIHH", 0x8664, 1, 0, reloc_start + len(relocations), 1, 0, 0)
    section = pack("<8sIIIIIIHHI", b".rsrc", 0, 0, len(data), 60, reloc_start,
                   0, len(leaves), 0, 0x40300040)
    symbol = pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0)
    return header + section + data + relocations + symbol + pack("<I", 4)


if __name__ == "__main__":
    target = Path(__file__).resolve().parents[2] / "cmd/vram-live/icon_windows_amd64.syso"
    target.write_bytes(resource_object(icon_resources()))
