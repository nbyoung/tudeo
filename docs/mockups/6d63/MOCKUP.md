# Tudeo languages (6d63): mockup

The mockup shows what the languages task delivers: five YAML languages, for programmes, series, pieces, brands and
themes, published as schemas; `tudeo init`, which creates a production workspace; and `tudeo check`, which validates a
workspace against the schemas and reports source drift. It puts the task's trade-offs before the owner for
deliberation. It is scaffolding: the project does not maintain it after the gate, it claims nothing about feasibility,
and the decisions it provokes live in the task's design and in the [description](../../DESCRIPTION.md).

## What it holds

- [`schemas/1/`](schemas/1): the proposed schemas of language 1, in JSON Schema 2020-12 written as YAML (M1):
  [`programme`](schemas/1/programme.schema.yaml), [`series`](schemas/1/series.schema.yaml),
  [`piece`](schemas/1/piece.schema.yaml), [`brand`](schemas/1/brand.schema.yaml),
  [`theme`](schemas/1/theme.schema.yaml), and one visual block per form under [`visual/`](schemas/1/visual) (M6).
- [`workspace/`](workspace): a Tableaux production workspace as `tudeo init` creates it, after an agent has written two
  pieces and the author has edited the theme. [`t01-plan-in-git`](workspace/pieces/t01-plan-in-git.yaml) is clean;
  [`t02-gates`](workspace/pieces/t02-gates.yaml) is an extraction agent's draft with typical slips.
- [`transcripts/init.txt`](transcripts/init.txt): mocked runs of `tudeo init`, the files it writes, its refusals, and
  `tudeo schema`.
- [`transcripts/check.txt`](transcripts/check.txt): mocked runs of `tudeo check` over the workspace: errors, warnings
  and drift, the same verdicts from `tudeo cut`, a run without network, `--strict`, one file, and the walking
  skeleton's piece outside any workspace.
- [`languages.svg`](languages.svg), drawn from [`languages.dot`](languages.dot): the files, the references between
  them, and the tasks that read them.

## Regenerating

Nothing lies outside Git. `dot -Tsvg languages.dot -o languages.svg` redraws the figure with Graphviz. The transcripts
depict output by hand: their positions match the sample files, and the mockup invents the sources' commits and dates.
A run of Python's `jsonschema` 4.19 over the sample files and the schemas keeps the mockup consistent with itself; it
proves nothing about `tudeo`.

## What it shows

![The five languages, their references and their readers](languages.svg)

### The languages

Each file names its kind in its first key, as the description's sketches do: `programme:`, `series:`, `piece:`,
`brand:` or `theme:`. A file refers to another by name, never by path, and the workspace layout turns a name into a
file (M4). The schemas state each file's shape; the references between files (a theme's slot to a brand colour, a
piece's source to the programme's, a series' piece to a piece file) carry an `x-tudeo-refers` annotation, which a
validator ignores and `tudeo check` enforces in Go (M1).

`programme.yaml` states `language: 1`, which governs every file of the workspace (M2). `tudeo` embeds the schemas, so
`tudeo schema piece` prints one without network, and the tudeo repository publishes them at stable URLs. Each file that
`tudeo init` writes starts with a `yaml-language-server` modeline, so an editor validates as the author types.

The piece language keeps the walking skeleton's fields and meanings (fcb6 D4, D12, D14, A1) and adds three:

- `sources[]` names a source of `programme.yaml` by `id`, at a `commit` of 7 to 40 hexadecimal digits, with `paths`
  that are files or directories. A branch or a tag warns, since drift needs a fixed point (M8). `url` remains only for
  a piece outside a workspace.
- `cites` on a scene, optional, lists `<source id>:<path>` entries from the piece's sources (M8).
- `takes` names the recorded takes' directory outside Git (TQ7). The schema reserves it; 043c gives it meaning.

A brand names its colours and typefaces freely; a theme fills fixed slots (`background`, `text`, `emphasis`, `muted`,
`faces`, `terminal.font`) with those names (M7).

### `tudeo init`

`tudeo init [dir] --programme --title --series --source id=url` asks nothing, so an agent runs it as readily as the
author. It writes `programme.yaml`, a placeholder brand in the proxy card's colours with the embedded DejaVu faces, a
theme on that brand, one series, an empty `pieces/`, and `.gitignore` listing `cuts/` (fcb6 M9, A2). Every reference
resolves, so the new workspace checks clean (M5). It refuses where `programme.yaml` exists or where a workspace lies
above, writes only missing files in a directory that holds others, and runs neither `git` nor `tabloio`.

