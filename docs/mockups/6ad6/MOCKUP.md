# Screen-capture scenes (6ad6): mockup

The mockup shows what the screen-capture form delivers: a scene that shows a graphical application, first as a proxy
card, then as one still screenshot at sketch fidelity, then as a scripted capture at rendered fidelity. It covers two
kinds of capture. A scripted browser capture drives an optional headless browser through a web interface, such as
`tableaud serve`. An OBS capture records a desktop application through a Windows-side OBS Studio that `tudeo` controls
over its WebSocket interface from WSL2 (TQ9). OBS only captures; `ffmpeg` composes (TQ10).

The mockup puts the form's trade-offs before the owner for deliberation. It is scaffolding: the project does not
maintain it after the gate, it claims nothing about feasibility, and the decisions it provokes live in the form's
design and in the [description](../../DESCRIPTION.md).

## What it holds

- [`scenes.yaml`](scenes.yaml): two screen-capture scenes of the first Tableaux piece. `front-ends` captures
  `tableaud serve` with a browser; `history` records `gitk` over the demonstration repository with OBS.
- [`config.yaml`](config.yaml): the configuration keys the form adds, `browser` and `obs`.
- [`transcript.txt`](transcript.txt): a mocked session of `tudeo doctor`, `tudeo capture`, `tudeo cut` and
  `tudeo check`, from the first cut to a stale take.
- [`storyboard-browser.svg`](storyboard-browser.svg): the frames that `front-ends` yields, and where each falls
  against the narration.
- [`storyboard-obs.svg`](storyboard-obs.svg): the conversation between `tudeo`, OBS and the author while `history`
  records, and the frames the recording yields.
- [`still-sketch.svg`](still-sketch.svg): `front-ends` at sketch fidelity, one still screenshot above the caption strip,
  at full size.
- [`framing.svg`](framing.svg): three ways to place a capture in the frame (M9).
- [`draw.py`](draw.py): the throwaway script that draws the four SVGs.

## Regenerating it

```sh
python3 docs/mockups/6ad6/draw.py docs/mockups/6ad6
```

The script needs Python 3 alone and redraws the four SVGs in place. Nothing lives outside Git: the mockup holds no video
and no audio. Neither a browser nor OBS exists on the host that drew it, so the storyboards draw the frames a capture
would yield, the screenshots imitate `tableaud`'s pages and `gitk`'s window by hand, and the transcript shows written output,
not recorded output.

## What it shows

### Where `tudeo capture` sits in the workflow

A screen-capture scene starts at proxy fidelity, as every scene does: its card shows `describe`. The author, or an
agent, raises it in the Refine stage (§ 7, stage 4) by writing its capture script and running
`tudeo capture <piece> <scene>`. The command writes a **capture take** into the piece's takes directory, outside Git
beside the narration takes (TQ7). `tudeo cut` then composes the take; it starts no browser and speaks to no OBS (M4).
Until a take exists, the cut warns, names the command, and shows the proxy card, so a cut never fails for want of a
capture (§ 5).

| Fidelity | What the scene shows | Where it comes from |
|---|---|---|
| proxy | The card with `describe` and the caption strip | fcb6's proxy renderer |
| sketch | One still screenshot, unstyled, above the caption strip ([`still-sketch.svg`](still-sketch.svg)) | The first still of a take, or an image the author supplies (M8) |
| rendered | Every still at its cue, or the recording split at its marks, framed by the theme | A capture take, composed by `ffmpeg` |
| final | The rendered scene after the author's review | The same take |

### A browser capture

`front-ends` names its subject and its steps. `tudeo capture` checks the `demo` source out at its cited commit, runs
the `serve` command there on a free port, waits for the page, and drives the browser through the steps. Each `shot`
saves one still, 1920×820: a viewport of 1536×656 CSS pixels at a device scale of 1.25, so the page fills the width
above the caption strip. The browser and the server stop when the script ends ([`transcript.txt`](transcript.txt)).

