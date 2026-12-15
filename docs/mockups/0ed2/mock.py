#!/usr/bin/env python3
"""Draw the 0ed2 mockup's stills, and optionally its clips: scaffolding, not the eventual vector renderer.

It reads piece.yaml, the diagram sources under diagrams/ and the placeholder motifs under motifs/, and writes:

  sketch/gate-ladder.svg          the ladder as `dot -Tsvg` lays it out, unstyled
  sketch/task-tree.svg            the generated task tree, likewise
  sketch/pan-zoom.svg             a storyboard of the ladder scene's camera at sketch fidelity
  rendered/gate-ladder.svg        the ladder scene's first frame at rendered fidelity, under the placeholder theme
  rendered/climb-storyboard.svg   a storyboard of the climb scene's steps at rendered fidelity

The stills time each cue by word position (TQ5) over an estimated narration of 2.6 words a second. With --clips
it also writes ladder.mp4 and climb.mp4 into that directory, frame by frame through ffmpeg's librsvg decoder,
and with --piper it narrates them and times the cues on the synthesised narration instead.

usage: mock.py [--clips DIR] [--piper PATH] [--voices DIR]
"""
import argparse, math, os, re, shutil, subprocess, tempfile, textwrap
import xml.etree.ElementTree as ET
import yaml

HERE = os.path.dirname(os.path.abspath(__file__))
W, H, STRIP, FPS, PAD, WPS = 1920, 1080, 820, 30, 0.6, 2.6
NS = "http://www.w3.org/2000/svg"
ET.register_namespace("", NS)
CUE = re.compile(r"\[\[([^\]]+)\]\]")
ANNOT = "#C2185B"


def path(*p):
    return os.path.join(HERE, *p)


def secs(v):
    return float(str(v).rstrip("s"))


def esc(s):
    return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


# Narration: spoken words, cue positions, caption pages (TQ5, fcb6 D6, A9: no markers above proxy).

def spoken_and_cues(text):
    spoken, cues = [], {}
    for tok in text.split():
        m = CUE.fullmatch(tok)
        if m:
            cues[m.group(1)] = len(spoken)
        else:
            spoken.append(tok)
    return spoken, cues


def cue_times(text, n):
    spoken, cues = spoken_and_cues(text)
    times = {name: n * s / len(spoken) for name, s in cues.items()}
    times["start"] = 0.0
    return times


def caption_pages(text, n):
    spoken, _ = spoken_and_cues(text)
    lines = textwrap.wrap(" ".join(spoken), 90)
    pages, word = [], 0
    for i in range(0, len(lines), 4):
        page = lines[i:i + 4]
        pages.append((n * word / len(spoken), page))
        word += sum(len(l.split()) for l in page)
    return pages


def caption_at(pages, t):
    cur = pages[0][1]
    for at, page in pages:
        if t >= at:
            cur = page
    return cur


def strip(lines):
    """The caption strip as the cut draws it today (fcb6 D4, D6)."""
    out = [f'<rect x="0" y="{STRIP}" width="{W}" height="{H - STRIP}" fill="#11151d"/>']
    for i, line in enumerate(lines):
        out.append(f'<text x="60" y="{850 + 34 + i * 46}" font-family="DejaVu Sans" font-size="34" '
                   f'fill="#c9d1e0">{esc(line)}</text>')
    return "".join(out)


# The theme: roles resolved against the brand (DESCRIPTION.md § 6), and the stylesheet for authored SVG (M3 b).

def load_theme():
    brand = yaml.safe_load(open(path("motifs", "placeholder.brand.yaml")))
    theme = yaml.safe_load(open(path("motifs", "placeholder-technical.theme.yaml")))
    c, d = brand["colours"], theme["diagram"]
    return {
        "background": c[theme["background"]], "node": c[d["node"]["fill"]], "stroke": c[d["node"]["stroke"]],
        "text": c[d["node"]["text"]], "edge": c[d["edge"]["stroke"]], "emphasis": c[d["emphasis"]["fill"]],
        "emphasis_text": c[d["emphasis"]["text"]], "muted": c[d["muted"]["text"]],
        "font": brand["typefaces"][d["node"]["font"]], "margin": float(theme["framing"]["margin"].rstrip("%")) / 100,
    }


