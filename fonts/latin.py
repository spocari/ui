"""Builds x8y12pxTheStrongGamer-latin.ttf: the accented Latin letters the
body font (x8y12pxTheStrongGamer.ttf, by hicc) lacks, each made of the body
font's own base letter and a pixel accent, so Turkish (and French, German,
Spanish...) text keeps the body font's look. The body font is unchanged;
this file is a modification of it under its licence (fonts/README.md):
hicc keeps the copyright.

Run with fontTools installed (pip install fonttools), from the repository:

    python fonts/latin.py

It writes the same file every time.
"""

import os

from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont

HERE = os.path.dirname(os.path.abspath(__file__))
BODY = os.path.join(HERE, "x8y12pxTheStrongGamer.ttf")
OUT = os.path.join(HERE, "x8y12pxTheStrongGamer-latin.ttf")

PX = 100  # font units a pixel

# Accents as rows of pixels, top row first, and the pixel row (0 the
# baseline) of their top row. Lower-case letters are 5 pixels tall (rows
# 0-4), capitals 8 (0-7); the line has room up to row 11 and a row below.
LOWER, UPPER = 7, 10
ACCENTS = {
    "grave": ["..##....", "...##..."],
    "acute": ["....##..", "...##..."],
    "circumflex": ["..###...", ".##.##.."],
    "tilde": [".###.##.", "##.###.."],
    "dieresis": [".##.##..", ".##.##.."],
    "ring": ["..###...", "..#.#...", "..###..."],
    "breve": [".#...#..", "..###..."],
    "dot": ["...##...", "...##..."],
}
CEDILLA = ["...##..."]  # the row under the baseline

# Each letter: its code point, base letter and accent ("cedilla" below;
# "dotless" the i without its dot).
LETTERS = []
for base, accents in [
    ("A", "grave acute circumflex tilde dieresis ring"),
    ("E", "grave acute circumflex dieresis"),
    ("I", "grave acute circumflex dieresis"),
    ("O", "grave acute circumflex tilde dieresis"),
    ("U", "grave acute circumflex dieresis"),
    ("N", "tilde"),
    ("Y", "acute"),
]:
    for a in accents.split():
        LETTERS.append((base, a))
LETTERS += [("y", "dieresis"), ("C", "cedilla"), ("S", "cedilla"), ("G", "breve"), ("I", "dot"), ("i", "dotless")]

NAMES = {"grave": "GRAVE", "acute": "ACUTE", "circumflex": "CIRCUMFLEX", "tilde": "TILDE",
         "dieresis": "DIAERESIS", "ring": "RING ABOVE", "cedilla": "CEDILLA", "breve": "BREVE",
         "dot": "DOT ABOVE"}


def codepoints():
    import unicodedata
    out = []
    for base, accent in LETTERS:
        if accent == "dotless":
            out.append((0x0131, "i", accent))
            continue
        for b in (base, base.lower()) if base not in "iy" else (base,):
            name = "LATIN %s LETTER %s WITH %s" % ("CAPITAL" if b.isupper() else "SMALL", b.upper(), NAMES[accent])
            try:
                out.append((ord(unicodedata.lookup(name)), b, accent))
            except KeyError:
                pass
    # İ has no small form with a dot above: i already has one.
    return [c for c in out if not (c[1] == "i" and c[2] == "dot")]


def contours(font, glyph):
    glyf = font["glyf"]
    g = glyf[glyph]
    if g.numberOfContours <= 0:
        return []
    coords, ends, _ = g.getCoordinates(glyf)
    out, s = [], 0
    for e in ends:
        out.append([tuple(p) for p in coords[s:e + 1]])
        s = e + 1
    return out


def rows_to_rects(rows, top):
    rects = []
    for i, row in enumerate(rows):
        y = (top - i) * PX
        x = 0
        while x < len(row):
            if row[x] != "#":
                x += 1
                continue
            x0 = x
            while x < len(row) and row[x] == "#":
                x += 1
            rects.append((x0 * PX, y, x * PX, y + PX))
    return rects


def main():
    body = TTFont(BODY)
    cmap = body.getBestCmap()
    order = [".notdef"]
    glyphs, metrics, mapping = {}, {}, {}
    empty = TTGlyphPen(None)
    glyphs[".notdef"] = empty.glyph()
    metrics[".notdef"] = (800, 0)
    for cp, base, accent in codepoints():
        name = "uni%04X" % cp
        pen = TTGlyphPen(None)
        parts = contours(body, cmap[ord(base)])
        if accent == "dotless":
            parts = [c for c in parts if min(y for _, y in c) < 5 * PX]
        for c in parts:
            pen.moveTo(c[0])
            for p in c[1:]:
                pen.lineTo(p)
            pen.closePath()
        if accent == "cedilla":
            rects = rows_to_rects(CEDILLA, -1)
        elif accent != "dotless":
            rects = rows_to_rects(ACCENTS[accent], UPPER if base.isupper() else LOWER)
        else:
            rects = []
        for x0, y0, x1, y1 in rects:  # clockwise, as TrueType's outer contours
            pen.moveTo((x0, y0))
            pen.lineTo((x0, y1))
            pen.lineTo((x1, y1))
            pen.lineTo((x1, y0))
            pen.closePath()
        order.append(name)
        glyphs[name] = pen.glyph()
        metrics[name] = (800, 0)
        mapping[cp] = name

    fb = FontBuilder(1200, isTTF=True)
    fb.setupGlyphOrder(order)
    fb.setupCharacterMap(mapping)
    fb.setupGlyf(glyphs)
    for n, g in glyphs.items():
        g.recalcBounds(fb.font["glyf"])
        metrics[n] = (800, g.xMin if hasattr(g, "xMin") else 0)
    fb.setupHorizontalMetrics(metrics)
    fb.setupHorizontalHeader(ascent=1200, descent=0)
    fb.setupNameTable({
        "familyName": "x8y12pxTheStrongGamer Latin",
        "styleName": "Regular",
        "copyright": "Copyright (c) 2018, hicc. Accented Latin letters made from its glyphs for langlike.",
    })
    fb.setupOS2(sTypoAscender=1200, sTypoDescender=0, usWinAscent=1200, usWinDescent=100)
    fb.setupPost()
    fb.font["head"].created = fb.font["head"].modified = 0
    fb.save(OUT)


if __name__ == "__main__":
    main()
