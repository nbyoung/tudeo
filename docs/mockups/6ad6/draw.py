#!/usr/bin/env python3
"""Draws the 6ad6 mockup's SVG sketches: python3 draw.py <dir>. Throwaway scaffolding; it claims nothing."""
import sys
from xml.sax.saxutils import escape

OUT = sys.argv[1]

# tableaud's light palette (its tableaud.css)
BG, FG, MUTED, LINE, BAND, ACCENT, MARK = "#fcfcfa", "#1c1d1f", "#5d6066", "#d9d9d4", "#f1f1ec", "#1f5fa8", "#fff3c4"
# the proxy card's colours (fcb6 D4)
CARD, STRIP, STRIPTXT, HEAD = "#1e2430", "#11151d", "#c9d1e0", "#8a93a6"
SANS = "DejaVu Sans, Verdana, sans-serif"
MONO = "DejaVu Sans Mono, monospace"


def t(x, y, s, size=16, fill=FG, weight="normal", family=SANS, anchor="start", extra=""):
    return (f'<text x="{x}" y="{y}" font-family="{family}" font-size="{size}" fill="{fill}" '
            f'font-weight="{weight}" text-anchor="{anchor}"{extra}>{escape(s)}</text>')


def r(x, y, w, h, fill="none", stroke="none", sw=1, rx=0, extra=""):
    return (f'<rect x="{x}" y="{y}" width="{w}" height="{h}" fill="{fill}" stroke="{stroke}" '
            f'stroke-width="{sw}" rx="{rx}"{extra}/>')


def ln(x1, y1, x2, y2, stroke=LINE, sw=1, extra=""):
    return f'<line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="{stroke}" stroke-width="{sw}"{extra}/>'


NAV = ["Tableau", "My corner", "Queue", "Blockage", "Task", "Assignment", "Authority", "History", "Audit", "Gates"]
GATES = ["def", "mock", "func", "des", "impl", "unit", "int", "val", "rel"]
EXTRA = [
    ("f1a2", "Power supply", 1, False, 1, "nominal", ["ada", "ada", "ada", "ada", "ada", "ada", "ben"]),
    ("f3b7", "Mast and mounting", 1, False, 0, "nominal", ["ada", "ada", "ada", "ada", "ada", "ada", "ada", "ben"]),
    ("f6c9", "Calibration", 1, False, 0, "nominal", ["ada", "ada", "ada", "ada", "ada", "ada", "ada", "ben"]),
    ("f8d0", "Field trial", 1, False, 0, "nominal", ["ada", "ada", "ada", "ada", "ada", "ada", "ada", "ben"]),
]
ROWS = [
    ("4e2b", "Weather station", 0, True, 3, "nominal", ["ben", "ben", "ben", "ben", "ben"]),
    ("9f31", "Sensor board", 1, False, 1, "review", ["ada", "ada", "ada", "ada", "ada", "ada", "ben"]),
    ("a7c0", "Enclosure", 1, False, 2, "nominal", ["ada", "ada", "ada", "ada", "ben", "ben"]),
    ("c21d", "Firmware", 1, True, 0, "nominal", ["ada", "ada", "ada", "ada", "ada", "ada", "ada", "ben"]),
    ("d5e8", "Sampling loop", 2, False, 2, "blocked", ["ada", "ada", "ada", "ada", "ada", "ben"]),
    ("e90f", "Radio link", 2, False, 0, "nominal", ["ada", "ada", "ada", "ada", "ada", "ada", "ada", "ben"]),
]
VW, VH = 1536, 656  # the browser viewport in CSS pixels (scale 1.25 gives 1920x820)
L, RR = 208, 1328  # body content edges: max-width 72rem centred, 1rem padding


def frame_head(current, title, question):
    o = []
    x = L
    for n in NAV:
        cur = n == current
        o.append(t(x, 30, n, 16, FG if cur else ACCENT, "bold" if cur else "normal",
                   extra='' if cur else ' text-decoration="underline"'))
        x += len(n) * 9 + 22
    o.append(t(L, 56, "Demonstration · main at 4f2a9c1, 2026-12-11 · viewer ada@example.org, owner", 14, MUTED))
    o.append(ln(L, 70, RR, 70))
    o.append(t(L, 108, title, 24, FG, "bold"))
    o.append(t(L, 136, question, 16, MUTED))
    return o