def stylesheet(t):
    return (f"<style>"
            f".themed .node rect, .themed .node circle {{ fill: {t['node']}; stroke: {t['stroke']}; }}"
            f".themed .label {{ fill: {t['text']}; font-family: '{t['font']}'; }}"
            f".themed .edge {{ stroke: {t['edge']}; }}"
            f".themed .muted .label, .themed .label.muted {{ fill: {t['muted']}; }}"
            f".themed .muted rect {{ stroke: {t['muted']}; }}"
            f".themed .emphasis > circle {{ fill: {t['emphasis']}; stroke: {t['emphasis']}; }}"
            f".themed .emphasis > .label {{ fill: {t['emphasis_text']}; font-weight: bold; }}"
            f".themed .passed rect {{ fill: {t['stroke']}; }}"
            f".themed .passed .label {{ fill: {t['node']}; }}"
            f".themed .next rect {{ stroke: {t['emphasis']}; stroke-width: 5; stroke-dasharray: 14 8; }}"
            f"</style>")


def dot_flags(t):
    """The theme written into DOT's defaults before layout (M3 a): dot measures the theme's font itself."""
    f = t["font"]
    return [f"-Gbgcolor=transparent", f"-Gfontname={f}", f"-Granksep=0.3",
            f"-Nfontname={f}", f"-Nfontsize=16", "-Nstyle=rounded,filled", f"-Nfillcolor={t['node']}",
            f"-Ncolor={t['stroke']}", f"-Nfontcolor={t['text']}", "-Npenwidth=2", "-Nmargin=0.3,0.12",
            f"-Ecolor={t['edge']}", "-Epenwidth=2", "-Earrowsize=0.8"]


def framing(t, inner, lines):
    """The theme's frame around a diagram: background, margin, a corner for the logo, and the strip."""
    m = t["margin"]
    return (f'<rect width="{W}" height="{H}" fill="{t["background"]}"/>{inner}'
            f'<rect x="{W - W * m - 150}" y="{H * m * 0.6}" width="150" height="64" fill="none" '
            f'stroke="{t["muted"]}" stroke-dasharray="8 6"/>'
            f'<text x="{W - W * m - 75}" y="{H * m * 0.6 + 41}" text-anchor="middle" font-family="DejaVu Sans" '
            f'font-size="24" fill="{t["muted"]}">logo</text>'
            f'<text x="{W * m}" y="{H * m * 0.6 + 41}" font-family="DejaVu Sans" font-size="24" '
            f'fill="{t["muted"]}">placeholder theme: a214 designs the real one</text>' + strip(lines))


# Graphviz: lay out, then find each node's box in the SVG's own coordinates.

def dot(src, flags=()):
    return subprocess.run(["dot", "-Tsvg", *flags, src], check=True, capture_output=True, text=True).stdout


def parse_dot(svg):
    root = ET.fromstring(svg)
    vb = [float(v) for v in root.get("viewBox").split()]
    g = root.find(f"{{{NS}}}g")
    tx, ty = (float(v) for v in re.search(r"translate\(([-\d.]+) ([-\d.]+)\)", g.get("transform")).groups())
    boxes = {}
    for node in g.iter(f"{{{NS}}}g"):
        if "node" not in (node.get("class") or "").split():
            continue
        name = node.find(f"{{{NS}}}title").text
        pts = []
        for shape in node:
            pts += re.findall(r"([-\d.]+),([-\d.]+)", shape.get("points") or shape.get("d") or "")
        xs = [float(x) + tx for x, _ in pts]
        ys = [float(y) + ty for _, y in pts]
        boxes[name] = (min(xs), min(ys), max(xs), max(ys))
    g.set("id", "dia-graph")
    return {"w": vb[2], "h": vb[3], "boxes": boxes, "defs": ET.tostring(g, encoding="unicode")}


