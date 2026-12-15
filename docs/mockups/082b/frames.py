#!/usr/bin/env python3
"""Draw the 082b mockup's storyboard frames and stills as SVG, from the captured tabloio sessions.

Throwaway scaffolding: it stands in for VHS 2, which is not installed, and claims nothing about how VHS draws.
It places each run of text on its terminal cell, two cells for an East Asian wide character, so the tables
stay aligned in any viewer. Run it from anywhere; it writes beside itself:

    python3 docs/mockups/082b/frames.py
"""

import math
import os
import unicodedata
from xml.sax.saxutils import escape

HERE = os.path.dirname(os.path.abspath(__file__))

# The frame: 1920x1080; the terminal above the caption strip's place (fcb6 D4: strip at y 820, 260 high).
W, H = 1920, 1080
STRIP_Y = 820
PAD = 48
FONT = 26
CELL_W = FONT * 0.602          # DejaVu Sans Mono's advance
LINE_H = FONT * 1.2
MONO = "DejaVu Sans Mono, Menlo, Consolas, monospace"
SANS = "DejaVu Sans, Helvetica, Arial, sans-serif"

# Placeholder theme colours, pending a214.
BG = "#161b24"
FG = "#e6e9ef"
DIM = "#8a93a6"
PROMPT = "#7fd1b9"
CMD = "#ffffff"
STRIP_BG = "#11151d"
STRIP_FG = "#c9d1e0"
NOTE = "#c2185b"

# The narration of the queue scene, its measured length (Piper, en_US-bryce-medium) and its cues.
NARRATION = ("Ask what to do next, and [[queue]] tabloio answers from the files and the history: "
             "a gateway to define, a board to reaffirm, and work that waits. "
             "[[task]] The sensor board's own view says why: its barometer chips are on backorder.")
NARRATION_S = 15.418
PAD_S = 0.6
TYPING = 0.045
BEFORE_ENTER = 0.3


def ceil30(t):
    return math.ceil(t * 30 - 1e-9) / 30


def words():
    return NARRATION.split()


def cue_times():
    spoken = [w for w in words() if not w.startswith("[[")]
    out, n = {}, 0
    for w in words():
        if w.startswith("[["):
            out[w.strip("[]")] = ceil30(NARRATION_S * n / len(spoken))
        else:
            n += 1
    return out


def caption():
    return " ".join(w for w in words() if not w.startswith("[["))


def cells(ch):
    return 2 if unicodedata.east_asian_width(ch) in ("W", "F") else 1


def runs(text, x0, cell_w):
    """Split a line into tspans that each start on their own cell: at a wide character, after one, and at
    each table border, so a viewer's fallback fonts cannot push the columns out of line."""
    out, cur, start, col, prev_wide = [], "", 0, 0, False
    for ch in text:
        wide = cells(ch) == 2
        if cur and (wide or prev_wide or ch in "│┼┤├┬┴┐┘"):
            out.append((start, cur))
            cur, start = "", col
        cur += ch
        col += cells(ch)
        prev_wide = wide
    if cur:
        out.append((start, cur))
    return "".join(f'<tspan x="{x0 + c * cell_w:.0f}">{escape(s)}</tspan>' for c, s in out)


def term_line(x0, y, text, colour, weight="normal", size=FONT, cell_w=CELL_W):
    if not text.strip():
        return ""
    return (f'<text y="{y:.0f}" fill="{colour}" font-family="{MONO}" font-size="{size}" '
            f'font-weight="{weight}" xml:space="preserve">{runs(text, x0, cell_w)}</text>')


def colour_of(line):
    if line.startswith("$ "):
        return CMD
    if line and line[0] in "┌├│└":
        return FG
    if line.startswith("Command:") or line.startswith("Legend:") or line.startswith("*"):
        return DIM
    return FG