The cut shows each still from the `[[cue]]` of the same name, by word position (TQ5), with a short cross-fade, and
holds the last still to the end of the hold ([`storyboard-browser.svg`](storyboard-browser.svg)). The first still shows
from the scene's start. Since the narration decides the times, a script edit re-composes the scene and re-captures
nothing. A headless capture shows the page alone, without the browser's frame, address bar or pointer; the click ring in
frame 2 is an optional overlay that `ffmpeg` draws at the box the browser reports for the click's target.

### An OBS capture

`history` names an OBS scene that the author prepared, a window capture of `gitk` running under WSLg. `tudeo capture`
connects to OBS, checks that the scene exists and that the output is 1920×1080 at 30 frames per second (M5 of fcb6),
and prompts the author through the steps. The first Enter switches OBS to the scene and starts the recording; each
further Enter marks a step; the last stops the recording and restores the author's previous scene. `tudeo` then
copies the file from its Windows path into the take, with the marks and the source's commit
([`storyboard-obs.svg`](storyboard-obs.svg)).

The cut splits the recording at the marks and starts each part at the later of its cue and the previous part's end. A
live recording runs at the author's pace, so the visual may outlast the narration: here it runs 17.4 s against 15.9 s,
and the scene holds 18.0 s by fcb6's rule (M2). The recording is a live take; `tudeo` cannot regenerate it, and
`tudeo capture --stale` skips it with a reminder.

### How a capture stays current

Each take records the commit of the source it captured. When the piece later cites a newer commit, `tudeo check`
reports the take as stale and names the command that refreshes it; it refuses nothing, and the cut still uses the old
take (§ 4.3, § 8). A browser take regenerates unattended, so `tudeo capture <piece> --stale` refreshes every stale
browser take in one run. The take records the subject repository's commit, not the build of the subject's executable:
`tableaud` comes from the `PATH`.

### Interfaces with neighbouring tasks

- **fcb6, the scene renderer seam (D1).** One renderer registers for `screen-capture` at sketch and one at rendered.
  `Key` returns the digest of the take's files; `Render` composes them with `ffmpeg`. A missing take is a render error,
  so the scene falls back to its proxy card with a warning, as A4 expects. Two gaps show. `scene.Scene` carries no
  narration, so a renderer cannot place stills at cue times (M3); the seam needs the narration's length and each cue's
  time, for example `Cues map[string]time.Duration` and `Narration time.Duration`. And `scene.Env` does not name the
  takes directory, which 043c defines. The caption strip falls over the capture as D6 and D14 say, and M9 decides what
  it covers.
- **a214, theme application.** Sketch stays unstyled. At rendered fidelity the theme's framing (margin, border, logo)
  shrinks the capture's box; the browser's viewport follows the box, so the page still fills it.
- **043c, narration takes.** Capture takes share the takes directory and its naming; `tudeo voice` and
  `tudeo capture` both end by asking whether to keep the take.
- **6d63, the languages.** The `browser`, `obs`, `steps` and `still` fields join the piece schema, and `tudeo check`
  reports stale takes beside source drift.
- **082b, terminal scenes.** The capture steps widen the terminal form's `steps` of `type` and `wait` with `open`,
  `click`, `scroll`, `shot`, `prompt` and `mark` (M2), so the two forms read alike.
- **6e8c, platform support.** It owns how WSL2 reaches the Windows host, where the OBS password lives, and how a
  Windows path becomes a WSL path; `config.yaml` marks the host as `windows-host`. It also owns whether a Windows-side
  Chrome may serve as the browser (M1).
- **cd86, the Tableaux series.** It needs rendered browser captures of `tableaud`; the `demo` source stands for its
  demonstration repository.

## Trade-offs for review

Each trade-off states a recommendation. The owner settles or defers each one.