def page_tableau(highlight=None, rows=None, vh=VH):
    rows = rows or ROWS
    o = [r(0, 0, VW, vh, BG)]
    o += frame_head("Tableau", "Global tableau", "How does the whole project stand?")
    o.append(t(L, 176, f"{len(rows)} of {len(rows)} tasks", 18, FG, "bold"))
    top, rh, tw = 192, 34, 330
    cw = (RR - L - tw) / len(GATES)
    o.append(r(L, top, RR - L, rh, BAND))
    o.append(t(L + 8, top + 22, "Task", 15, FG, "bold"))
    for i, g in enumerate(GATES):
        o.append(t(L + tw + cw * i + cw / 2, top + 22, g, 15, FG, "bold", anchor="middle"))
    o.append(ln(L, top + rh, RR, top + rh))
    for k, (tid, title, depth, parent, gate, state, later) in enumerate(rows):
        y = top + rh * (k + 1)
        if highlight == tid:
            o.append(r(L, y, RR - L, rh, MARK))
        o.append(t(L + 8 + depth * 18, y + 22, tid, 14, FG, family=MONO))
        o.append(t(L + 56 + depth * 18, y + 22, title, 15, FG, "bold" if parent else "normal"))
        cx = L + tw + cw * gate + cw / 2
        col = {"nominal": "#2f7d32", "review": "#b26a00", "blocked": "#b3261e"}[state]
        o.append(f'<circle cx="{cx - 26}" cy="{y + 17}" r="5" fill="{col}"/>')
        o.append(t(cx + 4, y + 22, state, 13, FG, anchor="middle"))
        for j, who in enumerate(later):
            if gate + 1 + j < len(GATES):
                o.append(t(L + tw + cw * (gate + 1 + j) + cw / 2, y + 22, who, 13, MUTED, anchor="middle"))
        o.append(ln(L, y + rh, RR, y + rh))
    yk = top + rh * (len(rows) + 1) + 34
    o.append(t(L, yk, "A row is a task, indented by depth, with a parent in bold. The cell at the gate a task passed", 15, FG))
    o.append(t(L, yk + 22, "last holds its state, and its reason when it has one. Each later cell says who works there.", 15, FG))
    return o


def page_task(scrolled=False):
    """The task view; scrolled, it starts 300 CSS pixels down, so the header is gone."""
    o = [r(0, 0, VW, VH, BG)]
    dy = -300 if scrolled else 0
    items = []  # (y, element)
    if not scrolled:
        items += [(30, e) for e in frame_head("Task", "Task definition", "What is this task and where does it stand?")]
    fields = [("id", "9f31"), ("title", "Sensor board"),
              ("description", "The PCB that carries the barometer, hygrometer and thermometer"),
              ("assignee", "ada@example.org"), ("parent", "4e2b Weather station, order 1"),
              ("status", "mockup · nominal · review, 2026-12-11")]
    y = 180
    for k, v in fields:
        items.append((y, t(L, y + dy, k, 16, MUTED)))
        items.append((y, t(L + 130, y + dy, v, 16, FG, family=MONO if k == "id" else SANS)))
        y += 28
    items.append((y + 24, t(L, y + 24 + dy, "Edges", 18, FG, "bold")))
    items.append((y + 54, t(L, y + 54 + dy, "requires a7c0 Enclosure from design to design: the board outline", 16, FG)))
    items.append((y + 82, t(L, y + 82 + dy, "unblocks d5e8 Sampling loop at function", 16, FG)))
    ye = y + 136
    items.append((ye, t(L, ye + dy, "Events", 18, FG, "bold")))
    ev = [("2026-12-11", "ada@example.org", "mockup · nominal · review", "The mockup awaits review"),
          ("2026-12-09", "ben@example.org", "authorised", "Authorise the sensor board"),
          ("2026-12-08", "ada@example.org", "defined · nominal", "Define the sensor board"),
          ("2026-12-02", "ben@example.org", "proposed", "Propose the sensor board"),
          ("2026-11-30", "ben@example.org", "parent 4e2b", "Start the weather station")]
    yy = ye + 14
    for d, who, st, subj in ev:
        items.append((yy, ln(L, yy + dy, RR, yy + dy)))
        items.append((yy + 24, t(L + 4, yy + 24 + dy, d, 15, MUTED, family=MONO)))
        items.append((yy + 24, t(L + 130, yy + 24 + dy, who, 15, FG)))
        items.append((yy + 24, t(L + 340, yy + 24 + dy, st, 15, FG)))
        items.append((yy + 24, t(L + 600, yy + 24 + dy, subj, 15, MUTED)))
        yy += 36
    items.append((yy, ln(L, yy + dy, RR, yy + dy)))
    o += [e for (yv, e) in items if 20 <= yv + dy <= VH]
    if scrolled:
        o.append(r(VW - 12, 330, 6, 260, "#b8b8b2", rx=3))
    return o


