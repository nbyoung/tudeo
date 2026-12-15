#!/usr/bin/env python3
"""Throwaway scaffolding for the a214 mockup: resolve two themes against their brands and draw stills.

It reads motifs/*.yaml beside it, writes stills/*.svg and prints the resolution, the warnings that
`tudeo check` might give, and what scene.Env.Theme might carry. It claims nothing about feasibility:
tudeo is Go, and this script only stands in for its output. Needs PyYAML.

    python3 docs/mockups/a214/gen.py > docs/mockups/a214/resolve.txt
"""
import colorsys
import hashlib
import json
import os
import sys
from xml.sax.saxutils import escape

import yaml

HERE = os.path.dirname(os.path.abspath(__file__))
W, H = 1920, 1080
SANS = "DejaVu Sans, Verdana, sans-serif"
MONO = "DejaVu Sans Mono, Menlo, monospace"
MINIMUM = {"high": 7.0, "normal": 4.5}
TEXT_SLOTS = {"text", "heading", "emphasis", "muted", "caption.text", "terminal.text", "terminal.prompt"}
PAIRS = [("text", "background"), ("heading", "background"), ("emphasis", "background"),
         ("muted", "background"), ("caption.text", "caption.background"),
         ("terminal.text", "terminal.background"), ("terminal.prompt", "terminal.background")]
# A stock dark ANSI palette (Tango); M9 keeps the sixteen colours out of the brand.
STOCK_DARK = {"blue": "#3465A4", "bright-blue": "#729FCF", "green": "#4E9A06", "bright-green": "#8AE234"}


# ---- colour arithmetic --------------------------------------------------------------------------

def rgb(h):
    h = h.lstrip("#")
    return tuple(int(h[i:i + 2], 16) / 255 for i in (0, 2, 4))


def hexof(c):
    return "#" + "".join(f"{round(v * 255):02X}" for v in c)


def luminance(h):
    def lin(v):
        return v / 12.92 if v <= 0.04045 else ((v + 0.055) / 1.055) ** 2.4
    r, g, b = (lin(v) for v in rgb(h))
    return 0.2126 * r + 0.7152 * g + 0.0722 * b


def ratio(a, b):
    la, lb = sorted((luminance(a), luminance(b)), reverse=True)
    return (la + 0.05) / (lb + 0.05)


def desaturate(h, s):
    hh, ll, ss = colorsys.rgb_to_hls(*rgb(h))
    return hexof(colorsys.hls_to_rgb(hh, ll, ss * s))


# ---- resolution ---------------------------------------------------------------------------------

def load(name):
    path = os.path.join(HERE, "motifs", name)
    with open(path) as f:
        text = f.read()
    return yaml.safe_load(text), yaml.compose(text), "motifs/" + name


def position(node, dotted):
    """Line and column of a dotted key's value in a composed YAML mapping."""
    for part in dotted.split("."):
        for k, v in node.value:
            if k.value == part:
                node = v
                break
        else:
            return 0, 0
    return node.start_mark.line + 1, node.start_mark.column + 1


def get(d, dotted):
    for part in dotted.split("."):
        d = d[part]
    return d


def resolve(theme_file):
    theme, tnode, tpath = load(theme_file)
    brand, _, _ = load(theme["brand"] + ".brand.yaml")
    colours = brand["dark"] if theme.get("scheme") == "dark" else brand["colours"]
    slots = ["background", "text", "heading", "emphasis", "muted", "rule", "panel", "underline",
             "caption.background", "caption.text", "terminal.background", "terminal.text", "terminal.prompt"]
    out, roles = {}, {}
    for slot in slots:
        role = get(theme, slot)
        value = colours[role]
        if isinstance(value, dict):
            value = value["text"] if slot in TEXT_SLOTS else value["value"]
        out[slot], roles[slot] = value, role
    warnings = []
    need = MINIMUM[theme["contrast"]]
    for fg, bg in PAIRS:
        r = ratio(out[fg], out[bg])
        if r < need:
            line, col = position(tnode, fg)
            warnings.append(f"{tpath}:{line}:{col}: warning: {fg} {roles[fg]} ({out[fg]}) on {bg} {roles[bg]} "
                            f"({out[bg]}) gives {r:.1f}:1, below {need:g}:1 for contrast {theme['contrast']}")
    resolved = {
        "name": theme["theme"], "brand": theme["brand"], "scheme": theme.get("scheme", "light"),
        "colours": out, "saturation": theme["saturation"], "min_contrast": need,
        "framing": theme["framing"], "terminal": {"palette": theme["terminal"]["palette"], "font": "mono"},
        "faces": {"display": "DejaVu Sans (embedded)", "body": "DejaVu Sans (embedded)",
                  "mono": "DejaVu Sans Mono (embedded)"},
        "logo": brand.get("logo", {}).get("wordmark", {}).get("file") if theme["framing"]["logo"] == "title" else None,
    }
    canon = json.dumps(resolved, sort_keys=True, separators=(",", ":"))
    resolved["digest"] = hashlib.sha256(canon.encode()).hexdigest()[:16]
    return resolved, roles, warnings, brand


