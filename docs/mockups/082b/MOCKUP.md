# Terminal scenes (082b): mockup

The mockup shows what the terminal scenes deliver: a terminal-static scene as one styled still of a command and its
output, and a terminal-interactive scene as a scripted session that `tudeo` writes as a VHS 2 tape from the scene's
`steps`, records to video, and records again whenever its subject changes. It puts the task's trade-offs before the
owner for deliberation. It is scaffolding: the project does not maintain it after the gate, it claims nothing about
feasibility, and the decisions it provokes live in the task's design.

Ruling TQ11 settles the stack: VHS 2 tapes first, CVT embedded only if `tudeo` needs finer control. The mockup does not
reopen it; M6 and M9 name the points where that "only if" might arrive.

## What it holds

- [`piece.yaml`](piece.yaml): three terminal scenes of the first Tableaux piece. `task` is terminal-static, `queue`
  is terminal-interactive, and `tui` sketches a full-screen session. Every field beyond fcb6's `lines`, `type` and
  `wait` is a proposal for review; 6d63 owns the schema.
- [`queue.tape`](queue.tape): the VHS 2 tape `tudeo` would write from the `queue` scene; the mockup writes it by hand.
- [`session-before.txt`](session-before.txt) and [`session-after.txt`](session-after.txt): the real text of the
  `queue` session, captured from `tabloio` v0.3.0 before and after the subject changes.
- Storyboard frames of the session, [`frame-1.svg`](frame-1.svg) to [`frame-4.svg`](frame-4.svg), and
  [`frame-4-after.svg`](frame-4-after.svg) after the subject changes; [`timeline.svg`](timeline.svg), where the
  cues meet the typed commands; [`geometry.svg`](geometry.svg), the terminal's place in the frame.
- [`static-sketch.svg`](static-sketch.svg) and [`static-rendered.svg`](static-rendered.svg): the terminal-static
  scene at sketch and at rendered fidelity.
- [`glyphs.png`](glyphs.png): the same output drawn with the embedded mono face alone, on the reference host.
- [`frames.py`](frames.py): a throwaway script that draws every SVG from the two transcripts.

VHS 2 is not installed, and VHS 0.11 lacks ttyd and Chrome here, so no frame comes from VHS: `frames.py` draws them.
The colours, the window and the logo corner are placeholders until a214 delivers the Tableaux theme.

## Regenerating it

Nothing here lives outside Git: the mockup holds no video or audio. To capture the transcripts again, build the
weather-station entry of the Tableaux conformance corpus, which stands in for cd86's demonstration repository (TQ6),
and run the session's commands under the session's identity:

```sh
work=$(mktemp -d)
git clone https://github.com/nbyoung/tableaux "$work/tableaux"
git -C "$work/tableaux" checkout cbcb3a2
sh "$work/tableaux/corpus/build.sh" weather-station
cd "$work/tableaux/corpus/build/weather-station"
export GIT_AUTHOR_NAME='Ada Byron' GIT_AUTHOR_EMAIL=ada@example.org
export GIT_COMMITTER_NAME='Ada Byron' GIT_COMMITTER_EMAIL=ada@example.org
tabloio queue --text --width 100
tabloio task 9f31 --text --width 100
```

The "after" transcript adds one commit to a copy of that repository, standing in for a later commit of the subject:

```sh
GIT_AUTHOR_DATE=2026-10-05T12:00:00Z GIT_COMMITTER_DATE=2026-10-05T12:00:00Z \
  tabloio record 9f31 --state nominal --no-reason --no-note -m 'Barometer ICs arrive' --yes
```

Then `python3 docs/mockups/082b/frames.py` redraws every SVG. The narration's length of 15.42 seconds comes from Piper
with `en_US-bryce-medium` reading the `queue` scene's speech; `frames.py` holds it as a constant.
`vhs validate queue.tape` with VHS 0.11 parses the tape; VHS 2's parser has not read it.

## What it shows

### A terminal-static scene

![The terminal-static scene at rendered fidelity](static-rendered.svg)

The `task` scene states the command to run (`run`) and keeps fcb6's `lines` for its proxy card. At sketch fidelity the
still is fcb6's plain card holding the captured text ([`static-sketch.svg`](static-sketch.svg)); at rendered fidelity
it takes the theme's terminal palette, a window, and the theme's framing. The text comes from running the command in
the scene's session at the cited commit, so the still changes when the subject does (M2). The mockup recommends drawing
it with the same engine as the interactive form: a one-step tape that ends in VHS's `Screenshot` (M1).

![The status emoji drawn with DejaVu Sans Mono alone](glyphs.png)

`tabloio`'s views carry their state in emoji: 📝 ⚙ ⚡ for gates, 🔴 🟢 for states, ⛔ for a reason. DejaVu Sans Mono,
the face `tudeo` embeds (fcb6 D5), has ⚙ and ⚡ but not 📝 🔴 🟢 ⛔, and the reference host has no emoji font. Drawn
with that face alone, the status cell loses its meaning and the table's border moves (M8).

### A terminal-interactive scene: steps, tape, frames

