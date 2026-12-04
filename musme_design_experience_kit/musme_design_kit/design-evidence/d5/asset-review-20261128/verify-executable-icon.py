from __future__ import annotations

import hashlib
from io import BytesIO
import json
from pathlib import Path
import struct

from PIL import Image

ROOT = Path(r"C:/Users/wuxi3/Desktop/musme")
OUTPUT = ROOT / ".tmp/d5/asset-review-20261128/executable-icon.json"
EXE = ROOT / "build/windows-amd64/musme.exe"
ICO = ROOT / "internal/app/assets/app-icon.ico"


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def mygo_resize_rgba(source: Image.Image, size: int) -> bytes:
    width, height = source.size
    pixels = source.convert("RGBA").tobytes()
    sx, sy = width / size, height / size
    output = bytearray(size * size * 4)

    def at(x: int, y: int) -> tuple[float, float, float, float]:
        x = min(max(x, 0), width - 1)
        y = min(max(y, 0), height - 1)
        offset = (y * width + x) * 4
        red, green, blue, alpha = pixels[offset:offset + 4]
        return red * alpha, green * alpha, blue * alpha, alpha

    for y in range(size):
        for x in range(size):
            red = green = blue = alpha = weight_sum = 0.0
            if sx >= 1:
                x0, x1 = int(x * sx), max(int((x + 1) * sx), int(x * sx) + 1)
                y0, y1 = int(y * sy), max(int((y + 1) * sy), int(y * sy) + 1)
                samples = [(xx, yy, 1.0) for yy in range(y0, y1) for xx in range(x0, x1)]
            else:
                fx, fy = (x + 0.5) * sx - 0.5, (y + 0.5) * sy - 0.5
                x0, y0 = int(fx), int(fy)
                dx, dy = fx - x0, fy - y0
                samples = [
                    (x0, y0, (1 - dx) * (1 - dy)),
                    (x0 + 1, y0, dx * (1 - dy)),
                    (x0, y0 + 1, (1 - dx) * dy),
                    (x0 + 1, y0 + 1, dx * dy),
                ]
            for sample_x, sample_y, weight in samples:
                sample_red, sample_green, sample_blue, sample_alpha = at(sample_x, sample_y)
                red += sample_red * weight
                green += sample_green * weight
                blue += sample_blue * weight
                alpha += sample_alpha * weight
                weight_sum += weight
            offset = (y * size + x) * 4
            if alpha:
                output[offset:offset + 4] = bytes((
                    int(red / alpha + 0.5), int(green / alpha + 0.5),
                    int(blue / alpha + 0.5), int(alpha / weight_sum + 0.5),
                ))
    return bytes(output)


pe_data = EXE.read_bytes()
u16 = lambda offset: struct.unpack_from("<H", pe_data, offset)[0]
u32 = lambda offset: struct.unpack_from("<I", pe_data, offset)[0]
pe_offset = u32(0x3C)
assert pe_data[pe_offset:pe_offset + 4] == b"PE\0\0"
section_count = u16(pe_offset + 6)
optional_size = u16(pe_offset + 20)
optional = pe_offset + 24
magic = u16(optional)
assert magic == 0x20B
sections = []
for index in range(section_count):
    offset = optional + optional_size + index * 40
    name = pe_data[offset:offset + 8].split(b"\0", 1)[0].decode("ascii")
    virtual_size, virtual_address, raw_size, raw_offset = struct.unpack_from("<IIII", pe_data, offset + 8)
    sections.append({
        "name": name,
        "virtual_size": virtual_size,
        "virtual_address": virtual_address,
        "raw_size": raw_size,
        "raw_offset": raw_offset,
    })
resource_section = next(section for section in sections if section["name"] == ".rsrc")
resource_rva, resource_size = struct.unpack_from("<II", pe_data, optional + 112 + 16)
resource_base = resource_section["raw_offset"]
assert resource_section["virtual_address"] <= resource_rva < resource_section["virtual_address"] + max(resource_section["virtual_size"], resource_section["raw_size"])


def resource_bytes(rva: int, size: int) -> bytes:
    relative = rva - resource_rva
    assert 0 <= relative and relative + size <= resource_section["raw_size"]
    offset = resource_base + relative
    return pe_data[offset:offset + size]


def entries(relative: int) -> list[tuple[int, int]]:
    assert 0 <= relative <= resource_size - 16
    named, ids = struct.unpack_from("<HH", pe_data, resource_base + relative + 12)
    result = []
    for index in range(named + ids):
        name, target = struct.unpack_from("<II", pe_data, resource_base + relative + 16 + index * 8)
        result.append((name, target))
    return result


def find_type(kind: int) -> list[tuple[int, int]]:
    root = [(name, target) for name, target in entries(0) if name == kind]
    assert len(root) == 1
    assert root[0][1] & 0x80000000
    return root


def find_language(kind: int, identifier: int) -> list[tuple[int, int]]:
    root = next(target for name, target in find_type(kind) if name == kind)
    children = entries(root & 0x7FFFFFFF)
    match = next((target for name, target in children if name == identifier), None)
    if match is None:
        return []
    assert match & 0x80000000
    return entries(match & 0x7FFFFFFF)