### `tudeo check`

`tudeo check` finds the workspace as the cut does (fcb6 D2), reads every file, and prints one line per finding in the
cut's form, `<file>:<line>:<column>: <kind>: <message>`, in file and document order, then a summary. It prints three
kinds of line (M3):

| Kind | Meaning | Example |
|---|---|---|
| `error` | The cut refuses the piece: fcb6 D12's errors, and no others | A repeated scene id |
| `warning` | The cut proceeds, with a proxy card, a default, or the field ignored | An unknown form, a misspelt field, a theme slot naming no brand colour, a series naming a missing piece, a commit that is a branch |
| `drift` | A cited path changed on its source's trunk since the cited commit | `tableaux README.md changed in 2 commits on main since 4c1e2a9 …; scene ladder cites it` |

It exits 1 on an error and 0 otherwise; `--strict` fails on a warning too, and nothing fails on drift. `tudeo cut`
validates its piece with the same schemas and prints the piece's own lines, so check and cut never disagree; the cut
never fetches a source and never reports drift.

For drift, `tudeo check` keeps a bare mirror of each source under `~/.cache/tudeo/sources`, fetches it on each run, and
compares each cited path between the cited commit and the trunk's tip (M9). An unchanged path prints nothing, even
when its trunk moved. `--offline`, or a failed fetch, measures against the mirror as it stands and says how old it is.

### Interfaces with neighbouring tasks

| Task | What it meets here |
|---|---|
| `fcb6` | `programme.yaml` marks the root (D2, A2); `series/<name>.yaml` keeps its place and fields (D3); the schemas replace the cut's known-field sets (A1), which changes D1's `Check` (M6); `sources` stays without effect on the cut (A7); D12's errors stay the only errors; `captions` appears at scene, piece and series level (D14) |
| `a214` | The brand and theme schemas and their slots (M7); the placeholder brand that its Tableaux brand replaces |
| `8f24` | The piece schema, which `tudeo schema piece` hands to the brief; `cites` per scene (M8); commits as hexadecimal digits, which the agent pins; the flow-mapping comma of fcb6 A8, which check catches (see the last run in `check.txt`) |
| `3fac` | `sources` and `cites` (M8), and the mirrors (M9), which the audit can read at the cited commit and the tip. Drift counts from the cited commit; whether an audit re-pins the commits it confirms is 3fac's to decide |
| `38b5`, `082b`, `0ed2`, `6ad6`, `d28b` | One visual schema each, which 6d63 starts with the proxy card's fields and the form task extends (M6) |
| `043c` | The reserved `takes` field |
| `cd86`, `78c5` | The Tableaux and OKOS workspaces that `tudeo init` creates |

### Where the fcb6 seams might not suit

D1's `Renderer.Check` returns the fields one renderer does not know, so the proxy renderer warns of a field that only a
sketch renderer reads, such as a screen capture's `url` today. Per-form schemas (M6) end that warning, and `Check`
then reports what the form's schema lacks, whatever the renderer reads. The design of 6d63 states the change, and fcb6's
A1 already anticipates it. D3's rule that the cut reads four fields of a series and ignores the rest without warning
suits a check that reads the rest.

## Trade-offs for review

Each trade-off states a recommendation. The owner settles or defers each one.