The `queue` scene's YAML states where the session runs, its hidden setup, its identity, and its steps; two steps name
the cues their Enter lands on:

```yaml
    visual:
      session:
        name: demo
        source: tableaux
        setup: [sh corpus/build.sh weather-station >/dev/null, cd corpus/build/weather-station]
        env: { GIT_AUTHOR_EMAIL: ada@example.org, … }
        require: [git, tabloio]
      steps:
        - type: tabloio queue --text --width 100
          cue: queue
        - wait: 3s
        - type: tabloio task 9f31 --text --width 100
          cue: task
        - wait: 2s
    narration: |
      Ask what to do next, and [[queue]] tabloio answers from the files and the history:
      a gateway to define, a board to reaffirm, and work that waits.
      [[task]] The sensor board's own view says why: its barometer chips are on backorder.
```

From it `tudeo` writes [`queue.tape`](queue.tape): the frame and theme as `Set` lines, the identity as `Env` lines,
the setup between `Hide` and `Show`, then one block per step. `Output session.txt` asks VHS 2 for a text snapshot
beside the video, which M5 compares between cuts. The tape is a build product in `cuts/.cache/`, not a file the author
edits (M3).

| Frame | Time | What the viewer sees |
|---|---|---|
| [`frame-1.svg`](frame-1.svg) | 0.00 s | The prompt, after the hidden setup |
| [`frame-2.svg`](frame-2.svg) | 1.50 s | Step 1 typing at 45 ms a character |
| [`frame-3.svg`](frame-3.svg) | 2.40 s | `[[queue]]`: Enter, and the queue view; its title scrolls off by two rows |
| [`frame-4.svg`](frame-4.svg) | 10.30 s | `[[task]]`: Enter, and the task's view, held to the end of the scene |

![The last frame of the session](frame-4.svg)

The caption strip under the terminal shows the narration without its markers, as A9 of fcb6 assumes for a visual
above proxy fidelity. The terminal stays above the strip's place whether or not the caption shows (M7,
[`geometry.svg`](geometry.svg)).

### Where the cues meet the typed commands

![The timeline of the queue scene](timeline.svg)

A cue's time is its word position over the narration's length (TQ5): `[[queue]]` falls after 6 of 39 spoken words, at
2.40 s, and `[[task]]` after 26, at 10.30 s. `tudeo` knows each step's typing time (characters times the typing
speed), so it writes a `Sleep` before each step that lands the Enter on its cue. It cannot know how long a command
runs, so each later Enter lands late by the sum of the earlier run times, never early. The session lasts about
12.5 s, the narration 15.42 s, and the scene holds 16.03 s, the last frame cloned (fcb6 D6). The alignment stays
approximate, as § 4.1 asks (M6).

### When the subject changes

![The same frame after the subject moves](frame-4-after.svg)

After one more commit in the subject, Ada's barometer chips arrive: the queue loses its "Work waiting" row, gains a
"Work ready" row, and the task's status reads 🟢 nominal. 28 of the transcript's lines change. The session re-records
from the same YAML with no edit by the author, but its narration still says the chips are on backorder. Regeneration
keeps the picture current and leaves the words behind, so the mockup recommends a warning when a regenerated
transcript differs from the last cut's (M5):

```
$ tudeo cut pieces/t01-plan-in-git.yaml
pieces/t01-plan-in-git.yaml:27:5: warning: scene queue: the session's output changed since the last cut
  (28 lines; session.txt in cuts/.cache/sessions/); its narration may no longer fit
 1/10 title           9.0s  cached
 …
 7/10 queue          16.0s  rendered
```

While capturing the transcripts, the mockup's first run printed the author's own address in the queue's heading:
`tabloio` reads `GIT_AUTHOR_EMAIL` from the environment, which the shell inherits. A session that runs in the author's
environment shows the author's identity, settings and clock, which is why the scene states its own (M4).

### Where it meets fcb6 and the neighbouring tasks

- **fcb6 D1, the renderer seam.** `scene.Scene` carries no cue times and no sources. M6's alignment needs each cue's
  time, and M4's session needs the cited source's URL and commit, so the seam gains two fields, such as
  `Cues map[string]time.Duration` and `Sources`. `Output` takes a 1920×1080 clip, so the renderer pads a terminal it
  records at 1920×820 (M7). A missing `vhs` is a render error, which falls back to proxy (A4) unless M9's sketch
  renderer exists.
- **fcb6 D4, the proxy's `Check`.** The proxy card knows `lines`, and `steps` of `type` and `wait`. A scene at proxy
  fidelity that already states `run`, `session` or `cue` warns of unknown fields, unless the proxy's known set grows
  with this task's fields (M3).
- **fcb6 D8, the segment cache.** The segment key holds the narration key, so a narration edit re-encodes the
  segment. A session records in about its own length, so re-recording it on every narration edit breaks the
  one-scene re-cut fcb6 aims at (P2, 8 s). The renderer keeps its own clip cache, keyed by M5's inputs and the cue
  times, so a narration edit that moves no cue re-encodes without recording.
