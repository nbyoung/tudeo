#!/usr/bin/env python3
"""Mockup of the photograph and video forms: placeholder media, stills of the framings, and a short cut.

Scaffolding for the d28b mockup review, not the eventual tudeo; it claims nothing about feasibility. It generates
placeholder photographs with ImageMagick and a placeholder clip with ffmpeg's test sources under OUTDIR/media, which
stands in for the piece's media root, so no media enters Git. It then draws each framing the mockup discusses into
OUTDIR/frames and, with --stills, writes the small labelled contact sheets that the mockup commits. With --cut it
narrates four scenes with piper and joins them into OUTDIR/d28b-mockup.mp4.

usage: mock.py PIECE.yaml OUTDIR [--stills DIR] [--cut] [--piper PATH] [--voices DIR]
"""
import argparse, math, os, shutil, subprocess, sys
from concurrent.futures import ThreadPoolExecutor
import yaml

W, H, FPS, PAD = 1920, 1080, 30, 0.6
FONT = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
BOLD = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
# The unstyled colours of fcb6 D4, and a placeholder theme whose values follow DESCRIPTION.md § 6's example.
CARD, HEADER, BODY, STRIP, STRIP_TEXT = "#1e2430", "#8a93a6", "#f2f2f2", "#11151d", "#c9d1e0"
THEME = {"surface": "#EBECEF", "primary": "#1B3F63", "margin": 0.06, "logo": "corner"}


def run(cmd):
    r = subprocess.run(cmd, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, text=True)
    if r.returncode:
        sys.exit(f"failed: {' '.join(cmd)[:300]}\n{r.stderr[-800:]}")


def probe(path, entry="format=duration"):
    return float(subprocess.run(["ffprobe", "-v", "error", "-show_entries", entry, "-of", "csv=p=0", path],
                                check=True, capture_output=True, text=True).stdout.strip())


# ---------------------------------------------------------------- placeholder media (outside Git)

