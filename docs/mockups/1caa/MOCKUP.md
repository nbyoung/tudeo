# Refinement brief (1caa): mockup

The mockup shows what the refinement brief delivers: `tudeo brief refine` reads a piece as it stands, with the
producer's words, and the scenes the producer chooses, and writes a brief that leads an agent to raise those scenes'
fidelity. The agent writes each form's fields, the files they name and any cue markers they need, and keeps every word
the producer wrote. The mockup follows one real case through: the extraction brief's demonstration piece,
`t02-passes-gates` ("One task passes its gates", eleven scenes at proxy fidelity), with six scenes chosen to rise to
rendered fidelity. It puts the brief's trade-offs before the owner. It is scaffolding: the project does not maintain
it after the gate, it claims nothing about feasibility, and the decisions it provokes live in the task's design.

## What it holds

- [`transcript.txt`](transcript.txt): the producer's session and the agent's. The `tudeo brief refine` lines are
  drawn; the `tudeo cut` and `tudeo check` lines are real output of `tudeo` built from `main`.
- [`brief.md`](brief.md): the brief the command writes for the six scenes, in full, as prompt `refine/1`.
- [`forms.md`](forms.md): the prompt's seven form sections, of which the brief carries the four its scenes need.
- [`t02-passes-gates.yaml`](t02-passes-gates.yaml): the piece as the agent leaves it. The mockup's author wrote it by
  following the brief, so it samples what the brief yields.
- [`revision.diff`](revision.diff): what the revision changes, against the piece the extraction prototype wrote
  ([`docs/function/8f24.md`](../../function/8f24.md)).
- [`diagrams/`](diagrams): the two DOT sources the agent writes, `gate-row.dot` and `roll-up.dot`.
- [`before-after.png`](before-after.png): each raised scene from the middle of its hold, at proxy fidelity before the
  revision (left) and at rendered fidelity after it (right), read back from the two cuts.

## Regenerating the cuts

The cuts stay outside Git. From a clone of `main`, with `ffmpeg`, Piper, VHS 2, Graphviz `dot` and `tabloio` on the
host:

```sh
go build -o tudeo ./cmd/tudeo
ws=$(mktemp -d)
cp -r docs/mockups/8f24/workspace/. "$ws"
cp -r docs/mockups/1caa/t02-passes-gates.yaml docs/mockups/1caa/diagrams "$ws/pieces/"
mkdir -p "$ws/pieces/emoji/flat"   # the ten gate emoji: see below
cp <the builder> "$ws/pieces/build-demo.sh"
(cd "$ws" && "$OLDPWD/tudeo" cut pieces/t02-passes-gates.yaml)    # the refined cut: $ws/cuts/t02-passes-gates.mp4
cp -r "$ws" "$ws-before"
(cd "$ws-before" && patch -R pieces/t02-passes-gates.yaml < "$OLDPWD/docs/mockups/1caa/revision.diff" &&
  "$OLDPWD/tudeo" cut pieces/t02-passes-gates.yaml)                 # the extraction's cut, every scene a proxy
```

- **The emoji.** Microsoft's Fluent Emoji (`github.com/microsoft/fluentui-emoji`, MIT), Flat style, one file per gate,
  named by the gate's key, each with `<?xml version="1.0" encoding="UTF-8"?>` prepended: `undefined` (white question
  mark), `defined` (memo), `mockup` (pushpin), `function` (wrench), `design` (triangular ruler), `implementation`
  (brick), `unit` (straight ruler), `integrate` (link), `validate` (globe showing Europe-Africa), `release` (rocket).
- **The builder.** The series' builder of its demonstration repository belongs to `cd86` and does not exist yet. The
  cut used the second composite cut's stand-in, `cuts/composite-2/build-demo.sh` under the Tudeo directory, outside
  Git, as the terminal scenes' demonstration does.
- The cut warns that the workspace holds no theme file; the renderers on `main` still draw the Tableaux technical
  theme's stand-in. The title card draws the brand's lockup when `TUDEO_TEXT_LOCKUP` names one, as
  [`docs/function/38b5.md`](../../function/38b5.md) describes.

## What it shows

**The command.** `tudeo brief refine <piece> <scene>...` takes the scenes the producer names. Without scenes it lists
each one with the fidelity it can reach on this host and what the agent must write for it, and stops (M1). An optional
`--direct SCENE=TEXT` carries the producer's direction for a scene, such as "Draw the states in the series' colours"
(M2). The brief goes to standard output and to `cuts/refine/<piece>/brief.md`, as the extraction brief's does.