# The camera (M5, M6): a view is a centre and a scale, framing its targets above the caption strip.

def fit(box, s_max=None, fill=0.88):
    bw, bh = box[2] - box[0], box[3] - box[1]
    s = min(W * fill / bw, STRIP * fill / bh)
    if s_max:
        s = min(s, s_max)
    return ((box[0] + box[2]) / 2, (box[1] + box[3]) / 2, s)


def view(target, d):
    whole = (0, 0, d["w"], d["h"])
    if target == "all":
        return fit(whole)
    bs = [d["boxes"][n] for n in target]
    box = (min(b[0] for b in bs) - 20, min(b[1] for b in bs) - 20,
           max(b[2] for b in bs) + 20, max(b[3] for b in bs) + 20)
    return fit(box, s_max=fit(whole)[2] * 3.5, fill=0.7)


def ease(u):
    return u * u * (3 - 2 * u)


def camera_at(moves, t):
    cur = moves[0][2]
    for t0, over, to in moves[1:]:
        if t < t0:
            break
        u = ease(min(1.0, (t - t0) / over)) if over else 1.0
        cur = (cur[0] + (to[0] - cur[0]) * u, cur[1] + (to[1] - cur[1]) * u, cur[2] * (to[2] / cur[2]) ** u)
    return cur


def camera_moves(scene, d, cues):
    moves = [(0.0, 0.0, view("all", d))]
    for m in scene["visual"].get("camera", []):
        moves.append((cues[m["at"]], secs(m.get("over", 0)), view(m["view"], d)))
    return moves


def sketch_frame(cam, lines):
    cx, cy, s = cam
    return (f'<rect width="{W}" height="{H}" fill="white"/>'
            f'<g transform="translate({W / 2},{STRIP / 2}) scale({s:.4f}) translate({-cx:.2f},{-cy:.2f})">'
            f'<use href="#dia-graph"/></g>' + strip(lines))


# The steps (M7 b): show, hide, move, fade and class changes over the authored SVG's ids.

def climb_state(steps, cues, t, src):
    shown = {i for st in steps for i in st.get("show", [])}
    state = {"hidden": set(shown), "opacity": {}, "pos": {}, "classes": {}}
    for el in src.iter():
        m = re.match(r"translate\(([-\d.]+),([-\d.]+)\)", el.get("transform") or "")
        if el.get("id") and m:
            state["pos"][el.get("id")] = (float(m[1]), float(m[2]))
    slots = {el.get("id"): (float(el.get("cx")), float(el.get("cy"))) for el in src.iter() if el.get("cx")}
    for st in sorted(steps, key=lambda s: cues[s["at"]]):
        t0 = cues[st["at"]]
        if t < t0:
            break
        if "move" in st:
            a, b = state["pos"][st["move"]], slots[st["to"]]
            u = ease(min(1.0, (t - t0) / secs(st.get("over", 0)))) if st.get("over") else 1.0
            state["pos"][st["move"]] = (a[0] + (b[0] - a[0]) * u, a[1] + (b[1] - a[1]) * u)
        for i in st.get("show", []):
            state["hidden"].discard(i)
            if "fade" in st:
                state["opacity"][i] = min(1.0, (t - t0) / secs(st["fade"]))
        for i in st.get("hide", []):
            state["hidden"].add(i)
        for i, c in st.get("class", {}).items():
            state["classes"].setdefault(i, []).append(c)
    return state


def climb_frame(steps, cues, t, prefix):
    src = ET.parse(path("diagrams", "climb.svg")).getroot()
    st = climb_state(steps, cues, t, src)
    for el in src.iter():
        i = el.get("id")
        if not i:
            continue
        if i in st["hidden"]:
            el.set("display", "none")
        if i in st["opacity"]:
            el.set("opacity", f"{st['opacity'][i]:.3f}")
        if i in st["pos"]:
            el.set("transform", "translate({:.1f},{:.1f})".format(*st["pos"][i]))
        if i in st["classes"]:
            el.set("class", " ".join([el.get("class", "")] + st["classes"][i]).strip())
        el.set("id", prefix + i)
    return '<g class="themed">' + "".join(ET.tostring(c, encoding="unicode") for c in src) + "</g>"