def make_media(root):
    os.makedirs(f"{root}/photos", exist_ok=True)
    os.makedirs(f"{root}/clips", exist_ok=True)
    board, encl, clip = f"{root}/photos/sensor-board.jpg", f"{root}/photos/enclosure.jpg", f"{root}/clips/reflow.mp4"
    if not os.path.exists(board):
        pins = " ".join(f"circle 720,{y} 742,{y}" for y in range(1100, 1950, 85))
        traces = " ".join(f"line {x},900 {x + 600},2100" for x in range(1500, 3200, 160))
        ticks = " ".join(f"line {x},0 {x},60 line {x},2940 {x},3000" for x in range(400, 4000, 400)) + " " + \
                " ".join(f"line 0,{y} 60,{y} line 3940,{y} 4000,{y}" for y in range(300, 3000, 300))
        run(["magick", "-size", "4000x3000", "gradient:#4a4f58-#24272d",
             "-fill", "#1f6b3a", "-stroke", "#174f2b", "-strokewidth", "12", "-draw", "roundrectangle 500,550 3500,2450 90,90",
             "-stroke", "#2f8a50", "-strokewidth", "10", "-fill", "none", "-draw", traces,
             "-stroke", "none", "-fill", "#c9a227", "-draw", pins,
             "-fill", "#d6d8dc", "-draw", "circle 640,690 690,690 circle 3360,690 3410,690 circle 640,2310 690,2310 circle 3360,2310 3410,2310",
             "-fill", "#111111", "-draw", "roundrectangle 1010,1220 1390,1600 20,20 roundrectangle 1850,1050 2150,1350 18,18 circle 2800,1700 2930,1700",
             "-fill", "#b8bcc4", "-draw", "rectangle 3330,1380 3620,1620",
             "-font", BOLD, "-fill", "#e8e8e8", "-pointsize", "70",
             "-annotate", "+1080+1440", "BARO", "-annotate", "+1880+1230", "HYGRO", "-annotate", "+2665+1725", "THERMO",
             "-pointsize", "56", "-annotate", "+640+1040", "PWR",
             "-stroke", "#9aa0aa", "-strokewidth", "6", "-draw", ticks, "-stroke", "none",
             "-fill", "#ffffff40", "-pointsize", "300", "-gravity", "south", "-annotate", "+0+170", "PLACEHOLDER",
             "-quality", "88", board])
    if not os.path.exists(encl):
        louvres = " ".join(f"line 1000,{y} 2000,{y}" for y in range(2000, 3150, 90))
        run(["magick", "-size", "3000x4000", "gradient:#8fa7bd-#dfe5ea",
             "-fill", "#6d7178", "-draw", "rectangle 1440,3300 1560,4000",
             "-fill", "#f4f4f2", "-stroke", "#b9bcc2", "-strokewidth", "14", "-draw", "roundrectangle 900,700 2100,3300 80,80",
             "-stroke", "#a7abb2", "-strokewidth", "18", "-draw", louvres, "-stroke", "none",
             "-fill", "#20252c", "-draw", "roundrectangle 1100,950 1900,1500 24,24",
             "-fill", "#2eb67d", "-draw", "circle 1200,1700 1240,1700", "-fill", "#e0a030", "-draw", "circle 1340,1700 1380,1700",
             "-font", BOLD, "-fill", "#9ee6c4", "-pointsize", "110", "-annotate", "+1180+1270", "21.4 °C",
             "-fill", "#ffffff60", "-pointsize", "240", "-gravity", "south", "-annotate", "+0+250", "PLACEHOLDER",
             "-quality", "88", encl])
    if not os.path.exists(clip):
        label = "PLACEHOLDER CLIP\\: reflow oven"
        vf = (f"drawtext=fontfile={BOLD}:text='{label}':fontsize=64:fontcolor=white:box=1:boxcolor=black@0.6:"
              f"boxborderw=16:x=(w-tw)/2:y=80,"
              f"drawtext=fontfile={BOLD}:text='source %{{pts\\:hms}}':fontsize=96:fontcolor=yellow:box=1:"
              f"boxcolor=black@0.6:boxborderw=20:x=(w-tw)/2:y=h*0.42")
        run(["ffmpeg", "-y", "-hide_banner", "-loglevel", "error",
             "-f", "lavfi", "-i", "testsrc2=size=1440x1080:rate=30:duration=20",
             "-f", "lavfi", "-i", "anoisesrc=color=brown:amplitude=0.25:duration=20:sample_rate=48000",
             "-vf", vf, "-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-c:a", "aac", clip])
    return {"photos/sensor-board.jpg": board, "photos/enclosure.jpg": encl, "clips/reflow.mp4": clip}


