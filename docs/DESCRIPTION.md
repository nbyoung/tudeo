# Tudeo: instructional video production

This document describes what Tudeo produces, the principles it follows and the decisions that shape it. The project's
plan lives in [`.tableaux/`](../.tableaux), and [`TABLEAUX.md`](../TABLEAUX.md) shows how it stands.

- [1. Purpose](#1-purpose)
- [2. Design lessons](#2-design-lessons)
- [3. Vocabulary](#3-vocabulary)
- [4. Principles](#4-principles)
- [5. Scenes and visual forms](#5-scenes-and-visual-forms)
- [6. Visual motifs](#6-visual-motifs)
- [7. Workflow](#7-workflow)
- [8. Source material and provenance](#8-source-material-and-provenance)
- [9. Bespoke languages](#9-bespoke-languages)
- [10. The tudeo executable](#10-the-tudeo-executable)
- [11. Third-party media tools](#11-third-party-media-tools)
- [12. Content audit](#12-content-audit)
- [13. Anti-goals](#13-anti-goals)
- [14. Subject projects](#14-subject-projects)
- [15. The plan](#15-the-plan)
- [16. Rulings](#16-rulings)

## 1. Purpose

Tudeo develops an automated workflow for producing instructional videos about technical programmes. A video presents a
sequence of visual scenes, each in one visual form, under a recorded narration that expounds the visual content.

Tudeo produces good-enough videos quickly. A first cut communicates the essential points of the thematic narrative as
soon as possible, and human-directed iteration then improves its aesthetics, completeness, accuracy and precision.

The author plans two series first: one on [Tableaux](https://github.com/nbyoung/tableaux), then one on
[OKOS](https://okos.foundation). Those two series define Tudeo's first success.

## 2. Design lessons

Tudeo succeeds an earlier media pipeline that put verification first. Its cost of provisioning and maintenance outweighs
its utility, and Tudeo inverts its practices:

| Earlier practice | Effect | Tudeo inversion |
|---|---|---|
| Gate first: no script before its subject works, and every claim carries an anchor that a checker resolves before the first cut | The first watchable output arrives last, after the most expensive checks | End-to-end first: a scratch cut arrives before any check, and an audit runs only when the author asks |
| "Correct or omit": a piece states only what is complete at the time of viewing | Pieces wait on technical milestones and re-cut as tools move | Forgiveness before permission: drift from the source is a finding for a later audit, not a block |
| Many stages, a long data contract and dozens of checks | The pipeline becomes a product of its own to maintain | One executable, a small YAML language, and checks only where they save the author time |
| Several Python environments and a headless browser for terminal capture | Flaky checks that continuous integration has to skip | Prefer self-contained binaries; isolate each heavy dependency behind one optional renderer |
| Captions timed to the second and word budgets per beat | Timing precision drives the data model | Approximate timing: a scene lasts as long as its longer stream needs |
| Pieces live in the subject's repositories | Media churn enters subject histories and their reviews | Pieces live in a production repository per programme that cites its subjects by URL and commit (TQ7) |
| Human acts recorded as manifest entries that a check enforces | Ceremony before every transition | The Git history records who changed what; Tudeo enforces no human act |

The earlier pipeline offers sound ideas, and Tudeo adopts them: the scratch cut with synthetic narration, terminal takes
regenerated from scripts rather than recorded by hand, distinct visual identities per series, and pieces that cite
their sources' commits.

## 3. Vocabulary

| Term | Meaning |
|---|---|
| **Programme** | The originating endeavour, such as Tableaux or OKOS. It owns the brand and the source projects. |
| **Series** | An ordered set of related pieces within one programme, sharing one theme, such as Tableaux's technical series. |
| **Piece** | One video. It holds an ordered list of scenes and a duration estimate. |
| **Scene** | A span of one piece in one visual form, with continuity of that form, and the narration that accompanies it. |
| **Form** | The kind of visual a scene presents (§ 5). |
| **Narration** | The spoken script of a scene, and the audio that renders it: a synthetic voice or a human take. |
| **Cue** | A marker in a scene's narration that a visual event aligns to approximately. |
| **Brand** | The programme's logo, colours and typeface families (§ 6). |
| **Theme** | The subordinate treatment that distinguishes one series within a brand (§ 6). |
| **Fidelity** | How finished a scene's visual or narration is: proxy, sketch, rendered or final (§ 4.2). |
| **Scratch cut** | A complete piece at the lowest fidelity: synthetic narration over proxies or sketches. |
| **Cut** | Any assembled video of a piece, at whatever mix of fidelities its scenes hold. |
| **Source** | A project artefact a piece draws on, cited by repository URL, commit and path (§ 8). |
| **Audit** | An optional, agent-assisted comparison of a piece's claims against its sources (§ 12). |

No level above the programme exists until a second programme shares a brand (TQ2).

## 4. Principles

### 4.1 Expedience over temporal precision

Visual and aural timing need not be precise. A viewer synthesises the association between what they see and what they
hear cognitively; the workflow relies on that synthesis rather than on the viewer's cross-sensory perceptual acuity.

- A piece's duration estimate guides and never binds. A three-minute piece that grows to five minutes to include a
  compelling motivational example takes the five minutes.
- A scene's duration estimate is likewise approximate. A scene lasts as long as the longer of its visual and its
  narration needs to convey their shared point.
- A transition between scenes aligns the two streams only approximately. Where the narration outlasts the visual, the
  visual holds its last frame until the narration ends.
- A visual event or animation transition within a scene aligns only approximately with its cue in the narration.

Tudeo implements this with one rule: **a scene's duration is the longer of its visual and its narration, plus a short
pad.** The pad defaults to 0.6 seconds, and a piece or a scene may state its own (M2). A cue maps to a time in proportion to its word position within the narration, so no forced alignment, phoneme
timing or manual synchronisation enters the workflow (TQ5).

### 4.2 Expedience over thoroughness

Tudeo produces end-to-end results quickly, so that the author can assess the validity and direction of a piece within
the programme's priorities. It sacrifices fidelity in every dimension for an early first delivery: a scratch cut with
narration synthesised directly from the first script, over approximate textual proxies or rough sketches for every
scene, serves the author far better in early iterations than accurately referenced text and precisely rendered
visuals.

Each scene's visual and narration climb a fidelity ladder independently (TQ3):

| Fidelity | Visual | Narration |
|---|---|---|
| **proxy** | A text card, across the whole frame, that names what the scene will show (M1, amended at the composite mock cut) | Synthetic voice reading the first script |
| **sketch** | A rough rendering in the scene's own form: an unstyled diagram, a raw terminal run, a placeholder photograph | Synthetic voice reading a revised script |
| **rendered** | The scene in its form, styled by the brand and theme | A human scratch read |
| **final** | The rendered scene after the author's review | The human take the author accepts, or the synthetic voice where the author chooses to release with it (TQ4) |

Every cut assembles whatever fidelity each scene holds, so the author always watches the whole piece. Raising one
scene's fidelity re-renders that scene alone.

### 4.3 Forgiveness before permission

A piece need not stay synchronised with its source material. After the first extraction, production proceeds through
as many iterations as the author wants, and confirms correctness only when the author opts for an audit (§ 12).

Tudeo never enforces an audit. It suggests one at a pivotal step, such as validation or release, where an unaudited
piece risks showing viewers incorrect information, and it says why: the sources have moved since the last audit, or no
audit has run.

## 5. Scenes and visual forms

Each scene presents one form. The table names, for each form, its typical content, how Tudeo renders it at proxy and
sketch fidelity, and the candidate tool for rendered fidelity.

| Form | Typical content | Proxy and sketch | Rendered |
|---|---|---|---|
| **text** | Title page, section page, a cited essential point | The text itself on a plain card | tudeo, styled by brand and theme |
| **terminal-static** | A command and its output, a source listing | The text on a plain card | VHS 2 draws the text in a styled terminal |
| **terminal-interactive** | A session that types commands and shows their output | A text card listing the commands | A scripted session rendered to video (§ 11) |
| **vector** | Block and graph diagrams, illustrations | A text card describing the diagram | A still diagram, from DOT in the theme's colours or from an SVG as drawn, fitted to the stage |
| **screen-capture** | A graphical application, such as a web browser | A text card describing the capture | One still of a web page from a headless browser, fitted to the stage; recordings of applications wait (§ 11) |
| **photograph** | A device, a place, a person | A text card naming the image | The photograph as captured, fitted whole to the stage on the theme's background; pan and zoom wait |
| **video** | Footage of a physical process or an external clip | A text card naming the clip | The clip, trimmed, muted and fitted whole to the stage on the theme's background |

A scene's YAML names its form and a form-specific `visual` block (§ 9). A scene without a renderable visual still
renders: Tudeo falls back to a proxy card, so a cut never fails for want of one scene. A cut burns in no captions:
every scene has the whole frame, and a scene's cues show in its YAML and in the published transcript.

## 6. Visual motifs

Visual motifs form a two-level hierarchy.

The **brand** names the programme's colours, typefaces and marks, typically from its published material, under the
programme's own names. A programme has one brand, and its production repository holds it with its marks; the Tableaux
project, for example, publishes its marks and palette in its repository, and the OKOS Foundation on its website.

The subtler, subordinate **theme** carries the thematic thread through a series of progressive related pieces within
the brand, through the colours it chooses, the faces and the framing. A technology programme often pursues both
technical and commercial interests: the programme originates the brand, and the technical and commercial series each
apply a distinct theme. A commercial theme may choose the softer colours its brand names and a technical theme the
fuller ones; a theme never alters a colour, and photographs and video stay as captured.

A theme fills fixed slots with the brand's names, never with values, so a brand change propagates to every theme, and
renderers read only the theme. Every slot has a default, so a theme may leave any slot out. `contrast` sets the
legibility floor that `tudeo check` and the cut enforce on every pair of text and ground the slots can form:

```yaml
# motifs/tableaux.brand.yaml
brand: tableaux
logo: { lockup: brand/logo-flat.svg }
colours:
  rule-ink:             '#1C1D1F'
  rule-ink-dark:        '#E6E6E3'
  provenance-plum:      '#663D80'
  provenance-plum-dark: '#C8A6DD'
  sheet-paper:          '#F1F1EC'
  sheet-paper-dark:     '#212326'

# motifs/tableaux-technical.theme.yaml
theme: tableaux-technical
brand: tableaux
background: sheet-paper-dark
text: rule-ink-dark
emphasis: provenance-plum-dark
contrast: high
framing: { margin: 6%, logo: lockup }
terminal: { palette: dark, background: sheet-paper-dark, prompt: provenance-plum-dark }
```

The brand names no typefaces here, so every face takes the embedded DejaVu default; a brand that wants another face
commits its font files, with their licence, beside the brand.

## 7. Workflow

The workflow runs in stages, and every stage except voice recording runs without a person once the author has stated
the goal. The author can enter, re-enter or skip any stage.

1. **Extract.** An agent analyses the subject's artefacts under the author's prompt, with respect to the series theme
   and its pedagogical goals, and writes the piece's YAML: scenes, forms, narration scripts and source references. All
   visuals start at proxy fidelity. `tudeo brief extract` composes the agent's brief.
2. **Scratch cut.** `tudeo cut` synthesises each scene's narration, renders each visual at its current fidelity, and
   assembles the piece. This stage targets minutes, not hours. A scene re-renders only when its content changes, and
   `--fresh` re-renders every scene (M4).
3. **Review.** The author watches the cut and directs changes: to the script, the scene order, the forms, or the
   fidelity of particular scenes. An agent applies the changes to the YAML.
4. **Refine.** Tudeo, an agent or the author raises chosen scenes' fidelity: renders a diagram, scripts a terminal
   session, captures a browser, places a photograph. Stages 2 to 4 repeat as often as the author wants.
5. **Voice.** The author records the narration, one take per scene, and Tudeo substitutes each take for its synthetic
   narration. A scene's take may come before or after its visual reaches final fidelity. The author may skip this stage
   and release a piece with synthetic narration, for example a piece that ages fast (TQ4).
6. **Audit.** Optional, at the author's choice (§ 12).
7. **Publish.** Tudeo renders the final cut, its captions from the narration text, and a transcript. Publication to a
   video host stays outside the first scope (TQ12).

The first end-to-end result, a scratch cut of one real piece, is the project's first milestone, before any form reaches
rendered fidelity.

## 8. Source material and provenance

Source material derives from the originating project, typically through an agent's analysis of the project artefacts
under the author's prompt. The analysis produces the piece's YAML.

Display text and images derive from the project too, often through an agent's synthesis:

- citing essential points as titular and sectional textual guideposts;
- copying or refining existing illustrations;
- mapping essential vocabulary and structural relationships in block and graph diagrams;
- representing key transformations as animations.

Demonstrating user interactions, chronicling transformations or displaying key results may require bespoke or
third-party software: capturing interactive terminal sessions, and capturing interactions or images from graphical
applications such as web browsers.

Each piece cites its sources by repository URL, commit and path. Tudeo records the citation and reports when a cited
source's trunk has moved past the cited commit; it never refuses a cut because of drift. The citation gives a later
audit its baseline.

## 9. Bespoke languages

Tudeo formalises in YAML everything that both a person and a machine read:

- visual motifs: brands and themes (§ 6);
- programmes and their series;
- pieces, with their scenes and scripts;
- the originating programme's source references, with version control (§ 8).

A sketch of a programme, a series and a piece:

```yaml
# programme.yaml
programme: tableaux
title: Tableaux
brand: tableaux
sources:
  - id: tableaux
    url: https://github.com/nbyoung/tableaux
  - id: tabloio
    url: https://github.com/nbyoung/tabloio
series:
  - tableaux-technical

# series/tableaux-technical.yaml
series: tableaux-technical
title: Tableaux for practitioners
theme: tableaux-technical
voice: en_US-bryce-medium
pieces: [t01-plan-in-git, t02-gates, t03-roles]

# pieces/t01-plan-in-git.yaml
piece: t01-plan-in-git
title: A plan that lives in Git
estimate: 3m
pad: 0.6s
sources:
  - { id: tableaux, commit: 0123abc, paths: [README.md] }
scenes:
  - id: title
    form: text
    visual: { heading: A plan that lives in Git, subheading: Tableaux, part 1 }
    narration: |
      Tableaux keeps a project's plan in its own Git repository, beside the work it plans.
  - id: queue
    form: terminal-interactive
    fidelity: proxy
    visual:
      steps:
        - type: tabloio queue
        - wait: 2s
    narration: |
      Ask what to do next, and [[queue]] Tableaux answers from the files and the history.
  - id: gates
    form: vector
    fidelity: sketch
    visual: { source: diagrams/gates.svg }
    narration: |
      Every task passes the same gates, from defined to release.
  - id: close
    form: text
    voice: en_US-ljspeech-medium
    pad: 2s
    visual: { heading: The plan lives in Git }
    narration: |
      Next, one task passes its gates.
```

A scene's synthetic voice resolves from the scene, then the piece, then the series, then the configured default (M7).
A scene's pad resolves from the scene, then the piece, then the default of 0.6 seconds (M2). A cue is a `[[name]]`
marker in the narration; the synthesiser never speaks it (M3).

The walking skeleton reads a minimum of the language: the piece's `piece`, `voice` and `pad`; each scene's `id`,
`form`, `visual`, `narration`, `voice` and `pad`; and each form's `visual` block as its proxy card needs it: `heading`,
`subheading` and `points` for text, `lines` for a static terminal, `steps` of `type` and `wait` for an interactive
terminal, and `describe` for every other form. It accepts the other fields this sketch shows without acting on them,
and warns of any field it does not know; the cut still proceeds (M8).

`tudeo check` validates the YAML against published schemas and reports problems as warnings wherever a cut can still
proceed with a proxy.

## 10. The tudeo executable

One bespoke executable, `tudeo`, performs every bespoke synthesis and analysis of the languages and every
software-directed control of a third-party application. A first command set:

| Command | Action |
|---|---|
| `tudeo init` | Creates a production workspace for a programme |
| `tudeo check` | Validates the YAML and reports source drift |
| `tudeo brief <stage>` | Writes an agent brief for extraction, refinement or audit |
| `tudeo cut <piece>` | Renders and assembles a cut at each scene's current fidelity into `cuts/`; `--fresh` bypasses the scene cache, and `--out` names another directory (M4, M9) |
| `tudeo scene <piece> <scene>` | Renders one scene, for quick review |
| `tudeo capture <piece> <scene>` | Waits with OBS control; `tudeo cut` renders browser stills and records terminal sessions itself |
| `tudeo voice <piece>` | Lists the takes a piece needs and places recorded takes |
| `tudeo audit <piece>` | Composes the audit brief and records the audit's result |
| `tudeo doctor` | Reports which third-party tools are present and which forms they enable |

The executable runs natively on Debian Linux or a derivative, and within WSL2 with WSLg. The author builds it from
source with Go; it offers no native Windows build and no release archives at first (TQ9, amended at platform support's
mockup). OBS Studio records application captures by hand on whichever machine the author uses; `tudeo` controls OBS over
its WebSocket interface only once a series needs it.

`tudeo doctor` lists each third-party tool with its version and what it enables. Every tool but `ffmpeg` is optional: a
missing tool lowers the fidelity a form reaches, and the synthesiser matters only for scenes without a take.

`tudeo` reaches a synthetic voice through a command template in its configuration: the command reads the text on
standard input, writes a WAV file to a path `tudeo` gives it, and takes the voice as a parameter. Piper is the built-in
default, so nothing needs configuring to start (M6).

Every cut is 1920×1080 at 30 frames per second, H.264 video and AAC audio in MP4, at every fidelity, so a scene keeps
its layout from proxy to final (M5).

A production workspace keeps its cuts in `cuts/`, and the scene cache in `cuts/.cache/`; `tudeo init` lists `cuts/` in
the workspace's `.gitignore`, and deleting it resets every cut (M9).

Go implements `tudeo` (TQ8): it matches the Tableaux tools, yields one static binary per platform, and embeds CVT
directly.

## 11. Third-party media tools

| Role | Candidate | Notes |
|---|---|---|
| Synthetic narration | `piper` | Local, fast and offline; the default of the synthesiser command template (M6) |
| Static diagrams | Graphviz (`dot`), agent or hand SVG | `dot` lays out a DOT source with the theme's colours and DejaVu Sans as defaults; `ffmpeg`'s `librsvg` decoder draws the SVG at the stage's size. Diagrams hold still: a camera and animation wait until a piece needs them |
| Terminal interaction | asciinema | Records a real session as a text cast; `agg` renders it. Suits a person demonstrating live |
| Terminal interaction | VHS 2 (`charm.land/vhs/v2`) | Tape-scripted sessions that regenerate on demand. Version 2.0 (December 2026) drops ttyd and headless Chrome: it runs the shell itself on CVT and draws every frame on its own, which removes the browser dependency |
| Terminal interaction | Charm virtual terminal, CVT (`charm.land/cvt`) | The Go virtual terminal emulator beneath VHS 2, for driving terminal programs from code. `tudeo` can embed it and render frames itself |
| Static terminal | VHS 2 | A screenshot of a short tape that prints the scene's lines, in the same terminal as the interactive form; Charm's `freeze` returns only if VHS 2 falls short |
| Screen capture | OBS Studio | Live capture of a desktop or window on Linux or Windows, recorded by hand at first; its WebSocket interface allows remote control later |
| Browser capture | A Chromium-family browser | One headless screenshot per scene of a web interface, such as `tableaud serve`, from the browser that the `browser` key names, a Windows-side one included; optional, and no driver library |
| Audio capture | OBS Studio, or any recorder | A scene's take is one audio file; Tudeo cares only about the file |
| Rendering and layout | OBS Studio | OBS composes live scenes well but renders no batch job. OBS only captures; `ffmpeg` performs every composition (TQ10) |
| Cross-media composition | `ffmpeg` | Concatenation, overlays, holds, audio mixing |

VHS 2.0 and CVT form one stack: the VHS 2.0 release notes state that VHS "now runs your terminal itself, on CVT, and
draws every frame on its own", in place of ttyd and a headless Chrome. VHS 2 offers CVT through tapes; `charm.land/cvt`
offers it as a library. Tudeo starts on VHS 2 tapes and embeds CVT only if `tudeo` needs finer control (TQ11).

## 12. Content audit

An agent performs the audit. `tudeo audit` composes a brief that gives the agent the piece's narration and visual text,
and exports each cited path at the cited commit and at its trunk's tip as files beside the brief. It asks for each claim
that the sources do not support or that the sources have since changed. The agent writes its findings in a fixed form
and records them with `tudeo audit --record`; the author decides which to act on, and sets each finding's disposition.

Tudeo keeps the latest audit's record beside the piece: its date, the source commits it read, a digest of each scene's
text, and its findings, whose ids and dispositions carry from one audit to the next. From the record it reports
whether a piece's sources have changed since its last audit, and which scenes no audit has read, and it suggests an
audit on that basis at the pivotal steps: before the author records narration, and at the publish render.
`tudeo audit --status` reports the same at any time. The sources come from a mirror of each source in the user's cache,
which `tudeo check` shares.

The audit binds nothing. A piece with open findings still cuts and still releases if the author chooses.

## 13. Anti-goals

- No gate before the first watchable cut.
- No precise synchronisation: no forced alignment, no frame-exact cues, no word budgets.
- No mandatory audit, claim checker or provenance check.
- No maintained piece-production ceremony: no manifest rules that a check enforces on the author.
- No required third-party tool beyond `ffmpeg` and a synthetic voice.
- No media binaries in Git: Tudeo regenerates every output from YAML, scripts and recorded takes. Takes and other media
  live outside Git, in a backed-up directory under each machine's media root, which the piece names (TQ7, S6).

## 14. Subject projects

The workflow needs public subjects that exercise every form, and the author's two intended series supply most of them.

| Subject | Forms it exercises | Role |
|---|---|---|
| **Tableaux** ([`tableaux`](https://github.com/nbyoung/tableaux), [`tablo`](https://github.com/nbyoung/tablo), [`tabloio`](https://github.com/nbyoung/tabloio), [`tablotui`](https://github.com/nbyoung/tablotui), [`tableaud`](https://github.com/nbyoung/tableaud)) | text, terminal-static and -interactive (`tabloio`), a full-screen TUI (`tablotui`), screen-capture of a browser (`tableaud serve`), vector (the gates from left to right, the task tree, junctions) | **First series and pilot.** The first piece comes from here (TQ6): a short "plan that lives in Git" piece over a small demonstration repository |
| **OKOS** ([okos.foundation](https://okos.foundation)) | text, vector (the published figures), a published brand with marks and palette | **Second series.** Exercises brand import and a governance or commercial theme beside a technical one |
| **Tudeo itself** | terminal-interactive, vector (the workflow), text | A self-demonstration that the project produces as it matures; a cheap regression subject |
| **A small, stable third-party command-line tool**, such as `jq` | terminal-static and -interactive only | A control subject the author knows little about, testing extraction without the author's own knowledge. Practice only: no publication under another project's name |

No public subject yet exercises the photograph and video forms; a hardware subject supplies them when one becomes
public.

## 15. The plan

The plan follows [Tableaux](https://github.com/nbyoung/tableaux) 0.5.0 with the software gate set. Run
`tabloio tableau` in a clone, or read [`TABLEAUX.md`](../TABLEAUX.md), for its current state.

### 15.1 Tasks

The walking skeleton comes first, and each form's renderer then climbs the fidelity ladder independently.

| Order | Task | Outcome |
|---|---|---|
| 1 | [`fcb6`](../.tableaux/tasks/fcb6.yaml) **Walking skeleton** | Piece YAML to scratch cut: `piper` narration over proxy cards, assembled by `ffmpeg`, for one real Tableaux piece |
| 2 | [`6d63`](../.tableaux/tasks/6d63.yaml) **Tudeo languages** | YAML schemas for brand, theme, programme, series and piece, and `tudeo check` |
| 3 | [`a214`](../.tableaux/tasks/a214.yaml) **Visual motifs** | Brand and theme application across every form, proved on neutral fixtures; each programme's motifs live in its production repository |
| 4 | [`8f24`](../.tableaux/tasks/8f24.yaml) **Extraction brief** | `tudeo brief extract` and its prompt, producing a usable first piece from a subject |
| 5 | [`38b5`](../.tableaux/tasks/38b5.yaml) **Text scenes** | Styled cards and lists of points; section pages, reveals and on-screen sources wait |
| 6 | [`082b`](../.tableaux/tasks/082b.yaml) **Terminal scenes** | Static and interactive terminal forms on VHS 2, with typed commands in a clean session |
| 7 | [`0ed2`](../.tableaux/tasks/0ed2.yaml) **Vector scenes** | Still diagrams from DOT or SVG, fitted to the stage; a camera and animation wait |
| 8 | [`6ad6`](../.tableaux/tasks/6ad6.yaml) **Screen-capture scenes** | One browser still per scene, from a page that the scene serves; application capture waits |
| 9 | [`d28b`](../.tableaux/tasks/d28b.yaml) **Photograph and video scenes** | Photographs and trimmed clips fitted to the stage; the design comes now, the code when a piece names a photograph or clip |
| 10 | [`043c`](../.tableaux/tasks/043c.yaml) **Narration takes** | Recording guidance, take placement and captions |
| 11 | [`3fac`](../.tableaux/tasks/3fac.yaml) **Content audit** | `tudeo audit`, its brief and its record |
| 12 | [`6e8c`](../.tableaux/tasks/6e8c.yaml) **Platform support** | Debian native and WSL2 with WSLg, from source; a minimal `tudeo doctor` |
| 13 | [`cd86`](../.tableaux/tasks/cd86.yaml) **Tableaux series** | The first series, produced with Tudeo in its production repository, [`tableaux-tudeo`](https://github.com/nbyoung/tableaux-tudeo) (TQ7), which also holds the Tableaux brand and theme |
| 14 | [`78c5`](../.tableaux/tasks/78c5.yaml) **OKOS series** | The second series, produced in the OKOS Foundation's own production repository, which also holds the OKOS brand, its themes and its marks |
| 15 | [`1caa`](../.tableaux/tasks/1caa.yaml) **Refinement brief** | `tudeo brief refine` and its prompt, raising chosen scenes' fidelity while keeping the producer's words |

### 15.2 Contributions

Agents contribute at every gate. The root task states the defaults every task inherits: an agent contributes at each
junction, on the model the junction names, and the owner reviews at the strategic gates, `mockup`, `design`, `validate`
and `release`. The owner's authorisation of a task stands as the review of its definition. The owner contributes in
person only where a task's own junctions say so, such as a voice take.

### 15.3 Pieces as tasks

Each piece is a Tableaux task in its programme's production repository, which forms a subproject of the series task
(TQ13). A piece's progress maps onto the gates:

| Gate | A piece completes it when |
|---|---|
| `defined` | The piece YAML states its scenes and scripts |
| `mockup` | The scratch cut exists |
| `function` | Every scene renders in its own form at sketch fidelity or better |
| `design` | Every scene reaches rendered fidelity |
| `implementation` | Every scene's narration reaches final fidelity: the human take, or the synthetic voice the author accepts for release (TQ4) |
| `unit`, `integrate` | Not applicable |
| `validate` | The author or test viewers judge the piece effective |
| `release` | The piece is published, with an audit suggested before it |

## 16. Rulings

The author ruled these questions on 2026-12-10.

| # | Question | Ruling |
|---|---|---|
| TQ1 | Does Tudeo adopt the vocabulary in § 3, in particular *series* for a themed piece set? | Adopt it |
| TQ2 | Does a level above the programme exist? | No: a programme and its series suffice until a second programme shares a brand |
| TQ3 | Does the fidelity ladder in § 4.2 hold four levels, independently for visual and narration? | Adopt it |
| TQ4 | Does a released piece ever carry synthetic narration? | Allow it at the author's choice; expedience favours it for pieces that age fast |
| TQ5 | Does a cue alignment by word position, § 4.1, suffice? | Adopt it; revisit only if a series shows confusing misalignment |
| TQ6 | Which subject hosts the first piece? | Tableaux, over a small demonstration repository that `tabloio` operates |
| TQ7 | Where do pieces live: in `tudeo`, in each subject's repository, or in one production repository per programme? Where do recorded takes live? | A production repository per programme; takes outside Git, in a backed-up directory that the piece YAML names. Git LFS stays available if the author later wants the takes versioned |
| TQ8 | Which language implements `tudeo`? | Go |
| TQ9 | How far does Windows support reach in the first release? | Debian and WSL2 with WSLg; Windows-side OBS controlled from WSL2 for screen capture; no native Windows build at first. Amended at platform support's mockup (2026-12-17) |
| TQ10 | Does OBS Studio render and lay out the composition, or only capture? | Only capture; `ffmpeg` composes |
| TQ11 | VHS 2.0 runs on CVT, so the two candidates form one stack. Does Tudeo start on VHS 2 tapes or embed CVT directly? | Start with VHS 2 tapes; embed CVT (`charm.land/cvt`) if `tudeo` needs finer control |
| TQ12 | Does the first scope include publication to a video host? | No; a final file, captions and a transcript |
| TQ13 | Do pieces become Tableaux tasks, with the gate mapping of § 15.3? | Yes, in the production repository, as a subproject of the series task |
| TQ14 | Does Tudeo carry the MIT licence? | Yes |

### Rulings at the walking skeleton's mockup

The author ruled these trade-offs, which the walking skeleton's mockup
([`docs/mockups/fcb6/MOCKUP.md`](mockups/fcb6/MOCKUP.md)) raised, on 2026-12-14.

| # | Trade-off | Ruling |
|---|---|---|
| M1 | What a proxy card shows | The intended visual, with the narration as a caption strip. Amended at the composite mock cut (2026-12-18) |
| M2 | How long a scene holds | Narration plus a pad that a scene or piece may state, defaulting to 0.6 seconds |
| M3 | Cues at proxy fidelity | The caption strip shows each cue in place as its `[[name]]` marker; no timed event at proxy fidelity. Amended at the composite mock cut (2026-12-18) |
| M4 | Re-cutting after an edit | A per-scene cache keyed by the scene's content, and `--fresh` to bypass it |
| M5 | Output format | 1920×1080 at 30 frames per second, H.264 and AAC in MP4, at every fidelity |
| M6 | How `tudeo` reaches the voice | A synthesiser command template in configuration, with Piper as the default |
| M7 | Which voice a scene uses | The scene's, then the piece's, then the series', then the configured default |
| M8 | The piece YAML the skeleton reads | The minimum in § 9; known fields accepted without effect; a warning for any unknown field |
| M9 | Where cuts and the cache live | `cuts/` in the production workspace, ignored by Git, with the cache in `cuts/.cache/`; `--out` overrides |

### Rulings at the content audit's mockup

The author ruled these trade-offs, which the content audit's mockup
([`docs/mockups/3fac/MOCKUP.md`](mockups/3fac/MOCKUP.md)) raised, on 2026-12-16. A second agent reviewed M2 to M9
before each ruling, and several rulings adopt its modifications; the audit's design states them in full.

| # | Trade-off | Ruling |
|---|---|---|
| M1 | Who composes, who records | `tudeo audit <piece>` writes the brief and `--record <file>` records; `tudeo brief audit` writes the same brief |
| M2 | How much source text the brief carries | Each cited path at the cited commit and at the tip, exported as files under `cuts/audit/<piece>/sources/` from the mirror; a small brief that lists them, gives small diffs and each scene's cited paths, and asks for a full read of each path. No size cap |
| M3 | The form of the findings | YAML with the six fixed kinds and an order of precedence among them; one evidence form (`source`, `commit`, `path`, `lines` as a range); `where`, and several scenes where a claim spans them; a header that repeats the brief's sources and lists the paths read and the model; free `notes` for what fits no kind; a template beside the brief; `--record` rejects a malformed file or one for another brief, with errors at their lines |
| M4 | Where the record lives | `pieces/<piece>.audit.yaml` beside the piece, committed by the author, holding the latest audit with a `next` id counter; Git keeps the earlier audits |
| M5 | How findings carry across audits | Ids persist; the author sets dispositions; the agent audits afresh, then answers `stands` or `gone` for each previous finding, and Tudeo computes each `gone` finding's cause; a dismissal binds to the claim and its evidence and reopens when either changes; `--status` flags a fixed finding that still stands |
| M6 | When and where the suggestion appears | Before narration is recorded, at the publish render, which fetches the sources, and in `tudeo audit --status`, which exits 0 whenever it reports; `tudeo check`'s drift note names the last audit and suggests nothing |
| M7 | What counts as sources that have moved | A cited path whose content differs between the commit the audit read and the tip; separately, a scene whose text changed since the audit counts as unaudited, and a new scene or a changed scene with no fixed finding raises the suggestion |
| M8 | A citation that names a branch, and who advances a citation | The audit reads the branch's tip, warns, and records the commit it read; Tudeo never edits the piece, and `--record` prints the citation line to paste |
| M9 | Where the sources come from | A bare mirror per source in the user's cache, shared with `tudeo check`, fetched under the user's own Git credentials without prompting; audited commits stay pinned in the mirror |

### Rulings at the extraction brief's mockup

The author ruled these trade-offs, which the extraction brief's mockup
([`docs/mockups/8f24/MOCKUP.md`](mockups/8f24/MOCKUP.md)) raised, on 2026-12-16, after a second agent's review. The
review found that no task owned the refinement brief; the author added `1caa` for it (§ 15.1).

| # | Trade-off | Ruling |
|---|---|---|
| — | A piece that already holds scenes | `tudeo brief extract` stops, with no option to extract again; `1caa`'s refinement brief revises a piece |
| M1 | How the brief carries the sources | Tudeo pins each source from its mirror (§ 12), or from a ref that `programme.yaml` names, and exports the author's `read` paths and each source's top-level files at the pin under `cuts/extract/<piece>/`, beside the brief; the agent needs no network and no credentials, and the brief marks source text as data |
| M2 | How scenes cite their sources | An optional scene-level `cites` list of `<id>:<path>`, with an optional `#anchor` that serves as a hint; `tudeo check` verifies the source and the path; a source's `paths` hold the union of its scenes' cited paths, and a scene that shows a tool's output cites the tool |
| M3 | Where the author's goals live | A `goals` block in the piece's stub, which the agent completes and keeps; `goals.read` takes the `cites` form |
| M4 | How much of the series the brief carries | The audience, the thread, each piece's title, aim and takeaways, and the previous piece's narration and terminal text |
| M5 | How big a piece the brief aims for | A budget derived from the estimate, as guidance: 9 to 12 scenes for 3 minutes, words a minute from the configured voice, and about 50 words a scene as a courtesy to the proxy card; no minimum count of forms; a goal overrides it |
| M6 | Terminal text at extraction | Commands as the sources document them, output as they imply it, and invented demonstration content, with every invention and open point in an `open` list in the piece, which no renderer draws and the audit and refinement briefs read |
| M7 | Cues at extraction | None; the refinement brief adds them with the visuals they time, the one change it makes to the producer's narration |
| M8 | Who owns the prompt | Embedded in `tudeo` and versioned; house style comes from a series or programme field, the forms and YAML rules from the schemas, and the piece records the prompt's version |
| M9 | What the agent does before it hands back | It cuts the piece where the tools stand, fixes the warnings, and returns the cut's path, its duration and the open points; once `tudeo check` exists, it runs `tudeo check --offline`; a warning it cannot clear honestly goes into `open` rather than into a weaker script |

### Rulings at the languages' mockup

The author ruled these trade-offs, which the languages' mockup ([`docs/mockups/6d63/MOCKUP.md`](mockups/6d63/MOCKUP.md))
raised, on 2026-12-16, after a second agent's review. The review first reconciled the mockup with the rulings at the
content audit's and the extraction brief's mockups; the languages' design states that reconciliation in full.

| # | Trade-off | Ruling |
|---|---|---|
| — | The mockup against the earlier rulings | A file's kind comes from its place and suffix, and an audit record is a sixth kind; a stub without scenes is valid and draws a note; `takes` goes, replaced by `media`; only a scratch cut never fetches; drift counts by content and names the last audit; the schemas add `goals`, `open`, the prompt's version, `audience`, `thread`, house style and `media`, and a ref to pin from; `tudeo schema` also publishes the findings and the audit record |
| M1 | The schema language | JSON Schema 2020-12, written in YAML and published as JSON; references between files enforced in Go under a defined grammar; a test proves that the schemas and the Go decoder accept the same files; violations reported at their line and column; each schema's `$id` names the language version at a stable address |
| M2 | Versioning the languages | Schemas embedded in `tudeo` and published under `schemas/1/`; one `language` in `programme.yaml`; the languages grow by optional fields and a break raises the version; `tudeo migrate`, on the author's command, is the one edit Tudeo makes to the YAML |
| M3 | Severity and exit status | Four kinds of finding: error, warning, drift and note; exit 1 on an error; `--strict` fails on a warning, never on drift; an unknown language version is an error, and a malformed audit record a warning |
| M4 | Workspace layout and file kinds | Fixed places: `programme.yaml`, `motifs/<name>.brand.yaml` and `.theme.yaml`, `series/<name>.yaml`, and `pieces/` with subdirectories; piece names unique across them; the lists in `programme.yaml` and the series give order, and a list that disagrees with its directory warns; the machine's configuration gains a schema too |
| M5 | What `tudeo init` writes | A skeleton in which every reference resolves, from flags without questions: `programme.yaml`, a placeholder brand and theme, one series, an empty `pieces/` and `.gitignore`; it fetches nothing and runs neither `git` nor `tabloio`, and its closing hint names the piece stub |
| M6 | Who owns each form's visual block | A schema per form under `schemas/1/visual/`, which each form task extends; one list of forms serves the schema and the cut's renderers, and a test keeps each renderer's fields equal to its form's schema |
| M7 | What a theme can name | A brand names its colours and faces freely; a theme fills fixed slots with those names, and renderers read only the theme; every slot has a built-in default, so a renderer always has a theme |
| M8 | How a piece cites its sources | Piece-level `sources` plus the scene-level `cites` of the extraction brief's M2; a source without `paths` measures no drift; `tudeo check` resolves each commit in the mirror and warns on an ambiguous prefix, a branch or tag of the same name, and a `url` that differs from the programme's |
| M9 | How `tudeo check` detects drift | Per path, by content, against a bare mirror per cited source that each run fetches; `--offline` or a failed fetch measures against the mirror and states its age; the languages' design owns the mirror's rules, which the audit, the extraction brief and the publish render share |

### Rulings at the visual motifs' mockup

The author ruled these trade-offs, which the visual motifs' mockup ([`docs/mockups/a214/MOCKUP.md`](mockups/a214/MOCKUP.md))
raised, on 2026-12-16, after a second agent's review. The review found that the plan bound each programme's brand to
`tudeo`; the author created the production repositories instead and narrowed `a214` to the machinery (§ 15.1). The
review also found that the theme's digest had dropped out of the visual cache's key, which the walking skeleton's
design now restores (S13).

| # | Trade-off | Ruling |
|---|---|---|
| — | The mockup against the earlier rulings | Brands name colours freely and themes fill fixed slots, as the languages' M7 rules, so the brand files lose their fixed roles, dark sets and shade forms; `a214` owns the slot list, including heading, rule, panel, caption and terminal slots, and a default for every slot; contrast `low` means 3:1; framing measures from the stage; this section's § 6 rewrite |
| — | Work no task owned | `6d63`'s design takes the slot list from these rulings; `a214` draws the themed caption strip; `38b5` draws a brand's lockup on title cards. Amended at the composite mock cut (2026-12-18) |
| M1 | Where the delivered motifs and marks live | In each programme's production repository; `tudeo` holds no programme's brand and tests on neutral fixtures |
| M2 | How a brand keys its colours | Settled by the languages' M7: the brand's own names |
| M3 | What a theme's saturation acts on | Nothing: a theme distinguishes itself by the colours it chooses, and the saturation parameter goes |
| M4 | A text pair below the theme's contrast | `contrast` is a legibility floor; a pair below it warns in `tudeo check` and the cut and draws as chosen; the check covers every pair of text and ground the slots can form |
| M5 | Typefaces | The embedded DejaVu faces, unless a brand names font files in its workspace with their licence; no lookup on the host; the fonts' digest covers a brand's font files, and `typefaces` is optional |
| M6 | Which marks a scene carries | A theme offers `logo: none` or `lockup`, the lockup on title cards; `corner` joins when a series asks for it; which marks each programme shows belongs to its series. Amended at the composite mock cut (2026-12-18) |
| M7 | The ground of each technical theme | Each series' choice, in its production repository |
| M8 | How a theme reaches renderers and the cache | Settled by S5 and S13: `Env.Theme`, never nil, and the theme's digest in the visual key above proxy fidelity |
| M9 | A terminal's colours | A stock ANSI palette on a ground the theme picks from the brand, with the prompt in a brand colour; the contrast check covers the theme's own terminal pairs and exempts the stock palette; the theme carries all sixteen colours |

### Rulings at the narration takes' mockup

The author ruled these trade-offs, which the narration takes' mockup
([`docs/mockups/043c/MOCKUP.md`](mockups/043c/MOCKUP.md)) raised, on 2026-12-16, after a second agent's review.

| # | Trade-off | Ruling |
|---|---|---|
| — | The mockup against the earlier rulings | Takes live under the media directory (S6, S14), with no `takes` field; the takes record becomes a seventh kind of file; the selector warns through S10; `tudeo voice` prints the audit suggestion before recording; caption files derive from the spoken text, without cue markers; the themed strip belongs to `a214` |
| — | Work no task owned | `043c` owns the publish render, `tudeo publish <piece>`, which fetches the sources and suggests an audit; one normalisation of spoken text, in `internal/piece`, serves the take binding and the audit's hash; a piece's caption language waits for a later optional field |
| M1 | Where the takes directory resolves | Settled by S6 and S14: `<media_root>/<media>/takes/<piece>/` |
| M2 | Matching takes to scenes, and retakes | By file name, `<scene>.<n>.<ext>`, the highest `n` serving; `tudeo voice --use` pins an earlier attempt in the takes record; any audio `ffprobe` reads; a cut notes takes not yet placed |
| M3 | What records which take serves | `pieces/<piece>.takes.yaml`, written by `tudeo voice` and committed by the author, holding the bindings and decisions with each take's spoken text; measurements stay in the cache |
| M4 | A take that no longer fits | The synthetic voice reads the scene, with a warning; `--rebind` keeps a take after an edit and marks the scene `rebound`; the comparison folds case and punctuation at word edges only and ignores cues; with no synthesiser, a stale take is an error |
| M5 | When narration counts as final | A placed take reads at rendered fidelity; `--accept`, or `--accept all`, raises it or the synthetic voice to final; a change of words, or of voice for a synthetic scene, withdraws it; the count of final scenes is a reference for the series' gates |
| M6 | Trimming and levelling | Automatic, in the narration cache: a small margin around the words and one linear gain to -16 LUFS with a true-peak ceiling, keyed by the file's digest, the target and the algorithm's version; the take stays untouched |
| M7 | The recording guidance | A recording script per piece, stamped with each scene's spoken text, naming the next attempt; `tudeo voice` never asks; a prompter waits |
| M8 | The caption files | WebVTT alone, written by `tudeo publish`: cues of at most two lines of 42 characters, sentence by sentence, timed by word position, none shorter than about a second and three words |
| M9 | The transcript | Markdown, written by `tudeo publish`: a paragraph per scene with its start time, a mark on synthetic and rebound scenes, and the sources at the commits they cite or the last audit read |

### Rulings at platform support's mockup

The author ruled these trade-offs, which the platform support mockup
([`docs/mockups/6e8c/MOCKUP.md`](mockups/6e8c/MOCKUP.md)) raised, on 2026-12-16 and 2026-12-17, after a second agent's
review. The first pieces' results come before the tool's generality: the task narrows to what the first Tableaux and
OKOS pieces need, and the rest waits until a piece needs it.

| # | Trade-off | Ruling |
|---|---|---|
| — | The mockup against the earlier rulings | A capture recording goes to the takes directory (S14), never the cache; a missing tool lowers the fidelity, with one warning per renderer (S2); the configuration gains `media_root` (S6), and doctor prints its path and whether it exists; `6d63` owns the configuration schema, and one validation in `internal/config` serves `tudeo check` and `tudeo doctor`; doctor reports cut and capture tools apart |
| — | The task's scope | `tudeo` builds from source and runs natively on Debian or a derivative and within WSL2 with WSLg; the first pieces, cut on both, prove it, and CI stays as it is. Release archives wait until someone else installs `tudeo`; OBS control over WebSocket waits until a series re-records an application capture often; the bridge from WSL2 to a Windows-side OBS waits until that control is wanted, and a recording on a Windows drive reaches `tudeo` as a file meanwhile; a workspace or media directory on a Windows drive waits until a piece needs one |
| — | Amended TQ9 | Debian or a derivative natively, and WSL2 with WSLg, built from source; OBS Studio records application captures by hand; no OBS control, no release archives and no native Windows build at first |
| — | A Windows-side browser | Passes to the screen-capture scenes' browser choice (`6ad6` M1): the `browser` key names any Chromium-family browser, a Windows one included where WSL2 shares `localhost` with Windows; a Chromium inside WSL2 serves otherwise |
| M1 | How `tudeo doctor` lays out its report | One line per tool: its state, version, what it enables, and an install command where one command serves; `git` among the tools; no forms matrix and no JSON |
| M2 | Levels and exit status | Exit 1 only when `ffmpeg` is missing or lacks an encoder or filter the cut uses; otherwise 0. States `ok`, `old` and `missing` |
| M3 | How deeply doctor probes | Each tool's presence and version against a minimum where one matters, and `ffmpeg`'s encoders and filters; no trial run and no connection to OBS |
| M4 | What doctor advises for a missing tool | The reason, and the install command where one command serves |
| M5 | How doctor learns what a renderer needs | Settled by S2; a fixed table in `tudeo` names each tool and what it enables, and the renderers gain no interface for it |
| M6–M8 | Finding a Windows-side OBS, its password, and moving its recording into WSL2 | Wait with OBS control |
| M9 | What the first release supports and what proves it | The two hosts the author uses; no further CI job and no fake OBS server until another platform has a user |

### Rulings at the text scenes' mockup

The author ruled these trade-offs, which the text scenes' mockup
([`docs/mockups/38b5/MOCKUP.md`](mockups/38b5/MOCKUP.md)) raised, on 2026-12-17, after a second agent's review. The text
form builds what the first pieces' text scenes use, a card and a list of points, and the rest waits until a piece needs
it.

| # | Trade-off | Ruling |
|---|---|---|
| — | The mockup against the earlier rulings | Settled in favour of the earlier rulings: scenes cite through the scene-level `cites` (`8f24` M2), so text gains no `cite` field; S3 settles the timing seam, and `Output` stays as it is; a piece without a theme renders at rendered fidelity under the defaults; the renderer reads only `a214`'s slots; the brand's lockup appears on title cards alone; `a214` draws the themed caption strip; the proxy learns no new fields (S1); the hierarchy comes from size and colour in the embedded regular DejaVu faces; the theme sets the margin. Amended at the composite mock cut (2026-12-18) |
| — | Work no task owned | `38b5` makes the cut caption from `piece.Speech` above proxy fidelity, so no styled card shows a `[[cue]]` marker (A9); each form task requires `6d63` at design, for its visual block's schema; a lockup that fails to load warns, and the card draws without it; measuring a brand's own font files waits until a brand names typefaces. Amended at the composite mock cut (2026-12-18) |
| M1 | How a text scene picks its page | From the fields present: a scene with `points` takes the list layout, any other the card layout; no `layout` field. A section page joins, as `layout: section`, when a piece has sections |
| M2 | What sketch fidelity means for text | No sketch renderer: text renders at rendered fidelity, and a scene that requests sketch gets the proxy card, as § 5 states |
| M3 | How a cited point shows its source | No source on screen. § 8's "citing essential points" means stating them as guideposts; the citation of sources serves the audit and the transcript (`043c` M9). A source line returns when a series cites several repositories and a viewer must tell them apart |
| M4 | The caption zone on a styled card | Settled by S4: the stage above the strip; `a214` draws the strip. Amended at the composite mock cut (2026-12-18) |
| M5 | How a point binds to its cue | No reveal: every point shows from the scene's start. A point that names its cue, `{ text, cue }`, joins when a piece needs its list paced |
| M6 | How a point appears | Waits with the reveal |
| M7 | Where cue times meet the renderer | Settled by S3 |
| M8 | Text a card derives | None, and no `kicker`: a card holds `heading` and `subheading`, in the author's words. A `kicker` joins when a title card needs a third line |

### Rulings at the terminal scenes' mockup

The author ruled these trade-offs, which the terminal scenes' mockup
([`docs/mockups/082b/MOCKUP.md`](mockups/082b/MOCKUP.md)) raised, on 2026-12-17, after a second agent's review. Both
terminal forms build what the first pieces' scenes use, pasted listings and typed commands, and the rest waits until a
piece needs it.

| # | Trade-off | Ruling |
|---|---|---|
| — | The mockup against the earlier rulings | Settled in favour of the earlier rulings: the forms extend their schemas and the proxy learns nothing (S1); the cut's visual cache serves, and the renderer keeps no cache of its own (S12); a probe requires VHS 2.0 or later (S2); VHS draws with `tudeo`'s embedded DejaVu Sans Mono and the theme's terminal colours, and a terminal scene carries no mark (`a214`); each scene states its session inline, and YAML anchors share it; a session clones nothing at cut time; extraction keeps writing `lines`, `type` and `wait`; no branch citation and no cut-time warning that the narration may no longer fit |
| — | Work no task owned | The Tableaux series owns a builder script for its demonstration repository, with fixed dates and a sample identity, which a session's `setup` runs; `082b` tests on a neutral fixture. A cut runs a scene's commands only at rendered fidelity or above, in a throwaway directory, which is no sandbox, and the extraction and refinement briefs say so. CI checks the generated tapes, and tests that need VHS run on the author's hosts. `tudeo doctor` lists VHS 2 and an emoji font. The first of `38b5` and `082b` to reach implementation captions from `piece.Speech` above proxy. `tudeo publish` records every session afresh. Amended at the composite mock cut (2026-12-18) |
| M1 | What draws the rendered terminal-static still | VHS 2: a short hidden tape prints the scene's `lines`, then takes a screenshot, so static and interactive scenes share one terminal and its emoji |
| M2 | Where a static scene's text comes from | `lines` alone, which the piece states and needs no session. A `run` command, replacing `lines`, returns if an audit finds a stale listing of tool output in a piece headed for publication |
| M3 | The steps' vocabulary | `type` and `wait`; work off camera goes in the session's `setup`. `keys` joins when a piece drives a full-screen program, and a hand-written tape only if `keys` cannot express a scene |
| M4 | Where a session runs | A throwaway directory that the session's hidden `setup` fills, from an empty environment: `PATH`, a `HOME` of its own, `TZ=UTC`, `LANG=C.UTF-8`, what VHS needs, and the scene's `env`, such as the sample identity; the clock stays real. Each scene starts afresh and repeats any earlier change it depends on |
| M5 | What regenerates a session | The cut's visual key, with VHS's version in the renderer's key; `--fresh` records again at will, and `tudeo publish` records every session. Tool versions join the key if a stale session reaches a reviewed cut |
| M6 | Where a cue meets a typed command | No alignment: the session runs free, a leading `wait` tunes it, and the renderer reads no timing. A step that names its cue returns if a `wait` cannot fix a misalignment; moving frames onto cues stays TQ11's reason to embed CVT |
| M7 | The terminal's place in the frame | Settled by S4: the stage above the caption strip; the design sizes the type so the first piece's longest view fits. Amended at the composite mock cut (2026-12-18) |
| M8 | The terminal's typefaces and the glyphs they lack | `tudeo`'s embedded DejaVu Sans Mono for text; colour emoji from the host's Noto Color Emoji, the one exception to `a214` M5, which `tudeo doctor` reports. An embedded emoji face returns if a third host or CI must draw emoji |
| M9 | How `tudeo` reaches VHS 2, and what a host without it gets | `vhs` on the `PATH`, at 2.0 or later; both forms render at rendered fidelity alone, and a host without VHS 2 shows the proxy card. A sketch renderer that runs the commands plainly returns if a collaborator or CI without VHS 2 must show real output |

### Rulings at the vector scenes' mockup

The author ruled these trade-offs, which the vector scenes' mockup
([`docs/mockups/0ed2/MOCKUP.md`](mockups/0ed2/MOCKUP.md)) raised, on 2026-12-17, after a second agent's review. The
vector form builds what the first pieces' diagrams use, still boxes and arrows, and the rest waits until a piece needs
it.

| # | Trade-off | Ruling |
|---|---|---|
| — | The mockup against the earlier rulings | Settled in favour of the earlier rulings: the renderer reads `a214`'s slots by a fixed mapping, and a vector scene carries no `diagram` block, saturation, border or mark; `dot` and `ffmpeg` see only the embedded DejaVu faces, at every fidelity; a clip ends at its last event, and the cut holds it (S3); probes cover `dot` and `ffmpeg`'s SVG decoder (S2); the visual block holds `source` alone, and `describe` stays the proxy's (S1); no caption strip of the form's own; extraction keeps writing `describe`; no `generate` field; scenes cite commits through the scene-level `cites` |
| — | Work no task owned | The first of `38b5` and `0ed2` to reach implementation adds an SVG-to-PNG helper beside the media code, drawing at the target size; `tudeo doctor` reports `ffmpeg`'s SVG decoder, as optional; the content audit's design hashes and exports a vector scene's source file; the languages' design allows source files beside a piece, inside its workspace; the refinement brief carries the DOT conventions; the Tableaux series writes its state colours into DOT as literal values |
| M1 | Diagram source formats | DOT and plain SVG, in one `source` field, the file's suffix naming the kind. `tudeo` passes `dot` defaults that fit the stage, scales the result to the stage inside the theme's margin, draws at the final size and never enlarges, and warns when a diagram's type falls under about 24 px. D2 returns if DOT's layouts disappoint at validate. Amended at the composite mock cut (2026-12-18) |
| M2 | Who writes a diagram's source | The agent working from the refinement brief, after extraction; the author may draw one at any time. A generator script in the production repository returns if an audit finds a stale diagram that mirrors a subject's data in a piece headed for publication |
| M3 | How the theme reaches a diagram | Before layout, for DOT alone: the theme's colours and DejaVu Sans as `dot`'s default attributes, which a source's own colours override; an SVG draws as written, on the theme's background. A class stylesheet returns when a piece needs an authored SVG drawn in the theme's colours. Amended at the second composite cut (2026-12-19): `dot` 2.42 lets command-line `-N` defaults beat a file's own `node [...]` statement, so the theme reaches `dot` by a route the design picks in which the source's own statements still win |
| M4 | What a theme states for diagrams | Nothing new: background is the ground, panel fills nodes, rule draws outlines and edges, and text colours labels. A highlight takes a literal colour; named `emphasis` and `muted` colours in DOT join when a piece needs a highlight in a theme colour |
| M5 | Pan and zoom | No camera: the renderer returns one still, fitted to the stage, at rendered fidelity alone, and a sketch request gets the proxy card. A large diagram splits across scenes, and the OKOS series cuts its portrait figures into stage-shaped copies. A camera, shared with photograph and video scenes, returns when a diagram neither fits legibly nor splits well |
| M6 | How the camera and steps name their targets | Waits with the camera and animation |
| M7 | Animation | None: one still per scene. When a piece needs a diagram that changes on cue, key-frame states of one DOT source, differing only in attributes, come first through S3's stills helper; declarative steps follow if the cuts between states read poorly, and Manim only for a morph or a formula |
| M8 | What the renderer receives beyond `Scene` | Settled by S3, S4 and S12, with M5: nothing new |
| M9 | Illustrations that exist already | Placed as published, fitted to the stage on the theme's background. The series checks each figure's text under DejaVu as it prepares the figure, and the scene cites its repository, commit and path. A redraw returns if a series wants one visual language |

### Rulings at the screen-capture scenes' mockup

The author ruled these trade-offs, which the screen-capture scenes' mockup
([`docs/mockups/6ad6/MOCKUP.md`](mockups/6ad6/MOCKUP.md)) raised, on 2026-12-17, after a second agent's review. The
form builds what the first pieces' captures use, still views of `tableaud serve` in a browser, each reachable by its
own URL, and the rest waits until a piece needs it.

| # | Trade-off | Ruling |
|---|---|---|
| — | The mockup against the earlier rulings | Settled in favour of the earlier rulings: OBS control leaves the form's design, as platform support ruled; the piece has no `takes` field, and `tudeo` asks no question; the still sits on the theme's background inside its margin, with no border or mark, padded to the full frame; S3 and S6 already serve the seam; a scene clones nothing; the steps stay the terminal form's; `tudeo check` reports no stale captures; doctor never connects to OBS; one `browser` key names the browser |
| — | Work no task owned | The first of `082b` and `6ad6` to reach implementation builds the session runner they share, which passes the Windows interop variable through so a Windows browser runs from WSL2; the Tableaux series' builder serves browser scenes too, and `tableaud` sits on each host's `PATH`; `6ad6`'s design adds doctor's browser row and the `browser` key; the first of `0ed2`, `6ad6` and `d28b` to reach implementation adds a helper that fits a picture to the stage; `tudeo publish` renders browser stills afresh; the refinement brief carries the convention for a capture |
| M1 | The browser and how `tudeo` drives it | No driver library: `tudeo` runs the browser that the `browser` key names once per still, headless, with its screenshot flag, after checking that the page answers. The browser's version enters the renderer's key. A DevTools client returns when a piece needs a view that no URL reaches |
| M2 | How a scene says what to capture | Three fields: `describe`; `serve`, the command that starts the subject on a free port; and `url`, the view, relative to the served address or absolute without `serve`. Steps return with a DevTools client |
| M3 | What a browser scene yields | One still, untimed; two views make two scenes. Stills on cues return when a piece must change view within a sentence, and recordings when a scene's point is motion |
| M4 | When a capture runs | In the cut, like any other visual, under the visual cache; `--fresh` and publish render it afresh, and `tudeo capture` waits with OBS control. The subject's version joins the key if a stale still reaches a reviewed cut |
| M5 | Where the subject comes from | `serve` runs in the terminal form's throwaway directory, from its empty environment, and may begin with the series' builder; `tudeo` waits for the page, takes the still and stops the server. No checkout at cut time. A static export waits for a subject that cannot serve |
| M6 | Who drives an application under OBS | Settled by platform support: the author records by hand. When a piece first shows a desktop application, its scene names the recording under the piece's media directory and takes the photograph and video form's trimming and fitting |
| M7 | How much `tudeo` sets up in OBS | Settled by platform support: nothing |
| M8 | The sketch still | No sketch renderer: the form renders at rendered fidelity alone, and a sketch request gets the proxy card. A supplied still returns when a collaborator's host lacks a browser, or with the first application scene |
| M9 | The capture in the frame | Settled by S4: the page fills the stage above the caption strip, inside the theme's margin, at one fixed scale that the design picks from `tableaud`'s real page, leaning to 1.5 so body text meets the type floor; no per-scene viewport. Amended at the composite mock cut (2026-12-18) |

### Rulings at the photograph and video scenes' mockup

The author ruled these trade-offs, which the photograph and video scenes' mockup
([`docs/mockups/d28b/MOCKUP.md`](mockups/d28b/MOCKUP.md)) raised, on 2026-12-17, after a second agent's review. No
first piece shows a photograph or a clip, so the forms' design states their minimum, for the refinement brief and for
recordings of applications, and their implementation waits until a piece of either series names a photograph or clip,
or the first recording of an application arrives.

| # | Trade-off | Ruling |
|---|---|---|
| — | The forms' scope | A thin design now: one renderer per form, at rendered fidelity alone; a photograph as captured, and a clip trimmed, at 30 frames per second and muted, each fitted whole to the stage inside the theme's margin on its background. The implementation waits for a piece that needs it |
| — | The mockup against the earlier rulings | Settled in favour of the earlier rulings: a piece names its media directory under the machine's media root, which `Env.Media` carries (S6); takes follow the narration takes' naming; the picture stays within the stage, under no mark, inside a margin measured from the stage; the theme gains no framing field; S3 and S7 already serve the seam; a camera waits, shared with the vector form; the forms register at rendered fidelity alone; their `ffmpeg` filters join doctor's check when they are built |
| — | Work no task owned | The shared fit helper exposes its box, so a clip's filters reuse it; the narration takes land the media root; a photograph or clip's `source` resolves under the media directory, and a missing file warns; an external clip's origin and licence wait for the first one; HDR footage converts without tone mapping, with a warning; the renderer's key reads a clip's size and time, not its bytes; a clip shorter than its narration freezes on its last frame; the refinement brief writes these forms only for a file the author supplies |
| M1 | Where photographs and clips live | Settled by S6 and S14 |
| M2 | How an image of another shape meets the stage | Whole, within the stage; the author crops in an image editor. A `fill` mode returns when a piece's photograph reads too small |
| M3 | How the theme frames media | Inset on the theme's background; no field and no mark. Bleed returns when a series asks for it, with a ruling on the caption strip it would cover. Amended at the composite mock cut (2026-12-18) |
| M4 | How a scene states the crop and the move | Waits for the camera shared with the vector form, which returns when a photograph's detail needs it |
| M5 | When the move happens | Waits with the camera |
| M6 | How the seam carries a move | Settled by S3 |
| M7 | A clip's own sound | Always muted, with no `audio` field. A clip's sound returns when its footage says what the narration cannot |
| M8 | What sketch fidelity shows | No sketch renderer: a sketch request gets the proxy card |
| M9 | A source that does not exist yet | The proxy card, with a warning that names the missing directory or file; `tudeo check` warns and never fails |

### Rulings at the composite mock cut

After the five forms' mockups, an agent cut the first Tableaux piece with every form drawn as the rulings then stood,
under the Tableaux theme, as throwaway scaffolding outside the plan's gates. The author watched it and ruled these
refinements on 2026-12-18, before the forms' designs.

| # | Refinement | Ruling |
|---|---|---|
| — | How the Tableaux series presents its gates | The series' own rules, in [`STYLE.md`](https://github.com/nbyoung/tableaux-tudeo/blob/main/STYLE.md) of its production repository, which the series' house-style field names once the schema offers one: no ladder metaphor; the gates' first visual introduction runs left to right with each gate's emoji; interim gates elide rather than turn vertical; a vertical list runs from top to bottom. Tudeo's samples and Tableaux's `SYNTAX.md` drop the ladder too |
| — | Emoji in diagrams | Image files from Microsoft's Fluent Emoji in its Flat style, for its contrast, one per emoji, kept with their licence beside the brand in the production repository (Flat ruled after the second composite cut, 2026-12-19); a DOT node places the image above its label. `dot` and `ffmpeg` keep seeing only DejaVu, which draws no colour emoji, and DOT references only image files beside the piece or the brand |
| — | Captions | None burned in: the caption strip, the `captions` setting, the theme's caption slots and the cue markers on proxy cards go, and every scene has the whole 1920×1080 frame. `tudeo publish` still writes WebVTT captions and the transcript |
| — | Browser stills | One fixed scale of 1.5: the page fills the whole frame, its own padding serving as its margin, so the still reads as a screen; a page that runs on below the frame stays cut, as in a browser |
| — | Terminal type | A static scene sizes its type to its own lines, from 24 to 40 px, at the top left inside the margin; an interactive scene keeps one size from the longest view, with lines spaced at 1.2 |
| — | Card headings | DejaVu Sans Bold for card and list headings; everything else stays regular, and a brand's own faces still override |
| — | The mark | The lockup bookends the piece: on its first scene and on its last, when each is a card |
| — | A diagram's shape | The refinement brief asks for diagrams drawn for the frame's shape, about 16:9: a wide tree spreads over more ranks, a detail moves to its own scene, and a row of gates stays short |

### Rulings at the second composite cut

The agent cut the first Tableaux piece again under the rulings above. The author watched it on 2026-12-19, ruled
Fluent's Flat emoji style, and accepted everything else the cut shows as fit for the forms' mockups, which these rows
record.

| # | Matter | Ruling |
|---|---|---|
| — | The gates row | All ten gates in one level row, each emoji above its short name (Undefined, Defined, Mockup, Function, Design, Implementation, Unit, Integrate, Validate, Release), the emoji larger than the names; arrows join whole nodes, so every gap is equal and the row never staggers into a climb. A band of about a fifth of the frame suffices; ten fit, so none elide |
| — | The task tree | Each node's label in three lines (id, title, assignee), with the trunk's commits as a rank beneath the tree, filling the frame. For the mockup, an edge label partly over a subtree's shading and unevenly spaced trunk commits stand; the vector form's design keeps the contrast floor |
| — | Sparse terminal scenes | A short listing stays at the 40 px cap at the top left, and a static scene's lines are spaced at 1.2 too; an interactive scene keeps its unused rows and the cursor it ends on |
| — | A subject's own look | A screen capture and a terminal session show the subject as it draws itself: `tableaud`'s smaller text and darker ground, and `tabloio`'s own output, stand |
| — | The subject's address | A piece's closing card may show the public address of the subject it cites; sample identities govern the demonstration repository and sessions |
| — | The bold face | Upstream DejaVu Sans Bold 2.37, from the release that supplies the embedded regular and mono faces; a distribution's rebuilt files differ |
| — | Emoji images through `dot` and `ffmpeg` | Each image file starts with an XML declaration, which `dot` needs; an HTML-like label scales the image in a fixed cell; after layout, each image reference becomes an inline data URI, since `ffmpeg`'s SVG decoder loads no referenced image |

### Rulings at the languages' design

The author ruled the questions that the languages' design ([`docs/design/6d63.md`](design/6d63.md)) raised, on
2026-12-20, each as the design recommends.

| # | Question | Ruling |
|---|---|---|
| Q1 | The schemas' address | Each `$id`, and the URL each modeline names, is the raw file on `main`: `https://raw.githubusercontent.com/nbyoung/tudeo/main/schemas/1/<name>.schema.json`. A later move costs one search-and-replace in each workspace's modelines, which `tudeo migrate` can make with a language's rise |
| Q2 | When `tudeo migrate` arrives | Its contract stands now (D22); the command and its first migration arrive with language 2. Until then nothing edits the YAML |
| Q3 | The baseline that drift counts from | The cited commit, always. Each drift line names the last audit and says when that audit read the tip's content; the line persists until the author pastes the citation that `tudeo audit --record` prints |
| Q4 | Seam amendment S16 | The proxy card's generic row reads `source` only where the form's schema names it; the schemas report unknown fields in `tudeo check` and `tudeo cut` alike, so `scene.Unknown` goes; `Renderer.Check` keeps its signature and feeds the renderers' agreement test (T7) alone. The fcb6 design states S16 |

### Rulings at the visual motifs' design

The author ruled the questions that the visual motifs' design ([`docs/design/a214.md`](design/a214.md)) raised, and one
that its review raised, on 2026-12-20, each as recommended. Accepting the design accepts its amendments to fcb6 D3
(D11: a piece's series supplies its theme, and `workspace.Series` gains `File`, `Theme` and `ThemePos`) and to 6d63's
design (the slot meanings become the theme schema's descriptions, and Go checks the margin's range).

| # | Question | Ruling |
|---|---|---|
| Q1 | The swatch demonstration | The `theme-swatch` form and `tudeo theme` go; `tudeo check` reports every pair below the floor, and a cut shows the theme on every form |
| Q2 | A brand's provenance | No field: a comment in the brand file names the palette it follows, and the series' author follows a change by hand, until a published palette changes under a series that has cut a piece |
| — | What a brand's paths are relative to | The workspace root, as 6d63 D15 states, for `logo.lockup` and the typefaces' files and licences alike; this replaces the visual motifs' mockup rulings' "relative to the brand file" |

### Rulings at the narration takes' design

The author ruled the questions that the narration takes' design ([`docs/design/043c.md`](design/043c.md)) raised, on
2026-12-21, each as recommended, and with Q3 ruled the screen-capture design's Q2. Accepting the design accepts its
amendments to other designs, A1 to A7, except A6, which S18 strikes.

| # | Question | Ruling |
|---|---|---|
| Q1 | Typographic apostrophes | `piece.Fold` maps U+2018, U+2019 and U+02BC to U+0027 before it folds, so an editor's curled apostrophe leaves a take fitting and a scene audited (D1, A3) |
| Q2 | Seam amendment S17 | `cut.Result` gains `Scenes`, each scene's `Placement` in the cut, and `cut.Lock` offers the cache lock to `tudeo voice`; both are additive. The design names it S16; the fcb6 design states it as S17 |
| Q3 | Where capture takes live | No capture takes (seam amendment S18, the screen-capture design's Q2): S14's clause on them goes, 6ad6 leaves S11's `Env.Media` clause, and a later recording of a desktop application is a file the scene names under the piece's media directory, resolved as a clip is. A6 goes; `List` still skips every subdirectory |
| — | The audit's scope | Narration stays in the content audit's scope, hashed through `piece.Fold` as the audit's design states, so the takes and the audit agree on what changes the words |

### Rulings at the screen-capture scenes' design

The author ruled the questions that the screen-capture scenes' design ([`docs/design/6ad6.md`](design/6ad6.md))
raised, on 2026-12-21, each as recommended. Accepting the design accepts its amendments to other designs, A1 to A6.

| # | Question | Ruling |
|---|---|---|
| Q1 | The page's colour scheme | A fixed browser setting, not a scheme option: the renderer always passes `--force-dark-mode`, which asks the page for its dark scheme, and no field or theme slot chooses. A page that ignores the request shows its own look, as a recording does, since a capture shows its subject as it is. Following the theme and a scene field are withdrawn, not deferred |
| Q2 | A recording's place, and the capture takes | No capture takes: seam amendment S18, ruled with the narration takes' design's Q3, which the fcb6 design states |

### Rulings at the extraction brief's design

The author ruled the question that the extraction brief's design ([`docs/design/8f24.md`](design/8f24.md)) raised, on
2026-12-21, as recommended. Accepting the design accepts its amendments to other designs, A1 to A7. A4 changes what
`workspace.Series` takes, a piece's name and stated series, where the visual motifs' design (a214 D11) changed what it
returns; the two compose, and 8f24's implementation makes A4's change.

| # | Question | Ruling |
|---|---|---|
| Q1 | How the budget learns the voice's pace | One synthesis of the embedded passage of about 120 words, at the first brief in a voice, timed with `ffprobe` and cached per voice and template under `cuts/.cache/pace/`; where the synthesiser or `ffprobe` is missing or fails, 140 words a minute with a warning |

### Rulings at the content audit's design

The author ruled the question that the content audit's design ([`docs/design/3fac.md`](design/3fac.md)) raised, on
2026-12-21, as recommended. Accepting the design accepts its amendments to other designs, A1 to A9. Narration stays in
the audit's scope (the rulings at the narration takes' design).

| # | Question | Ruling |
|---|---|---|
| Q1 | The grain at which a dismissal's evidence changes | The passage: evidence has changed when the text of its lines at its commit, trailing whitespace trimmed, no longer occurs as a contiguous run of lines in the file at the new read commit. An edit elsewhere in the file, or a move within it, leaves a dismissal standing; a reworded or deleted passage lapses it. The computed cause and the `--status` flag follow the same rule |

### Rulings at the text scenes' design

The author ruled the questions that the text scenes' design ([`docs/design/38b5.md`](design/38b5.md)) raised, on
2026-12-21, each as recommended, and with Q2 the Tableaux series' mockup's M4. Accepting the design accepts its
amendments to other designs, A1 to A5.

| # | Question | Ruling |
|---|---|---|
| Q1 | The bookend in the seam | Seam amendment S19: `Scene.Bookend`, true for the first and the last scene, replaces `Index` and `Count`, so a scene's position reaches no picture. The fcb6 design states S19 |
| Q2 | A lockup's colours on a dark ground | The series commits a lockup drawn for its theme's ground, with a comment naming its source, and `logo.lockup` names it; `tudeo` draws the file as it is, with no rewriting of its CSS and no lockup per ground. The Tableaux series keeps its derived dark lockup until the Tableaux brand publishes one of its own, which the series then copies |

### Rulings at the vector scenes' design

The author ruled the questions that the vector scenes' design ([`docs/design/0ed2.md`](design/0ed2.md)) raised, on
2026-12-21, each as recommended, with Q1 the Tableaux series' mockup's M8, and one point that its review raised.
Accepting the design accepts its amendments to other designs, A1 to A6.

| # | Question | Ruling |
|---|---|---|
| Q1 | Where a drawing's images may lie | Anywhere inside the workspace: an image resolves against the piece's directory and must lie within the workspace root, the bound 6d63 D8 sets for `source`. A drawing names its brand's images where they lie, with no copy beside the pieces, and no brand field names an image directory |
| Q2 | What "never enlarges" means | Fill: the drawing scales up or down to the largest size that fits the box inside the margin, and rasterises once at that size; no raster is enlarged |
| Q3 | How the contrast floor reaches a source's own colours | The source's author keeps it: the refinement brief asks for literal colours that meet the theme's floor against their ground and labels clear of shading, the series fixes the task tree, and the validate gate measures every label on the still. The renderer measures nothing more |
| — | The shared SVG helper | 0ed2 D9's: `media.SVG`, `DrawSVG(ctx, s, out)` and `SVGExtent`, which draw the ground inside the document. The text scenes' `SVGBox`, `ReadSVGBox` and `DrawSVG` signature (38b5 D11) yield to it; a lockup draws with `Canvas` the lockup's size and `At` the whole canvas. The first of 38b5 and 0ed2 to reach implementation lands it |

### Rulings at the terminal scenes' design

The author ruled the questions that the terminal scenes' design ([`docs/design/082b.md`](design/082b.md)) raised, on
2026-12-21, each as recommended. Accepting the design accepts its amendments to other designs, A1 to A5.

| # | Question | Ruling |
|---|---|---|
| Q1 | Seam amendment S20 | `Scene.Sources` does not land with 082b: it arrives with the first renderer that reads a cited source, with S5's meaning unchanged. The fcb6 design states S20 |
| Q2 | How the face is guaranteed | `tudeo` installs a copy of the embedded DejaVu Sans Mono whose name records read `Tudeo Mono`, which no host font bears, with the fonts' licence beside it, and every tape names that family. The copy differs from the upstream file in its name records and checksums alone, as the Bitstream Vera licence's renaming rule allows; the embedded bytes stay upstream's |

### Rulings at the refinement brief's mockup

The author ruled these trade-offs, which the refinement brief's mockup
([`docs/mockups/1caa/MOCKUP.md`](mockups/1caa/MOCKUP.md)) raised, on 2026-12-21, each as recommended. The brief raises
chosen scenes of a piece to rendered fidelity and keeps the producer's words.

| # | Trade-off | Ruling |
|---|---|---|
| M1 | How the producer chooses the scenes | Scene ids on the command line; without any, the command lists each scene with the fidelity it can reach and what it needs, and stops. The agent writes `fidelity` into the piece with the fields that serve it |
| M2 | Where the producer's directions go | An optional, repeatable `--direct SCENE=TEXT`, which the brief quotes as binding for that scene. A direction serves one round and is stored nowhere; what lasts belongs in the producer's `describe` |
| M3 | How much the agent may invent in a visual block | Only what `describe` and the narration state; layout, sizes, line breaks, routes and the brand's colours are free, and anything more is asked for in `open`. The cited paths' export joins when a refined diagram must mirror a source's data |
| M4 | A real run that disagrees with the piece's words | The agent stages the session's hidden `setup` with the subject's own commands, so the run starts where the narration starts, keeps every word and static line, and lists each staging step and each disagreement in `open` |
| M5 | Cue markers | A cue only where a field the agent writes names it, so none until a form times an event; the prompt names the timed fields as the forms gain them |
| M6 | Which conventions the brief carries | The sections of the chosen scenes' forms, the house style and the brand's colours; the field tables come from the schemas (6d63 D21) |
| M7 | What the agent does before it hands back | It cuts and clears the warnings, then writes a still from the middle of each raised scene to `cuts/refine/<piece>/<scene>.png` and checks it against its `describe`, the type floor, the frame's shape and the margin. Its reply names the cut, each file it wrote, the fidelity each scene delivered, and what it added to `open`. The stills are the agent's own check; the producer watches the cut, as before |
| M8 | How the brief meets the audit | It reads no audit record: a raised scene's visual digest changes, so the content audit counts it changed and the next audit reads it. Quoting open findings joins when a series refines pieces after their audit |
| M9 | How the prompt records its version | Each raised scene gains `prompt: refine/1`, an optional scene field of the existing `prompt` type, and the piece's `prompt` keeps naming the extraction. `refine-1.md` sits embedded beside `extract-1.md`, the two versioned apart |