| # | Trade-off | Options | Recommendation |
|---|---|---|---|
| M1 | Schema language | (a) JSON Schema 2020-12, written in YAML and published as JSON, with references between files as `x-tudeo-refers` annotations that `tudeo check` enforces in Go; (b) CUE, which states shape and references in one language but reaches editors and agents only by export; (c) Go types as the only schema, with a generated reference page | (a): editors validate as the author types, agents know the language, and the references between files stay a short list in code |
| M2 | Where schemas live, and how a workspace names its version | (a) embedded in `tudeo` and published under `schemas/1/`; one `language: 1` in `programme.yaml` governs the workspace; language 1 grows only by optional fields, a break raises it, and `tudeo migrate` rewrites the workspace; (b) as (a), with a version per file, so pieces migrate one at a time and `tudeo` reads every past version; (c) no version until the first break | (a): one fact in one place, and `tudeo` reads one language at a time; a workspace at a language `tudeo` does not know is an error, since the output would be ambiguous |
| M3 | Severity and exit status | (a) three kinds: error (D12's alone), warning, and drift, which is never a warning; exit 1 on an error; `--strict` fails on a warning, never on drift; (b) two kinds, with drift as a warning; (c) check fails on any warning, while the cut stays lenient | (a): check and cut give one verdict, drift stays a finding for an audit (§ 4.3), and strictness in CI stays the author's choice |
| M4 | Workspace layout and file kinds | (a) fixed places: `programme.yaml`, `motifs/<name>.brand.yaml` and `.theme.yaml`, `series/<name>.yaml` (D3), `pieces/` with subdirectories; each file's first key must agree with its place and its name with its file name; the lists in `programme.yaml` and the series give order, and a list that disagrees with its directory warns; (b) kind by first key, anywhere but `cuts/`; (c) check reads only what the lists reach | (a): the author and agents know where to look, D3 already fixes `series/`, and an orphan piece shows as a warning |
| M5 | What `tudeo init` writes | (a) `programme.yaml` and `.gitignore`; (b) a skeleton in which every reference resolves: a placeholder brand and theme, one series, an empty `pieces/`, `.gitignore`, from flags without questions; (c) as (b), plus a sample piece that cuts at once; (d) as (b), plus `git init` and a Tableaux plan for the pieces (TQ13) | (b): the workspace checks clean from its first minute, a214's brand replaces the placeholder, and the author starts Git and the plan when ready |
| M6 | Who owns each form's visual block | (a) the piece schema holds every form's block, and each form task amends it; (b) a schema per form under `schemas/1/visual/`, which 6d63 starts and each form task extends; a field the form's schema knows never warns, whatever the renderer reads; (c) no schema for visual blocks: each renderer's `Check` (D1) stays the authority | (b): each form task owns one file, the editor sees every form's fields, and D1's `Check` reads the form's schema, as fcb6's A1 foresees |
| M7 | What a theme can name | (a) fixed brand roles, such as § 6's `primary`, `secondary`, `surface`, `accent` and `display`, `body`, `mono`, that every theme and renderer assumes; (b) a brand names its colours and faces freely, and a theme's fixed slots name them; renderers read only the theme | (b): a published brand, such as OKOS's, keeps its own names, renderers (a214) see one fixed vocabulary, and check verifies each slot against the brand |
| M8 | How a piece cites its sources | (a) piece-level `sources` alone, as § 9 sketches; (b) as (a), plus an optional scene-level `cites` of `<id>:<path>`, so drift and the audit name scenes; (c) sources per scene only. In each, a commit is hexadecimal and a branch warns, and URLs live in `programme.yaml` | (b): the extraction agent (8f24) knows which artefact each scene draws on, the audit (3fac) narrows each claim's evidence, and a piece without `cites` still works |
| M9 | How `tudeo check` detects drift | (a) trunk only: `git ls-remote`, and "the trunk moved past the cited commit", with no clone, firing on every commit to the trunk; (b) per path: a bare mirror per source in the user's cache, fetched on each check, naming each changed path, its commit count and the scenes citing it; `--offline` skips the fetch; (c) none in check, leaving every comparison to the audit (3fac) | (b): a busy trunk raises no false alarm, each line says whether the change matters, and the audit reads the same mirrors; the first fetch of a large source costs time once |

### The schema languages side by side (M1)

The same source citation, in the three schema languages. The JSON Schema form is in
[`piece.schema.yaml`](schemas/1/piece.schema.yaml).

```cue
#Source: {
	id:     #Name & or([for s in programme.sources {s.id}]) // the reference, in the schema itself
	url?:   string
	commit: =~"^[0-9a-f]{7,40}$"
	paths?: [...string]
}
```

```go
// Source is a piece's citation; the struct tags are the only schema, and a generator writes the reference page.
type Source struct {
	ID     string   `yaml:"id" tudeo:"refers=programme.sources"`
	URL    string   `yaml:"url,omitempty"`
	Commit string   `yaml:"commit" tudeo:"pattern=^[0-9a-f]{7,40}$"`
	Paths  []string `yaml:"paths,omitempty"`
}
```

The sample pieces' content belongs to the Tableaux series (`cd86`), and the placeholder brand's colours to the proxy
card (fcb6 D4); the review judges the languages and the commands, not the script or the palette.