def terminal(lines, x0, y0, w, h, cursor=True):
    """Draw the last rows of the screen buffer `lines` in a terminal box."""
    rows = int((h - 2 * PAD) // LINE_H)
    shown = lines[-rows:]
    out = [f'<rect x="{x0}" y="{y0}" width="{w}" height="{h}" fill="{BG}"/>']
    for i, line in enumerate(shown):
        y = y0 + PAD + (i + 1) * LINE_H - 7
        if line.startswith("$ "):
            out.append(term_line(x0 + PAD, y, "$", PROMPT, "bold"))
            out.append(term_line(x0 + PAD + 2 * CELL_W, y, line[2:], CMD, "bold"))
        else:
            out.append(term_line(x0 + PAD, y, line, colour_of(line)))
    if cursor and shown:
        last = shown[-1]
        cx = x0 + PAD + sum(cells(c) for c in last) * CELL_W
        cy = y0 + PAD + (len(shown) - 1) * LINE_H + 4
        out.append(f'<rect x="{cx:.0f}" y="{cy:.0f}" width="{CELL_W:.0f}" height="{LINE_H - 4:.0f}" fill="{PROMPT}"/>')
    hidden = len(lines) - len(shown)
    return "\n".join(out), rows, hidden


def wrap(text, width_px, size):
    """Wrap Sans text by an estimated advance of 0.55 em; the real cut measures (fcb6 D5)."""
    per = int(width_px // (size * 0.55))
    lines, cur = [], ""
    for w in text.split():
        if len(cur) + 1 + len(w) > per and cur:
            lines.append(cur)
            cur = w
        else:
            cur = (cur + " " + w).strip()
    lines.append(cur)
    return lines


def strip(y0=STRIP_Y):
    out = [f'<rect x="0" y="{y0}" width="{W}" height="{H - y0}" fill="{STRIP_BG}"/>']
    for i, line in enumerate(wrap(caption(), 1800, 34)[:4]):
        out.append(f'<text x="60" y="{y0 + 30 + 34 + i * 46}" fill="{STRIP_FG}" font-family="{SANS}" '
                   f'font-size="34">{escape(line)}</text>')
    return "\n".join(out)


def svg(body, note, height=H):
    top = 56 if note else 0
    head = (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 {-top} {W} {height + top}" '
            f'width="960" height="{(height + top) // 2}">')
    n = ""
    if note:
        n = (f'<rect x="0" y="{-top}" width="{W}" height="{top}" fill="#ffffff"/>'
             f'<text x="8" y="-16" fill="{NOTE}" font-family="{SANS}" font-size="30">{escape(note)}</text>')
    return f'{head}\n{n}\n{body}\n</svg>\n'


def read(name):
    with open(os.path.join(HERE, name), encoding="utf-8") as f:
        return f.read().rstrip("\n").split("\n")


def write(name, text):
    with open(os.path.join(HERE, name), "w", encoding="utf-8") as f:
        f.write(text)


def storyboard():
    cues = cue_times()
    before, after = read("session-before.txt"), read("session-after.txt")
    first = "tabloio queue --text --width 100"
    start1 = cues["queue"] - len(first) * TYPING - BEFORE_ENTER
    second = [i for i, l in enumerate(before) if l.startswith("$ ")][1]
    second_a = [i for i, l in enumerate(after) if l.startswith("$ ")][1]

    typed = int((1.5 - start1) / TYPING)
    frames = [
        ("frame-1.svg", "t 0.00 s: the first frame after the hidden setup", ["$ "]),
        ("frame-2.svg", f"t 1.50 s: step 1 types at 45 ms a character", ["$ " + first[:typed]]),
        ("frame-3.svg", f"t {cues['queue']:.2f} s: [[queue]] Enter; tabloio answers",
         before[:second] + ["$ "]),
        ("frame-4.svg", f"t {cues['task']:.2f} s: [[task]] Enter; the task's view, held to the end of the hold",
         before),
        ("frame-4-after.svg", f"t {cues['task']:.2f} s, regenerated after the subject moves: the narration no longer fits",
         after),
    ]
    for name, note, lines in frames:
        body, rows, hidden = terminal(lines, 0, 0, W, STRIP_Y)
        if hidden:
            note += f" ({hidden} rows scrolled off; {rows} rows show)"
        write(name, svg(body + "\n" + strip(), note))
    del second_a


def static():
    lines = read("session-before.txt")
    i = [k for k, l in enumerate(lines) if l.startswith("$ ")][1]
    out = lines[i:-1]

    # Sketch: fcb6's plain card (D4 colours), the captured text in Mono, no theme.
    size = 30
    body = [f'<rect width="{W}" height="{H}" fill="#1e2430"/>',
            f'<text x="60" y="80" fill="#8a93a6" font-family="{SANS}" font-size="30">task · terminal-static · sketch</text>']
    y = 110 + (680 - len(out) * (size + 12)) / 2
    for k, line in enumerate(out):
        body.append(term_line(60, y + (k + 1) * (size + 12), line, "#f2f2f2", size=size, cell_w=size * 0.602))
    body.append(f'<rect x="0" y="{STRIP_Y}" width="{W}" height="{H - STRIP_Y}" fill="{STRIP_BG}"/>')
    body.append(f'<text x="60" y="{STRIP_Y + 64}" fill="{STRIP_FG}" font-family="{SANS}" font-size="34">'
                'Each task has its own view: who carries it, where it stands, and why.</text>')
    write("static-sketch.svg", svg("\n".join(body), "terminal-static at sketch: fcb6's card, the captured text, no theme"))

    # Rendered: a themed window on the brand surface, a window bar, the captured text, a logo corner.
    wx, wy, ww = 200, 60, 1520
    wh = int(2 * PAD + 40 + len(out) * LINE_H)
    body = [f'<rect width="{W}" height="{H}" fill="#2a3242"/>',
            f'<rect x="{wx}" y="{wy}" width="{ww}" height="{wh}" rx="14" fill="{BG}"/>',
            f'<circle cx="{wx + 30}" cy="{wy + 24}" r="9" fill="#e06c75"/>',
            f'<circle cx="{wx + 58}" cy="{wy + 24}" r="9" fill="#e5c07b"/>',
            f'<circle cx="{wx + 86}" cy="{wy + 24}" r="9" fill="#7fd1b9"/>']
    for k, line in enumerate(out):
        y = wy + 40 + PAD + (k + 1) * LINE_H - 7
        if line.startswith("$ "):
            body.append(term_line(wx + PAD, y, "$", PROMPT, "bold"))
            body.append(term_line(wx + PAD + 2 * CELL_W, y, line[2:], CMD, "bold"))
        else:
            body.append(term_line(wx + PAD, y, line, colour_of(line)))
    body.append(f'<text x="1860" y="790" text-anchor="end" fill="#8a93a6" font-family="{SANS}" font-size="28" '
                'font-weight="bold">TABLEAUX</text>')
    body.append(f'<rect x="0" y="{STRIP_Y}" width="{W}" height="{H - STRIP_Y}" fill="{STRIP_BG}"/>')
    body.append(f'<text x="60" y="{STRIP_Y + 64}" fill="{STRIP_FG}" font-family="{SANS}" font-size="34">'
                'Each task has its own view: who carries it, where it stands, and why.</text>')
    write("static-rendered.svg", svg("\n".join(body), "terminal-static at rendered: placeholder theme (a214), window and logo corner"))


def geometry():
    lines = read("session-before.txt")
    second = [i for i, l in enumerate(lines) if l.startswith("$ ")][1]
    buf = lines[:second] + ["$ "]
    a, rows_a, hid_a = terminal(buf, 0, 0, W, H)
    b, rows_b, hid_b = terminal(buf, 0, 0, W, STRIP_Y)
    body = (f'<g>{a}\n{strip()}</g>'
            f'<g transform="translate({W + 80},0)">{b}\n{strip()}</g>'
            f'<text x="0" y="{H + 60}" fill="{NOTE}" font-family="{SANS}" font-size="40">(a) full height: {rows_a} rows, '
            f'the strip covers the last {int((H - STRIP_Y) // LINE_H)}</text>'
            f'<text x="{W + 80}" y="{H + 60}" fill="{NOTE}" font-family="{SANS}" font-size="40">(b) above the strip: '
            f'{rows_b} rows, {hid_b} scrolled off</text>')
    head = (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {2 * W + 80} {H + 90}" width="1000" '
            f'height="{int((H + 90) * 1000 / (2 * W + 80))}">')
    write("geometry.svg", head + "\n" + body + "\n</svg>\n")


def timeline():
    cues = cue_times()
    first, second = "tabloio queue --text --width 100", "tabloio task 9f31 --text --width 100"
    run = 0.1  # an assumed run time per command; tudeo cannot know it when it writes the tape
    s1 = cues["queue"] - len(first) * TYPING - BEFORE_ENTER
    e1 = cues["queue"]
    est = e1 + 3.0
    s2 = cues["task"] - len(second) * TYPING - BEFORE_ENTER - est
    t2_start = e1 + run + 3.0 + s2
    e2 = t2_start + len(second) * TYPING + BEFORE_ENTER
    video = e2 + run + 2.0
    hold = ceil30(max(video, NARRATION_S) + PAD_S)

    X0, SC = 220, 100  # px per second
    out = [f'<rect width="2200" height="560" fill="#ffffff"/>']

    def x(t):
        return X0 + t * SC

    def label(y, text):
        out.append(f'<text x="10" y="{y}" font-family="{SANS}" font-size="22" fill="#333">{escape(text)}</text>')

    def block(t0, t1, y, fill, text):
        out.append(f'<rect x="{x(t0):.0f}" y="{y}" width="{max(2, (t1 - t0) * SC):.0f}" height="44" fill="{fill}" '
                   f'stroke="#fff"/>')
        if (t1 - t0) * SC > 60:
            out.append(f'<text x="{x(t0) + 6:.0f}" y="{y + 29}" font-family="{SANS}" font-size="18" '
                       f'fill="#111">{escape(text)}</text>')

    for s in range(0, 18):
        out.append(f'<line x1="{x(s)}" y1="40" x2="{x(s)}" y2="470" stroke="#eee"/>')
        out.append(f'<text x="{x(s)}" y="30" font-family="{SANS}" font-size="18" fill="#666" '
                   f'text-anchor="middle">{s} s</text>')

    label(90, "narration words")
    spoken = [w for w in words() if not w.startswith("[[")]
    n = 0
    for w in words():
        if w.startswith("[["):
            continue
        t = NARRATION_S * n / len(spoken)
        out.append(f'<line x1="{x(t):.0f}" y1="70" x2="{x(t):.0f}" y2="100" stroke="#999"/>')
        n += 1
    block(0, NARRATION_S, 110, "#cfe3f7", f"synthetic narration {NARRATION_S:.2f} s, 39 spoken words")

    label(210, "tape steps")
    block(0, s1, 180, "#eeeeee", "sleep")
    block(s1, e1 - BEFORE_ENTER, 180, "#ffe7a8", "type step 1")
    block(e1, e1 + run, 180, "#f7b0b0", "")
    block(e1 + run, e1 + run + 3.0, 180, "#eeeeee", "wait 3s")
    block(e1 + run + 3.0, t2_start, 180, "#eeeeee", "sleep")
    block(t2_start, e2 - BEFORE_ENTER, 180, "#ffe7a8", "type step 3")
    block(e2, e2 + run, 180, "#f7b0b0", "")
    block(e2 + run, video, 180, "#eeeeee", "wait 2s")

    label(290, "video and hold")
    block(0, video, 260, "#c8ecd9", f"session video {video:.2f} s")
    block(video, hold, 260, "#e0e0e0", "last frame held")
    out.append(f'<text x="{x(hold) + 6:.0f}" y="{289}" font-family="{SANS}" font-size="18" fill="#111">'
               f'hold {hold:.2f} s</text>')

    for name, t in cues.items():
        out.append(f'<line x1="{x(t):.0f}" y1="60" x2="{x(t):.0f}" y2="330" stroke="{NOTE}" stroke-width="3"/>')
        out.append(f'<text x="{x(t) + 6:.0f}" y="350" font-family="{SANS}" font-size="20" fill="{NOTE}">'
                   f'[[{name}]] {t:.2f} s: Enter</text>')

    notes = [
        f"A cue's time is its word position over the narration's length (TQ5): [[queue]] after 6 of 39 words, [[task]] after 26.",
        f"tudeo writes Sleeps so each Enter lands on its cue; red marks a command's run time ({run:.1f} s assumed),",
        "which the tape cannot know, so a later Enter lands late by the sum of earlier run times, never early (M6).",
        f"The scene holds max(video, narration) + pad = {hold:.2f} s (fcb6 D6); the cut clones the last frame.",
    ]
    for k, t in enumerate(notes):
        out.append(f'<text x="10" y="{400 + k * 34}" font-family="{SANS}" font-size="20" fill="#333">{escape(t)}</text>')
    write("timeline.svg", '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 2200 560" width="1100" height="280">\n'
          + "\n".join(out) + "\n</svg>\n")


if __name__ == "__main__":
    storyboard()
    static()
    geometry()
    timeline()
