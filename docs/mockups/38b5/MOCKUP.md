# Text scenes (38b5): mockup

The mockup shows what the text renderer delivers: the text form at sketch and rendered fidelity, as title pages,
section pages and cited essential points, laid out on one grid, styled by brand and theme, and revealed point by point
at the narration's cues. It puts the task's trade-offs before the owner for deliberation. It is scaffolding: the
project does not maintain it after the gate, it claims nothing about feasibility, and the decisions it provokes live in
the task's design.

The styling comes from a **neutral placeholder theme**. The theme's schema and its application belong to `a214`, which
has no design yet, so every colour, face and mark in the rendered stills stands in for a theme that does not exist. The
review judges the layout, the hierarchy, the citation, the caption and the reveal, not the palette.

## What it holds

- [`scenes.yaml`](scenes.yaml): four text scenes of the first Tableaux piece as a piece would state them: a title page,
  a section page, a cited point, and a list of points that reveal at cues. Comments mark each field the mockup
  proposes; `heading`, `subheading` and `points` are the walking skeleton's.
- [`stills.py`](stills.py): a throwaway Python script that reads `scenes.yaml` and draws every still below as SVG. Its
  text widths come from a rough table of DejaVu Sans advances, not from measurement.
- Review sheets, each a grid of 1920×1080 frames drawn at a reduced scale:
  - [`grid.svg`](grid.svg) and [`type.svg`](type.svg): the layout grid and the typographic hierarchy, at full size.
  - [`ladder-title.svg`](ladder-title.svg), [`ladder-authority.svg`](ladder-authority.svg),
    [`ladder-authorises.svg`](ladder-authorises.svg), [`ladder-one-history.svg`](ladder-one-history.svg): each scene
    at proxy, sketch and rendered fidelity, side by side.
  - [`citation.svg`](citation.svg): four ways a point can show its source (M3).
  - [`captions.svg`](captions.svg): the burned-in caption over a styled card, and the card with captions off (M4).
  - [`reveal.svg`](reveal.svg) and [`reveal-styles.svg`](reveal-styles.svg): frames of a reveal at its cues, and three
    reveal styles at one moment (M5, M6).
- [`frames/`](frames): the twelve full-size frames of the ladders, one SVG per scene and fidelity.

## Regenerating it

```sh
python3 docs/mockups/38b5/stills.py
```

The script needs Python 3 and PyYAML, and rewrites the SVG files beside it; nothing lives outside Git. The reveal shows
as frames rather than a clip, so no video exists to regenerate. The SVGs name DejaVu Sans first and fall back to
Verdana or any sans-serif face. The contributor checks the stills by rasterising them with ImageMagick's own SVG
renderer on the reference host, which draws some strokes in the wrong colour; no browser exists there to check them in.

## What it shows

### The fidelity ladder

Each ladder sheet puts one scene at three fidelities side by side, with captions at `auto` under a synthetic voice
(fcb6 D14), so the caption shows on all three.

