#!/usr/bin/env python3
"""Draw the 38b5 mockup's stills: text scenes at proxy, sketch and rendered fidelity, as SVG.

Scaffolding for the text scenes' mockup review, not the eventual renderer. It reads scenes.yaml and writes
1920x1080 frames under frames/ and review sheets beside this script. Text widths come from a rough table of
DejaVu Sans advances, so wrapping is approximate; the eventual renderer measures text (fcb6 D5). The rendered
frames use a neutral placeholder theme, since the theme schema belongs to a214, which has no design yet.

usage: stills.py [OUTDIR]     (default: this script's directory)
"""
import math, os, re, sys
import yaml

W, H, FPS = 1920, 1080, 30
FADE = 0.3            # seconds a fade reveal takes (M6)
WPS = 2.75            # assumed words a second of synthetic narration, for cue times only
FONT = "DejaVu Sans, Verdana, sans-serif"

# The proxy card of fcb6 D4, unchanged.
PROXY = dict(bg="#1e2430", fg="#f2f2f2", dim="#8a93a6", strip="#11151d", cap="#c9d1e0")

# Sketch: the layout and hierarchy in the proxy's colours, with no brand and a scene label (M2).
SKETCH = dict(name="sketch", surface="#1e2430", ink="#f2f2f2", muted="#8a93a6", emphasis="#b8c0cf",
              on_emphasis="#f2f2f2", section="#2b3344", rule="#4a5263", band="#11151d", band_op=1.0,
              cap="#c9d1e0", label=True, logo="outline")

# Rendered: a neutral placeholder theme standing in for a214's, in roles the text renderer would read.
RENDERED = dict(name="rendered", surface="#f4f3ef", ink="#1f2328", muted="#5f6670", emphasis="#2f5d8a",
                on_emphasis="#f4f3ef", section="#2f5d8a", rule="#c9ccd1", band="#1f2328", band_op=0.9,
                cap="#f4f3ef", label=False, logo="mark")

# The layout grid: 12 columns inside 120-pixel side margins, and a caption zone that D4's strip fills.
ML, MR, COLS, GUT = 120, 120, 12, 24
COLW = (W - ML - MR - (COLS - 1) * GUT) / COLS
TOP, CONTENT_TOP, CONTENT_BOTTOM, CITE_BASE, CAPTION_TOP = 72, 180, 700, 784, 820


def col(i):
    return ML + i * (COLW + GUT)


def span(n):
    return n * COLW + (n - 1) * GUT


# Rough DejaVu Sans advances in units of 2048 per em.
ADV = {" ": 651, ".": 651, ",": 651, ":": 690, ";": 690, "'": 563, "-": 739, "·": 651, "§": 1024, "@": 2048,
       "/": 690, "(": 799, ")": 799, "[": 799, "]": 799, "–": 1024, "—": 2048, "…": 2048, "?": 1087, "!": 821}
ADV.update(dict(zip("abcdefghijklmnopqrstuvwxyz",
                    [1255, 1300, 1126, 1300, 1260, 721, 1300, 1298, 569, 569, 1186, 569, 1995, 1298, 1253, 1300,
                     1300, 842, 1067, 803, 1298, 1212, 1675, 1212, 1212, 1075])))
ADV.update(dict(zip("ABCDEFGHIJKLMNOPQRSTUVWXYZ",
                    [1401, 1405, 1430, 1577, 1294, 1178, 1587, 1540, 604, 604, 1343, 1141, 1767, 1532, 1612, 1235,
                     1612, 1423, 1300, 1251, 1499, 1401, 2025, 1403, 1251, 1403])))


def width(text, size, bold=False):
    w = sum(ADV.get(c, 1303) for c in text) / 2048 * size
    return w * (1.09 if bold else 1.0)


def wrap(text, size, maxw, bold=False):
    lines, cur = [], ""
    for word in text.split():
        trial = (cur + " " + word).strip()
        if cur and width(trial, size, bold) > maxw:
            lines.append(cur)
            cur = word
        else:
            cur = trial
    return lines + ([cur] if cur else [])


