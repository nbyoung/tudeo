# Refinement brief: t02-passes-gates, "One task passes its gates"

`tudeo brief refine` composed this brief with prompt `refine/1` of tudeo v0.0.0-20261219203352-8aa347652c95. It
stands alone: everything you need is here, in the piece file it names, and in the workspace around it.

## 1. Your task

The piece `pieces/t02-passes-gates.yaml` is one instructional video: eleven scenes, each a visual under the narration
a synthetic voice reads. An extraction agent wrote it with prompt `extract/1`, and the producer has revised it since.
Every visual is a proxy, a text card that names what the scene will show. The producer has chosen six scenes to raise
to rendered fidelity, where each shows its real form: a styled card, a terminal, a diagram. You write what each
form's renderer needs, so that the next `tudeo cut` draws those scenes for real.

You change the piece in these ways, and no other:

- on each scene in § 2, set `fidelity: rendered` and add `prompt: refine/1`;
- add to its `visual` block the fields its form needs (§ 4), beside the fields already there;
- write the files those fields name, beside the piece;
- add `[[cue]]` markers to its narration only where its visual names that cue (§ 5);
- append items to `open`.

**The words are the producer's.** Keep every word of every narration, every field already in a visual block
(`describe`, `heading`, `points`, `lines`, `steps`), and `goals`, `sources`, `cites`, `prompt` and the other five
scenes, exactly as they stand. Where you think a word is wrong, or a real run disagrees with it, say so in `open`;
the producer decides.

Change no file other than the piece, the files you write beside it, and what you cut into `cuts/`.

## 2. The scenes to raise

| # | Scene | Form | Now | Raise to | What you write |
|---|---|---|---|---|---|
| 1 | `title` | text | proxy | rendered | Nothing beyond the fidelity: the card draws its heading and subheading |
| 2 | `gate-row` | vector | proxy | rendered | A DOT source drawn from its `describe` |
| 4 | `status-file` | terminal-static | proxy | rendered | Nothing beyond the fidelity: the terminal draws its `lines` |
| 5 | `record` | terminal-interactive | proxy | rendered | A `session` in which its `steps` run |
| 10 | `roll-up` | vector | proxy | rendered | A DOT source drawn from its `describe` |
| 11 | `close` | text | proxy | rendered | Nothing beyond the fidelity: the list draws its heading and points |

The producer's directions, which bind you:

- **roll-up.** Draw the states in the series' colours.

The scenes `risk`, `git-supplies`, `history`, `review` and `stalled` stay at proxy fidelity, untouched.

## 3. What binds you

### The piece's own words

A visual's `describe` is your specification. Draw what it names, in its words; the layout, the sizes, the line
breaks and the routes of arrows are yours to choose. A node, a label or a fact that neither `describe` nor the
scene's narration states is not yours to add: ask for it in `open`. The narration says what the viewer hears while the
visual shows, so a visual never contradicts it.

### The open list

The extraction agent left these points. They tell you what the piece invented and what it could not cite; keep them,
and add your own after them, each beginning `Refinement (refine/1).`

