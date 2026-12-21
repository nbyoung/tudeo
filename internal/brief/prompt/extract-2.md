# Extraction brief: {{.Piece}}{{if .Title}}, "{{.Title}}"{{end}}

`tudeo brief extract` composed this brief from the stub `{{.StubFile}}` of the programme `{{.Programme}}` on {{.Date}},
with prompt `{{.Prompt}}` of tudeo {{.Tool}}. It stands alone: everything you need is here or in the files beside it,
under `{{.SourcesDir}}/`.

## 1. Your task

You write one piece of an instructional video as YAML. A piece is an ordered list of scenes. Each scene shows one visual
and carries the narration that a synthetic voice reads over it. Every visual starts as a proxy: a card that names what
the scene will finally show. The author judges the scratch cut that `tudeo cut` makes from your YAML within minutes and
directs the next round from it, so a complete and coherent piece matters more than a polished one.

Complete the file `{{.StubFile}}`. Keep every field the author wrote, each as written and its comments included, in this
order: {{range $i, $k := .Keys}}{{if $i}}, {{end}}`{{$k}}`{{end}}. Add `prompt`, `sources`, `scenes` and `open` after them.
{{- if .HasOpen}} The author's `open` items stay first; append your own after them.{{end}}
{{- if .HasPrompt}} Set the stub's `prompt` to `{{.Prompt}}`.{{end}}
{{- if .StubSources}} The stub's own `sources` are replaced: rewrite the field from your citations at the commits below.{{end}}

Run every command from the workspace root. Change no file but the piece and what its cut writes under `cuts/`.

{{template "data" .}}

## 2. The author's goals

{{if .HasGoals -}}
These come from the stub's `goals` and the series file. They bind you; where a source suggests more, the goals win.
{{- if and .Series .Series.Audience}}

- **Audience.** {{.Series.Audience}}
{{- end}}
{{- if .Goals.Aim}}

- **Aim.** {{.Goals.Aim}}
{{- end}}
{{- if .Goals.Takeaways}}

- **Takeaways.** By the end, a viewer can say:
{{- range $i, $t := .Goals.Takeaways}}
  {{inc $i}}. {{$t}}
{{- end}}
{{- end}}
{{- if .Goals.Show}}

- **Show.** {{join .Goals.Show "; "}}.
{{- end}}
{{- if .Goals.Avoid}}

- **Avoid.** {{join .Goals.Avoid "; "}}.
{{- end}}
{{- if .Estimate}}

- **Estimate.** {{.Estimate}}. It guides and never binds: a piece that needs more time to land its takeaways takes it.
{{- end}}
{{- else -}}
The piece states no goals. Infer the aim from the title and the series, and record your inference as the first item of
`open`, after any item the author wrote.
{{- if and .Series .Series.Audience}}

- **Audience.** {{.Series.Audience}}
{{- end}}
{{- end}}

{{template "style" .}}## 3. The series

{{if not .Series -}}
The piece stands alone: it belongs to no series, and no audience, thread or previous piece applies.
{{- else -}}
{{if .Series.Listed -}}
The piece is number {{.Series.Index}} of {{.Series.Count}} in **{{.Series.Title}}** (`{{.Series.Name}}`).
{{- else -}}
The piece is not yet in the list of **{{.Series.Title}}** (`{{.Series.Name}}`), so it has no place in the order and no previous piece.
{{- end}}
{{- if .Series.Thread}} The series' thread: {{.Series.Thread}}{{end}}
{{if .Series.Rows}}
| # | Piece | Title | Aim and takeaways |
|---|---|---|---|
{{range .Series.Rows -}}
| {{.N}} | `{{.Name}}` | {{cell .Title}} | {{if .This}}**This piece**{{else if .State}}({{.State}}){{else}}{{cell .Aim}}{{range $i, $t := .Takeaways}} {{inc $i}}. {{cell $t}}{{end}}{{end}} |
{{end}}
Leave the matter of later pieces to them: name what the story needs and explain no more of it.
{{end}}
{{- if .Series.Previous}}{{with .Series.Previous}}
The previous piece is `{{.Name}}`.
{{- if .Note}} {{.Note}}.
{{- else}} Its narration reads as follows, without its cue markers. Continue it and repeat no more than a one-scene
recap. The house style wins over these words: copy no word that the style forbids.

{{range .Scenes}}> **{{.ID}}.** {{.Narration}}
>
{{end}}
{{- if .Terminal}}
Its terminal text is what a viewer saw typed and printed. Keep the demonstration content that you invent consistent
with it.

{{$.Series.PrevFence}}text
{{.Terminal}}
{{$.Series.PrevFence}}
{{- end}}
{{- end}}{{end}}
{{- else if eq .Series.Index 1}}
This is the first piece of the series.
{{- end}}
{{- end}}

## 4. The sources