- **a214, visual motifs.** The theme's `terminal: { palette, font }` maps onto VHS's `Set Theme` and `Set FontFamily`
  once, for both forms (M1, M8).
- **6d63, the languages.** The schema owns `session`, `run`, `cue`, `keys` and `tape`.
- **8f24, the extraction brief.** The brief asks the agent for `run` and `steps`, not pasted output (M2).
- **043c, narration takes.** A recorded take changes the narration's length and so every cue time (M6).
- **3fac, the audit.** M5's warning is the cheap half of what an audit finds; the audit still judges the claims.
- **cd86, the Tableaux series.** It requires rendered terminal scenes at design and supplies the demonstration
  repository that the weather-station entry stands in for here.

## Trade-offs for review

Each trade-off states a recommendation. The owner settles or defers each one.

| # | Trade-off | Options | Recommendation |
|---|---|---|---|
| M1 | What draws the rendered terminal-static still | (a) VHS 2: a one-step tape that ends in `Screenshot`, the same engine as the interactive form; (b) `tudeo` draws the text itself with its embedded fonts, as the proxy card does, with no colour from the program unless it parses ANSI, which is CVT's work; (c) Charm's `freeze`, a third tool built for styled stills | (a): one engine, one theme mapping and one look for both forms; § 5's candidates are (b) and (c), so (a) departs from them |
| M2 | Where a static scene's text comes from | (a) `lines` only, as the extraction agent pastes them, which drift silently; (b) `run` only, captured at render time in the scene's session; (c) `run` where stated, else `lines`, and `lines` always feeds the proxy card | (c): the output regenerates with its subject, a source listing can stay literal, and the proxy needs no run |
| M3 | The steps' vocabulary | (a) fcb6's `type` and `wait`, plus `cue`, `keys` and `hide`; (b) (a), plus a `tape:` file that replaces `steps` with a hand-written tape, under `tudeo`'s own header; (c) a YAML form of every VHS command | (b): the YAML stays small, a full-screen program such as `tablotui` needs only `keys`, and anything rarer goes in a tape the author owns; the proxy's known fields grow with it (fcb6 D4) |
| M4 | Where a session runs | (a) in the author's shell and clone: fast, but it shows the author's identity, settings and clock; (b) in a throwaway clone of the cited source at the cited commit, with hidden `setup`, its own `env`, `HOME` in the work directory, `TZ=UTC` and a fixed locale; (c) in a container | (b): the session depends on the cited commit and the scene, not on the author's shell, and needs no container runtime; a session defined once serves every scene that names it |
| M5 | What regenerates a session | (a) a key of the tape, the cited commit, the cue times, and the versions of `vhs` and each `require`d tool, so a session records again when the author moves the citation or a tool changes; (b) a cited `commit: main` resolved at every cut, so the session follows the trunk; (c) no cache: every cut records every session | (a), with a warning when a recorded transcript differs from the last cut's, since the narration may no longer fit; § 8's drift report prompts the author to move the citation |
| M6 | Where a cue meets a typed command | (a) the step's Enter lands on its cue, its typing before it; (b) the step's typing starts on its cue; (c) no alignment: the tape runs free and the cues go unused above proxy; (d) record free, then freeze frames to move each step onto its cue, which needs each step's time in the recording: a tape reports none, CVT would | (a): the output appears as the narration names it; Enter lands late by earlier run times, within § 4.1's tolerance; (d) is the first concrete trigger for TQ11's "finer control", deferred until validate shows (a) fails |
| M7 | The terminal's place in the frame | (a) the full 1920×1080, the caption strip covering its last eight rows; (b) always 1920×820 above the strip's place, padded to 1080, whatever the captions setting; (c) 820 high with captions and 1080 without, so a captions toggle re-records | (b): a captions toggle re-encodes only (fcb6 D14), nothing hides under the strip, and 23 rows by 116 columns at 26 pixels suit `--width 100`; a view longer than 23 lines scrolls its head off (frame 3) |
| M8 | The terminal's typefaces and the glyphs they lack | (a) VHS 2's own choice through fontconfig on each host, so the same tape looks different on another host; (b) `tudeo` supplies the faces: its embedded DejaVu Sans Mono and an embedded colour emoji face, several megabytes more, through a private fontconfig file; (c) the theme names the faces (a214), the host installs them, `tudeo doctor` reports a missing one, and the cut warns where a transcript holds a glyph no face covers | (c): the binary stays small and the warning catches `glyphs.png`'s failure; the reference host installs an emoji font |
| M9 | How `tudeo` reaches VHS 2, and what a host without it gets | (a) `vhs` on the `PATH`; without it a scene falls back to its proxy card (A4); (b) as (a), but without it a sketch renderer runs the session's commands in a plain pipe and draws the transcript as stills, one per step, with no VHS at all; (c) link `charm.land/vhs/v2` into `tudeo`, if its packages allow, so no host lacks it | (b): § 5's "raw run" sketch costs no tool, so a cut on a host without VHS still shows real output; (c) joins (d) of M6 as a reason to embed CVT, deferred |

The piece's script is a sample: its content belongs to the Tableaux series (cd86), and the review judges the terminal
scenes, not the script.
