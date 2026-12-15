#!/usr/bin/env python3
"""Mockup of the files `tudeo voice` and `tudeo cut` write from the narration text (043c).

Scaffolding for the 043c mockup review, not the eventual tudeo. It synthesises each scene's
speech with piper only to measure its length, stretches the scenes that the mockup gives a
recorded take by a stand-in factor (no human take exists yet), lays the scenes end to end by
the walking skeleton's hold rule (fcb6 D6), and writes:

  t01-plan-in-git.srt            captions, SubRip
  t01-plan-in-git.vtt            captions, WebVTT, each cue named by its scene
  t01-plan-in-git.transcript.md  the transcript
  script.md                      the recording script

Captions split each scene's spoken text into cues of at most two lines of 42 characters,
sentence by sentence, and time each cue by its word position within the scene (TQ5).

usage: captions.py PIECE.yaml OUTDIR [--piper PATH] [--voices DIR] [--take-factor F]
"""
import argparse, math, os, re, shutil, subprocess, sys, tempfile
import yaml

LINE, LINES = 42, 2
TAKES = ["title", "one-history", "layout", "task", "ladder", "authority", "queue"]  # the mockup's recorded scenes


def speech(text):
    return " ".join(re.sub(r"\[\[[^\]]*\]\]", " ", text or "").split())


def ceil30(t):
    return math.ceil(t * 30 - 1e-9) / 30


def seconds(s, default):
    if s is None:
        return default
    m = re.fullmatch(r"([0-9.]+)(ms|s)", str(s))
    return float(m.group(1)) / (1000 if m.group(2) == "ms" else 1) if m else default


def length(wav):
    out = subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", wav],
                         check=True, capture_output=True, text=True).stdout
    return float(out.strip())


def greedy(words, width=LINE):
    lines, cur = [], ""
    for w in words:
        if cur and len(cur) + 1 + len(w) > width:
            lines.append(cur)
            cur = w
        else:
            cur = f"{cur} {w}" if cur else w
    if cur:
        lines.append(cur)
    return lines


def wrap(words, width=LINE):
    """One line where the words fit; else two lines as nearly equal as the width allows; else greedy lines."""
    text = " ".join(words)
    if len(text) <= width:
        return [text]
    best = None
    for i in range(1, len(words)):
        a, b = " ".join(words[:i]), " ".join(words[i:])
        if len(a) <= width and len(b) <= width and (best is None or max(len(a), len(b)) < best[0]):
            best = (max(len(a), len(b)), [a, b])
    return best[1] if best else greedy(words, width)


def fits(words):
    return len(wrap(words)) <= LINES


