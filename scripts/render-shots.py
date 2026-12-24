#!/usr/bin/env python3
"""Turn captured terminal screens (*.ansi) into the README's PNG images.

usage: scripts/render-shots.py <ansi-folder> <png-folder>

Each screen is drawn in a dark terminal window titled after its file name ("5-steelgate-setup.ansi"
gets "steelgate setup"), photographed with headless Chrome and cropped to the window. Needs Google
Chrome or Chromium (set CHROME to its path if it is not found) and Pillow. scripts/screenshots.sh
runs the whole pipeline.
"""
import html
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import unicodedata

from PIL import Image, ImageChops

BASE16 = ["#000000", "#cd3131", "#0dbc79", "#e5e510", "#2472c8", "#bc3fbc", "#11a8cd", "#e5e5e5",
          "#666666", "#f14c4c", "#23d18b", "#f5f543", "#3b8eea", "#d670d6", "#29b8db", "#ffffff"]


def colour256(n):
    if n < 16:
        return BASE16[n]
    if n < 232:
        n -= 16
        steps = [0, 95, 135, 175, 215, 255]
        return "#%02x%02x%02x" % (steps[n // 36], steps[(n // 6) % 6], steps[n % 6])
    grey = 8 + (n - 232) * 10
    return "#%02x%02x%02x" % (grey, grey, grey)


def escape(text):
    # Terminals give wide characters (emoji) two columns, and so must the image, or borders drift.
    out = []
    for ch in text:
        if ch in "\ufe0f\u200d":
            continue
        if unicodedata.east_asian_width(ch) in ("W", "F"):
            out.append('<span style="display:inline-block;width:2ch;text-align:center">%s</span>' % html.escape(ch))
        else:
            out.append(html.escape(ch))
    return "".join(out)


def to_html(text):
    out, fg, bg, bold, faint, pos = [], None, None, False, False, 0
    text = re.sub(r"\x1b\[\?[0-9;]*[a-zA-Z]", "", text)
    for m in re.finditer(r"\x1b\[([0-9;]*)m", text):
        seg = text[pos:m.start()]
        pos = m.end()
        if seg:
            style = []
            if fg:
                style.append("color:" + fg)
            if bg:
                style.append("background:" + bg)
            if bold:
                style.append("font-weight:700")
            if faint:
                style.append("opacity:.6")
            out.append('<span style="%s">%s</span>' % (";".join(style), escape(seg)) if style else escape(seg))
        codes = [int(c) for c in m.group(1).split(";") if c] or [0]
        i = 0
        while i < len(codes):
            c = codes[i]
            if c == 0:
                fg = bg = None
                bold = faint = False
            elif c == 1:
                bold = True
            elif c == 2:
                faint = True
            elif c == 22:
                bold = faint = False
            elif c == 39:
                fg = None
            elif c == 49:
                bg = None
            elif c in (38, 48) and i + 1 < len(codes):
                if codes[i + 1] == 5:
                    colour = colour256(codes[i + 2])
                    i += 2
                else:
                    colour = "#%02x%02x%02x" % tuple(codes[i + 2:i + 5])
                    i += 4
                if c == 38:
                    fg = colour
                else:
                    bg = colour
            i += 1
    out.append(escape(text[pos:]))
    return "".join(out)


PAGE = """<html><head><meta charset="utf-8"><style>
body{margin:0;background:#0d1117}
.win{display:inline-block;margin:24px;border-radius:12px;background:#0b0f19;box-shadow:0 12px 40px rgba(0,0,0,.55);border:1px solid #1f2937;overflow:hidden}
.bar{height:30px;background:#111827;display:flex;align-items:center;padding:0 12px;gap:8px}
.dot{width:12px;height:12px;border-radius:50%%}
.title{color:#6b7280;font:12px -apple-system,Segoe UI,sans-serif;margin-left:10px}
pre{margin:0;padding:16px 22px 20px;color:#e5e7eb;font:14px/1.22 "SF Mono",Menlo,Consolas,monospace;white-space:pre}
</style></head><body><div class="win"><div class="bar"><span class="dot" style="background:#ff5f57"></span><span class="dot" style="background:#febc2e"></span><span class="dot" style="background:#28c840"></span><span class="title">%s</span></div><pre>%s</pre></div></body></html>"""


def chrome():
    for candidate in (os.environ.get("CHROME"), "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
                      shutil.which("google-chrome"), shutil.which("chromium"), shutil.which("chromium-browser")):
        if candidate and os.path.exists(candidate):
            return candidate
    sys.exit("render-shots: Chrome or Chromium not found; set CHROME to its path")


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    src, dst = pathlib.Path(sys.argv[1]), pathlib.Path(sys.argv[2])
    dst.mkdir(parents=True, exist_ok=True)
    browser = chrome()
    with tempfile.TemporaryDirectory() as tmp:
        for f in sorted(src.glob("*.ansi")):
            title = f.stem.split("-", 1)[-1].replace("-", " ")
            page = pathlib.Path(tmp) / (f.stem + ".html")
            page.write_text(PAGE % (html.escape(title), to_html(f.read_text(errors="replace"))), encoding="utf-8")
            shot = pathlib.Path(tmp) / (f.stem + ".png")
            subprocess.run([browser, "--headless=new", "--disable-gpu", "--hide-scrollbars", "--force-device-scale-factor=1",
                            "--window-size=1600,1500", "--user-data-dir=" + str(pathlib.Path(tmp) / "profile"),
                            "--screenshot=" + str(shot), page.as_uri()], check=True, capture_output=True)
            image = Image.open(shot).convert("RGB")
            background = Image.new("RGB", image.size, image.getpixel((0, 0)))
            box = ImageChops.difference(image, background).point(lambda v: 255 if v > 6 else 0).getbbox()
            if box:
                pad = 16
                box = (max(box[0] - pad, 0), max(box[1] - pad, 0), min(box[2] + pad, image.width), min(box[3] + pad, image.height))
                image = image.crop(box)
            image.save(dst / (f.stem + ".png"), optimize=True)
            print("wrote", dst / (f.stem + ".png"), "%dx%d" % image.size)


if __name__ == "__main__":
    main()