def esc(s):
    return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


def text(x, y, s, size, fill, bold=False, anchor="start", opacity=1.0, italic=False):
    if opacity <= 0:
        return ""
    attrs = f'x="{x:.0f}" y="{y:.0f}" font-size="{size}" fill="{fill}"'
    if bold:
        attrs += ' font-weight="bold"'
    if italic:
        attrs += ' font-style="italic"'
    if anchor != "start":
        attrs += f' text-anchor="{anchor}"'
    if opacity < 1:
        attrs += f' opacity="{opacity:.2f}"'
    return f"<text {attrs}>{esc(s)}</text>"


def rect(x, y, w, h, fill, opacity=1.0, extra=""):
    if opacity <= 0:
        return ""
    op = f' opacity="{opacity:.2f}"' if opacity < 1 else ""
    return f'<rect x="{x:.0f}" y="{y:.0f}" width="{w:.0f}" height="{h:.0f}" fill="{fill}"{op} {extra}/>'


# Narration, captions and cue times (DESCRIPTION.md § 4.1, fcb6 D6).

def words(narration):
    return re.sub(r"\s+", " ", narration).strip().split(" ")


def caption(narration, markers):
    """The caption text: with [[cue]] markers at proxy fidelity (M3), without them above it (fcb6 A9)."""
    s = re.sub(r"\s+", " ", narration).strip()
    return s if markers else re.sub(r"\[\[[^\]]*\]\]\s*", "", s)


def duration(narration):
    spoken = [w for w in words(narration) if not w.startswith("[[")]
    return len(spoken) / WPS


def ceil30(t):
    return math.ceil(t * FPS - 1e-9) / FPS


def cue_times(narration):
    """Each cue's time, in proportion to the spoken words before it (TQ5)."""
    toks, n = words(narration), duration(narration)
    spoken = [w for w in toks if not w.startswith("[[")]
    times, s = {}, 0
    for w in toks:
        m = re.fullmatch(r"\[\[([^\]]+)\]\]", w)
        if m:
            times[m.group(1)] = ceil30(n * s / len(spoken))
        else:
            s += 1
    return times


def hold(narration, pad=0.6):
    return ceil30(duration(narration) + pad)


# The caption strip.

def strip(narration, style, markers):
    """D4's geometry; the colours are D4's at proxy and the theme's above it (fcb6 A9)."""
    lines = wrap(caption(narration, markers), 34, 1800)[:4]
    if style is PROXY:
        band, op, fill = PROXY["strip"], 1.0, PROXY["cap"]
    else:
        band, op, fill = style["band"], style["band_op"], style["cap"]
    out = [rect(0, CAPTION_TOP, W, H - CAPTION_TOP, band, op)]
    for i, line in enumerate(lines):
        out.append(text(60, 882 + i * 46, line, 34, fill))
    return out


# Proxy card: fcb6 D4 as the walking skeleton draws it.

def proxy(scene, captions=True):
    v = scene["visual"]
    paras = [v.get("heading", "")]
    if v.get("subheading"):
        paras += ["", v["subheading"]]
    for p in v.get("points", []):
        paras += ["", "•  " + (p["text"] if isinstance(p, dict) else p)]
    paras = [p for p in paras if p is not None]
    if paras and paras[0] == "":
        paras = paras[2:] if len(paras) > 1 and paras[1] == "" else paras[1:]
    size, lines = 64, []
    while True:
        lines = []
        for p in paras:
            lines += wrap(p, size, 1800) if p else [""]
        if len(lines) * (size + 12) <= 680 or size <= 24:
            break
        size = int(size * 0.9)
    out = [rect(0, 0, W, H, PROXY["bg"]), text(60, 50 + 28, f"{scene['id']} · {scene['form']} · proxy", 30, PROXY["dim"])]
    pitch = size + 12
    y0 = 110 + (680 - len(lines) * pitch) / 2 + size * 0.85
    for i, line in enumerate(lines):
        out.append(text(W / 2, y0 + i * pitch, line, size, PROXY["fg"], anchor="middle"))
    if captions:
        out += strip(scene["narration"], PROXY, markers=True)
    return out


