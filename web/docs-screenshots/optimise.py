"""Shrinks documentation screenshots in place: scales them down to a
maximum width (1600 px for landscape, 720 px for portrait/phone captures)
and converts them to a 256-colour palette PNG. Needs Pillow.

    python3 -I optimise.py file.png [file.png ...]
"""

import sys

from PIL import Image

LANDSCAPE_MAX = 1600
PORTRAIT_MAX = 720


def shrink(path: str) -> None:
    im = Image.open(path).convert("RGB")
    w, h = im.size
    limit = PORTRAIT_MAX if h > w else LANDSCAPE_MAX
    if w > limit:
        im = im.resize((limit, round(h * limit / w)), Image.LANCZOS)
    im = im.quantize(colors=256, method=Image.Quantize.FASTOCTREE, dither=Image.Dither.NONE)
    im.save(path, optimize=True)


def main() -> int:
    for path in sys.argv[1:]:
        shrink(path)
    return 0


if __name__ == "__main__":
    sys.exit(main())