# Storyboards: frames in a grid, and a timeline of the narration, its cues and the moves.

def timeline(y, n, cues, moves, marks, note):
    hold = n + PAD
    x0, x1 = 80, W - 80
    X = lambda t: x0 + (x1 - x0) * t / hold
    out = [f'<text x="{x0}" y="{y}" font-family="DejaVu Sans" font-size="24" fill="#333">{esc(note)}</text>',
           f'<rect x="{x0}" y="{y + 20}" width="{X(n) - x0:.1f}" height="26" fill="#9fb4c7"/>',
           f'<rect x="{X(n):.1f}" y="{y + 20}" width="{X(hold) - X(n):.1f}" height="26" fill="#d9d9d9"/>',
           f'<text x="{x0 + 8}" y="{y + 41}" font-family="DejaVu Sans" font-size="18" fill="#1e2430">narration</text>',
           f'<text x="{X(n) + 4:.1f}" y="{y + 41}" font-family="DejaVu Sans" font-size="18" fill="#1e2430">pad</text>']
    for s in range(int(hold) + 1):
        out.append(f'<line x1="{X(s):.1f}" y1="{y + 50}" x2="{X(s):.1f}" y2="{y + 58}" stroke="#333"/>'
                   f'<text x="{X(s):.1f}" y="{y + 80}" text-anchor="middle" font-family="DejaVu Sans" '
                   f'font-size="18" fill="#333">{s}s</text>')
    for name, t in cues.items():
        if name == "start":
            continue
        out.append(f'<line x1="{X(t):.1f}" y1="{y + 14}" x2="{X(t):.1f}" y2="{y + 160}" stroke="{ANNOT}" '
                   f'stroke-width="3"/><text x="{X(t) + 6:.1f}" y="{y + 108}" font-family="DejaVu Sans Mono" '
                   f'font-size="20" fill="{ANNOT}">[[{name}]]</text>')
    for t0, over, label in moves:
        out.append(f'<rect x="{X(t0):.1f}" y="{y + 120}" width="{max(6, X(t0 + over) - X(t0)):.1f}" height="22" '
                   f'fill="#6B8794"/><text x="{X(t0) + 4:.1f}" y="{y + 162}" font-family="DejaVu Sans" '
                   f'font-size="17" fill="#333">{esc(label)}</text>')
    for k, t in enumerate(marks, 1):
        out.append(f'<circle cx="{X(t):.1f}" cy="{y + 196}" r="16" fill="#1e2430"/><text x="{X(t):.1f}" '
                   f'y="{y + 203}" text-anchor="middle" font-family="DejaVu Sans" font-size="20" '
                   f'fill="white">{k}</text>')
    return "".join(out)


def storyboard(title, head, frames, tl):
    sc, gap = 0.46, 40
    fw, fh = W * sc, H * sc
    x0, y0 = (W - 2 * fw - gap) / 2, 120
    body = []
    for i, (inner, label) in enumerate(frames):
        x, y = x0 + (i % 2) * (fw + gap), y0 + (i // 2) * (fh + 110)
        body.append(f'<svg x="{x:.1f}" y="{y:.1f}" width="{fw:.1f}" height="{fh:.1f}" viewBox="0 0 {W} {H}">'
                    f'{inner}</svg><rect x="{x:.1f}" y="{y:.1f}" width="{fw:.1f}" height="{fh:.1f}" fill="none" '
                    f'stroke="#777"/>')
        for j, line in enumerate(textwrap.wrap(f"{i + 1}  {label}", 64, break_on_hyphens=False)):
            body.append(f'<text x="{x:.1f}" y="{y + fh + 34 + j * 30:.1f}" font-family="DejaVu Sans" '
                        f'font-size="24" fill="#1e2430">{esc(line)}</text>')
    ty = y0 + 2 * (fh + 110) + 20
    total = ty + 240
    return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {total:.0f}" width="{W}" '
            f'height="{total:.0f}">{head}<rect width="{W}" height="{total:.0f}" fill="#ececec"/>'
            f'<text x="{x0:.1f}" y="70" font-family="DejaVu Sans" font-size="36" fill="#1e2430">{esc(title)}</text>'
            + "".join(body) + tl(ty) + "</svg>\n")