# ---- drawing ------------------------------------------------------------------------------------

def svg(body, bg):
    return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" width="640" height="360">\n'
            f'<rect width="{W}" height="{H}" fill="{bg}"/>\n{body}</svg>\n')


def text(x, y, s, size, fill, face=SANS, weight="normal", anchor="start"):
    return (f'<text x="{x}" y="{y}" font-family="{face}" font-size="{size}" font-weight="{weight}" '
            f'fill="{fill}" text-anchor="{anchor}">{escape(s)}</text>\n')


def wrap(s, width):
    words, lines, line = s.split(), [], ""
    for w in words:
        if len(line) + len(w) + 1 > width:
            lines.append(line)
            line = w
        else:
            line = (line + " " + w).strip()
    return lines + [line]


def caption(t, narration):
    """The themed strip of A9: fcb6's geometry, the theme's colours, no cue markers."""
    c = t["colours"]
    spoken = " ".join(w for w in narration.split() if not w.startswith("[["))
    out = f'<rect x="0" y="820" width="{W}" height="260" fill="{c["caption.background"]}"/>\n'
    for i, line in enumerate(wrap(spoken, 80)):
        out += text(60, 885 + i * 46, line, 34, c["caption.text"])
    return out


def margins(t):
    m = float(t["framing"]["margin"].rstrip("%")) / 100
    return round(W * m), round(H * m)


def title_scene(t, scene):
    c = t["colours"]
    x0, y0 = margins(t)
    body = ""
    if t["logo"]:
        # A placeholder for the published wordmark: the mockup copies no mark (M1, M6).
        body += (f'<rect x="{x0}" y="{y0}" width="300" height="119" fill="none" stroke="{c["muted"]}" '
                 f'stroke-width="3" stroke-dasharray="12,8"/>\n')
        body += text(x0 + 150, y0 + 70, "wordmark.svg", 30, c["muted"], anchor="middle")
    body += text(x0, 430, scene["heading"], 104, c["heading"], weight="bold")
    body += f'<rect x="{x0}" y="470" width="260" height="8" fill="{c["underline"]}"/>\n'
    body += text(x0, 570, scene["subheading"], 52, c["muted"])
    return svg(body + caption(t, scene["narration"]), c["background"])


def terminal_scene(t, scene):
    c = t["colours"]
    x0, y0 = margins(t)
    body = f'<rect x="{x0}" y="{y0}" width="{W - 2 * x0}" height="{780 - y0}" fill="{c["terminal.background"]}"/>\n'
    y = y0 + 90
    for line in scene["lines"]:
        x = x0 + 50
        if line.startswith("$ "):
            body += text(x, y, "$", 44, c["terminal.prompt"], MONO, "bold")
            body += text(x + 54, y, line[2:], 44, c["terminal.text"], MONO)
        elif line == "gates.yaml  status  tasks":
            # ls --color: directories in the stock palette's bold blue (M9).
            cw = 44 * 0.602  # the advance of DejaVu Sans Mono
            body += text(x, y, "gates.yaml", 44, c["terminal.text"], MONO)
            body += text(x + 12 * cw, y, "status", 44, STOCK_DARK["bright-blue"], MONO, "bold")
            body += text(x + 20 * cw, y, "tasks", 44, STOCK_DARK["bright-blue"], MONO, "bold")
        else:
            body += text(x, y, line, 44, c["terminal.text"], MONO)
        y += 66
    return svg(body + caption(t, scene["narration"]), c["background"])