- Invented, from the series thread and the sources' examples, because the demonstration repository does not exist yet. The sensor board 9f31 and the weather station 4e2b exist as tasks, and the radio board 5a10 is a second child of 4e2b.
- Invented statuses and dates. 9f31 stands at mockup nominal, then function nominal, then function stalled for blocked (the sources' own example). The dates 2026-09-22 and 2026-09-25 and the address ada@example.org follow the sources' examples. 5a10 at mockup at risk is invented for the roll-up.
- The output of tabloio review (review) is implied by the README's "compose the commit with the right trailers"; the real command shows the commit before it makes it. The flags of tabloio record follow the README's example; --model applies only to an agent and appears nowhere here.
- Cannot cite. The narration of risk says the wrong outcome is less likely after the mockup and the technology is "known to work" after the functional prototype; the sources state the risks, not these consequences.
- Cannot cite. The history scene says a tool "replays the history to see any past status"; the source says a status at any past commit is its file at that commit.
- Takeaway 1 lands weakly. The gates file appears only as a diagram, and no scene shows its text; the demonstration repository will supply a listing.
- The roll-up scene assumes the weather station's two children both have non-zero severity, so neither steps aside.
- Cut first if the piece runs long, in order. stalled, then risk, then history.
- The sources tablo, tablotui and tableaud are unused. The gate-row scene names the gates' emoji in angle brackets as the style requires; the brand files in the production repository will draw them.

### House style

The series' style file `STYLE.md` binds every piece of the series, in every visual. It reads:

~~~markdown
# Tableaux series style

The author's rules for how the Tableaux series presents its subject. Extraction and refinement follow them in every
piece, and the series' house-style field names this file once Tudeo's schema offers one.

## Gates

- **No ladder.** The series never calls the gates a ladder, their order rungs, or a task's progress a climb. The name
  *gate* comes from a human-scale, physical mechanism that controls passage, and the narration and visuals keep to
  that image.
- **Left to right.** The first visual introduction of the gates orders them from left to right, as Tableaux's own
  views do: a task's risk diminishes with each gate it passes over time, from left to right. A vertical, bottom-to-top
  order undermines that framing.
- **Each gate's emoji.** A visual that introduces the gates shows each gate's emoji wherever it can, since each emoji
  stands for the mechanism that retires the gate's risk.
- **Fewer gates, not another direction.** When the whole set does not fit in a row, the visual elides gates rather
  than turning vertical: the mandatory *Undefined*, *Defined* and *Release* alone, with the discretionary gates between
  them elided, or a few consecutive gates where the order itself is the point.
- **Vertical lists run downwards.** Visuals avoid ordering gates vertically. Where a vertical list cannot be avoided,
  such as a list of the gates' definitions, the order runs from top to bottom.
~~~

### The brand's colours

The theme `tableaux-technical` supplies the ground, the text, the panel and the rule to every renderer. Where a
visual needs a colour of its own, such as a state, take it by value from the brand `motifs/tableaux.brand.yaml`:

| Name | Value |
|---|---|
| `nominal-green` | `#5FD295` |
| `at-risk-yellow` | `#F8CA4D` |
| `stalled-red-dark` | `#EC6A7A` |
| `provenance-plum-dark` | `#C8A6DD` |

## 4. The forms

These sections cover the forms of the scenes in § 2.

### 4.1 text

- A text scene renders at rendered fidelity from the fields it already has: `heading` and `subheading` make a card,
  `points` make a list. Raising it means setting `fidelity: rendered` and nothing else.
- Add no field: no `layout`, `kicker`, `cite` or reveal. Every point shows from the scene's start.
- The brand's lockup appears by itself on the piece's first and last scene when each is a card. Draw no mark.
- A heading or point that cannot fit at 24 px wraps and warns. Do not shorten the producer's text to clear the
  warning; record it in `open`.

### 4.2 terminal-static

- The scene's `lines` render as written, in a terminal drawn by VHS 2, at the top left, at the largest size from 24 to
  40 px at which they fit. Raising it means setting `fidelity: rendered` and nothing else.
- Keep every line. You do not run them, and a cut never runs them. Where you know a line misstates what its command
  prints, say so in `open` and leave the line.
- Emoji draw in colour from the host's emoji font; `<pushpin>` stays as written.

### 4.3 terminal-interactive

- Add a `session` to the visual block: `setup`, a list of shell lines that run hidden before the recording, and `env`,
  the variables the session needs beyond the base. Keep `steps` as written: each `type` is typed and entered, each
  `wait` pauses.
- **The commands run.** A cut runs a scene's `setup` and `type` lines only at rendered fidelity or above, on the host,
  as the user who cuts, in a throwaway directory. That directory is no sandbox: write only commands the scene needs,
  touch nothing outside the session's directory, and reach no network.
- The session starts from an empty environment: `PATH`, a `HOME` of its own, `TZ=UTC`, `LANG=C.UTF-8`, and `env`.
  Give it the series' sample identity in `env`, never a real person's.
- Begin `setup` with the series' builder of its demonstration repository, `sh $TUDEO_PIECE_DIR/build-demo.sh demo`,
  then `cd demo`. Each scene starts afresh: repeat in `setup` any change an earlier scene makes that this one depends
  on. Where the builder's repository does not stand where the narration starts, bring it there with the subject's own
  commands in `setup`, and list each such step in `open`.
- The session runs free: no cue aligns a step. A leading `wait` delays the first command. The cut holds the last frame
  until the narration ends.
- The terminal holds 111 columns and 28 rows at 24 px. Keep each view within them.
- No `keys` step exists. A scene that needs a full-screen program goes into `open`.
- Where the real output disagrees with the narration, keep the narration and say so in `open`.

### 4.4 vector

- Write the diagram's source beside the piece, as `diagrams/<scene>.dot` (DOT) or `.svg` (an SVG drawn as written),
  and name it in `source`. Keep `describe`: the proxy card and the audit read it.
- **Draw what `describe` names.** Layout, sizes, line breaks and the routes of arrows are yours; a node, label or fact
  that `describe` does not state is not. Ask for it in `open`.
- **The frame's shape.** Draw for 16:9. A wide tree spreads over more ranks; a row of gates stays short. A detail that
  crowds the frame belongs in its own scene: say so in `open`, since you cannot add a scene.
- **The theme reaches `dot`** as default statements ahead of the source's own: the background is the ground, the
  panel fills every node, the rule draws outlines and edges, the text colours labels, all in DejaVu Sans. State none
  of these colours. Because the panel fills every node, a `shape=plain` node, or a node whose HTML-like label draws
  its own box, states `style=""`.
- **Literal colours.** A highlight or a state takes a literal colour from the brand file that § 3 quotes, as the series
  writes them.
- **Emoji.** DejaVu draws no colour emoji, so a label never holds an emoji character. Each emoji is an image file
  beside the piece or the brand, from Microsoft's Fluent Emoji in its Flat style, whose first line is an XML
  declaration (`dot` refuses the file without it). Place it in a fixed cell of an HTML-like label,
  `<TD FIXEDSIZE="TRUE" WIDTH="120" HEIGHT="120"><IMG SRC="emoji/flat/<name>.svg" SCALE="TRUE"/></TD>`, above its name.
  Ask in `open` for an emoji whose file is missing.
- **Type.** The renderer fits the drawing inside the theme's margin and warns when its smallest type falls under 24
  px. Clear the warning by raising that label's `fontsize` or by drawing less, never by dropping a label `describe`
  names.
- One still: no animation, no camera, no reveal.

The brand's emoji files sit beside the piece in `pieces/emoji/flat/`, one per gate, named by the gate's key:
`undefined`, `defined`, `mockup`, `function`, `design`, `implementation`, `unit`, `integrate`, `validate`, `release`.

## 5. Cues

A cue is a `[[name]]` marker in a scene's narration. The synthetic voice never speaks it; the cut turns it into a time,
in proportion to its word's position, and hands that time to the renderer of a visual that names the cue.

No form that this piece raises times an event: a text scene shows every point from its start, a terminal session runs
free, and a diagram holds still. So no field you write names a cue, and you add none. The narration stays word for
word.

## 6. Check and hand back

1. Run `tudeo cut pieces/t02-passes-gates.yaml` from the workspace's root. The cut runs `record`'s session, as § 4.3
   warns. A renderer whose tool is missing gives way to the proxy card with one warning that names the tool; if that
   happens, say so and go on.
2. Fix every warning except those that name the fields `goals`, `prompt`, `cites` and `open`, which the cut does not
   know yet. A warning you cannot clear honestly goes into `open`; never weaken a visual to silence it.
3. Look at each raised scene. Take a still from the middle of each with `ffmpeg -ss <seconds> -i <cut> -frames:v 1
   <scene>.png` (the cut's report lists each scene's length) and check: the type reads at a glance, the drawing fills
   the frame's shape, nothing crosses the margin, and the picture matches its `describe`.
4. Reply with:
   - the piece, and each file you wrote beside it;
   - the cut's path and duration;
   - for each scene in § 2, the fidelity it delivered;
   - the items you added to `open`.

Commit nothing: the producer watches the cut first.