def resource_payload(kind: int, identifier: int) -> bytes:
    languages = find_language(kind, identifier)
    assert len(languages) == 1, (kind, identifier, languages)
    target = languages[0][1]
    assert not target & 0x80000000
    data_rva, size, code_page, reserved = struct.unpack_from("<IIII", pe_data, resource_base + target)
    assert reserved == 0
    return resource_bytes(data_rva, size)


ico_data = ICO.read_bytes()
reserved, icon_type, icon_count = struct.unpack_from("<HHH", ico_data, 0)
assert (reserved, icon_type) == (0, 1)
assert icon_count > 0
ico_entries = []
for index in range(icon_count):
    offset = 6 + index * 16
    width, height, colors, reserved, planes, bits, size, payload_offset = struct.unpack_from("<BBBBHHII", ico_data, offset)
    assert reserved == 0 and payload_offset + size <= len(ico_data)
    ico_entries.append({
        "width": width or 256,
        "height": height or 256,
        "colors": colors,
        "planes": planes,
        "bits": bits,
        "size": size,
        "payload_offset": payload_offset,
        "payload": ico_data[payload_offset:payload_offset + size],
    })

embedded = {}
for _, root in find_type(3):
    for identifier, _ in entries(root & 0x7FFFFFFF):
        payload = resource_payload(3, identifier)
        embedded[identifier] = payload
assert len(embedded) == icon_count, (len(embedded), icon_count)
group = resource_payload(14, 1)
group_reserved, group_type, group_count = struct.unpack_from("<HHH", group, 0)
assert (group_reserved, group_type, group_count) == (0, 1, icon_count)
comparisons = []
seen_sizes = set()
for index, entry in enumerate(ico_entries):
    group_entry = struct.unpack_from("<BBBBHHIH", group, 6 + index * 14)
    width, height, colors, reserved, planes, bits, size, identifier = group_entry
    key = (width or 256, height or 256)
    assert key not in seen_sizes
    seen_sizes.add(key)
    payload = embedded[identifier]
    assert payload.startswith(b"\x89PNG\r\n\x1a\n")
    ico_image = Image.open(BytesIO(entry["payload"])).convert("RGBA")
    embedded_image = Image.open(BytesIO(payload)).convert("RGBA")
    assert ico_image.size == embedded_image.size == key
    comparisons.append({
        "group_index": index,
        "resource_id": identifier,
        "width": width or 256,
        "height": height or 256,
        "ico_size": entry["size"],
        "embedded_size": len(payload),
        "group_size": size,
        "ico_sha256": sha256(entry["payload"]),
        "embedded_sha256": sha256(payload),
        "byte_identical": payload == entry["payload"],
        "ico_rgba_sha256": sha256(ico_image.tobytes()),
        "embedded_rgba_sha256": sha256(embedded_image.tobytes()),
        "decoded_rgba_identical": ico_image.tobytes() == embedded_image.tobytes(),
    })
source_png = ROOT / "internal/app/assets/app-icon.png"
source_data = source_png.read_bytes()
source_image = Image.open(BytesIO(source_data)).convert("RGBA")
resource_png = ROOT / "resources/icon.png"
assert resource_png.read_bytes() == source_data
for item in comparisons:
    expected = mygo_resize_rgba(source_image, item["width"])
    item["expected_rgba_sha256"] = sha256(expected)
    item["matches_mygo_render_of_supplied_png"] = expected == Image.open(BytesIO(embedded[item["resource_id"]])).convert("RGBA").tobytes()
    item["supplied_ico_matches_mygo_render_of_supplied_png"] = expected == Image.open(BytesIO(ico_entries[item["group_index"]]["payload"])).convert("RGBA").tobytes()

result = {
    "verdict": "PASS" if all(item["matches_mygo_render_of_supplied_png"] for item in comparisons) else "FAIL",
    "executable": str(EXE),
    "executable_size": len(pe_data),
    "executable_sha256": sha256(pe_data),
    "ico": str(ICO),
    "ico_size": len(ico_data),
    "ico_sha256": sha256(ico_data),
    "pe_offset": pe_offset,
    "optional_header_magic": hex(magic),
    "resource_data_directory_index": 1,
    "resource_rva": hex(resource_rva),
    "resource_size": resource_size,
    "resource_section": resource_section,
    "resource_raw_base": hex(resource_base),
    "group_icon_count": group_count,
    "embedded_icon_count": len(embedded),
    "source_png": str(source_png),
    "source_png_size": len(source_data),
    "source_png_sha256": sha256(source_data),
    "resource_png": str(resource_png),
    "resource_png_byte_identical_to_supplied_png": True,
    "identity_method": "reproduce vendored MyGo area/bilinear resampling from the supplied app-icon.png and compare exact RGBA pixels for every embedded size; supplied ICO pixels are compared separately and may use a different scaler",
    "all_embedded_icons_match_mygo_render_of_supplied_png": all(item["matches_mygo_render_of_supplied_png"] for item in comparisons),
    "all_embedded_icons_match_supplied_ico_decoded_rgba": all(item["decoded_rgba_identical"] for item in comparisons),
    "comparisons": comparisons,
}
OUTPUT.write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8")
print(json.dumps(result, indent=2))
