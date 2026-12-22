# Refinement brief: {{.Piece}}{{if .Title}}, "{{.Title}}"{{end}}

`tudeo brief refine` composed this brief on {{.Date}} with prompt `{{.Prompt}}` of tudeo {{.Tool}}. It stands alone:
everything you need is here, in the piece file it names, and in the workspace around it.

## 1. Your task

The piece `{{.PieceFile}}` is one instructional video of {{.Total}} scenes, each a visual under the narration that a
synthetic voice reads. Below rendered fidelity a scene shows a proxy, a text card that names what the scene will show.
The producer has chosen {{len .Chosen}} of them to raise to rendered fidelity, where each shows its real form. You write what
each form's renderer needs, so that the next `tudeo cut` draws those scenes for real.

You change the piece in these ways, and no other:

- on each scene in section 2, set `fidelity: rendered` and add `prompt: {{.Prompt}}` to the scene;
- add to its `visual` block the fields its form needs (section 4), beside the fields already there;
- write the files that those fields name, beside the piece;
- add `[[cue]]` markers to its narration only where its visual names that cue (section 5);
- append items to `open`.

**The words are the producer's.** Keep every word of every narration, every field already in a visual block (such as
`describe`, `heading`, `points`, `lines` and `steps`), and `goals`, `sources`, `cites`, the piece's `prompt` and every
other scene, exactly as they stand, comments included. Where you think a word is wrong, or a real run disagrees with it,
say so in `open`; the producer decides.

Change no file other than the piece, the files you write beside it, and what you cut and write under `cuts/`. Run every
command from the workspace's root. Commit nothing.

The fields that you write on the piece and its scenes:

| Field | Type | The schema says | Guidance |
|---|---|---|---|
{{field "piece" "scenes[].fidelity" "Write `rendered`."}}
{{field "piece" "scenes[].prompt" (printf "Write `%s`." .Prompt)}}
{{field "piece" "scenes[].visual" "Add the fields of section 4; keep the others."}}
{{field "piece" "open" "Append only; section 3."}}

## 2. The scenes to raise

| # | Scene | Form | Now | Raise to | What you write |
|---|---|---|---|---|---|
{{range .Chosen -}}
| {{.N}} | `{{.ID}}` | {{.Form}} | {{.Now}} | {{.Target}} | {{cell .Task}} |
{{end}}
{{- if .Directs}}
The producer's directions, which bind you for this round alone:
{{range .Directs}}
- **{{.Scene}}.**

{{.Quoted}}
{{end}}
{{- end}}
{{- if .Others}}
The other scenes ({{range $i, $s := .Others}}{{if $i}}, {{end}}`{{$s}}`{{end}}) stay as they are, untouched.
{{- end}}

## 3. What binds you

### The piece's own words

A visual's `describe` is your specification, with the scene's narration. Draw what they state, in their words. The
layout, the sizes, the line breaks, the routes of arrows and the brand's colours are yours to choose. A node, a label
or a fact that neither states is not yours to add: ask for it in `open`. The narration says what the viewer hears while
the visual shows, so a visual never contradicts it.

### The open list

`open` is a list of text that no renderer draws and that later rounds read. Keep every item, and append your own after
them, one point an item, each beginning `Refinement ({{.Prompt}}).`
{{- if .Open}} The items that the piece holds now tell you what it invented and what it could not cite:

{{.OpenFence}}text
{{range .Open}}- {{.}}
{{end -}}
{{.OpenFence}}
{{- end}}

{{template "style" .}}{{if .Style -}}
This brief holds no series section. Where the piece's own words break the style, keep them, since they are the
producer's, and say so in `open`.

{{end -}}
### The brand's colours

{{if .Brand -}}
The theme `{{.Theme}}` gives every renderer the ground, the text, the panel and the rule, so state none of these in a
source. The ground is `{{.Ground}}`, the panel `{{.Panel}}` and the text `{{.Text}}`. Where a visual needs a colour of its
own, such as a state, take it by value from the brand file `{{.BrandFile}}`, and choose one that stands at least
{{.Floor}}:1 against the ground or panel it lies on:

| Name | Value |
|---|---|
{{range .Brand -}}
| `{{.Name}}` | `{{.Value}}` |
{{end}}
{{- else -}}
The workspace states no brand colours. State no colour of your own; the theme supplies the ground, the text, the panel
and the rule.
{{end}}
## 4. The forms

