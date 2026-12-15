# Photograph and video scenes (d28b): mockup

The mockup shows what the photograph and video forms deliver: a photograph framed by theme, cropped, and given an
optional pan and zoom, and a clip trimmed to one span and framed the same way, each at proxy, sketch and rendered
fidelity. It puts the forms' trade-offs before the owner for deliberation. It is scaffolding: the project does not
maintain it after the gate, it claims nothing about feasibility, and the decisions it provokes live in the forms' design
and in the [description](../../DESCRIPTION.md).

No public subject supplies photographs or footage yet (DESCRIPTION.md § 14), so every image and clip here is a
placeholder that a script generates: a drawn sensor board, a drawn enclosure and `ffmpeg`'s test pattern. No real
person's image appears.

## What it holds

- [`piece.yaml`](piece.yaml): a hypothetical hardware piece, "Inside the sensor board", in five scenes: two
  photographs, two clips and a photograph not yet shot, at proxy, sketch and rendered fidelity. It shows the visual
  blocks the forms read: `source`, `describe`, `fit`, `crop`, `move`, `trim`, `audio` and `aspect`, and the piece's
  `media` root.
- [`notations.yaml`](notations.yaml): one scene written in each notation that M4 and M5 weigh.
- [`stills/`](stills): six contact sheets of 480×270 panels, drawn from the placeholders, and
  [`timing.svg`](stills/timing.svg), the scene timings to scale.
- [`mock.py`](mock.py): a throwaway Python script. It generates the placeholders with ImageMagick and `ffmpeg`'s test
  sources, draws every framing with ImageMagick, and with `--cut` narrates four scenes with `piper` and joins them.

## Running it

```sh
python3 -m venv venv && venv/bin/pip install piper-tts pyyaml
venv/bin/python docs/mockups/d28b/mock.py docs/mockups/d28b/piece.yaml <outdir> \
  --stills docs/mockups/d28b/stills --cut --piper venv/bin/piper
```

It needs ImageMagick 7 (`magick`), `ffmpeg` and `ffprobe` on the `PATH`, the DejaVu fonts at Debian's path, and the
voices in `~/.local/share/piper-voices` (`--voices` overrides it). It writes the placeholders to `<outdir>/media/`,
which stands in for the piece's `media` root, its working frames to `<outdir>/frames/`, and the cut to
`<outdir>/d28b-mockup.mp4`; without `--cut` it writes only the media and the stills. No media enters Git apart from
the six small stills and one SVG (about 140 KB together).

The cut runs about 32 seconds in four scenes: the `board` photograph at proxy, at sketch and at rendered fidelity under one
narration, then the `reflow` clip at rendered fidelity with its sound `under` the narration. On the author's machine
the stills take about 20 seconds and the cut about 3.5 minutes, nearly all of it ImageMagick drawing each moving frame
apart. These figures say nothing about the eventual renderer; the function gate, not this mockup, proves feasibility.

## What it shows

### Where media live (M1)

No media binary enters Git (§ 13, TQ7). The piece names a backed-up `media` directory outside the workspace, and each
`source` resolves against it:

```
<production repository>/                in Git (TQ7)
├── programme.yaml                      under M1 (b), may state media once for every piece
├── pieces/s01-sensor-board.yaml        media: ~/tudeo-media/sensor-demo; source: photos/sensor-board.jpg
└── cuts/                               ignored by Git (M9 of fcb6)

~/tudeo-media/sensor-demo/              outside Git, backed up
├── photos/sensor-board.jpg             4000×3000
├── photos/enclosure.jpg                3000×4000, portrait
├── clips/reflow.mp4                    1440×1080, 20 s, with sound
└── takes/s01-sensor-board/board.wav    a recorded take (043c), beside the media it narrates
```

### The fidelity ladder

[`stills/fidelity.png`](stills/fidelity.png) shows the `board` scene three ways. At proxy it is fcb6's card, which
names the photograph by its `describe`. At sketch (M8 b) the crop applies, unstyled, and the image bleeds to the frame.
At rendered the image sits within the theme's margin on its surface colour, with the logo in the corner (M3). Every
fidelity keeps fcb6's caption strip, which covers the frame's lowest quarter.