GATES = [["defined", "mockup", "function", "design", "implementation"],
         ["unit", "integrate", "validate", "release"]]


def ladder_scene(t, scene):
    c = t["colours"]
    x0, y0 = margins(t)
    body = text(x0, y0 + 60, scene["heading"], 60, c["heading"], weight="bold")
    bw, bh, gap = 300, 110, 40
    for r, row in enumerate(GATES):
        for i, gate in enumerate(row):
            x = x0 + i * (bw + gap)
            y = y0 + 150 + r * (bh + 90)
            here = gate == scene["here"]
            stroke, width = (c["emphasis"], 8) if here else (c["rule"], 3)
            body += (f'<rect x="{x}" y="{y}" width="{bw}" height="{bh}" rx="6" fill="{c["panel"]}" '
                     f'stroke="{stroke}" stroke-width="{width}"/>\n')
            body += text(x + bw / 2, y + 68, gate, 34 if len(gate) < 12 else 30,
                         c["emphasis"] if here else c["text"], weight="bold" if here else "normal", anchor="middle")
            if i < len(row) - 1:
                ax = x + bw
                body += (f'<path d="M{ax + 6} {y + bh / 2} h{gap - 16}" stroke="{c["muted"]}" stroke-width="4"/>\n'
                         f'<path d="M{ax + gap - 4} {y + bh / 2} l-14 -9 v18 z" fill="{c["muted"]}"/>\n')
    return svg(body + caption(t, scene["narration"]), c["background"])


def proxy_scene(scene):
    """fcb6 D4 as it stands: the same card under every theme (A3)."""
    body = text(60, 85, f'{scene["id"]} · {scene["form"]} · proxy', 30, "#8a93a6")
    y = 300
    for line in scene["lines"]:
        body += text(960, y, line, 44, "#f2f2f2", MONO, anchor="middle")
        y += 62
    body += '<rect x="0" y="820" width="1920" height="260" fill="#11151d"/>\n'
    for i, line in enumerate(wrap(scene["narration"], 80)):
        body += text(60, 885 + i * 46, line, 34, "#c9d1e0")
    return svg(body, "#1e2430")


def swatches(themes):
    body = ""
    for col, (t, roles, warnings) in enumerate(themes):
        c = t["colours"]
        x = 60 + col * 930
        body += text(x, 80, t["name"], 44, "#1c1d1f", weight="bold")
        body += text(x, 125, f'brand {t["brand"]}, scheme {t["scheme"]}, contrast ≥ {t["min_contrast"]:g}:1',
                     28, "#5d6066")
        bad = {w.split(": warning: ")[1].split(" ")[0] for w in warnings}
        for i, slot in enumerate(c):
            y = 165 + i * 62
            body += (f'<rect x="{x}" y="{y}" width="90" height="48" fill="{c[slot]}" stroke="#9a9a9a" '
                     f'stroke-width="2"/>\n')
            body += text(x + 110, y + 34, slot, 26, "#1c1d1f")
            body += text(x + 440, y + 34, f"{roles[slot]}  {c[slot]}", 26, "#1c1d1f", MONO)
            pair = dict(PAIRS).get(slot)
            if pair:
                r = ratio(c[slot], c[pair])
                body += text(x + 760, y + 34, f"{r:.1f}:1", 28, "#b3261e" if slot in bad else "#2e6b30",
                             weight="bold" if slot in bad else "normal")
    return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} 1000" width="960" height="500">\n'
            f'<rect width="{W}" height="1000" fill="#ffffff"/>\n{body}</svg>\n')


