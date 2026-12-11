#!/usr/bin/env bash
# Makes the test photos of AT-CAT-03 in a folder (default /tmp/bloomy-photos):
#   ok.webp        800×800, about 100–300 KB  — must be accepted
#   big.webp       1200×1200 of noise, over 1 MB — must be refused (size)
#   huge.webp      3000×3000, under 1 MB      — must be refused (dimensions)
#   fake.webp      a PNG renamed to .webp     — must be refused (not WebP)
# Needs Pillow with WebP: python3 -m pip install --user pillow
. "$(dirname "$0")/common.sh"

out="${1:-/tmp/bloomy-photos}"
mkdir -p "$out"
python3 - "$out" <<'EOF'
import os, sys
from PIL import Image, features

out = sys.argv[1]
if not features.check("webp"):
    sys.exit("Pillow was built without WebP")

def gradient(n):
    img = Image.new("RGB", (n, n))
    px = img.load()
    for y in range(n):
        for x in range(n):
            px[x, y] = (x * 255 // n, y * 255 // n, 160)
    return img

gradient(800).save(os.path.join(out, "ok.webp"), "WEBP", quality=90)
Image.frombytes("RGB", (1200, 1200), os.urandom(1200 * 1200 * 3)).save(os.path.join(out, "big.webp"), "WEBP", quality=100)
Image.new("RGB", (3000, 3000), (240, 200, 210)).save(os.path.join(out, "huge.webp"), "WEBP", quality=50)
gradient(300).save(os.path.join(out, "fake.webp"), "PNG")

for name in ("ok.webp", "big.webp", "huge.webp", "fake.webp"):
    print(f"{name}\t{os.path.getsize(os.path.join(out, name))} bytes")
EOF