def gitk(step):
    """A gitk window as a WSLg window capture, in a 1920x1080 OBS canvas."""
    o = [r(0, 0, 1920, 1080, "#2b2b2b")]
    wx, wy, ww, wh = 120, 60, 1680, 960
    o.append(r(wx, wy, ww, wh, "#ececec", "#888", 2))
    o.append(r(wx, wy, ww, 40, "#d6d6d6"))
    o.append(t(wx + ww / 2, wy + 27, "gitk: demonstration", 20, "#222", anchor="middle"))
    commits = ["Record 9f31 at mockup", "Authorise the sensor board", "Define the sensor board",
               "Propose the sensor board", "Add the gates", "Start the plan"]
    authors = ["ada@example.org", "ben@example.org", "ada@example.org", "ben@example.org", "ben@example.org", "ben@example.org"]
    py = wy + 70
    for i, c in enumerate(commits):
        y = py + i * 34
        sel = (step >= 1 and i == 1)
        if sel:
            o.append(r(wx + 10, y - 22, ww - 20, 32, "#3874d8"))
        col = "#fff" if sel else "#111"
        o.append(f'<circle cx="{wx + 34}" cy="{y - 6}" r="7" fill="{"#fff" if sel else "#2a7"}" stroke="#222"/>')
        if i < len(commits) - 1:
            o.append(ln(wx + 34, y + 1, wx + 34, y + 21, "#222", 2))
        o.append(t(wx + 60, y, c, 20, col))
        o.append(t(wx + 900, y, authors[i], 20, col))
        o.append(t(wx + 1300, y, f"2026-12-{11 - i * 2:02d} 10:{12 + i:02d}", 20, col, family=MONO))
    o.append(ln(wx, wy + 290, wx + ww, wy + 290, "#999", 2))
    dy = wy + 330
    if step == 0:
        o.append(t(wx + 30, dy, "Author: ada@example.org", 20, "#333", family=MONO))
        o.append(t(wx + 30, dy + 30, "    Record 9f31 at mockup", 20, "#333", family=MONO))
    else:
        lines = [("Author: ben@example.org", "#333"), ("    Authorise the sensor board", "#333"), ("", "#333"),
                 ("--- a/.tableaux/tasks/9f31.yaml", "#333"), ("+++ b/.tableaux/tasks/9f31.yaml", "#333")]
        if step == 2:
            lines += [("@@ -1,5 +1,6 @@", "#7a4bb3"), (" title: Sensor board", "#333"),
                      ("-assignee: ben@example.org", "#c01c28"), ("+assignee: ada@example.org", "#26a269"),
                      ("+parent: { id: \"4e2b\", order: 1 }", "#26a269")]
        for i, (s, c) in enumerate(lines):
            o.append(t(wx + 30, dy + i * 30, s, 20, c, family=MONO))
    return o


def place(inner, sw, sh, x, y, w, h, bg=CARD):
    """Fit content of size sw x sh into the box, centred, on bg."""
    k = min(w / sw, h / sh)
    ox, oy = x + (w - sw * k) / 2, y + (h - sh * k) / 2
    return ([r(x, y, w, h, bg)] +
            [f'<g transform="translate({ox:.2f},{oy:.2f}) scale({k:.5f})">'] + inner + ['</g>'])


def cut_frame(inner, sw, sh, caption, framing="b", extra=None):
    """A 1920x1080 cut frame holding a capture and the caption strip (fcb6 D4, D6)."""
    o = [r(0, 0, 1920, 1080, CARD)]
    if framing == "a":
        o += place(inner, sw, sh, 0, 0, 1920, 1080)
    elif framing == "b":
        o += place(inner, sw, sh, 0, 0, 1920, 820)
    else:  # c: the proxy's body box below its header
        o.append(t(60, 80, "front-ends · screen-capture · sketch", 30, HEAD))
        o += place(inner, sw, sh, 60, 110, 1800, 680)
    if extra:
        o += extra
    if caption:
        o.append(r(0, 820, 1920, 260, STRIP, extra=' fill-opacity="0.94"' if framing == "a" else ""))
        for i, line in enumerate(caption):
            o.append(t(60, 885 + i * 46, line, 34, STRIPTXT))
    return o