def cues(text):
    """Split spoken text into cues: whole sentences where they fit, else at a comma or colon past half way."""
    words = text.split()
    sentences, cur = [], []
    for w in words:
        cur.append(w)
        if w.endswith((".", "?", "!")):
            sentences.append(cur)
            cur = []
    if cur:
        sentences.append(cur)
    out = []
    for s in sentences:
        while s:
            n = len(s)
            while not fits(s[:n]):
                n -= 1
            if n < len(s):
                for i in range(n, n // 2, -1):
                    if s[i - 1].endswith((",", ":", ";")):
                        n = i
                        break
            out.append(s[:n])
            s = s[n:]
    return out


def stamp(t, sep):
    ms = round(t * 1000)
    h, ms = divmod(ms, 3600000)
    m, ms = divmod(ms, 60000)
    s, ms = divmod(ms, 1000)
    return f"{h:02}:{m:02}:{s:02}{sep}{ms:03}"


def clock(t):
    return f"{int(t // 60)}:{int(t % 60):02}"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("piece")
    ap.add_argument("outdir")
    ap.add_argument("--piper", default=shutil.which("piper") or "piper")
    ap.add_argument("--voices", default=os.path.expanduser("~/.local/share/piper-voices"))
    ap.add_argument("--take-factor", type=float, default=1.1, help="a take's length over the synthetic length")
    a = ap.parse_args()

    p = yaml.safe_load(open(a.piece))
    os.makedirs(a.outdir, exist_ok=True)
    tmp = tempfile.mkdtemp()
    rows, t = [], 0.0
    for sc in p["scenes"]:
        text = speech(sc.get("narration"))
        voice = sc.get("voice") or p.get("voice")
        wav = os.path.join(tmp, sc["id"] + ".wav")
        subprocess.run([a.piper, "-m", os.path.join(a.voices, voice + ".onnx"), "-f", wav], input=text, text=True,
                       check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        synth = length(wav)
        take = sc["id"] in TAKES
        n = synth * a.take_factor if take else synth
        pad = seconds(sc.get("pad"), seconds(p.get("pad"), 0.6))
        hold = ceil30(n + pad)
        rows.append(dict(id=sc["id"], form=sc["form"], text=text, voice=voice, synth=synth, take=take, n=n,
                         start=t, hold=hold, visual=sc.get("visual") or {}))
        t += hold
    shutil.rmtree(tmp)
    total = t

    srt, vtt = [], ["WEBVTT", "", f"NOTE {p['piece']}: captions from the narration text, timed by word position", ""]
    k = 0
    for r in rows:
        cs = cues(r["text"])
        S = sum(len(c) for c in cs)
        s = 0
        times = []
        for c in cs:
            times.append(r["start"] + r["n"] * s / S)
            s += len(c)
        times.append(r["start"] + r["n"])
        for i, c in enumerate(cs):
            k += 1
            body = "\n".join(wrap(c))
            srt += [str(k), f"{stamp(times[i], ',')} --> {stamp(times[i + 1], ',')}", body, ""]
            vtt += [f"{r['id']}-{i + 1}", f"{stamp(times[i], '.')} --> {stamp(times[i + 1], '.')}", body, ""]
    base = os.path.join(a.outdir, p["piece"])
    open(base + ".srt", "w").write("\n".join(srt))
    open(base + ".vtt", "w").write("\n".join(vtt))

    synth_scenes = [r["id"] for r in rows if not r["take"]]
    md = [f"# {p['title']}", "",
          f"{p['piece']} · {clock(total)} · narrated by the author, with a synthetic voice in "
          f"{len(synth_scenes)} of {len(rows)} scenes", ""]
    for r in rows:
        mark = "" if r["take"] else "†"
        md += [f"**[{clock(r['start'])}]**{mark} {r['text']}", ""]
    md += ["† A synthetic voice reads this scene.", "", "## Sources", ""]
    for s in p.get("sources", []):
        md.append(f"- {s['url']} at `{s['commit']}`: {', '.join(s['paths'])}")
    open(base + ".transcript.md", "w").write("\n".join(md) + "\n")

    sc_md = [f"# Recording script: {p['title']}", "",
             f"Piece `{p['piece']}`, {len(rows)} scenes. Save each take in the piece's takes directory under the name "
             "shown, as WAV or FLAC, mono, 48 kHz, 24 bit. Record every take of a piece with the same microphone in "
             "the same room. Leave about half a second of silence before and after the words: `tudeo voice` trims "
             "it and levels every take to the same loudness. A later attempt takes the next number and serves in "
             "place of the earlier one.", "",
             "A ▸ marks a cue, where the picture changes; a short beat there helps. The pace line gives the "
             "synthetic voice's length, a guide and not a target.", ""]
    for i, r in enumerate(rows, 1):
        sc = p["scenes"][i - 1]
        shown = r["visual"]
        what = shown.get("describe") or shown.get("heading") or "; ".join(shown.get("lines", [])[:1]) \
            or "; ".join("$ " + s["type"] for s in shown.get("steps", []) if "type" in s)
        read = " ".join(re.sub(r"\[\[[^\]]*\]\]", "▸", sc["narration"]).split())
        words = len(r["text"].split())
        sc_md += [f"## {i}. {r['id']} → `{r['id']}.1.wav`", "",
                  f"On screen: {what}", "",
                  f"> {read}", "",
                  f"Pace: {words} words, {r['synth']:.1f} s synthetic ({words / r['synth'] * 60:.0f} words a minute)",
                  ""]
    open(os.path.join(a.outdir, "script.md"), "w").write("\n".join(sc_md))

    for r in rows:
        print(f"{r['id']:<12} {r['form']:<22} synth {r['synth']:5.1f}s  narration {r['n']:5.1f}s  "
              f"start {r['start']:6.1f}s  hold {r['hold']:5.2f}s  {'take' if r['take'] else 'synth'}")
    print(f"total {total:.1f}s")


if __name__ == "__main__":
    sys.exit(main())