![The board scene at proxy, sketch and rendered fidelity](stills/fidelity.png)

### Crop and move (M4, M5, M6)

The scene states a `crop` and a `move.to` as rectangles: a centre and a width, as fractions of the image, with the
height following the 16:9 frame. [`stills/move.png`](stills/move.png) draws both on the source, then three moments of
the rendered scene. The move spans the narration, eased in and out, and the pad holds its last frame;
[`stills/timing.svg`](stills/timing.svg) draws that timing to scale beside the two alternatives.

![The crop and the move on the source, and three moments of the move](stills/move.png)

![Timing of the move and of the trimmed clip](stills/timing.svg)

### Fit (M2) and framing (M3)

[`stills/fit.png`](stills/fit.png) puts a portrait photograph into the 16:9 frame three ways: `fill` crops it, `contain`
shows it whole between bars, and `blur` shows it whole over a blurred copy of itself.
[`stills/framing.png`](stills/framing.png) shows the rendered `board` scene bleeding to the frame and inset within the
theme's margin. In both, the strip and the logo lie over the image.

![A portrait photograph filled, contained and over a blurred copy](stills/fit.png)

![The rendered board scene, bled and inset](stills/framing.png)

### The clip (M7)

The `reflow` scene trims its source to one span, `trim: { in: 4.0s, out: 11.5s }`, and contains the 4:3 picture in the
theme's frame. The clip's 7.5 seconds outlast the narration's 5, so fcb6's hold rule plays the clip out and adds the
pad, during which the last frame holds. [`stills/video.png`](stills/video.png) shows the first, middle and last frames,
each stamped with its source time, and a frame in the pad. Piper's lengths vary by a tenth
or two from run to run, so the timings drawn here differ slightly from a fresh run. The cut plays the clip's placeholder sound, brown noise,
at −18 dB under the narration, so the owner hears `audio: under`.