CAPTION = ["The same views appear on the command line with tabloio, in a terminal with",
           "tablotui, and in a browser with tableaud. Its global tableau shows every task",
           "against the ladder of gates. One click opens a task's own view, down to the",
           "events that moved it."]


def svg(w, h, body, title):
    return (f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}">\n'
            f'<title>{escape(title)}</title>\n' + "\n".join(body) + "\n</svg>\n")


def thumb(frame, x, y, w):
    s = w / 1920
    return [f'<g transform="translate({x},{y}) scale({s:.5f})">'] + frame + ['</g>',
            r(x, y, w, 1080 * s, "none", "#444", 1)]


def cursor(x, y):
    # a click ring and arrow that the cut would overlay; dashed to mark it optional
    return [f'<circle cx="{x}" cy="{y}" r="34" fill="none" stroke="#e5484d" stroke-width="6" stroke-opacity="0.8"/>',
            f'<path d="M{x},{y} l0,52 l13,-13 l11,24 l9,-4 l-11,-23 l19,0 z" fill="#111" stroke="#fff" stroke-width="3"/>']


# ---------- still-sketch.svg: the sketch still, full size ----------
still = cut_frame(page_tableau(), VW, VH, CAPTION, "b")
open(f"{OUT}/still-sketch.svg", "w").write(svg(1920, 1080, still, "front-ends at sketch fidelity: one still screenshot above the caption strip"))

# ---------- framing.svg: M9's three options ----------
fb = [r(0, 0, 1880, 560, "#ffffff")]
fb.append(t(30, 44, "M9: how a capture sits in the 1920×1080 frame (the strip is fcb6 D4's caption strip)", 26, "#222", "bold"))
opts = [("a", "(a) fill the frame; the strip covers the page's foot", page_tableau(), 1920, 1080),
        ("b", "(b) fit above the strip; viewport 1536×656 at 1.25", page_tableau(), VW, VH),
        ("c", "(c) the proxy's body box, below its header", page_tableau(), VW, VH)]
for i, (k, label, inner, sw, sh) in enumerate(opts):
    x = 30 + i * 620
    if k == "a":
        # at (a) the browser captures a 1536x864 viewport at 1.25, so the page fills 1920x1080
        inner = page_tableau(rows=ROWS + EXTRA, vh=864)
        sw, sh = VW, 864
    fb += thumb(cut_frame(inner, sw, sh, CAPTION, k), x, 80, 580)
    fb.append(t(x, 80 + 326 + 34, label, 20, "#222"))
notes = ["(a) hides the lowest quarter of the page whenever the caption shows;",
         "(b) loses nothing and keeps one box whether or not the caption shows (D6);",
         "(c) keeps the proxy's header but shrinks the page to 83 % of its size at (b)."]
for i, n in enumerate(notes):
    fb.append(t(30, 490 + i * 26, n, 18, "#444"))
open(f"{OUT}/framing.svg", "w").write(svg(1880, 570, fb, "Three ways to frame a capture"))