# Sketch and rendered frames: one layout per kind of page, styled by the fidelity's palette.

def logo(style, on_emphasis=False):
    x, y, s = W - MR - 64, TOP, 64
    if style["logo"] == "outline":
        return [f'<rect x="{x}" y="{y}" width="{s}" height="{s}" fill="none" stroke="{style["rule"]}" '
                f'stroke-width="3" stroke-dasharray="8 6"/>', text(x + s / 2, y + 40, "logo", 18, style["muted"], anchor="middle")]
    fg = style["on_emphasis"] if on_emphasis else style["emphasis"]
    bg = style["section"] if on_emphasis else style["surface"]
    return [rect(x, y, s, s, fg, extra='rx="10"'), f'<circle cx="{x + s / 2}" cy="{y + s / 2}" r="16" fill="{bg}"/>']


def label(scene, style, fill):
    if not style["label"]:
        return []
    return [text(ML, 48, f"{scene['id']} · {scene['form']} · sketch", 24, fill)]


def citation(scene, style, mode, fill, rulefill):
    cite = scene["visual"].get("cite")
    if not cite or mode == "none":
        return []
    src = {s["id"]: s for s in PIECE["sources"]}[cite["source"]]
    where = src["url"].removeprefix("https://") + " · " + cite["path"]
    if cite.get("anchor"):
        where += " § " + cite["anchor"].replace("-", " ").capitalize()
    if mode == "commit":
        where += f" @ {src['commit']}"
    return [rect(ML, CITE_BASE - 46, 80, 3, rulefill),
            text(ML, CITE_BASE, "SOURCE", 22, fill, bold=True),
            text(ML + 120, CITE_BASE, where, 28, fill)]


def reveal_opacity(point_cues, times, t, mode):
    """Opacity of each point at time t: shown from the start without a cue, else per the reveal mode (M6)."""
    ops = []
    starts = [times.get(c, 0.0) if c else 0.0 for c in point_cues]
    for i, c in enumerate(point_cues):
        if t is None or not c:
            ops.append(1.0)
            continue
        tc = starts[i]
        if mode == "appear":
            op = 1.0 if t >= tc else 0.0
        else:
            op = max(0.0, min(1.0, (t - tc) / FADE))
        if mode == "dim" and op > 0:
            later = [s for s in starts[i + 1:] if s <= t]
            if later:
                op = max(0.4, 1.0 - 0.6 * min(1.0, (t - later[0]) / FADE))
        ops.append(op)
    return ops