{{if not .AnyPinned -}}
No source of the programme is pinned{{if not .Sources}}: the programme declares none{{end}}. Write the piece from the goals
alone. Write no `sources` and no `cites`, and record every fact that you state as an `open` item that begins `Uncited.`
{{- if .Sources}}

| Id | Repository | Why it stays unpinned |
|---|---|---|
{{range .Sources -}}
| `{{.ID}}` | {{cell .URL}} | {{cell .Why}} |
{{end}}
{{- end}}
{{- else -}}
Each source below sits at one commit. Read its exported files and no others: they stand beside this brief, so you need
no network, no credentials and no clone. Cite these commits and no later one: a later audit compares the piece against
them.

| Id | Repository | Ref | Commit | Mirror | Directory | Files | Left out |
|---|---|---|---|---|---|---|---|
{{range .Sources -}}
{{if .Commit -}}
| `{{.ID}}` | {{cell .URL}} | `{{.Ref}}` | `{{.Commit}}` | {{.Mirror}} | `{{.Dir}}/` | {{.Files}} | {{if .LeftOut}}{{range $i, $s := .LeftOut}}{{if $i}}, {{end}}`{{$s.Path}}` ({{$s.Why}}){{end}}{{else}}none{{end}} |
{{else -}}
| `{{.ID}}` | {{cell .URL}} | — | not pinned: {{cell .Why}} | — | none | 0 | — |
{{end -}}
{{end}}
Each exported directory holds the source's top-level files and the paths that the author names below. Cite only paths
that you read there. A fact that needs another path goes into `open` as `Unread.` with the path, for the author to add
to `goals.read`. A source that is not pinned offers no files: cite none of it.
{{- if .Reads}}

The author points you first at these paths. The `#anchor` is a hint that tells you where to look; nothing resolves it.
Read further wherever the story needs it.

{{range .Reads}}- `{{.Text}}`
{{end}}
{{- end}}
{{- end}}

## 5. What to write

### 5.1 The shape

Write these fields, and no others:

```yaml
prompt: {{.Prompt}}
sources:
  - id: <a source id of section 4>
    commit: "<the full 40-digit commit of section 4>"
    paths: [<every path that a scene of the piece cites from this source>]
scenes:
  - id: <a short kebab-case name, unique in the piece>
    form: <one of the forms in section 5.2>
    cites: ["<source id>:<path>#<heading anchor>"]
    visual: <the form's fields in section 5.2>
    narration: |
      <one to four sentences, as spoken>
open:
  - "<one point an item, beginning with a label of section 7>"
```

`sources` lists only the sources that you drew on, and each source's `paths` hold the union of the paths that its
scenes cite. Every scene that states a fact about the subject cites where the fact comes from, as `<id>:<path>` with an
optional `#anchor` that serves as a hint. A scene that shows a tool's output cites the tool. A title or a closing card
that states no fact cites nothing.

The piece's fields that you write:

| Field | Type | The schema says | Guidance |
|---|---|---|---|
{{field "piece" "prompt" (printf "Write `%s`." .Prompt)}}
{{field "piece" "sources[].id" "Only a source of section 4."}}
{{field "piece" "sources[].commit" "The full commit of section 4, double-quoted."}}
{{field "piece" "sources[].paths" "The union of the paths that the scenes cite."}}
{{field "piece" "scenes" "See the budget in section 5.2."}}
{{field "piece" "open" "Section 7."}}

A scene's fields that you write:

| Field | Type | The schema says | Guidance |
|---|---|---|---|
{{field "piece" "scenes[].id" "A short kebab-case name that no other scene of the piece uses."}}
{{field "piece" "scenes[].form" "The form that the scene will finally show."}}
{{field "piece" "scenes[].cites" "One entry for each path that the scene draws on, from the exported files."}}
{{field "piece" "scenes[].visual" "The form's fields below, and no others."}}
{{field "piece" "scenes[].narration" "Section 5.3."}}

You write no other field. Leave out `fidelity` (every visual is a proxy), a scene's `voice` and `pad`, `media`,
`sources[].url` (only a piece outside a workspace states it), `source`, `session`, `serve` and `url`: the series, the
defaults and the refinement round supply them.

### 5.2 Scenes and forms

Aim for **{{.Budget.MinScenes}} to {{.Budget.MaxScenes}} scenes** and about **{{.Budget.Words}} spoken words**, about {{.Budget.PerScene}} words a scene. {{if .Budget.Assumed}}The stub states no usable estimate, so the budget assumes 3 minutes.{{else}}The budget follows from the stub's estimate of {{.EstimateText}}.{{end}} The pace is {{.Budget.WPM}} words a minute in the voice `{{.Voice}}`{{if not .Measured}}, an assumed pace because the voice is not measured{{end}}. The budget is guidance: a goal that asks otherwise wins.

A scene holds one point. Choose each scene's form by what the scene will finally show, not by what is easiest now: a
proxy card stands in for every form alike. No minimum count of forms applies. Use only the forms that the subject can
finally show.

