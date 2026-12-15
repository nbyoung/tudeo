#!/usr/bin/env python3
"""Mockup of the walking skeleton: piece YAML to scratch cut.

Scaffolding for the fcb6 mockup review, not the eventual tudeo. It synthesises each
scene's narration with piper, renders a proxy card per scene, holds each card for the
longer of its visual and its narration plus a pad, and concatenates the scenes with
ffmpeg. A scene whose YAML and voice have not changed reuses its cached segment.

usage: cut.py PIECE.yaml OUTDIR [--voices DIR] [--piper PATH] [--pad SECONDS]
"""
import argparse, hashlib, json, os, re, shutil, subprocess, sys, tempfile, textwrap, time
import yaml

W, H, FPS = 1920, 1080, 30
FONT = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
MONO = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"
BG, FG, DIM = "0x1e2430", "0xf2f2f2", "0x8a93a6"


def run(cmd, **kw):
    subprocess.run(cmd, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, **kw)


def duration(path):
    out = subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path],
                         check=True, capture_output=True, text=True).stdout
    return float(out.strip())


def card_text(scene):
    """The proxy card names what the scene will show; the narration is heard, not shown."""
    v, form = scene.get("visual") or {}, scene["form"]
    if form == "text":
        lines = [v.get("heading", "")]
        if v.get("subheading"):
            lines += ["", v["subheading"]]
        for p in v.get("points", []):
            lines += ["", "•  " + p]
        return "\n".join(lines), FONT, 64
    if form == "terminal-static":
        return "\n".join(v.get("lines", [])), MONO, 44
    if form == "terminal-interactive":
        cmds = ["$ " + s["type"] for s in v.get("steps", []) if "type" in s]
        return "\n".join(cmds + ["", "[a scripted terminal session]"]), MONO, 48
    return "\n".join(textwrap.wrap(v.get("describe", scene["id"]), 48)), FONT, 52


def render_scene(scene, n, total, voice, piper, pad, cache):
    key = hashlib.sha256(json.dumps([scene, voice, pad, W, H], sort_keys=True).encode()).hexdigest()[:16]
    seg = os.path.join(cache, f"{key}.mp4")
    if os.path.exists(seg):
        return seg, True
    with tempfile.TemporaryDirectory() as tmp:
        speech = re.sub(r"\[\[[^\]]*\]\]\s*", "", scene.get("narration", "")).strip()
        wav = os.path.join(tmp, "n.wav")
        subprocess.run([piper, "-m", voice, "-f", wav], input=speech, text=True, check=True,
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        hold = duration(wav) + pad
        body, font, size = card_text(scene)
        bodyf, headf = os.path.join(tmp, "body.txt"), os.path.join(tmp, "head.txt")
        open(bodyf, "w").write(body)
        open(headf, "w").write(f"{n}/{total}  ·  {scene['id']}  ·  {scene['form']}  ·  proxy")
        vf = (f"drawtext=fontfile={FONT}:textfile={headf}:fontcolor={DIM}:fontsize=30:x=60:y=50,"
              f"drawtext=fontfile={font}:textfile={bodyf}:fontcolor={FG}:fontsize={size}:line_spacing=14:"
              f"x=(w-text_w)/2:y=(h-text_h)/2")
        run(["ffmpeg", "-y", "-f", "lavfi", "-i", f"color=c={BG}:s={W}x{H}:r={FPS}", "-i", wav,
             "-af", f"apad=pad_dur={pad}", "-vf", vf, "-t", f"{hold:.3f}",
             "-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p",
             "-c:a", "aac", "-ar", "48000", "-ac", "2", seg])
    return seg, False


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("piece"), ap.add_argument("outdir")
    ap.add_argument("--voices", default=os.path.expanduser("~/.local/share/piper-voices"))
    ap.add_argument("--piper", default=shutil.which("piper") or "piper")
    ap.add_argument("--pad", type=float, default=0.6)
    a = ap.parse_args()
    piece = yaml.safe_load(open(a.piece))
    voice = os.path.join(a.voices, piece.get("voice", "en_US-bryce-medium") + ".onnx")
    cache = os.path.join(a.outdir, "cache")
    os.makedirs(cache, exist_ok=True)
    start, scenes = time.time(), piece["scenes"]
    segs = []
    for n, s in enumerate(scenes, 1):
        seg, hit = render_scene(s, n, len(scenes), voice, a.piper, a.pad, cache)
        print(f"{n:2}/{len(scenes)} {s['id']:<12} {duration(seg):5.1f}s {'cached' if hit else 'rendered'}", file=sys.stderr)
        segs.append(seg)
    listf = os.path.join(a.outdir, "concat.txt")
    open(listf, "w").write("".join(f"file '{os.path.abspath(s)}'\n" for s in segs))
    out = os.path.join(a.outdir, f"{piece['piece']}.mp4")
    run(["ffmpeg", "-y", "-f", "concat", "-safe", "0", "-i", listf, "-c", "copy", out])
    print(f"{out}: {duration(out):.1f}s in {time.time() - start:.1f}s", file=sys.stderr)


if __name__ == "__main__":
    main()