These sections cover the forms of the scenes in section 2.
{{range $i, $f := .Forms}}
### 4.{{inc $i}} {{$f}}

| Field | Type | The schema says | Guidance |
|---|---|---|---|
{{if eq $f "text" -}}
{{field "visual/text" "heading" "Keep the producer's."}}
{{field "visual/text" "subheading" "Keep the producer's."}}
{{field "visual/text" "points" "Keep the producer's."}}

- A text scene renders from the fields it already has: `heading` and `subheading` make a card, `points` make a list.
  Raising it means setting `fidelity: rendered`, unless the block holds neither.
- Add no other field: no layout, kicker, citation or reveal. Every point shows from the scene's start.
- The brand's lockup appears by itself on a card that is the piece's first or last scene. Draw no mark.
- A heading or point that cannot fit wraps and warns. Do not shorten the producer's text to clear the warning; record it
  in `open`.
{{- else if eq $f "terminal-static" -}}
{{field "visual/terminal-static" "lines" "Keep every line."}}

- The `lines` render as written, at the top left, at the largest size from 24 to 40 px at which they fit. Raising the
  scene means setting `fidelity: rendered` and nothing else.
- You do not run the lines, and a cut never runs them. Where you know that a line misstates what its command prints, say
  so in `open` and leave the line.
- Emoji draw in colour from the host's emoji font; a name such as `<pushpin>` stays as written.
{{- else if eq $f "terminal-interactive" -}}
{{field "visual/terminal-interactive" "session" "Add it."}}
{{field "visual/terminal-interactive" "session.setup" "The hidden staging."}}
{{field "visual/terminal-interactive" "session.env" "A sample identity, such as an `@example.org` address."}}
{{field "visual/terminal-interactive" "steps[].type" "Keep as written."}}
{{field "visual/terminal-interactive" "steps[].wait" "Keep as written."}}

- **The commands run.** A cut runs a scene's `setup` and `type` lines only at rendered fidelity or above, on the host, as
  the user who cuts, in a throwaway directory. That directory is no sandbox: write only commands that the scene needs,
  touch nothing outside the session's directory, and reach no network.