def frame(scene, style, t=None, captions=True, reveal="fade", cite="footer", reflow=False, strip_style=None):
    v, layout = scene["visual"], scene["visual"].get("layout", "point")
    section = layout == "section"
    bg = style["section"] if section else style["surface"]
    ink = style["on_emphasis"] if section else style["ink"]
    muted = style["on_emphasis"] if section else style["muted"]
    emph = style["on_emphasis"] if section else style["emphasis"]
    out = [rect(0, 0, W, H, bg)] + label(scene, style, muted) + logo(style, on_emphasis=section)
    shift = 130 if reflow else 0          # M4 (b): with captions off, content centres in the full height
    if layout == "title":
        head = wrap(v["heading"], 120, span(12), bold=True)
        y = 300 + shift
        out.append(rect(ML, y, 160, 10, emph))
        out.append(text(ML, y + 80, v.get("kicker", "").upper(), 34, emph, bold=True))
        y += 80 + 150
        for line in head:
            out.append(text(ML - 6, y, line, 120, ink, bold=True))
            y += 136
        if v.get("subheading"):
            out.append(text(ML, y - 136 + 90, v["subheading"], 48, muted))
    elif layout == "section":
        sub = wrap(v.get("subheading", ""), 44, span(9)) if v.get("subheading") else []
        top = 330 + shift
        bottom = top + 70 + 130 + len(sub) * 60
        out.append(rect(ML, top, 10, bottom - top, emph))
        x = ML + 50
        out.append(text(x, top + 40, v.get("kicker", "").upper(), 34, ink, bold=True, opacity=0.75))
        out.append(text(x - 4, top + 170, v["heading"], 104, ink, bold=True))
        for i, line in enumerate(sub):
            out.append(text(x, top + 250 + i * 60, line, 44, ink, opacity=0.85))
    else:
        pts = [p if isinstance(p, dict) else {"text": p} for p in v.get("points", [])]
        times = cue_times(scene["narration"])
        ops = reveal_opacity([p.get("cue") for p in pts], times, t, reveal)
        y = CONTENT_TOP + 20 + shift
        if v.get("kicker"):
            out.append(text(ML, y, v["kicker"].upper(), 30, emph, bold=True))
            y += 70
        if v.get("heading"):
            y += 60
            out.append(text(ML - 4, y, v["heading"], 80, ink, bold=True))
            y += 70
        if len(pts) == 1:                     # one point: a statement, set large beside a rule
            lines = wrap(pts[0]["text"], 72, span(10) - 50, bold=True)
            block = len(lines) * 92
            y0 = max(y + 40, (CONTENT_TOP + CONTENT_BOTTOM) / 2 - block / 2 + shift)
            out.append(rect(ML, y0, 10, block + 10, emph))
            for i, line in enumerate(lines):
                out.append(text(ML + 50, y0 + 70 + i * 92, line, 72, ink, bold=True, opacity=ops[0]))
        else:                                 # several points: a list, laid out at its final state, never reflowed
            y += 60
            for i, p in enumerate(pts):
                yy = y + 50 + i * 108
                out.append(rect(ML + 4, yy - 40, 26, 26, emph, ops[i]))
                out.append(text(ML + 64, yy, p["text"], 64, ink, opacity=ops[i]))
                if cite == "per-point" and p.get("cite"):
                    out.append(text(ML + 64 + width(p["text"], 64) + 8, yy - 30, str(i + 1), 34, emph, opacity=ops[i]))
        cb = CITE_BASE + (236 if reflow else 0)
        if cite == "per-point":
            for i, p in enumerate(x for x in pts if x.get("cite")):
                out.append(text(ML, cb - 34 * (len(pts) - 1 - i), f"{i + 1}  {p['cite']}", 26, muted))
        else:
            saved = CITE_BASE
            out += [s.replace(f'y="{saved}"', f'y="{cb}"').replace(f'y="{saved - 46}"', f'y="{cb - 46}"')
                    for s in citation(scene, style, cite, muted, style["rule"] if not section else muted)]
    if captions:
        out += strip(scene["narration"], strip_style or style, markers=False)
    return out


# SVG documents and review sheets.

def doc(body, w=W, h=H, title=""):
    t = f"<title>{esc(title)}</title>" if title else ""
    return (f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" '
            f'font-family="{FONT}">{t}\n' + "\n".join(b for b in body if b) + "\n</svg>\n")


def sheet(title, panels, cols, scale=0.5, note=""):
    """Panels of (caption, body) laid out in a grid, each a 1920x1080 frame drawn at the given scale."""
    pw, ph, gap, head, cap = W * scale, H * scale, 40, 110, 56
    rows = math.ceil(len(panels) / cols)
    sw = cols * pw + (cols + 1) * gap
    sh = head + rows * (ph + cap + gap) + gap + (50 if note else 0)
    out = [rect(0, 0, sw, sh, "#ffffff"), text(gap, 64, title, 40, "#1f2328", bold=True)]
    for i, (capn, body) in enumerate(panels):
        r, c = divmod(i, cols)
        x, y = gap + c * (pw + gap), head + r * (ph + cap + gap)
        out.append(text(x, y + 36, capn, 28, "#3a3f47"))
        out.append(f'<g transform="translate({x:.0f} {y + cap:.0f}) scale({scale})">')
        out += body
        out.append("</g>")
        out.append(f'<rect x="{x:.0f}" y="{y + cap:.0f}" width="{pw:.0f}" height="{ph:.0f}" fill="none" stroke="#9aa0a8" stroke-width="2"/>')
    if note:
        out.append(text(gap, sh - 30, note, 24, "#5f6670"))
    return doc(out, sw, sh, title)