![The trimmed clip's first, middle and last frames, and a frame in the pad](stills/video.png)

### A photograph not yet shot (M9)

The `bench` scene names `photos/bench.jpg`, which does not exist. [`stills/missing.png`](stills/missing.png) shows
fcb6's fallback, the proxy card noting the sketch requested, beside the alternative: a labelled grid of the scene's
stated `aspect`, over which the crop and the move already run.

![The missing photograph as a proxy card, and as a placeholder grid at the start and end of its move](stills/missing.png)

## Interfaces with neighbouring tasks

| Task | Where d28b meets it |
|---|---|
| `fcb6` | The renderers register for `photograph` and `video` at sketch and rendered through `scene.Register` (D1, A4); the proxy stays D4's generic card. `Renderer.Key` returns the source file's digest, so a replaced photograph re-renders. A clip's `Output.Duration` is its trimmed span, and D10's `tpad` holds its last frame. Three points may not suit the seam: `Scene.Dir` resolves a source against the piece file's directory, but media live outside the workspace (M1); a moving still needs its length before it renders (M6); and `Output` carries no audio (M7) |
| `a214` | The theme reaches the renderers through `scene.Env` (A3). The rendered stills assume § 6's `background: surface`, `framing: { margin: 6%, logo: corner }`; M3 asks a214 for a field that chooses bleed or inset, and M2's `blur` waits on a theme that wants it. The colours here follow § 6's example and are placeholders |
| `6d63` | The schema gains the visual blocks of `piece.yaml` and the `media` field at piece, series and programme level (M1) |
| `043c` | Takes share the media root (M1). A9 restyles the caption strip above proxy fidelity; until then the strip covers the lowest quarter of every photograph and clip (M3) |
| `0ed2` | § 11 plans `ffmpeg` pan and zoom over a static SVG at vector sketch fidelity; M6 decides whether that move and this one share one mechanism |
| `6e8c` | The forms need no tool beyond `ffmpeg`; `tudeo doctor` has nothing new to report. The mockup uses ImageMagick only because it draws stills quickly |
| `cd86`, `78c5` | Neither series has a photograph or a clip yet (§ 14); a hardware subject supplies them when one becomes public |

## Trade-offs for review

Each trade-off states a recommendation. The owner settles or defers each one.

| # | Trade-off | Options | Recommendation |
|---|---|---|---|
| M1 | Where photographs and clips live | (a) a `media` directory that the piece names, as TQ7 has it for takes; (b) the same field, resolving from the piece, then the series, then the programme, as the voice does (M7 of fcb6); (c) Git LFS in the production repository; (d) a directory inside the workspace that Git ignores | (b): in practice one backed-up root per programme, with `photos/`, `clips/` and `takes/` beneath it; `scene.Scene` gains the resolved root beside `Dir`, and 043c resolves takes the same way |
| M2 | How an image of another shape meets the 16:9 frame | (a) `fill`: cover the frame and crop the rest; (b) `contain`: the whole image between bars; (c) `blur`: the whole image over a blurred copy of itself | A `fit` field with (a) by default and (b) on request, for photographs and clips alike; (c) only if a theme asks for it (a214) |
| M3 | How the theme frames media | (a) bleed: the image fills the frame, and the logo and strip lie over it; (b) inset: the image sits within the theme's margin on its surface; (c) the theme chooses between them with a framing field, and a scene may override it | (c), with a214 owning the field; the image's box stays put whether or not a caption shows, as D6 keeps a card's body, so a crop keeps its subject above the strip |
| M4 | How a scene states the crop and the move | (a) rectangles: a centre and a width, as fractions of the image; (b) named moves, such as `push-in` or `pan-left`, about a focus point with a zoom factor; (c) pixel rectangles of the source | (a): it survives a re-shot or resized photograph, an agent writes it from a description, and one notation serves the crop and the move |
| M5 | When the move happens | (a) across the narration, with the pad holding the last frame; (b) keyframes that land on cues, placed by word position (TQ5); (c) a duration the scene states | (a) now; (b) later, in the same notation, if a review asks a move to land on a word |
| M6 | How the renderer seam carries a move | (a) `scene.Scene` gains the narration's length, and the renderer returns a clip of that length; (b) `scene.Output` gains a move for a still, and the cut applies it over the hold, for any form, 0ed2's sketches included | (a): one field, each renderer keeps its own drawing, and a shared package serves 0ed2; D10 already synthesises before it renders, and the segment key already holds the narration key |
| M7 | A clip's own sound | (a) always mute; (b) an `audio` field of `mute`, `under` (−18 dB beneath the narration) or `full`, mute by default; (c) always as recorded | (b): `scene.Output` gains an audio stream, and the cut mixes it where it already pads the narration; footage of a physical process often says something its picture does not |
| M8 | What sketch fidelity shows | (a) the source fitted whole, unstyled, with no crop or move; (b) the crop and the move, unstyled; rendered then adds only the theme | (b): the crop and the move are content the author judges early, and styling is what rendered adds (§ 4.2) |
| M9 | A source that does not exist yet | (a) the proxy card, with a warning, as D1's fallback has it; (b) a labelled grid of the scene's stated `aspect`, with the crop and the move applied and a warning; (c) an error | (b) at sketch and above: no public subject has photographs yet (§ 14), and the author stages the move before the shoot; a missing clip becomes a test pattern for the narration's length |

On M9: PyYAML reads an unquoted `aspect: 3:2` as the base-60 integer 182, so `piece.yaml` quotes it; the design either
asks for the quotes or takes the aspect as a number, such as `1.5`.

The piece's subject and script are samples; the review judges the forms, not the script. The mockup raises no
trade-off on what the task description settles or nobody doubts: one trim span per scene (a second span is a second
scene, since editing beyond trimming lies out of scope), conversion of every clip to 30 frames per second, honouring a
photograph's orientation tag, and no colour grading.