def saturation_strip(brand, s):
    body = text(60, 60, f"okos brand colours: as published (upper) and at saturation {s:g} (lower)", 30, "#1c1d1f")
    for i, (role, v) in enumerate(brand["colours"].items()):
        v = v["value"] if isinstance(v, dict) else v
        x = 60 + i * 225
        body += f'<rect x="{x}" y="90" width="200" height="90" fill="{v}" stroke="#9a9a9a" stroke-width="2"/>\n'
        body += (f'<rect x="{x}" y="185" width="200" height="90" fill="{desaturate(v, s)}" stroke="#9a9a9a" '
                 f'stroke-width="2"/>\n')
        body += text(x + 100, 315, role, 26, "#1c1d1f", anchor="middle")
        body += text(x + 100, 350, f"{v} → {desaturate(v, s)}", 18, "#5d6066", MONO, anchor="middle")
    return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} 380" width="960" height="190">\n'
            f'<rect width="{W}" height="380" fill="#ffffff"/>\n{body}</svg>\n')


SCENES = {
    "title": {"id": "title", "form": "text", "heading": "A plan that lives in Git", "subheading": "Tableaux, part 1",
              "narration": "Tableaux keeps a project's plan in its own Git repository, beside the work it plans."},
    "files": {"id": "files", "form": "terminal-static",
              "lines": ["$ ls .tableaux", "gates.yaml  status  tasks", "$ head -3 .tableaux/tasks/a214.yaml",
                        "# tasks/a214.yaml", "title: Visual motifs", "description: >"],
              "narration": "The plan is plain files: [[gates]] the gates, the tasks, and each task's status."},
    "ladder": {"id": "ladder", "form": "vector", "heading": "Every task climbs the same gates", "here": "mockup",
               "narration": "Every task climbs the same ladder of gates, from defined to release."},
}


def main():
    stills = os.path.join(HERE, "stills")
    os.makedirs(stills, exist_ok=True)
    report = []
    for name in ("tableaux-technical", "okos-technical"):
        t, roles, warnings, brand = resolve(name + ".theme.yaml")
        report.append((t, roles, warnings, brand))
        short = name.split("-")[0]
        for sid, draw in (("title", title_scene), ("files", terminal_scene), ("ladder", ladder_scene)):
            with open(os.path.join(stills, f"{sid}-{short}.svg"), "w") as f:
                f.write(draw(t, SCENES[sid]))
    with open(os.path.join(stills, "files-proxy.svg"), "w") as f:
        f.write(proxy_scene(SCENES["files"]))
    with open(os.path.join(stills, "roles.svg"), "w") as f:
        f.write(swatches([(t, r, w) for t, r, w, _ in report]))
    with open(os.path.join(stills, "saturation.svg"), "w") as f:
        f.write(saturation_strip(report[1][3], report[1][0]["saturation"]))

    w = sys.stdout.write
    w("# Generated by gen.py: scaffolding, not tudeo output.\n\n")
    for t, roles, warnings, _ in report:
        w(f"## {t['name']} against brand {t['brand']} ({t['scheme']} scheme)\n\n")
        w(f"{'slot':<22}{'brand role':<12}{'value':<10}contrast\n")
        for slot, value in t["colours"].items():
            pair = dict(PAIRS).get(slot)
            r = f"{ratio(value, t['colours'][pair]):.1f}:1 on {pair}" if pair else ""
            w(f"{slot:<22}{roles[slot]:<12}{value:<10}{r}\n")
        w("\nWhat tudeo check might print (6d63):\n\n")
        w("".join(x + "\n" for x in warnings) or "(no warnings)\n")
        w("\nWhat scene.Env.Theme might carry (A3), as JSON:\n\n")
        w(json.dumps(t, indent=2, ensure_ascii=False) + "\n\n")
    blue = STOCK_DARK["bright-blue"]
    w("## The stock palette against each terminal ground (M9)\n\n")
    for t, roles, _, brand in report:
        g = t["colours"]["terminal.background"]
        w(f"{t['name']}: bold blue {blue} on {roles['terminal.background']} {g} gives {ratio(blue, g):.1f}:1\n")
    okos = report[1][3]["colours"]["primary"]
    w(f"option (b), okos primary {okos} as the ground: bold blue {blue} gives {ratio(blue, okos):.1f}:1, "
      f"blue {STOCK_DARK['blue']} gives {ratio(STOCK_DARK['blue'], okos):.1f}:1\n")


if __name__ == "__main__":
    main()
