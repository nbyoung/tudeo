# The form sections of prompt `refine/1`

The refinement prompt holds one section per form. `tudeo brief refine` copies into a brief only the sections of the
forms among the scenes it raises, so a brief that raises two diagrams carries the vector section alone (M6). Each
section restates the rulings in [`docs/DESCRIPTION.md`](../../DESCRIPTION.md) § 16 that the agent needs, and the quirks
the forms' function records warn of. This file holds all seven; [`brief.md`](brief.md) shows four of them in place.

## text

- A text scene renders at rendered fidelity from the fields it already has: `heading` and `subheading` make a card,
  `points` make a list. Raising it means setting `fidelity: rendered` and nothing else.
- Add no field: no `layout`, `kicker`, `cite` or reveal. Every point shows from the scene's start.
- The brand's lockup appears by itself on the piece's first and last scene when each is a card. Draw no mark.
- A heading or point that cannot fit at 24 px wraps and warns. Do not shorten the producer's text to clear the
  warning; record it in `open`.

## terminal-static

- The scene's `lines` render as written, in a terminal drawn by VHS 2, at the top left, at the largest size from 24 to
  40 px at which they fit. Raising it means setting `fidelity: rendered` and nothing else.
- Keep every line. You do not run them, and a cut never runs them. Where you know a line misstates what its command
  prints, say so in `open` and leave the line.
- Emoji draw in colour from the host's emoji font; `<pushpin>` stays as written.

## terminal-interactive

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

## vector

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

## screen-capture

- Add `serve`, the command that starts the subject on `{port}`, and `url`, the view, relative to the served address.
  Keep `describe`. One view per scene; a `describe` that names two views goes into `open`, since you cannot add a
  scene.
- `serve` runs as a terminal session's commands do, in a throwaway directory that is no sandbox; begin it with the
  series' builder, as in the terminal section.
- The page fills the whole frame at a scale of 1.5, its own padding serving as its margin; a page that runs below the
  frame stays cut. Choose the view whose top shows what the narration names.

## photograph

- Write this form only for a file the author supplies under the piece's media directory: name it in `source`. Never
  find, fetch or generate an image. Without a file, leave the scene at proxy and say so in `open`.
- The photograph shows whole, as captured, inside the theme's margin; no crop, pan or zoom.

## video

- Write this form only for a clip the author supplies under the piece's media directory: name it in `source`. Never
  find, fetch or generate a clip. Without a file, leave the scene at proxy and say so in `open`.
- The clip plays muted and whole, fitted inside the theme's margin; a clip shorter than its narration freezes on its
  last frame.