- The session starts from a small environment: `PATH`, a `HOME` of its own, `TZ=UTC`, `LANG=C.UTF-8`,
  `TUDEO_PIECE_DIR` (the piece's directory) and `env`. Never give it a real person's identity.
- {{if $.Builder}}The series' builder of its demonstration repository stands beside the piece. Begin `setup` with
  `sh "$TUDEO_PIECE_DIR/{{$.Builder}}" demo`, then `cd demo`, and read the script to learn what the repository holds.
  {{- else}}Where a series has a builder script for its demonstration repository, begin `setup` with it, through
  `$TUDEO_PIECE_DIR`. This workspace holds none beside the piece, so stage the session with the subject's own commands.
  {{- end}}
  Each scene starts afresh: repeat in `setup` any change that an earlier scene makes and this one depends on.
- **Stage the start.** Where the repository does not stand where the narration starts, bring it there with the subject's
  own commands in `setup`, keep every word and line, and list in `open` each staging step and each disagreement between
  the run and the piece's words.
- The session runs free: no cue aligns a step. The cut holds the last frame until the narration ends.
- The terminal holds 111 columns and 28 rows at 24 px. Keep each view within them.
- No step sends keys. A scene that needs a full-screen program goes into `open`.
{{- else if eq $f "vector" -}}
{{field "visual/vector" "describe" "Keep the producer's."}}
{{field "visual/vector" "source" "`diagrams/<scene>.dot` (DOT) or `.svg` (drawn as written)."}}

- Write one graph to a `.dot` file, with node ids that name their thing. **Draw what `describe` names**, and keep
  `describe`: the proxy card reads it.
- **The frame's shape.** Draw for 16:9. A wide tree spreads over more ranks; a row stays short. A detail that crowds the
  frame belongs in its own scene: say so in `open`, since you cannot add a scene. The renderer fits the drawing inside the
  theme's margin and warns when its smallest type lands under 24 px. Clear that warning by raising the label's
  `fontsize` or by drawing less, never by dropping a label that `describe` names.
- **The theme reaches `dot`** as defaults that your source's own statements override: state no face and no theme colour.
  Every node takes a filled panel, so a `shape=plain` node, or one whose HTML-like label draws its own box, states
  `style=""` on itself.
- **Literal colours** (`#rrggbb`) mark a highlight or a state alone, from the brand's table in section 3.
- **Emoji are image files**, never characters: a label such as
  `<TABLE BORDER="0"><TR><TD FIXEDSIZE="TRUE" WIDTH="120" HEIGHT="120"><IMG SRC="<path>" SCALE="TRUE"/></TD></TR><TR><TD>Name</TD></TR></TABLE>`.
  Name each image by a path relative to the piece's directory, inside the workspace, and check that an SVG starts with an
  XML declaration. Where the cut refuses an image outside the piece's directory, copy it beside the piece.
- One still: no animation, camera or reveal.
{{- else if eq $f "screen-capture" -}}
{{field "visual/screen-capture" "describe" "Keep the producer's."}}
{{field "visual/screen-capture" "serve" "Starts the subject in the foreground on `{port}`."}}
{{field "visual/screen-capture" "url" "The view: a path under the served address."}}

- One view a scene. A `describe` that names two views goes into `open`, since you cannot add a scene.
- `serve` runs as a terminal session's commands do, in a throwaway directory that is no sandbox.
  {{- if $.Builder}} Begin it with `sh "$TUDEO_PIECE_DIR/{{$.Builder}}" demo && cd demo &&`.{{end}}
- Take the view's `url` from the link that the subject's own page shows. Choose the view whose top shows what the
  narration names: the page fills the frame at a scale of 1.5, and what runs below the frame stays cut.
- A Windows browser under WSL needs a WSL terminal, or `WSL_INTEROP`, only where discovery finds no socket.
{{- else if eq $f "photograph" -}}
{{field "visual/photograph" "describe" "Keep the producer's."}}
{{field "visual/photograph" "source" "Only a file that the producer supplies."}}

- Write `source` only for a file that the producer supplies under the piece's media directory. Never find, fetch or
  generate an image. Without a file, leave the scene at proxy and say so in `open`.
- The photograph shows whole, inside the theme's margin; no crop, pan or zoom.
{{- else if eq $f "video" -}}
{{field "visual/video" "describe" "Keep the producer's."}}
{{field "visual/video" "source" "Only a clip that the producer supplies."}}

- Write `source` only for a clip that the producer supplies under the piece's media directory. Never find, fetch or
  generate a clip. Without a file, leave the scene at proxy and say so in `open`.
- The clip plays muted and whole, inside the theme's margin; a clip shorter than its narration freezes on its last frame.
{{- end}}
{{end}}
## 5. Cues

A cue is a `[[name]]` marker in a scene's narration. The voice never speaks it; the cut turns it into a time, and hands
that time to a visual that names the cue. Add a cue only where a field that you write names it. No field of any form
above names a cue yet, so add none: the narration stays word for word.

## 6. YAML rules

{{template "yaml-rules" .}}

## 7. Check and hand back

1. Run `tudeo check --offline {{.PieceFile}}` and clear every error and warning that it reports about what you changed.
2. Run `tudeo cut {{.PieceFile}}`. It runs the sessions of section 4, as those warn. Clear every warning. A renderer whose
   tool is missing gives way to the proxy card with one warning that names the tool; if that happens, say so and go on. A
   warning that you cannot clear honestly goes into `open`; never weaken a visual to silence it.
3. Write a still from the middle of each raised scene. The cut's report lists each scene's length in order, so a scene's
   middle lies at the sum of the lengths before it plus half its own:

   ```sh
   mkdir -p cuts/refine/{{.Piece}}
   ffmpeg -y -ss <seconds> -i cuts/{{.Piece}}.mp4 -frames:v 1 -update 1 cuts/refine/{{.Piece}}/<scene>.png
   ```

4. Look at each still and check it: the picture matches its `describe`, the type reads at a glance and stands at 24 px
   or more, the frame is the whole 1920×1080 with no caption, and nothing crosses the margin of {{.Margin}}% on each side.
   Fix what fails, cut again and take the still again.
5. Reply with:
   - the cut's path and duration;
   - each file that you wrote or changed;
   - for each scene in section 2, the fidelity it delivered: rendered, or proxy with the warning that says why;
   - the items that you added to `open`.

The stills are your own check; the producer watches the cut. Commit nothing.