**The brief.** Six sections, 202 lines: the task and the five ways the agent may change the piece; the scenes, each
with what its form needs; what binds the agent (the piece's words, the `open` list, the house style, the brand's
colours); the form sections of the chosen scenes' forms (M6); cues (M5); and the check and hand-back (M7). Its first
rule is the ruling's: the words are the producer's, and the agent changes narration only by adding cue markers.

**The revision.** [`revision.diff`](revision.diff) shows every change, and none touches a word the producer wrote:

- every raised scene gains `fidelity: rendered` and `prompt: refine/1` (M9);
- `title`, `close` and `status-file` need nothing else: a text card and a static listing already hold what their
  renderers draw;
- `gate-row` and `roll-up` gain a `source`, a DOT file drawn from the scene's `describe` (M3);
- `record` gains a `session` whose hidden setup runs the series' builder and then brings the sensor board back to the
  mockup, so that the typed `tabloio record` makes the pass the narration describes (M4);
- `open` gains five items;
- no narration changes: no form on `main` times an event, so no cue has a reader (M5).

**The cut.** The refined cut runs 2 minutes 40 seconds, six scenes rendered and five still proxies, every scene on the
whole 1920×1080 frame with no caption. The first cut of the revision warned that the "risk retired" label of the gates
row fell to 22.8 px, under the 24 px floor; the agent raised its size, and the re-cut rendered that diagram alone in 3
seconds. A cold cut of the refined piece takes about 35 seconds on this host.

**Findings from the sample.**

1. **The real run disagrees with the invented facts.** The builder's repository names `4e2b` the sensor node, under
   the weather station `a1c0`; it holds no radio board `5a10`; and its dates differ from the piece's listings. The
   extraction invented those facts (its `open` list says so), and the series' thread repeats one of them. The revision
   keeps the piece's words and lists each disagreement in `open`, so the producer decides which side changes (M4).
2. **"Raise" means proxy to rendered.** No form on `main` has a sketch renderer, so a scene rises straight to
   rendered fidelity. Half the chosen scenes need only the fidelity field; the brief still lists them, since only the
   agent edits the piece.
3. **A diagram's words against an accepted drawing.** The `gate-row` scene's `describe` names "Functional prototype",
   where the gates row accepted at the second composite cut says "Function". The agent draws the producer's words on
   two lines (M3).
4. **The cut's report says "rendered" or "cached", not the fidelity a scene delivered.** A renderer that falls back
   to the proxy card warns (S2), so the warnings and the stills suffice for now (M7).
5. **The schemas lag the renderers.** `tudeo check` warns of the interactive scene's `session`, which the terminal
   form's renderer reads and its schema does not list yet, and of the scene-level `prompt` (M9). The cut warns of
   `goals`, `prompt`, `cites` and `open`, as it did for the extracted piece.
6. **The real command says more than the narration.** `tabloio record` prints the commit it makes, with its diff,
   before the status file. The narration still holds, and the 24 px terminal holds the output.

**The neighbours.**

- The extraction brief (`8f24`) lends the machinery: `internal/brief`, the embedded prompt with its version, the YAML
  rules, the `open` list that both briefs read, and the place under `cuts/`. A piece with scenes stops
  `tudeo brief extract` and starts here.
- The languages (`6d63`) own the fields the revision writes: `fidelity`, `prompt` on a scene (M9), and each form's
  visual schema, which must list `session` and `serve`.
- The visual motifs (`a214`) give every renderer the theme, so the brief names no theme colour; it quotes the brand's
  colours for the values a series writes literally, such as a state. The brand's emoji files have no place in the
  workspace yet, so the sample keeps them beside the piece.
- The forms (`38b5`, `082b`, `0ed2`, `6ad6`, `d28b`) each own their fields and their quirks, which
  [`forms.md`](forms.md) restates: `style=""` on a plain DOT node, the XML declaration an emoji file needs, a cut that
  runs commands in a throwaway directory that is no sandbox, a capture's one view, a photograph only from a file the
  author supplies.
- The walking skeleton (`fcb6`) cuts the revision; its `Timing` seam (S3) turns any cue into a time for a visual that
  names it, and S15 gives every scene the whole frame.
- The content audit (`3fac`) reads a refined scene afresh, since its visual text and source changed (M8). The narration
  takes (`043c`) stay bound, since the words do not change and a cue never counts.