def placeholder(path, aspect, label):
    """M9 (b): a labelled grid of the stated aspect, standing in for a photograph not yet shot."""
    a, b = (float(v) for v in aspect.split(":"))
    w, h = 3000, int(3000 * b / a)
    grid = " ".join(f"line {x},0 {x},{h}" for x in range(0, w + 1, w // 10)) + " " + \
           " ".join(f"line 0,{y} {w},{y}" for y in range(0, h + 1, h // 10))
    run(["magick", "-size", f"{w}x{h}", "xc:#3a4150", "-stroke", "#5b6578", "-strokewidth", "6", "-draw", grid,
         "-stroke", "none", "-font", BOLD, "-fill", "#d7dce6", "-pointsize", "100", "-gravity", "center",
         "-annotate", "+0-120", label, "-pointsize", "70", "-annotate", "+0+60", f"placeholder {aspect}", path])


# ---------------------------------------------------------------- geometry

def default_crop(W0, H0):
    return {"x": 0.5, "y": 0.5, "w": min(1.0, (H0 * 16 / 9) / W0)}


def rect_px(r, W0, H0):
    cw = r["w"] * W0
    return r["x"] * W0, r["y"] * H0, cw, cw * 9 / 16


def at(visual, W0, H0, p):
    """The rectangle at fraction p of the move, eased in and out (M4 (a), M5 (a))."""
    a = visual.get("crop") or default_crop(W0, H0)
    mv = visual.get("move")
    if not mv:
        return a
    b, e = mv["to"], (1 - math.cos(math.pi * p)) / 2
    return {k: a[k] + (b[k] - a[k]) * e for k in ("x", "y", "w")}


def size(path):
    out = subprocess.run(["magick", "identify", "-format", "%w %h", path], capture_output=True, text=True, check=True)
    return tuple(int(v) for v in out.stdout.split())


# ---------------------------------------------------------------- frames

def box(fidelity, framing):
    if fidelity == "rendered" and framing == "inset":
        mx, my = round(W * THEME["margin"]), round(H * THEME["margin"])
        return mx, my, W - 2 * mx, H - 2 * my
    return 0, 0, W, H


def image_args(src, dims, visual, p, bw, bh, bg):
    """ImageMagick arguments that leave the framed image, bw x bh, on the stack (M2)."""
    fit = visual.get("fit", "fill")
    if fit == "contain":
        return ["(", src, "-resize", f"{bw}x{bh}", "-background", bg, "-gravity", "center", "-extent", f"{bw}x{bh}", ")"]
    if fit == "blur":
        return ["(", src, "-resize", f"{bw}x{bh}^", "-gravity", "center", "-extent", f"{bw}x{bh}", "-blur", "0x40",
                "-fill", "black", "-colorize", "35%", "(", src, "-resize", f"{bw}x{bh}", ")", "-composite", ")"]
    cx, cy, cw, _ = rect_px(at(visual, *dims, p), *dims)
    return ["(", src, "-background", bg, "-virtual-pixel", "background", "-define", f"distort:viewport={bw}x{bh}+0+0",
            "-distort", "SRT", f"{cx:.3f},{cy:.3f} {bw / cw:.6f} 0 {bw / 2:.3f},{bh / 2:.3f}", "+repage", ")"]


def overlay(path, scene, fidelity, framing):
    """The caption strip of fcb6 D4 and, at rendered fidelity, the theme's logo, on a transparent frame."""
    text = scene["narration"].strip()
    args = ["magick", "-size", f"{W}x{H}", "xc:none", "-fill", STRIP, "-draw", f"rectangle 0,820 {W},{H}",
            "(", "-size", "1800x220", "-background", "none", "-fill", STRIP_TEXT, "-font", FONT, "-pointsize", "34",
            "-interline-spacing", "12", f"caption:{text}", ")", "-geometry", "+60+850", "-composite"]
    if fidelity == "rendered":
        x0, y0, bw, _ = box(fidelity, framing)
        lx, ly = x0 + bw - 110 - 28, y0 + 28
        args += ["-fill", THEME["primary"], "-draw", f"roundrectangle {lx},{ly} {lx + 110},{ly + 110} 18,18",
                 "-font", BOLD, "-fill", "white", "-pointsize", "26", "-annotate", f"+{lx + 22}+{ly + 66}", "logo"]
    run(args + [path])


def proxy(path, scene, note=""):
    v = scene.get("visual") or {}
    head = f"{scene['id']} · {scene['form']} · proxy{note}"
    run(["magick", "-size", f"{W}x{H}", f"xc:{CARD}", "-font", FONT, "-fill", HEADER, "-pointsize", "30",
         "-annotate", "+60+80", head,
         "(", "-size", "1800x680", "-background", "none", "-fill", BODY, "-pointsize", "52", "-gravity", "center",
         f"caption:{v.get('describe', scene['id'])}", ")", "-gravity", "northwest", "-geometry", "+60+110", "-composite",
         "-fill", STRIP, "-draw", f"rectangle 0,820 {W},{H}",
         "(", "-size", "1800x220", "-background", "none", "-fill", STRIP_TEXT, "-pointsize", "34", "-gravity", "northwest",
         "-interline-spacing", "12", f"caption:{scene['narration'].strip()}", ")", "-geometry", "+60+850", "-composite",
         path])


def frame(path, scene, src, dims, fidelity, p, ov, framing="inset"):
    x0, y0, bw, bh = box(fidelity, framing)
    bg = THEME["surface"] if fidelity == "rendered" else CARD
    run(["magick", "-size", f"{W}x{H}", f"xc:{bg}"] + image_args(src, dims, scene["visual"], p, bw, bh, bg) +
        ["-gravity", "northwest", "-geometry", f"+{x0}+{y0}", "-composite", ov, "-geometry", "+0+0", "-composite", path])


# ---------------------------------------------------------------- the stills the mockup commits

def sheet(out, panels, cols):
    """A contact sheet of labelled 480 x 270 panels, reduced to a small palette."""
    args = ["magick", "montage", "-font", FONT, "-pointsize", "15", "-background", "#b4b9c1"]
    for img, label in panels:
        args += ["-label", label, img]
    run(args + ["-geometry", "480x270+6+6", "-tile", f"{cols}x", "-colors", "128", "-strip", f"PNG8:{out}"])


def stills(scenes, media, work, outdir):
    os.makedirs(outdir, exist_ok=True)
    f = lambda name: os.path.join(work, name)
    board, encl, bench = scenes["board"], scenes["enclosure"], scenes["bench"]
    bsrc, bdims = media["photos/sensor-board.jpg"], size(media["photos/sensor-board.jpg"])
    esrc, edims = media["photos/enclosure.jpg"], size(media["photos/enclosure.jpg"])

    for fid, fr in (("sketch", "bleed"), ("rendered", "inset"), ("rendered", "bleed")):
        overlay(f(f"ov-board-{fid}-{fr}.png"), board, fid, fr)
    proxy(f("board-proxy.png"), board)
    frame(f("board-sketch.png"), board, bsrc, bdims, "sketch", 0, f("ov-board-sketch-bleed.png"), "bleed")
    frame(f("board-rendered.png"), board, bsrc, bdims, "rendered", 0, f("ov-board-rendered-inset.png"))
    sheet(f"{outdir}/fidelity.png", [(f("board-proxy.png"), "proxy: the card of fcb6 D4"),
                                     (f("board-sketch.png"), "sketch: crop applied, unstyled (M8 b)"),
                                     (f("board-rendered.png"), "rendered: theme framing and logo")], 3)

    # The move: the source with both rectangles, then three moments of the rendered scene.
    sw, sh = bdims
    k = 960 / sw
    rects = []
    for r, colour in ((board["visual"]["crop"], "#ffd34d"), (board["visual"]["move"]["to"], "#4dd2ff")):
        cx, cy, cw, ch = (v * k for v in rect_px(r, sw, sh))
        rects += ["-stroke", colour, "-strokewidth", "5", "-fill", "none",
                  "-draw", f"rectangle {cx - cw / 2:.0f},{cy - ch / 2:.0f} {cx + cw / 2:.0f},{cy + ch / 2:.0f}"]
    a, b = board["visual"]["crop"], board["visual"]["move"]["to"]
    rects += ["-stroke", "white", "-strokewidth", "4",
              "-draw", f"line {a['x'] * sw * k:.0f},{a['y'] * sh * k:.0f} {b['x'] * sw * k:.0f},{b['y'] * sh * k:.0f}"]
    run(["magick", bsrc, "-resize", "960x"] + rects + [f("board-source.png")])
    for p in (0, 0.5, 1):
        frame(f(f"board-move-{p}.png"), board, bsrc, bdims, "rendered", p, f("ov-board-rendered-inset.png"))
    sheet(f"{outdir}/move.png", [(f("board-source.png"), "source 4000x3000: crop (yellow) to move.to (blue)"),
                                 (f("board-move-0.png"), "rendered, start of narration"),
                                 (f("board-move-0.5.png"), "half-way"),
                                 (f("board-move-1.png"), "end of narration; the pad holds it")], 2)

    # Fit: one portrait photograph three ways.
    overlay(f("ov-encl.png"), encl, "sketch", "bleed")
    for fit in ("fill", "contain", "blur"):
        s = dict(encl, visual=dict(encl["visual"], fit=fit))
        frame(f(f"encl-{fit}.png"), s, esrc, edims, "sketch", 0, f("ov-encl.png"), "bleed")
    sheet(f"{outdir}/fit.png", [(f("encl-fill.png"), "fill: cover the frame, crop the rest"),
                                (f("encl-contain.png"), "contain: the whole image, bars beside it"),
                                (f("encl-blur.png"), "blur: the whole image over a blurred copy")], 3)

    # Framing at rendered fidelity: the image bleeds, or sits inset within the theme's margin.
    frame(f("board-bleed.png"), board, bsrc, bdims, "rendered", 0, f("ov-board-rendered-bleed.png"), "bleed")
    sheet(f"{outdir}/framing.png", [(f("board-bleed.png"), "bleed: the strip and logo over the image"),
                                    (f("board-rendered.png"), "inset: 6% margin on the theme surface")], 2)

    # A missing source: the proxy fallback, or a placeholder that still shows the crop and the move.
    ph = f("bench-placeholder.png")
    placeholder(ph, bench["visual"]["aspect"], "photos/bench.jpg not found")
    pd = size(ph)
    proxy(f("bench-proxy.png"), bench, " (sketch requested)")
    overlay(f("ov-bench.png"), bench, "sketch", "bleed")
    frame(f("bench-0.png"), bench, ph, pd, "sketch", 0, f("ov-bench.png"), "bleed")
    frame(f("bench-1.png"), bench, ph, pd, "sketch", 1, f("ov-bench.png"), "bleed")
    sheet(f"{outdir}/missing.png", [(f("bench-proxy.png"), "(a) fall back to the proxy card"),
                                    (f("bench-0.png"), "(b) placeholder 3:2, start of the move"),
                                    (f("bench-1.png"), "(b) placeholder, end of the move")], 3)


# ---------------------------------------------------------------- the cut

def narrate(text, wav, voice, piper, voices):
    subprocess.run([piper, "-m", os.path.join(voices, voice + ".onnx"), "-f", wav], input=text, text=True,
                   check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    return probe(wav)


def encode_frames(pattern, wav, hold, seg):
    run(["ffmpeg", "-y", "-hide_banner", "-loglevel", "error", "-framerate", str(FPS), "-i", pattern, "-i", wav,
         "-af", "apad", "-t", f"{hold:.3f}", "-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p",
         "-r", str(FPS), "-c:a", "aac", "-ar", "48000", "-ac", "2", seg])


def photo_segment(scene, src, dims, fidelity, framing, wav, n, work, tag):
    hold = math.ceil((n + PAD) * FPS) / FPS
    ov = os.path.join(work, f"ov-{tag}.png")
    overlay(ov, scene, fidelity, framing)
    frames = os.path.join(work, f"frames-{tag}")
    os.makedirs(frames, exist_ok=True)
    count = round(hold * FPS)
    # M5 (a): the move spans the narration, and the pad holds its last frame.
    jobs = [(os.path.join(frames, f"{i:05d}.png"), min(1.0, i / FPS / n)) for i in range(count)]
    with ThreadPoolExecutor(os.cpu_count() or 4) as pool:
        list(pool.map(lambda j: frame(j[0], scene, src, dims, fidelity, j[1], ov, framing), jobs))
    seg = os.path.join(work, f"seg-{tag}.mp4")
    encode_frames(os.path.join(frames, "%05d.png"), wav, hold, seg)
    return seg


def video_segment(scene, src, wav, n, work, tag):
    v = scene["visual"]
    t0, t1 = (float(str(v["trim"][k]).rstrip("s")) for k in ("in", "out"))
    hold = math.ceil((max(t1 - t0, n) + PAD) * FPS) / FPS
    x0, y0, bw, bh = box("rendered", "inset")
    ov = os.path.join(work, f"ov-{tag}.png")
    overlay(ov, scene, "rendered", "inset")
    level = {"mute": "0", "under": "0.125", "full": "1"}[v.get("audio", "mute")]   # M7: under is -18 dB
    surface = "0x" + THEME["surface"][1:]
    fc = (f"[0:v]fps={FPS},scale={bw}:{bh}:force_original_aspect_ratio=decrease,"
          f"pad={bw}:{bh}:(ow-iw)/2:(oh-ih)/2:color={surface}[v];"
          f"color=c={surface}:s={W}x{H}:r={FPS}[bg];[bg][v]overlay={x0}:{y0}:shortest=1[b];"
          f"[b][2:v]overlay=0:0,tpad=stop_mode=clone:stop_duration=60,format=yuv420p[vo];"
          f"[0:a]volume={level},apad[ca];[1:a]apad[na];[na][ca]amix=inputs=2:duration=first:normalize=0[ao]")
    seg = os.path.join(work, f"seg-{tag}.mp4")
    run(["ffmpeg", "-y", "-hide_banner", "-loglevel", "error", "-ss", str(t0), "-to", str(t1), "-i", src, "-i", wav,
         "-loop", "1", "-i", ov, "-filter_complex", fc, "-map", "[vo]", "-map", "[ao]", "-t", f"{hold:.3f}",
         "-c:v", "libx264", "-preset", "veryfast", "-r", str(FPS), "-c:a", "aac", "-ar", "48000", "-ac", "2", seg])
    return seg, t0, t1


def cut(scenes, media, work, out, piper, voices, voice, stills_dir):
    board, reflow = scenes["board"], scenes["reflow"]
    bsrc, bdims = media["photos/sensor-board.jpg"], size(media["photos/sensor-board.jpg"])
    segs = []
    wav = os.path.join(work, "board.wav")
    n = narrate(board["narration"], wav, voice, piper, voices)
    proxy(os.path.join(work, "proxy-00000.png"), board)
    hold = math.ceil((n + PAD) * FPS) / FPS
    seg = os.path.join(work, "seg-proxy.mp4")
    run(["ffmpeg", "-y", "-hide_banner", "-loglevel", "error", "-loop", "1", "-framerate", str(FPS),
         "-i", os.path.join(work, "proxy-00000.png"), "-i", wav, "-af", "apad", "-t", f"{hold:.3f}",
         "-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-c:a", "aac", "-ar", "48000", "-ac", "2", seg])
    segs.append(seg)
    segs.append(photo_segment(board, bsrc, bdims, "sketch", "bleed", wav, n, work, "board-sketch"))
    segs.append(photo_segment(board, bsrc, bdims, "rendered", "inset", wav, n, work, "board-rendered"))
    wav2 = os.path.join(work, "reflow.wav")
    n2 = narrate(reflow["narration"], wav2, voice, piper, voices)
    seg, t0, t1 = video_segment(reflow, media["clips/reflow.mp4"], wav2, n2, work, "reflow")
    segs.append(seg)
    lst = os.path.join(work, "concat.txt")
    with open(lst, "w") as fh:
        fh.writelines(f"file '{s}'\n" for s in segs)
    run(["ffmpeg", "-y", "-hide_banner", "-loglevel", "error", "-f", "concat", "-safe", "0", "-i", lst, "-c", "copy", out])
    if stills_dir:
        span = t1 - t0
        picks = []
        for label, t in (("first frame: source 00:00:04", 0.05), ("mid-way", span / 2),
                         ("near the out point, 11.5 s", span - 0.1), ("in the pad: the last frame holds", span + 0.3)):
            png = os.path.join(work, f"reflow-{t:.2f}.png")
            run(["ffmpeg", "-y", "-hide_banner", "-loglevel", "error", "-ss", f"{t:.3f}", "-i", seg, "-frames:v", "1", png])
            picks.append((png, label))
        sheet(os.path.join(stills_dir, "video.png"), picks, 2)
    return n, n2, t1 - t0


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("piece")
    ap.add_argument("outdir")
    ap.add_argument("--stills", help="write the committed contact sheets here")
    ap.add_argument("--cut", action="store_true", help="narrate and join a four-scene cut")
    ap.add_argument("--piper", default=shutil.which("piper") or "piper")
    ap.add_argument("--voices", default=os.path.expanduser("~/.local/share/piper-voices"))
    a = ap.parse_args()
    piece = yaml.safe_load(open(a.piece))
    scenes = {s["id"]: s for s in piece["scenes"]}
    media = make_media(os.path.join(a.outdir, "media"))
    work = os.path.join(a.outdir, "frames")
    os.makedirs(work, exist_ok=True)
    if a.stills:
        stills(scenes, media, work, a.stills)
    if a.cut:
        out = os.path.join(a.outdir, "d28b-mockup.mp4")
        n, n2, span = cut(scenes, media, work, out, a.piper, a.voices, piece["voice"], a.stills)
        print(f"{out}: {probe(out):.1f} s; board narration {n:.1f} s, reflow narration {n2:.1f} s, clip {span:.1f} s")


if __name__ == "__main__":
    main()
