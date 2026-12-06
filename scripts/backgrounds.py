#!/usr/bin/env python3
"""Build the web versions of the background pictures (internal/art).

The owner's original pictures live in internal/art/backgrounds/<group>/
(PNG, about 1672 x 941, up to 4 MB each, 447 MB in all). They are far too
big to embed in the binary, so this script writes small derivatives that
are committed and embedded instead:

  internal/art/backgrounds-web/full/<id>.webp    at most 1920 px wide
  internal/art/backgrounds-web/thumb/<id>.webp   400 px wide (picker)
  internal/art/backgrounds-web/sources.json      source and output hashes
  internal/art/backgrounds.json                  the manifest

The manifest is shared by the server (package art) and the web app. Per
picture it holds the id (from the file name), the group ("abstract" or
"photo"), the category, the size, the average colour, whether the picture
is light or dark and the 5th and 95th percentile of its relative luminance
(for readable text on top of it), and a name and search keywords in the
five languages. Names in other languages than English, the keywords and
the category are written by hand in the manifest and kept when the script
runs again; the English name is always derived from the file name (the
"-N" suffix is dropped). A new picture gets an entry with empty
translations, which the Go tests reject until they are filled in.

The output depends only on the sources and on the encoder (Pillow and
libwebp, recorded in sources.json), so running the script twice gives the
same bytes.

  scripts/backgrounds.py            write the derivatives and the manifest
  scripts/backgrounds.py --check    verify them against the sources (no writes)

Needs Python 3.9+ and Pillow with WebP support (pip install Pillow).
"""

import argparse
import concurrent.futures
import hashlib
import io
import json
import os
import re
import sys
import unicodedata

try:
    from PIL import Image, features
except ImportError:  # pragma: no cover
    sys.exit("backgrounds.py: needs Pillow (pip install Pillow)")