- The Tableaux series (`cd86`) owns the builder and `STYLE.md`, which the brief quotes whole.

## Trade-offs for review

Each trade-off states a recommendation. The owner settles or defers each one.

| # | Trade-off | Options | Recommendation |
|---|---|---|---|
| M1 | How the producer chooses the scenes | (a) scene ids on the command line; without any, the command lists each scene with the fidelity it can reach and what it needs, and stops; (b) the producer first sets `fidelity: rendered` on the chosen scenes, and the brief takes every scene whose fields cannot serve its fidelity; (c) every scene below rendered, every time | (a): the choice is one round's direction and stays out of the piece until the agent writes it with the fields it needs; the list gives the producer a menu |
| M2 | Where the producer's directions go | (a) nowhere: the brief works from the piece's words alone; (b) an optional, repeatable `--direct SCENE=TEXT`, quoted in the brief as binding; (c) a `direct` block in the piece, which the agent clears | (b): a review yields directions that a `describe` lacks, and they are spent once applied; anything lasting belongs in the producer's own `describe` |
| M3 | How much the agent may invent in a visual block | (a) only what `describe` and the narration state, with layout, sizes, line breaks, routes and the brand's colours free, and anything more asked for in `open`; (b) (a), plus whatever helps the drawing read, such as a legend, each listed in `open`; (c) (a), plus the chosen scenes' cited paths exported at the cited commits, as extraction exports them, for detail the words leave out | (a): the producer's `describe` is the specification, and the audit judges every claim the picture adds; (c) joins when a refined diagram must mirror a source's data |
| M4 | A real run that disagrees with the piece's words | (a) the agent stages the session's hidden `setup` with the subject's own commands, so the run starts where the narration starts, keeps every word and static line, and lists each staging step and each disagreement in `open`; (b) the agent runs the builder alone and lists the disagreements; (c) the agent also corrects static lines and `describe` to match the run (the narration stays, by ruling) | (a): the scene then shows what the narration says, the producer sees each step that bends the subject, and the words stay theirs |
| M5 | Cue markers | (a) a cue only where a field the agent writes names it, so none today and the narration stays word for word; (b) a cue at each foreseen visual event, ready for later forms, which S3 leaves unread until a visual names it | (a): no form on `main` times an event (text shows every point at once, a session runs free, a diagram and a still hold), so a cue now has no reader; § 5 of the prompt names the timed fields as the forms gain them |
| M6 | Which conventions the brief carries | (a) the sections of the chosen scenes' forms, plus the house style and the brand's colours; (b) all seven sections, always; (c) conventions written into each form's schema, from which both briefs emit them | (a): the sample brief carries four of seven sections in 202 lines; (c) when the languages' design makes the schemas emit prompt text |
| M7 | What the agent does before it hands back | (a) as extraction's M9: cut, fix the warnings, reply with the cut and `open`; (b) (a), plus a still from the middle of each raised scene, checked against its `describe`, the type floor, the frame's shape and the margin, and a reply that names the fidelity each scene delivered; (c) the YAML and its files alone | (b): only a picture shows that a diagram reads; in the sample the cut caught a label under the floor, and the stills catch what no warning names |
| M8 | How the brief meets the audit | (a) it reads no audit record: a refined scene's visual text and source change its digest, so the audit counts it unaudited and reads it afresh (`3fac` M7), while cue markers stay out of the digest by `043c`'s one normalisation (the audit prototype still hashes them); (b) it quotes the latest audit's open findings on the chosen scenes, and the agent draws no claim a finding disputes; (c) refinement counts as no change, since the words stay | (a): refinement comes before the optional audit in § 7, and a diagram makes claims the audit must read; (b) when a series refines pieces after their audit |
| M9 | How the prompt records its version beside `extract/1` | (a) each raised scene gains `prompt: refine/1`, and the piece's `prompt` keeps naming the extraction; (b) the piece's `prompt` becomes a list of every prompt that wrote it; (c) the brief's header and the producer's commit alone name it. In each, `refine-1.md` sits embedded beside `extract-1.md`, the two sharing the YAML rules and versioned apart | (a): it names exactly the scenes a prompt shaped, and it grows language 1 by an optional field, where (b) changes a field's type, a break that raises the language's version (`6d63` M2) |

The piece's script and its invented facts belong to the Tableaux series (`cd86`); the review judges the brief and the
revision it leads to, not the script.
