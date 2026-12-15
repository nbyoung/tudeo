# Walking skeleton (fcb6): mockup

The mockup shows what the walking skeleton delivers: one command that turns a piece's YAML into a watchable scratch
cut. It puts the skeleton's trade-offs before the owner for deliberation. It is scaffolding: the project does not
maintain it after the gate, it claims nothing about feasibility, and the decisions it provokes live in the skeleton's
design and in the [description](../../DESCRIPTION.md).

## What it holds

- [`piece.yaml`](piece.yaml): the first Tableaux piece, "A plan that lives in Git", in ten scenes across five forms
  (text, terminal-static, terminal-interactive, vector and screen-capture), every visual at proxy fidelity.
- [`cut.py`](cut.py): a throwaway Python script standing in for `tudeo cut`. For each scene it synthesises the
  narration with `piper`, renders a proxy card, holds the card for the narration's length plus a pad, and concatenates
  the scenes with `ffmpeg`. It caches each scene's segment under a hash of the scene, the voice and the pad.

## Running it

```sh
python3 -m venv venv && venv/bin/pip install piper-tts pyyaml
venv/bin/python docs/mockups/fcb6/cut.py docs/mockups/fcb6/piece.yaml <outdir> --piper venv/bin/piper
```

The voices come from `~/.local/share/piper-voices` (`--voices` overrides it), and `ffmpeg` and `ffprobe` stand on the
`PATH`. The script writes `<outdir>/t01-plan-in-git.mp4`; no media enters Git.

## What it shows

On the author's machine the full cut runs 2 minutes 26 seconds and renders in about 35 seconds. A change to one scene's
narration re-renders that scene alone, and the re-cut takes about 3 seconds. These figures inform the review; the
function gate, not this mockup, proves feasibility.

Each proxy card names what its scene will show: the heading and points of a text scene, the lines of a terminal scene,
the commands of a terminal session, or the description of a diagram or screen capture. A small header names the
scene's position, id, form and fidelity.

## Trade-offs for review

Each trade-off states a recommendation. The owner settles or defers each one.

| # | Trade-off | Options | Recommendation |
|---|---|---|---|
| M1 | What a proxy card shows | (a) what the scene will show; (b) the narration as on-screen text | (a): the narration is heard, and captions arrive with the narration takes (`043c`) |
| M2 | How long a scene holds | (a) narration plus one pad for every scene; (b) a pad per scene in the YAML | (a) with a 0.6-second pad; add (b) only when a review asks for it |
| M3 | Cues at proxy fidelity | (a) strip and ignore them; (b) change the card at the cue's word position | (a): a proxy has no visual event to align, and the first form that renders events adopts cues |
| M4 | Re-cutting after an edit | (a) a per-scene cache keyed by the scene's content; (b) re-render every scene | (a): the author's loop is edit, re-cut, watch, and a 3-second re-cut keeps it tight |
| M5 | Output format | (a) 1920×1080 at 30 fps, H.264 and AAC in MP4; (b) 1280×720 for speed | (a): it matches the release target, so no layout changes between fidelities |
| M6 | How `tudeo` reaches the voice | (a) invoke a `piper` executable from the `PATH` or configuration; (b) bundle a synthesiser | (a): `tudeo` stays one binary, and `tudeo doctor` reports a missing synthesiser |
| M7 | Which voice a piece uses | (a) a `voice` field on the piece; (b) a default from the series theme, which a piece may override | (a) in the skeleton; (b) belongs to the languages (`6d63`) and motifs (`a214`) tasks |
| M8 | The piece YAML the skeleton reads | (a) only `piece`, `voice` and each scene's `id`, `form`, `visual` and `narration`; (b) the full language | (a): the skeleton ignores the other fields, and the languages task (`6d63`) owns the full shape |
| M9 | Where cuts and the cache live | (a) an output directory outside Git, the cache inside it; (b) a directory in the workspace that Git ignores | (b): `cuts/` in the production workspace, listed in its `.gitignore`, so a clone knows where to look |

The piece's script is a sample: its content belongs to the Tableaux series (`cd86`), and the review judges the
skeleton, not the script.