# ---------- storyboard-browser.svg ----------
sb = [r(0, 0, 1880, 1820, "#ffffff")]
sb.append(t(30, 46, "Storyboard: scene front-ends, a scripted browser capture of tableaud serve (drawn; no browser ran)", 26, "#222", "bold"))
sb.append(t(30, 78, "tudeo capture takes three named stills; tudeo cut places each at its [[cue]] by word position (TQ5) and holds the last.", 19, "#444"))
frames = [
    ("0.0 s", "shot tableau", "open / ; shot tableau", cut_frame(page_tableau(), VW, VH, CAPTION)),
    ("11.9 s", "click ring (optional overlay)", "click a[href^=\"/task?task=9f31\"]",
     cut_frame(page_tableau("9f31"), VW, VH, CAPTION, extra=cursor(520, 352))),
    ("12.4 s", "[[task]]: shot task", "shot task", cut_frame(page_task(), VW, VH, CAPTION)),
    ("15.1 s", "[[events]]: shot events", "scroll #events ; shot events", cut_frame(page_task(True), VW, VH, CAPTION)),
]
for i, (tm, what, step, fr) in enumerate(frames):
    x = 30 + (i % 2) * 920
    yf = 110 + (i // 2) * 580
    sb += thumb(fr, x, yf, 880)
    sb.append(t(x, yf + 495 + 30, f"{i + 1}  {tm}  ·  {what}", 21, "#222", "bold"))
    sb.append(t(x, yf + 495 + 58, step, 19, "#555", family=MONO))
# the timeline
y0, x0, x1, total = 1340, 80, 1800, 18.4
def X(s): return x0 + (x1 - x0) * s / total
sb.append(t(30, 1290, "The hold: narration 17.8 s plus the 0.6 s pad (M2); stills cross-fade in 0.3 s at their cues", 20, "#222", "bold"))
blocks = [(0, 12.4, "tableau", "#dbe7f5"), (12.4, 15.1, "task", "#e6dcf2"), (15.1, 18.4, "events", "#dcefe0")]
for a, b, n, c in blocks:
    sb.append(r(X(a), y0, X(b) - X(a), 54, c, "#666"))
    sb.append(t((X(a) + X(b)) / 2, y0 + 34, f"still: {n}", 19, "#222", anchor="middle"))
sb.append(r(X(11.9), y0 - 8, X(12.4) - X(11.9), 70, "none", "#e5484d", 2, extra=' stroke-dasharray="6 4"'))
sb.append(t(X(11.9) - 6, y0 - 14, "click ring", 15, "#e5484d", anchor="end"))
sb.append(r(X(0), y0 + 70, X(17.8) - X(0), 40, "#f4f4f4", "#999"))
sb.append(r(X(17.8), y0 + 70, X(18.4) - X(17.8), 40, "#eeeeee", "#999", extra=' stroke-dasharray="4 3"'))
sb.append(t(X(0) + 10, y0 + 96, "narration (Piper)", 17, "#444"))
sb.append(t(X(18.4) + 8, y0 + 96, "pad", 15, "#666"))
for s, n in [(8.1, "[[tableau]]"), (12.4, "[[task]]"), (15.1, "[[events]]")]:
    sb.append(ln(X(s), y0 + 64, X(s), y0 + 118, "#b26a00", 2))
    sb.append(t(X(s), y0 + 138, n, 16, "#b26a00", anchor="middle"))
for s in range(0, 19, 2):
    sb.append(ln(X(s), y0 + 150, X(s), y0 + 158, "#999"))
    sb.append(t(X(s), y0 + 176, f"{s} s", 14, "#777", anchor="middle"))
sb.append(t(30, y0 + 224, "Notes", 20, "#222", "bold"))
notes = [
    "· [[tableau]] falls at 8.1 s, but the first still shows from the scene's start: nothing precedes it.",
    "· The narration decides the times, so an edit to the script re-composes the scene and re-captures nothing (M3).",
    "· A headless capture shows the page alone: no browser chrome, no address bar, no pointer. ffmpeg draws the optional",
    "  click ring at the box that the browser reports for the click's target (M3).",
    "· The stills are 1920×820: a 1536×656 viewport at device scale 1.25, so the page fills the width above the strip (M9).",
    "· The caption omits the [[cue]] markers above proxy fidelity (fcb6 A9); its colours stay D4's until a214 styles it.",
]
for i, n in enumerate(notes):
    sb.append(t(30, y0 + 256 + i * 28, n, 18, "#333"))
open(f"{OUT}/storyboard-browser.svg", "w").write(svg(1880, 1820, sb, "Storyboard of a scripted browser capture"))

# ---------- storyboard-obs.svg ----------
so = [r(0, 0, 1880, 1260, "#ffffff")]
so.append(t(30, 46, "Storyboard: scene history, an OBS capture of gitk under WSLg, controlled from WSL2 (drawn; no OBS ran)", 26, "#222", "bold"))
so.append(t(30, 78, "OBS only captures (TQ10). tudeo speaks obs-websocket 5 to a Windows-side OBS (TQ9); the author drives the application.", 19, "#444"))
lanes = [("tudeo capture (WSL2)", 260), ("OBS Studio on Windows, obs-websocket 5", 900), ("the author, and gitk under WSLg", 1540)]
ly0, ly1 = 120, 690
for n, x in lanes:
    so.append(r(x - 210, ly0, 420, 40, "#f1f1ec", "#888", 1, 6))
    so.append(t(x, ly0 + 27, n, 18, "#222", "bold", anchor="middle"))
    so.append(ln(x, ly0 + 40, x, ly1, "#aaa", 2, ' stroke-dasharray="6 5"'))
msgs = [
    (0, 1, "Identify (password from TUDEO_OBS_PASSWORD)"),
    (0, 1, "GetVersion; GetVideoSettings → 1920×1080 at 30 fps"),
    (0, 1, "GetSceneList → \"gitk\" exists; GetCurrentProgramScene → \"Desk\""),
    (0, 2, "prompt 1: Show the history of the demonstration repository"),
    (2, 0, "Enter"),
    (0, 1, "SetCurrentProgramScene \"gitk\"; StartRecord"),
    (0, 2, "prompt 2: Select the commit \"Authorise the sensor board\""),
    (2, 0, "Enter: mark authorise at 6.8 s"),
    (0, 2, "prompt 3: Show its diff of .tableaux/tasks/9f31.yaml"),
    (2, 0, "Enter: mark diff at 12.1 s; Enter: end at 17.4 s"),
    (0, 1, "StopRecord → outputPath (a Windows path)"),
    (0, 1, "SetCurrentProgramScene \"Desk\": restore the author's scene"),
    (0, 0, "wslpath, copy the file into the take; write marks and source commit"),
]
y = ly0 + 76
for a, b, label in msgs:
    xa, xb = lanes[a][1], lanes[b][1]
    if a == b:
        so.append(f'<path d="M{xa},{y - 8} h60 v18 h-56" fill="none" stroke="#1f5fa8" stroke-width="2"/>')
        so.append(t(xa + 72, y + 6, label, 16, "#1f5fa8"))
    else:
        col = "#1f5fa8" if b == 1 or a == 1 else "#2f7d32"
        if a == 2 or b == 2:
            col = "#2f7d32"
        d = 1 if xb > xa else -1
        so.append(ln(xa, y, xb - d * 10, y, col, 2))
        so.append(f'<path d="M{xb},{y} l{-d * 12},-6 l0,12 z" fill="{col}"/>')
        lx = (lanes[1][1] + lanes[2][1]) / 2 + 30 if 2 in (a, b) else (xa + xb) / 2
        so.append(t(lx, y - 7, label, 16, col, anchor="middle"))
    y += 38
# frames of the recording
fy = 760
so.append(t(30, fy - 12, "The take's recording, split at the marks; tudeo cut starts each part at its [[cue]] and holds a part's last frame until the next", 19, "#222", "bold"))
CAP_OBS = ["Every change to the plan is a commit, and gitk shows the demonstration repository's",
           "history like any other. Here the owner authorises the sensor board, in a commit of its",
           "own, and the diff shows the one task file that the authorisation changed."]
parts = [("plays 0.0–6.8 s of the recording", "[[history]] at 0.0 s; starts 0.0 s", 0),
         ("plays 6.8–12.1 s", "[[authorise]] at 6.7 s; starts 6.8 s", 1),
         ("plays 12.1–17.4 s", "[[diff]] at 11.5 s; starts 12.1 s", 2)]
for i, (rng, cue, step) in enumerate(parts):
    x = 30 + i * 610
    fr = cut_frame(gitk(step), 1920, 1080, CAP_OBS)
    so += thumb(fr, x, fy, 580)
    so.append(t(x, fy + 326 + 30, f"{i + 1}  part {i + 1}: {rng}", 19, "#222", "bold"))
    so.append(t(x, fy + 326 + 56, cue, 17, "#b26a00", family=MONO))
so.append(t(30, fy + 420, "· Each part starts at the later of its cue and the previous part's end. The visual runs 17.4 s against 15.9 s of narration, so the scene holds 18.0 s (M2).", 17, "#333"))
so.append(t(30, fy + 472, "· The OBS output is 16:9, so it pillarboxes to 1458×820 above the strip (M9).", 17, "#333"))
so.append(t(30, fy + 446, "· The recording is a live take: tudeo cannot regenerate it. The take records the demonstration repository's commit, so tudeo check reports when it ages (M5).", 17, "#333"))
open(f"{OUT}/storyboard-obs.svg", "w").write(svg(1880, 1260, so, "Storyboard of an OBS-driven application capture"))
print("ok")