| # | Trade-off | Options | Recommendation |
|---|---|---|---|
| M1 | The browser driver and its weight | (a) a Go DevTools-protocol client, such as `chromedp`, driving a Chromium the host already has, which `tudeo doctor` finds; (b) the same client downloading a pinned Chromium, over 100 MB, into a cache on first use; (c) Playwright, an external Node or Python runtime with its own browsers | (a): `tudeo` stays one binary, downloads nothing, and the browser stays optional (§ 11, § 13). The take records the browser's version, since stills may differ between hosts |
| M2 | The form of a capture script | (a) `steps` in the scene's `visual` block: `open`, `click`, `type`, `scroll`, `wait`, `shot` for a browser, `prompt` and `mark` for OBS, beside the terminal form's `type` and `wait`; (b) a script file in another language, such as a Playwright script, that the scene cites by `source` | (a): one vocabulary across forms, readable by the extraction agent (8f24) and checkable by `tudeo check`; add (b) only when a subject needs more than the steps express |
| M3 | What a browser capture yields, and where its timing lives | (a) named stills, one per `shot`, which the cut places at the cues of the same names, with an optional click ring; (b) a screen recording at 30 fps, timed by the steps' waits at capture | (a): a narration edit re-composes and re-captures nothing, and the stills cache well. It needs D1's `scene.Scene` to carry the cue times. Offer (b) as `record: true` for a scene whose point is motion |
| M4 | When a capture runs | (a) only in `tudeo capture`, which writes a take outside Git; the cut composes takes and starts no browser and no OBS; (b) the cut runs a browser capture whenever its key changes, as it renders any other visual; OBS stays a take | (a): the cut stays fast, offline and repeatable, and a failing server or browser never touches it (§ 2). A browser capture becomes a deliberate step, which `--stale` keeps cheap |
| M5 | How a capture stays current with its subject | (a) `tudeo` checks the cited source out at its commit and runs the scene's `serve` command there; the take records the commit, and `tudeo check` reports a stale take; (b) the author starts the subject, `tudeo` opens the URL, and the take records only its date; (c) capture a static export, such as `tableaud export`, from files | (a) for browser captures: the take reproduces from the YAML alone. An OBS take records the cited commit at capture, since `tudeo` starts nothing for it |
| M6 | Who drives an application under OBS | (a) the author, live, with `tudeo` prompting each step and Enter marking it; (b) `tudeo` injects input, through `xdotool` on WSLg's X server or a Windows-side automation tool, so an OBS capture regenerates unattended | (a): OBS captures suit applications a browser cannot reach, which seldom need re-recording; revisit (b) if a series re-records one often |
| M7 | How much `tudeo` sets up in OBS | (a) the author prepares an OBS scene per application; `tudeo` checks it and the video settings, switches to it, records, and restores the previous scene; (b) `tudeo` creates a scene and a window-capture input from a window title in the YAML, and removes them afterwards | (a): input kinds differ between OBS on Windows and on Linux, and an author who already uses OBS keeps their set-up; `tudeo` changes nothing it does not restore |
| M8 | Where the sketch still comes from | (a) the first still of a capture take, or OBS's screenshot of the scene; (b) an image file in the takes directory, from any screenshot tool; (c) `still` where the scene names one, otherwise (a) | (c): a host without a browser or OBS still reaches sketch fidelity, and the still stays outside Git (§ 13) |
| M9 | How a capture sits in the frame ([`framing.svg`](framing.svg)) | (a) fill 1920×1080, and let the caption strip cover the page's lowest quarter; (b) fit into the 1920×820 above the strip, with the browser's viewport shaped to fill it and an OBS recording pillarboxed; (c) fit into the proxy card's body box, below its header | (b): nothing hides under the caption, and the box stays the same whether the caption shows or not, as D6 keeps the proxy's |

The scenes' scripts are samples: their content belongs to the Tableaux series (`cd86`), and the review judges the form,
not the scripts.