def grid():
    """The layout grid of the sketch and rendered frames."""
    a = "#c2185b"
    out = [rect(0, 0, W, H, "#f4f3ef")]
    for i in range(COLS):
        out.append(rect(col(i), 0, COLW, CAPTION_TOP, "#2f5d8a", 0.08))
    for y, h, name in [(0, TOP, "label row (sketch only): 0–72"), (TOP, 64, "top band: kicker row, logo at right: 72–136"),
                       (CONTENT_TOP, CONTENT_BOTTOM - CONTENT_TOP, "content zone: 180–700"),
                       (CITE_BASE - 46, 62, "citation line: baseline 784"),
                       (CAPTION_TOP, H - CAPTION_TOP, "caption zone, reserved at every captions setting: 820–1080 (fcb6 D4 strip)")]:
        out.append(f'<rect x="{ML}" y="{y}" width="{W - ML - MR}" height="{h}" fill="none" stroke="{a}" stroke-width="2"/>')
        out.append(text(ML + 12, y + 30, name, 24, a))
    out.append(rect(0, CAPTION_TOP, W, H - CAPTION_TOP, "#1f2328", 0.12))
    out.append(f'<rect x="{W - MR - 64}" y="{TOP}" width="64" height="64" fill="none" stroke="{a}" stroke-width="2"/>')
    out.append(text(W - MR - 76, TOP + 40, "logo 64", 22, a, anchor="end"))
    for x in (ML, W - MR):
        out.append(f'<line x1="{x}" y1="0" x2="{x}" y2="{H}" stroke="{a}" stroke-width="2"/>')
    out.append(text(ML + 8, 560, f"12 columns of {COLW:.0f} px, gutters 24 px, side margins 120 px (6.25%)", 26, a))
    out.append(text(ML + 8, 600, "title heading: columns 1–12; statement: columns 1–10 beside a 10 px rule; caption text: 60–1860", 26, a))
    return doc(out, title="38b5 layout grid")


def typescale():
    rows = [("Display", "title heading", 120, True, "A plan that lives in Git"),
            ("Section", "section heading", 104, True, "Authority"),
            ("Statement", "a single point", 72, True, "A commit authorises"),
            ("Heading", "point list heading", 80, True, "One repository"),
            ("Point", "list item", 64, False, "One set of branches"),
            ("Subheading", "title, section", 48, False, "Part 1"),
            ("Kicker", "above a heading, capitals", 34, True, "TABLEAUX FOR PRACTITIONERS"),
            ("Caption", "fcb6 D4, fixed", 34, False, "The plan and the work then share one history"),
            ("Citation", "source line", 28, False, "github.com/nbyoung/tableaux · README.md"),
            ("Label", "sketch only", 24, False, "authorises · text · sketch")]
    out = [rect(0, 0, W, H, "#f4f3ef"), text(ML, 80, "Typographic hierarchy (placeholder theme: DejaVu Sans; a214 supplies the brand's faces)", 30, "#5f6670")]
    y = 110
    for name, role, size, bold, sample in rows:
        y += max(size * 1.15, 70)
        out.append(text(ML, y, name, 26, "#2f5d8a", bold=True))
        out.append(text(ML, y + 30, f"{size} px · {role}", 20, "#5f6670"))
        out.append(text(ML + 330, y, sample, size, "#1f2328", bold=bold))
    return doc(out, title="38b5 typographic hierarchy")