ROOT = os.path.normpath(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
SRC = os.path.join(ROOT, "internal", "art", "backgrounds")
OUT = os.path.join(ROOT, "internal", "art", "backgrounds-web")
MANIFEST = os.path.join(ROOT, "internal", "art", "backgrounds.json")

FULL_WIDTH = 1920
THUMB_WIDTH = 400
FULL_QUALITY = 82
THUMB_QUALITY = 72
LANGS = ["en", "sv", "nb", "da", "fi"]
# Source folder -> group in the manifest.
GROUPS = {"abstract": "abstract", "photorealistic": "photo"}
# Words that keep their capital letter in the sentence-case English name.
PROPER = {
    "scandinavian", "nordic", "swedish", "european", "japanese", "mediterranean", "martian",
    "antarctic", "earth's", "earth’s", "bauhaus", "plc", "1980s",
}
ID_RE = re.compile(r"^[a-z0-9]+(?:-[a-z0-9]+)*$")
MAX_ID = 60


def title_of(filename):
    """The English name of a source file: no "-N" suffix, sentence case."""
    stem = re.sub(r"-\d+$", "", os.path.splitext(filename)[0])
    stem = re.sub(r"_+", " ", stem)
    words = stem.split()
    out = []
    for i, w in enumerate(words):
        lw = w.lower()
        if lw.strip(",") in PROPER:
            out.append(w[0].upper() + w[1:] if lw.strip(",") not in ("plc",) else w.upper())
        elif i == 0:
            out.append(w[0].upper() + w[1:].lower())
        elif "-" in w:
            out.append("-".join(p.lower() for p in w.split("-")))
        else:
            out.append(lw)
    return " ".join(out)


def id_of(title):
    s = unicodedata.normalize("NFKD", title.lower().replace("’", "").replace("'", ""))
    s = "".join(c for c in s if not unicodedata.combining(c))
    return re.sub(r"[^a-z0-9]+", "-", s).strip("-")


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def encode(im, width, quality):
    if im.width > width:
        im = im.resize((width, round(im.height * width / im.width)), Image.LANCZOS)
    buf = io.BytesIO()
    # method 6: slowest, smallest; no metadata is written.
    im.save(buf, "WEBP", quality=quality, method=6)
    return buf.getvalue(), im.width, im.height


def srgb_to_linear(c):
    c /= 255.0
    return c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4


LIN = [srgb_to_linear(float(i)) for i in range(256)]


def stats(im):
    """Average colour, tone and luminance percentiles of a picture."""
    small = im.resize((96, max(1, round(96 * im.height / im.width))), Image.BOX)
    raw = small.tobytes()
    px = [raw[i:i + 3] for i in range(0, len(raw), 3)]
    n = len(px)
    r = sum(p[0] for p in px) / n
    g = sum(p[1] for p in px) / n
    b = sum(p[2] for p in px) / n
    lum = sorted(0.2126 * LIN[p[0]] + 0.7152 * LIN[p[1]] + 0.0722 * LIN[p[2]] for p in px)
    mean = sum(lum) / n
    lo = lum[int(0.05 * (n - 1))]
    hi = lum[int(0.95 * (n - 1))]
    # 0.179 is where black and white text have the same contrast.
    tone = "light" if mean > 0.179 else "dark"
    color = "#%02x%02x%02x" % (round(r), round(g), round(b))
    return color, tone, round(lo, 3), round(hi, 3)


def process(job):
    group, folder, name = job
    path = os.path.join(SRC, folder, name)
    with open(path, "rb") as f:
        raw = f.read()
    im = Image.open(io.BytesIO(raw))
    im.load()
    if im.mode != "RGB":
        im = im.convert("RGB")
    title = title_of(name)
    full, fw, fh = encode(im, FULL_WIDTH, FULL_QUALITY)
    thumb, _, _ = encode(im, THUMB_WIDTH, THUMB_QUALITY)
    color, tone, lo, hi = stats(im)
    return {
        "id": id_of(title), "group": group, "title": title, "source": folder + "/" + name,
        "sha256": sha256(raw), "w": fw, "h": fh, "color": color, "tone": tone, "lo": lo, "hi": hi,
        "full": full, "thumb": thumb,
    }


def encoder():
    import PIL
    return "Pillow %s, libwebp %s" % (PIL.__version__, features.version("webp"))


def sources():
    jobs = []
    for folder, group in sorted(GROUPS.items()):
        d = os.path.join(SRC, folder)
        for name in sorted(os.listdir(d)):
            if name.lower().endswith(".png"):
                jobs.append((group, folder, name))
    return jobs


def load_manifest():
    try:
        with open(MANIFEST, encoding="utf-8") as f:
            return {it["id"]: it for it in json.load(f)}
    except FileNotFoundError:
        return {}


def manifest_entry(r, old):
    e = {"id": r["id"], "group": r["group"], "cat": old.get("cat", ""),
         "w": r["w"], "h": r["h"], "color": r["color"], "tone": r["tone"], "lo": r["lo"], "hi": r["hi"]}
    for lang in LANGS:
        name, kw = (old.get(lang) or ["", ""])[:2]
        if lang == "en":
            name = r["title"]
        e[lang] = [name, kw]
    return e


def dump_manifest(entries):
    # One picture per line, like the other library files.
    lines = [json.dumps(e, ensure_ascii=False, separators=(",", ":")) for e in entries]
    return "[\n" + ",\n".join(lines) + "\n]\n"


def dump_sources(results):
    doc = {
        "encoder": encoder(),
        "full": {"max_width": FULL_WIDTH, "quality": FULL_QUALITY},
        "thumb": {"width": THUMB_WIDTH, "quality": THUMB_QUALITY},
        "items": {r["id"]: {"source": r["source"], "sha256": r["sha256"], "full": sha256(r["full"]), "thumb": sha256(r["thumb"])} for r in results},
    }
    return json.dumps(doc, ensure_ascii=False, indent=1, sort_keys=True) + "\n"


def read(path, mode="rb"):
    try:
        with open(path, mode, **({} if "b" in mode else {"encoding": "utf-8"})) as f:
            return f.read()
    except FileNotFoundError:
        return None


def write(path, data):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    if read(path, "rb" if isinstance(data, bytes) else "r") == data:
        return
    with open(path, "wb" if isinstance(data, bytes) else "w", **({} if isinstance(data, bytes) else {"encoding": "utf-8", "newline": "\n"})) as f:
        f.write(data)


def human(n):
    return "%.1f MB" % (n / 1e6) if n >= 1e6 else "%.0f KB" % (n / 1e3)


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("--check", action="store_true", help="verify the derivatives and manifest, write nothing")
    ap.add_argument("--jobs", type=int, default=os.cpu_count() or 1)
    args = ap.parse_args()

    if not features.check("webp"):
        sys.exit("backgrounds.py: this Pillow has no WebP support")
    jobs = sources()
    with concurrent.futures.ProcessPoolExecutor(max_workers=max(1, args.jobs)) as ex:
        results = list(ex.map(process, jobs))

    problems = []
    seen = {}
    for r in results:
        if not ID_RE.match(r["id"]) or len(r["id"]) > MAX_ID:
            problems.append("%s: bad id %r" % (r["source"], r["id"]))
        if r["id"] in seen:
            problems.append("%s and %s have the same id %s" % (seen[r["id"]], r["source"], r["id"]))
        seen[r["id"]] = r["source"]
    if problems:
        sys.exit("\n".join(problems))

    old = load_manifest()
    results.sort(key=lambda r: (r["group"], r["id"]))
    entries = [manifest_entry(r, old.get(r["id"], {})) for r in results]
    manifest = dump_manifest(entries)
    src_doc = dump_sources(results)

    full_total = sum(len(r["full"]) for r in results)
    thumb_total = sum(len(r["thumb"]) for r in results)
    src_total = sum(os.path.getsize(os.path.join(SRC, r["source"])) for r in results)

    if args.check:
        bad = []
        if read(MANIFEST, "r") != manifest:
            bad.append("internal/art/backgrounds.json is out of date")
        recorded = json.loads(read(os.path.join(OUT, "sources.json"), "r") or "{}")
        same_encoder = recorded.get("encoder") == encoder()
        rec_items = recorded.get("items", {})
        if set(rec_items) != {r["id"] for r in results}:
            bad.append("sources.json lists other pictures than internal/art/backgrounds")
        for r in results:
            rec = rec_items.get(r["id"], {})
            if rec.get("sha256") != r["sha256"] or rec.get("source") != r["source"]:
                bad.append("%s: the source changed" % r["source"])
            for kind in ("full", "thumb"):
                path = os.path.join(OUT, kind, r["id"] + ".webp")
                data = read(path)
                if data is None:
                    bad.append("%s is missing" % os.path.relpath(path, ROOT))
                elif sha256(data) != rec.get(kind):
                    bad.append("%s does not match sources.json" % os.path.relpath(path, ROOT))
                elif same_encoder and data != r[kind]:
                    bad.append("%s differs from a fresh encoding" % os.path.relpath(path, ROOT))
        for kind in ("full", "thumb"):
            d = os.path.join(OUT, kind)
            for name in sorted(os.listdir(d)) if os.path.isdir(d) else []:
                if name[:-5] not in seen:
                    bad.append("%s/%s has no source" % (kind, name))
        if not same_encoder:
            print("note: encoded with %s, checking with %s: the pictures were compared by hash only" % (recorded.get("encoder"), encoder()))
        if bad:
            print("\n".join(bad))
            sys.exit("backgrounds.py --check: %d problem(s); run `make backgrounds`" % len(bad))
        print("backgrounds: %d pictures match their sources" % len(results))
    else:
        for r in results:
            write(os.path.join(OUT, "full", r["id"] + ".webp"), r["full"])
            write(os.path.join(OUT, "thumb", r["id"] + ".webp"), r["thumb"])
        for kind in ("full", "thumb"):
            for name in os.listdir(os.path.join(OUT, kind)):
                if name[:-5] not in seen:
                    os.remove(os.path.join(OUT, kind, name))
        write(MANIFEST, manifest)
        write(os.path.join(OUT, "sources.json"), src_doc)
        untranslated = [e["id"] for e in entries if not all(e[l][0] and e[l][1] for l in LANGS) or not e["cat"]]
        if untranslated:
            print("needs names, keywords or a category in internal/art/backgrounds.json: " + ", ".join(untranslated))
    print("%d pictures: sources %s, full %s, thumbnails %s, manifest %s (%s)" % (
        len(results), human(src_total), human(full_total), human(thumb_total), human(len(manifest.encode())), encoder()))


if __name__ == "__main__":
    main()