| Fidelity | What the text renderer draws |
|---|---|
| proxy | fcb6 D4's card, unchanged: the text centred on `0x1e2430`, a header naming the scene, and D4's caption strip with each `[[cue]]` marker in place (M1, M3 of the skeleton's rulings). No 38b5 code draws it |
| sketch | The page's real layout and hierarchy in the proxy's colours: no brand, a dashed box where the logo goes, a small scene label at the top, and D4's strip without the cue markers (fcb6 A9). Reveals happen at their cues |
| rendered | The same layout styled by the theme: its surface, ink and emphasis colours, its faces, its mark, and a caption strip in its colours |

The sketch lets the author judge a page's layout and its reveals before any theme exists; the rendered page differs from
it only in style (M2).

### The layout grid

[`grid.svg`](grid.svg) draws the grid every page shares: twelve columns of 118 pixels with 24-pixel gutters inside
120-pixel side margins (6.25%), a label row that only the sketch uses, a top band for the kicker and the logo, a content
zone from 180 to 700, a citation line on the baseline at 784, and the caption zone from 820 to 1080, which is fcb6 D4's
strip. The caption zone stays empty of content at every captions setting (M4). The theme may set the margins (§ 6's
`framing.margin`); the zones keep their heights.

### The typographic hierarchy

[`type.svg`](type.svg) sets each role at its size. Two faces serve every page: a display face, bold, and a body face,
regular. The placeholder uses DejaVu Sans for both, the face `tudeo` already embeds (fcb6 Q1).

| Role | Size | Face | Where |
|---|---|---|---|
| Display | 120 | display | The title page's heading |
| Section | 104 | display | The section page's heading |
| Statement | 72 | display | A point page with one point |
| Heading | 80 | display | A point page's heading, above a list |
| Point | 64 | body | Each point of a list |
| Subheading | 48 | body | The title and section pages |
| Kicker | 34 | display, capitals | A short line above a heading, in the emphasis colour |
| Caption | 34 | body | fcb6 D4, fixed |
| Citation | 28 | body | The source line |
| Label | 24 | body | The sketch's scene label |

Each size is a starting size: a box that overflows shrinks by fcb6 D5's `Fit`, as the proxy's body does.

### The three pages

- **Title page** ([`ladder-title.svg`](ladder-title.svg)): an emphasis rule, the kicker, the heading across up to twelve
  columns, the subheading beneath, and the mark in the corner.
- **Section page** ([`ladder-authority.svg`](ladder-authority.svg)): the page inverts to the theme's emphasis colour,
  so a viewer sees a break in the piece at a glance. A rule runs beside the kicker, the heading and the subheading. The
  caption strip sits over the coloured card exactly as it sits over the light one.
- **Point page** ([`ladder-authorises.svg`](ladder-authorises.svg), [`ladder-one-history.svg`](ladder-one-history.svg)):
  one point sets as a statement beside an emphasis rule; several set as a list under a heading. A cited point shows its
  source on the citation line.

### The citation

`cite` names a source of the piece's `sources` by its id, a path within it, and optionally an anchor or lines. The
commit comes from the piece's source entry, so one edit there moves every citation. On screen, option (a) of
[`citation.svg`](citation.svg) reads `SOURCE  github.com/nbyoung/tableaux · README.md § Proposed and authorised tasks`;
the other options add the commit, number a source per point of a list, or show nothing (M3). The citation serves the
audit (`3fac`) whatever the screen shows, since the YAML keeps it.

### The caption over a styled card

[`captions.svg`](captions.svg) keeps fcb6 D4's geometry for the strip: the band from 820 to 1080 across the full width,
text at 34 pixels from 60 to 1860, four lines a page, and D6's pages by word position. Above proxy fidelity the caption
omits the cue markers and takes its colours from the theme, as fcb6 A9 assumes; the placeholder draws the theme's ink at
90% opacity under text in its surface colour. The sheet sets that beside D4's strip as the skeleton draws it, and shows
the card with captions off two ways (M4).

### The reveal at a cue

A point that names a cue appears when the narration reaches it; a plain point shows from the start:

```yaml
points:
  - { text: One history, cue: history }      # appears at [[history]]
  - { text: One set of branches, cue: branches }
  - Git records who did what                 # a plain string shows from the scene's start
```

The cue's time follows the one rule of § 4.1 (TQ5): the spoken words before the marker, over all the spoken words,
times the narration's duration, rounded up to a frame. [`reveal.svg`](reveal.svg) shows five frames of `one-history`
as a 0.3-second fade brings in each point, assuming a synthetic voice at 2.75 words a second; the real times come from
the synthesised narration. The list lays out at its final state, so no point moves when a later one appears. At proxy
fidelity every point shows from the start and the caption shows the markers, as the skeleton's M3 rules.
[`reveal-styles.svg`](reveal-styles.svg) sets three reveal styles side by side at one moment (M6).

### The interfaces with neighbouring tasks

| Task | Where the text form meets it | What the mockup assumes or asks |
|---|---|---|
| `fcb6` D1 | The renderer seam | Text registers renderers at `Sketch` and `Rendered`. A reveal needs the cut to time its states; M7 asks whether `scene.Output` grows to carry them |
| `fcb6` D4 | The proxy card | The proxy learns the new fields, so they raise no warning, and reads a point's `text` from a `{ text, cue }` mapping; today D4 warns on a mapping where text belongs and drops it |
| `fcb6` D6, D14, A9 | The caption | The strip keeps D4's geometry and D6's pages; above proxy it drops the markers and takes the theme's colours (M4) |
| `a214` | Theme application (A3) | The text renderer reads these roles from `scene.Env`: surface, ink, muted, emphasis, the colour on emphasis, rule, caption band and caption text, display and body faces as font files, the mark, and the margin. A brand names a family, such as Inter; the renderer needs the files of its bold and regular weights |
| `6d63` | The piece schema | `layout`, `kicker`, `cite`, and a point as a string or a `{ text, cue, cite }` mapping join the text form's `visual` block |
| `043c` | Narration takes and captions | A recorded take turns `auto` captions off (fcb6 D14); the zone stays reserved under M4 (a). Cue times come from the take's duration as from a synthetic one |
| `0ed2`, `082b` | Other forms' cue events | M7 (b) gives every form one way to hand timed states to the cut |
| `8f24` | The extraction brief | The brief writes every word a card shows, kickers included (M8), and a `cite` for each point it draws from a source |
| `3fac` | The audit | The audit reads `cite` and the piece's sources, whatever the screen shows (M3) |
| `cd86`, `78c5` | The series | Each series sees its own theme through the same three pages; the OKOS series tests the layout against a published brand |

## Trade-offs for review

Each trade-off states a recommendation. The owner settles or defers each one.

| # | Trade-off | Options | Recommendation |
|---|---|---|---|
| M1 | How a text scene picks its page | (a) an explicit `layout` of `title`, `section` or `point`; (b) inference from the fields present | (a): a title and a section page hold the same fields, so only the scene's position could tell them apart, which fcb6 Q3 keeps out of a card. Without `layout`, a scene with `points` takes `point` and any other takes `title` |
| M2 | What sketch fidelity means for text | (a) the real layout and hierarchy in the proxy's colours, with a scene label and no brand, and rendered adds the theme; (b) no sketch renderer, so text goes from proxy to rendered | (a): the author judges layouts and reveals before `a214` lands, and a piece with no theme renders as a sketch with the header noting the request, as D4 notes a fidelity no renderer delivers |
| M3 | How a cited point shows its source | (a) a source line of repository, path and anchor; (b) that line with the commit; (c) a numbered source per point of a list; (d) no source on screen | (a): a viewer can find the source, and the commit, which ages and means little on screen, stays in the YAML for the audit. Add (c) when a piece needs it |
| M4 | The caption zone on a styled card | (a) reserved at every captions setting, so the layout never moves; (b) reserved only while a caption shows, so the content re-centres in the full frame when captions are off | (a): a scene keeps its layout across captions settings as it does across fidelities (M5 of the skeleton), switching captions re-encodes without re-laying out (D14), and the empty band reads as a lower margin |
| M5 | How a point binds to its cue | (a) each point names its cue, `{ text, cue }`; (b) points reveal in order at successive cues, whatever their names; (c) points reveal evenly over the narration, with no markers | (a): the binding survives edits to the narration and to the list, an unmatched cue warns with its position (D12), and a plain string stays static |
| M6 | How a point appears | (a) at once, on the cue's frame; (b) a 0.3-second fade; (c) a fade that also dims the earlier points | (b) as the one built-in reveal: it softens the approximate timing of TQ5 without drawing the eye. Keep (c) for a later request; the task's scope stops at simple reveals |
| M7 | Where cue times meet the renderer | (a) the cut passes the cue times and the hold in `scene.Scene`, and the renderer encodes a clip; (b) the renderer returns one still per state, each tagged with the cue that starts it, and the cut times and fades them as it times caption pages (D6) | (b): renderers stay free of narration and timing, the TQ5 rule lives in one place, and vector and terminal scenes (`0ed2`, `082b`) reuse it. It changes fcb6 D1's `Output`, which the 38b5 design proposes and the owner rules |
| M8 | Text a card derives | (a) none: the YAML states every word, kickers such as "Section 2" and "Part 1" included; (b) the series title, the part number and section numbers derived from the series file and the scene order | (a): derived text ties a card to its position, against fcb6 Q3, or to the series file, which the cut reads only for voice and captions (D3); the extraction brief (`8f24`) writes the words |

The scenes' words are samples: their content belongs to the Tableaux series (`cd86`), and the review judges the text
form, not the script.
