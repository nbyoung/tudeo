# Functional prototype of `tudeo brief refine` (task 1caa)

This record covers the refinement brief's `function` gate. The prototype lists the scenes of a piece, composes the prompt
that leads an agent to raise chosen scenes to rendered fidelity, and proves the path end to end: an agent followed one
composed brief, revised a piece, and `tudeo cut` drew the raised scenes. It demonstrates the rulings at the refinement
brief's mockup ([`docs/DESCRIPTION.md`](../DESCRIPTION.md) § 16), M1 to M9. The design need not grow from this code.

## Technology choices

- **Language and layout.** Go, in `internal/brief` (`refine.go`) beside the extraction brief, with the command in
  `cmd/tudeo/refine.go` and one case in `cmd/tudeo/brief.go`. The code adds no dependency.
- **The prompt (M9).** `internal/brief/prompt/refine-1.md`, embedded and filled by `text/template`, versioned `refine/1`
  apart from `extract/2`, with its digest on its own line of `versions.txt`. It reuses 8f24's `style` and `yaml-rules`
  partials, and `Dir`, `Replace`, `Fence`, `HouseStyle` and `Fields`.
- **The scene's `prompt` (M9).** The piece schema, its published JSON and the decoder gain the optional field.
- **The list (M1).** `tudeo brief refine <piece>` shows each scene's fidelity, the fidelity it can reach (the highest
  registered renderer whose probe passes on this host) and what the agent must write, and writes nothing.
- **The brief (M2 to M8).** With scene ids, it writes `cuts/refine/<piece>/brief.md` and standard output. It quotes each
  `--direct` as binding, the piece's `open` items, the house style and the brand's colours; it carries the form sections of
  the chosen scenes alone, with field tables from the schemas. It reads no audit record.

## Running it

```sh
go build -o tudeo ./cmd/tudeo
cd <workspace>
tudeo brief refine pieces/<piece>.yaml                      # list the scenes
tudeo brief refine pieces/<piece>.yaml <scene>... [--direct SCENE=TEXT]... > brief.md
# an agent follows brief.md: revises the piece, cuts it, checks a still of each raised scene and replies
```

## The demonstration

The prototype ran on one host (Debian 13 under WSL2, Go 1.27.1, ffmpeg 7.1.5, Piper 1.9.1, VHS 2.0.0, Graphviz 2.42.4).
The workspace is a clone of `https://github.com/nbyoung/tableaux-tudeo` at `3452302`, which holds the series, the brand,
`STYLE.md` and the builder `pieces/build-demo.sh`. It gains the refinement mockup's `t02-passes-gates.yaml`, taken back
to its state before the mockup's revision with `patch -R` and `revision.diff`, since the mockup's file is already
refined. Nothing goes back to that repository.

The brief raises three scenes of three forms: `gate-row` (vector, with a direction), `risk` (text) and `record`
(terminal-interactive). The author of the prototype acted as the refining agent and followed the brief. The first cut of
the revision showed the proxy card for `gate-row`, because the vector renderer on this base refuses an image outside the
piece's directory; the agent copied the emoji beside the piece, as the brief says. The first still then showed an arrow
under four gates only; the agent widened it and cut again. A cut lasts 160 to 161 s, since the voice varies between renders, with the three scenes rendered,
no warning, and the narration word for word.

The files sit outside Git, in `cuts/1caa-function/` under the Tudeo directory: `list.txt`, `brief.md`,
`piece-before.yaml`, `piece-refined.yaml`, `piece.diff`, `check.log`, `cut.log` (with `cut-1.log` to `cut-3.log` from the
agent's rounds), `reply.md`, `gate-row-first.png`, and `workspace/`, which holds the diagram, the cut and the stills
under `cuts/`. `make.sh` composes the brief and cuts the refined piece again.

## Tests

`go test ./internal/brief ./cmd/tudeo` proves the composition and no more: the list and what each form needs, the chosen
forms' sections and no others, the direction and its one round, the house style, the brand's colours, every field path of
all seven form sections, the unchanged piece, the refusals, the prompt's digest, and a scene's `prompt` under
`tudeo check`. No test needs a renderer's tool.

## Unknowns for the design

1. **What a form needs (M1).** A table in `refine.go` states it from the visual's fields, apart from the renderers, so a
   new field or form needs an edit there. It does not say what a source file or a serve command must hold.
2. **Reach.** The list probes each renderer with an empty `scene.Env` and no configuration. A scene that can reach proxy
   alone (a photograph or a video today) still enters a brief, with a warning; the design decides whether to refuse it.
3. **Checking the piece.** The command decodes the piece and runs no `tudeo check`, so a schema finding reaches no one.
4. **Stills and the brief's directory (M7).** Both sit in `cuts/refine/<piece>/`, and a new brief replaces the directory,
   stills and all. `--out` moves the brief and leaves the stills' path as ruled, so the default directory then holds
   stills and no brief, and a later brief without `--out` refuses to replace it. The demonstration met this refusal.
5. **Field tables.** The prompt names each field, as the extraction brief does, so a schema's new field appears when the
   prompt names it. `session.setup` shows no type, because `Describe` names none for `anyOf`.
6. **The shared partials.** `style` speaks of a series section that this brief lacks, and the prompt adds a sentence.
   Changing `common.md` raises the extraction prompt's version too.
7. **The version guard.** `checkVersions` requires the extraction's line alone; a test of its own guards `refine/1`.
8. **The builder.** The brief names `build-demo.sh` where it stands beside the piece. No field declares a series' builder.
9. **Images outside `pieces/`.** The brief states 0ed2's bound (anywhere in the workspace) and tells the agent to copy an
   image where the cut refuses it. The copy's sentence goes once the renderer implements the bound.
10. **Delivered fidelity (M7).** The cut's report says `rendered` or `cached`, which is the cache's state. The agent
    infers the fidelity from the warnings and the stills.
11. **Still times (M7).** The agent sums the scenes' lengths from the report. A command that writes the stills would
    remove the arithmetic and its errors.
12. **Directions (M2).** The piece stores none, but the brief under `cuts/` holds them until the next brief replaces it.
13. **Contrast.** The brief states the theme's floor for literal colours, and nothing measures them.
14. **A diagram's layout.** The brief's rules did not keep the arrow under the whole row; the still check caught it. The
    design decides whether the brief needs recipes for common shapes.
15. **Cues (M5).** The prompt states that no field names a cue. A form that times an event changes the prompt and its
    version.
16. **Agent compliance.** One agent, the prompt's author, followed the brief once. How other agents and models read it
    belongs to the series' trials.
17. **Interface.** `tudeo help` does not list `brief refine`, because the prototype leaves `main.go` as it is.