def main():
    global PIECE
    here = os.path.dirname(os.path.abspath(__file__))
    outdir = sys.argv[1] if len(sys.argv) > 1 else here
    PIECE = yaml.safe_load(open(os.path.join(here, "scenes.yaml")))
    scenes = {s["id"]: s for s in PIECE["scenes"]}
    fdir = os.path.join(outdir, "frames")
    os.makedirs(fdir, exist_ok=True)

    def write(name, content):
        with open(os.path.join(outdir, name), "w") as f:
            f.write(content)

    write("grid.svg", grid())
    write("type.svg", typescale())

    # Each scene at the three fidelities, captions on (auto, synthetic narration), reveals at their final state.
    for sid, s in scenes.items():
        fr = {"proxy": proxy(s), "sketch": frame(s, SKETCH), "rendered": frame(s, RENDERED)}
        for fid, body in fr.items():
            write(f"frames/{sid}-{fid}.svg", doc(body, title=f"{sid} at {fid}"))
        write(f"ladder-{sid}.svg", sheet(f"{sid}: proxy, sketch and rendered (placeholder theme), captions auto",
                                         [(f"proxy (fcb6 D4)", fr["proxy"]), ("sketch", fr["sketch"]),
                                          ("rendered, placeholder theme", fr["rendered"])], cols=3))

    # The reveal: frames of one-history at moments around its cues (M5, M6).
    s = scenes["one-history"]
    times = cue_times(s["narration"])
    hd = hold(s["narration"])
    th, tb, ti = times["history"], times["branches"], times["identities"]
    moments = [0.0, th + FADE / 2, tb + FADE, ti + FADE / 3, hd - 1 / FPS]
    film = [(f"t = {t:.2f} s" + ("  (hold ends)" if t > ti + 1 else ""), frame(s, RENDERED, t=t)) for t in moments]
    note = (f"Cues by word position (TQ5), assuming {WPS} words a second: [[history]] {th:.2f} s, [[branches]] {tb:.2f} s, "
            f"[[identities]] {ti:.2f} s; hold {hd:.2f} s with the 0.6 s pad. Fades take {FADE} s ({int(FADE * FPS)} frames).")
    write("reveal.svg", sheet("one-history: a fade reveal at each cue, rendered", film, cols=5, scale=0.3, note=note))
    tm = ti + FADE / 2
    write("reveal-styles.svg", sheet(f"Reveal styles at t = {tm:.2f} s, mid-way through the third reveal (M6)",
                                     [("(a) appear at the cue", frame(s, RENDERED, t=tm, reveal="appear")),
                                      ("(b) fade over 0.3 s", frame(s, RENDERED, t=tm, reveal="fade")),
                                      ("(c) fade, and dim the earlier points", frame(s, RENDERED, t=tm, reveal="dim")),
                                      ("proxy: every point from the start (M3)", proxy(s))], cols=2))

    # Captions over a styled card (M4).
    p = scenes["authorises"]
    write("captions.svg", sheet("authorises, rendered: the caption over a styled card (M4, fcb6 D14, A9)",
                                [("(a) captions on: theme-styled strip in D4's geometry", frame(p, RENDERED)),
                                 ("(a) captions on: D4's strip as the skeleton draws it", frame(p, RENDERED, strip_style=PROXY)),
                                 ("(a) captions off: the zone stays empty, the layout holds", frame(p, RENDERED, captions=False)),
                                 ("(b) captions off: the content re-centres in the full frame", frame(p, RENDERED, captions=False, reflow=True))],
                                cols=2))

    # How a cited point shows its citation (M3).
    listed = dict(s, visual=dict(s["visual"], points=[
        {"text": "One history", "cite": "github.com/nbyoung/tableaux · README.md"},
        {"text": "One set of branches", "cite": "github.com/nbyoung/tableaux · README.md"},
        {"text": "One set of identities", "cite": "github.com/nbyoung/tableaux · SYNTAX.md"}]))
    write("citation.svg", sheet("authorises, rendered: how a point shows its source (M3)",
                                [("(a) a source line: repository, path and anchor", frame(p, RENDERED)),
                                 ("(b) the source line with the cited commit", frame(p, RENDERED, cite="commit")),
                                 ("(c) a numbered source per point, on a list", frame(listed, RENDERED, cite="per-point")),
                                 ("(d) no source on screen; the YAML keeps it for the audit", frame(p, RENDERED, cite="none"))],
                                cols=2))


if __name__ == "__main__":
    main()