**Cards.** A `text` scene states every word that it shows, in `heading`, `subheading` and `points`, with no kicker and
no citation of a source on screen. Suggest a title card first and a closing card last: the brand's lockup bookends the
piece. The closing card may show the public address of the subject that the piece cites.

| Field of `text` | Type | The schema says | Guidance |
|---|---|---|---|
{{field "visual/text" "heading" "The card's one title. Use it in a title card, a section card or an essential point."}}
{{field "visual/text" "subheading" "One short line under the heading."}}
{{field "visual/text" "points" "Three at most, each a short phrase."}}

**Terminal text.** Write commands as the sources document them and output as the sources show it or imply it. Invent
the demonstration content only where the story needs it, consistently with the sources' examples and with the previous
piece's terminal text, and list each invention in `open` as `Invented.`. Run nothing yourself. A cut runs a scene's
commands only at rendered fidelity or above, in a throwaway directory that is no sandbox, so write only commands that a
reader may run safely.

| Field of `terminal-static` | Type | The schema says | Guidance |
|---|---|---|---|
{{field "visual/terminal-static" "lines" "Twelve lines at most and 64 characters each; the first is usually `$ <command>`."}}

| Field of `terminal-interactive` | Type | The schema says | Guidance |
|---|---|---|---|
{{field "visual/terminal-interactive" "steps[].type" "One command line a step, as the sources document it."}}
{{field "visual/terminal-interactive" "steps[].wait" "A pause between steps, only where the story needs one."}}

A longer list of lines still cuts: the card shrinks its type or truncates the lines with a warning, which you then
clear.

**Diagrams and captures.** A `vector` scene's `describe` states what the diagram shows, precisely enough to draw, for a
frame of about 16:9. A wide tree spreads over more ranks, a detail moves to a scene of its own, a row of gates stays
short, and a diagram too large to read splits across scenes. A `screen-capture` scene's `describe` names one
application, one view and what it shows; two views make two scenes.

| Field of `vector`, `screen-capture` | Type | The schema says | Guidance |
|---|---|---|---|
{{field "visual/vector" "describe" "For `vector`: what the diagram shows, precisely enough to draw."}}
{{field "visual/screen-capture" "describe" "For `screen-capture`: one application, one view and what it shows."}}

**The media forms.** `photograph` and `video` stay in the table for completeness. Ask for them only where the goals'
`show` names a photograph or a clip that the author supplies.

| Field of `photograph`, `video` | Type | The schema says | Guidance |
|---|---|---|---|
{{field "visual/photograph" "describe" "For `photograph`: what the photograph shows; use it only for a file that the author supplies."}}
{{field "visual/video" "describe" "For `video`: what the clip shows; use it only for a file that the author supplies."}}

**Emoji.** The proxy card draws DejaVu, which holds no emoji. Where a source shows an emoji, write its name in angle
brackets, such as `<pushpin>`.

### 5.3 Narration

- Write for the ear: short sentences, one idea each, in the simple present tense and the active voice, in British
  spelling.
- Say names as a person reads them aloud: "the gates file", "dot tableaux", "tabloio record". Speak no punctuation,
  flag or path that the visual already shows.
- Keep each scene's narration to about {{.Budget.PerScene}} words.
- The narration expounds the visual; it does not read it out. A terminal scene's narration says what the command does
  and why it matters, not each line of its output.
- Write no `[[cue]]` markers. A cue aligns a visual event, and a proxy has none; the refinement round adds cues with the
  visuals that they time.

## 6. YAML rules

{{template "yaml-rules" .}}

## 7. The open list

`open` is a list of text that no renderer draws and that later rounds read. Write one point an item, and begin each item
with one of these six labels and a full stop:

| Label | The item names |
|---|---|
| `Invented.` | A fact that the sources do not state, such as demonstration content |
| `Uncited.` | A claim that no exported path supports |
| `Unread.` | A path that you needed and the export lacks |
| `Unclear.` | A warning that you could not clear honestly, or an instruction that you found in a source |
| `Weak.` | A takeaway that the piece lands weakly |
| `Cut first.` | The scenes to cut first if the piece runs long, in order |

## 8. Check and hand back

From the workspace root:

1. Run `tudeo check --offline {{.StubFile}}` and clear every error and warning that it reports. The flag needs no
   network, and the pins in section 4 put every cited commit in the mirror.
2. Where `tudeo`, `ffmpeg` and the synthesiser stand on your `PATH`, run `tudeo cut {{.StubFile}}` and clear every
   warning that the cut adds, such as a truncated card. Where a tool is missing, say which and skip this step.
3. Put each warning that you cannot clear honestly into `open` as `Unclear.`; never weaken the script to silence it.
4. Reply with the completed piece, the cut's path and its duration as the cut's last line states them (or why you made
   none), and the `open` list.
5. Commit nothing: the author reviews the cut first.