def write(rel, text):
    with open(path(rel), "w") as f:
        f.write(text)
    print("wrote", rel)


# The clips: one SVG per frame, rasterised by ffmpeg's librsvg decoder, with optional narration.

def narrate(text, out, a):
    spoken, _ = spoken_and_cues(text)
    voice = os.path.join(a.voices, "en_US-bryce-medium.onnx")
    subprocess.run([a.piper, "-m", voice, "-f", out], input=" ".join(spoken), text=True, check=True,
                   capture_output=True)
    return float(subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0",
                                 out], check=True, capture_output=True, text=True).stdout)


def clip(out, n, frame, head, wav):
    hold = math.ceil((n + PAD) * FPS) / FPS
    with tempfile.TemporaryDirectory() as tmp:
        for f in range(int(round(hold * FPS))):
            with open(os.path.join(tmp, f"{f:05d}.svg"), "w") as fh:
                fh.write(f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" width="{W}" '
                         f'height="{H}">{head}{frame(f / FPS)}</svg>')
        cmd = ["ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-framerate", str(FPS),
               "-i", os.path.join(tmp, "%05d.svg")]
        if wav:
            cmd += ["-i", wav, "-af", "apad", "-c:a", "aac", "-ar", "48000", "-ac", "2"]
        cmd += ["-t", f"{hold:.3f}", "-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", out]
        subprocess.run(cmd, check=True)
    print("wrote", out)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--clips")
    ap.add_argument("--piper")
    ap.add_argument("--voices", default=os.path.expanduser("~/.local/share/piper-voices"))
    a = ap.parse_args()
    piece = yaml.safe_load(open(path("piece.yaml")))
    scenes = {s["id"]: s for s in piece["scenes"]}
    theme = load_theme()

    # Sketch: raw layouts.
    write("sketch/gate-ladder.svg", dot(path("diagrams", "gate-ladder.dot")))
    write("sketch/task-tree.svg", dot(path("diagrams", "task-tree.dot")))

    # Sketch: the ladder's camera.
    ladder = scenes["ladder"]
    d = parse_dot(dot(path("diagrams", "gate-ladder.dot")))
    head = f"<defs>{d['defs']}</defs>"

    def ladder_parts(n):
        cues = cue_times(ladder["narration"], n)
        return cues, camera_moves(ladder, d, cues), caption_pages(ladder["narration"], n)

    n = len(spoken_and_cues(ladder["narration"])[0]) / WPS
    cues, moves, pages = ladder_parts(n)
    marks = [0.0] + [t0 + over for t0, over, _ in moves[1:]]
    labels = ["opens on all"] + [f"[[{m['at']}]] at {cues[m['at']]:.1f}s, then {secs(m['over']):g}s to "
                                 f"{'all' if m['view'] == 'all' else ', '.join(m['view'])}"
                                 for m in ladder["visual"]["camera"]]
    frames = [(sketch_frame(camera_at(moves, t), caption_at(pages, t)), lab) for t, lab in zip(marks, labels)]
    tl_moves = [(t0, over, f"camera {over:g}s") for t0, over, _ in moves[1:]]
    write("sketch/pan-zoom.svg", storyboard(
        "ladder · vector · sketch: pan and zoom on cues (frames after each move)", head, frames,
        lambda y: timeline(y, n, cues, tl_moves, marks,
                           f"Timeline: narration estimated at {WPS} words a second; cues by word position (TQ5)")))

    # Rendered: the same ladder source, the theme applied before layout, fitted inside the theme's margin.
    rd = parse_dot(dot(path("diagrams", "gate-ladder.dot"), dot_flags(theme)))
    m = theme["margin"]
    box_w, box_h = W * (1 - 2 * m), STRIP - H * m * 0.6 - 90
    s = min(box_w / rd["w"], box_h / rd["h"])
    inner = (f'<defs>{rd["defs"]}</defs><g transform="translate({W / 2 - rd["w"] * s / 2:.1f},'
             f'{H * m * 0.6 + 80:.1f}) scale({s:.4f})"><use href="#dia-graph"/></g>')
    write("rendered/gate-ladder.svg",
          f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" width="{W}" height="{H}">'
          + framing(theme, inner, caption_at(pages, 0.0)) + "</svg>\n")

    # Rendered: the climb's steps on cues.
    climb = scenes["climb"]
    steps = climb["visual"]["steps"]
    cn = len(spoken_and_cues(climb["narration"])[0]) / WPS
    ccues = cue_times(climb["narration"], cn)
    cpages = caption_pages(climb["narration"], cn)
    cmarks = [0.0] + [ccues[st["at"]] + max(secs(st.get("over", 0)), secs(st.get("fade", 0))) for st in steps]
    clabels = ["opens at defined"] + [
        f"[[{st['at']}]] at {ccues[st['at']]:.1f}s: " + ", ".join(
            ([f"move {st['move']} {secs(st['over']):g}s"] if "move" in st else [])
            + ([f"show {', '.join(st['show'])}"] if "show" in st else [])
            + ([f"hide {', '.join(st['hide'])}"] if "hide" in st else [])
            + ([f"class {', '.join(f'{k}={v}' for k, v in st['class'].items())}"] if "class" in st else []))
        for st in steps]
    arrow = (f'<circle cx="740" cy="750" r="40" fill="none" stroke="{ANNOT}" stroke-width="3" '
             f'stroke-dasharray="8 6"/><path d="M 740 710 L 740 716" stroke="{ANNOT}" stroke-width="4"/>'
             f'<text x="470" y="760" font-family="DejaVu Sans" font-size="26" fill="{ANNOT}">from here, 1 s</text>')
    cframes = []
    for k, (t, lab) in enumerate(zip(cmarks, clabels)):
        body = climb_frame(steps, ccues, t, f"f{k}-") + (arrow if k == 1 else "")
        cframes.append((framing(theme, body, caption_at(cpages, t)), lab))
    tl_steps = [(ccues[st["at"]], secs(st.get("over", st.get("fade", 0))), st["at"]) for st in steps]
    write("rendered/climb-storyboard.svg", storyboard(
        "climb · vector · rendered: steps on cues (frames after each step; magenta marks annotate)",
        stylesheet(theme), cframes,
        lambda y: timeline(y, cn, ccues, tl_steps, cmarks,
                           f"Timeline: narration estimated at {WPS} words a second; cues by word position (TQ5)")))

    if not a.clips:
        return
    os.makedirs(a.clips, exist_ok=True)
    lw = cw = None
    if a.piper:
        lw, cw = os.path.join(a.clips, "ladder.wav"), os.path.join(a.clips, "climb.wav")
        n, cn = narrate(ladder["narration"], lw, a), narrate(climb["narration"], cw, a)
        cues, moves, pages = ladder_parts(n)
        ccues, cpages = cue_times(climb["narration"], cn), caption_pages(climb["narration"], cn)
    clip(os.path.join(a.clips, "ladder.mp4"), n,
         lambda t: sketch_frame(camera_at(moves, t), caption_at(pages, t)), head, lw)
    clip(os.path.join(a.clips, "climb.mp4"), cn,
         lambda t: framing(theme, climb_frame(steps, ccues, t, ""), caption_at(cpages, t)), stylesheet(theme), cw)


main()
