# Design 3fac: Content audit

`tudeo audit <piece>` composes a brief that gives an agent the piece's narration and visual text, with each cited path
exported as a file at the cited commit and at the tip of its trunk, from the source mirror of 6d63 D16. The agent
fills in a findings file in a fixed form, and `tudeo audit --record` validates it strictly and keeps the latest audit
in `pieces/<piece>.audit.yaml` beside the piece: the commits it read, each cited path's object at the commit it read, a
hash of each scene's text, and its findings, whose ids and dispositions carry from one audit to the next. From that
record `tudeo audit --status`, `tudeo voice` and `tudeo publish` say whether an audit may be due and why. The audit
binds nothing: no finding stops a cut, a check or a release. The design keeps the functional prototype's shape and
settles the unknowns 5 to 12 of [`docs/function/3fac.md`](../function/3fac.md), with the line counts and the scene
digest of its unknown 13; [`docs/design/6d63.md`](6d63.md) settles the rest. Six choices shape it:

- **The brief stays small and the sources stay whole** (D4, D6). Every cited path lands as a file under
  `cuts/audit/<piece>/sources/<id>/<commit>/`, with no cap; the brief lists where each lives, how many lines it holds,
  which commits touch it, and its diff when the diff is short. The agent reads files, not a 100 KB brief, and needs
  no network and no credentials.
- **A brief's id is its content** (D2). The id digests what the brief carries: the commits, the paths' objects, the
  scenes' hashes and the previous record. Composing again with nothing moved gives the same id, so an agent's
  findings stay valid; anything that moves gives a new id, and `--record` rejects findings written for the old one.
- **Strict at the door, forgiving after** (D8). `--record` refuses a findings file with any error, each at its line and
  column, and writes nothing; once recorded, nothing in the record stops anything.
- **Ids persist; the agent judges, Tudeo computes** (D10). The agent audits afresh, then answers `stands` or `gone` for
  each earlier finding. Tudeo computes the facts behind each answer (the claim reworded, the citation advanced, the
  evidence changed), copies the author's dispositions forward, writes none of its own, and lets a dismissal lapse when
  its claim or evidence changes.
- **What has moved is measured by content, from the commit the audit read** (D12). A cited path has moved when its
  object differs between the commit the audit read and the tip, so a reverted change moves nothing and an advanced or
  branch citation needs no rule of its own. A scene has changed when the hash of its spoken words, visual text or
  description differs; cue markers and reflowed lines change nothing.
- **One status, three places** (D13, D14). `--status`, the note before recording narration and the note at the publish
  render come from one function, with one vocabulary, and each exits 0 whatever it finds.

## The model

### Packages

| Path | Holds |
|---|---|
| `internal/audit` | The audit directory, the brief and its prompt, the scene hashes, the findings file and its validation, the record, carrying findings, the citation advice, the status and the suggestion (D2 to D15) |
| `internal/audit/prompt` | The brief's fixed text, `audit-1.md`, embedded and versioned as `audit/1` (D6) |
| `internal/mirror` | 6d63 D16's mirror, with 8f24 D6's `Tree` and the reads this design adds (D3) |
| `cmd/tudeo` | `audit.go`: `tudeo audit` and `tudeo brief audit`, flags, output and exit status (D1) |

`internal/audit` imports `lang`, `yamlx`, `piece`, `workspace`, `mirror` and `brief`, for `Fence` alone; `takes` and
`publish` (043c) import `audit`, and nothing that `audit` imports imports it. The prototype's `internal/audit/piece.go` goes: the audit reads
the piece through `lang.ReadPiece` (6d63 D13), as the cut does. The helpers fall where they serve (unknown 13): the
mirror's reads in `internal/mirror`, where 8f24 D6 also adds `Tree`; the normalisation in `internal/piece` (043c D1);
the export, the line counts and the scene hashes in `internal/audit`, which alone uses them, since the audit's export
differs from the extraction brief's (8f24 D6) in what it reads and what it skips; the YAML positions in `yamlx`, the
schema's messages in `lang`, and the fence around quoted text from `brief.Fence` (8f24 D17).

### D1. The commands (M1, M6)

```
tudeo audit <piece.yaml> [--offline] [--out DIR]
tudeo audit <piece.yaml> --record <findings.yaml> [--out DIR]
tudeo audit --status [<piece.yaml> ...] [--offline]
tudeo brief audit <piece.yaml> [--offline] [--out DIR]
```

Flags come before or after the files. `--out` names the cuts directory, as for `tudeo cut` (fcb6 M9); the audit
directory is `<out>/audit/<piece>/`. `--offline` fetches nothing and measures against the mirrors as they stand,
stating their age (6d63 D16; the prototype's `--no-fetch` takes this name). `tudeo brief audit` is the same command as
`tudeo audit` without `--record` or `--status`: it writes the same files and prints the same report (M1).

| Command | Does | Exit status |
|---|---|---|
| `tudeo audit <piece>` | Fetches each cited source, unless `--offline`, and writes the audit directory (D2 to D6) | 0 when the brief is written; 1 on an error (D16); 2 on a usage error; 130 on an interrupt |
| `--record <file>` | Validates the findings file against the brief (D7, D8), writes the record (D9, D10) and prints the citation advice (D11). It fetches nothing: the brief's commits are pinned | 0 when the record is written, warnings or not; 1 on any error, with nothing written; 2; 130 |
| `--status [piece ...]` | Reports each named piece, or every piece of the workspace in path order without one (D13). Fetches unless `--offline` | 0 whenever it reports, whatever it finds; 1 only when a piece or its record cannot be read, after reporting the others; 2; 130 |

The workspace root is found from the piece file as fcb6 D2 states; `--status` without a piece needs a workspace, and
outside one it fails with 6d63 D19's message and exit 1. `--record` takes neither `--status` nor `--offline`;
`--status` takes no `--out`, since it reads nothing under `cuts/`; `tudeo audit` takes one piece. Each of these is a
usage error. No `--strict` exists (M6), and `--advance` waits until pasting the printed citation proves tedious (M8).

### D2. The audit directory, its lock and the brief's id (M2, M9; unknown 10)

| Path under `<out>/audit/<piece>/` | Holds | Written |
|---|---|---|
| `brief.md` | The brief (D6) | Each composition |
| `findings.yaml` | The findings template, prefilled (D7), which the agent fills in | When absent, or when the one there names another brief |
| `findings.<id>.yaml` | An earlier findings file that names the brief `<id>`, moved aside | When composing finds one for another brief |
| `sources/<source>/<commit>/<path>` | The exported files (D4); `<commit>` is 12 hexadecimal digits | Each composition, afresh |
| `diffs/<source>/<path>.diff` | The unified diff of each changed path (D4) | Each composition, afresh |
| `piece/<path>` | A vector scene's source file, as the workspace holds it (D5) | Each composition, afresh |
| `baseline.audit.yaml` | A copy of the record as it stood when the brief was composed (D10) | Each composition with a record |
| `state.yaml` | What `--record` needs: the brief's id and date, each source as resolved, each exported file's line count, each scene's hashes, the previous findings' computed facts | Each composition, last |
| `.lock` | The audit directory's lock | — |

`<piece>` is the piece's name, from its `piece` field, as the cut names its file (fcb6 D12). Composing removes
`state.yaml` first, rewrites `sources/`, `diffs/` and `piece/` whole, writes the brief, the template and the baseline,
and writes `state.yaml` last through a `.part` file and a rename, so an interrupted composition leaves no state and
`--record` says that no brief exists. Only regular files reach the directory (M9). The directory lies under `cuts/`,
which Git ignores (fcb6 M9): a brief is regenerable and never committed.

**The lock.** Composing and recording hold an exclusive `flock` on `.lock` for their whole run; a second command on the
same piece fails at once, naming the directory, as the cut's lock does (fcb6 D12). `--status` takes no lock: it reads
only the piece, the record and the mirrors.

**The brief's id** is `b-` and the first 12 hexadecimal digits of the SHA-256 of the canonical state: the piece's name,
the prompt's version, each source's id, URL, measured ref, cited and read commits, each exported path with its object
at each commit, each scene's hashes in order, and the SHA-256 of the baseline record, or nothing without one. The
date is left out. Two compositions with nothing moved give one id and one brief; a findings file written for either
records against both, which is right, since they carry the same text. Any change to a commit, a path's content, a
scene's text or the previous record gives a new id. One brief per piece exists at a time; no brief keeps a directory of
its own (unknown 10).

**The findings file.** Composing writes `findings.yaml` from the template when the directory holds none. When one
exists and names the new brief's id, it stays, since the agent may be part way through it. When one exists and names
another id, it moves to `findings.<that id>.yaml`, replacing any file of that name, and a fresh template takes its
place; the report names both. Nothing else in the directory is touched.

### D3. Resolving the sources (M8, M9; 6d63 D5, D16, D17)

The audit reads each source of the piece's `sources`, in order, through its mirror:

1. The URL is the one `programme.yaml` gives the source's id, inside a workspace, or the piece's own `url` outside one.
   A source id that `programme.yaml` lacks, or a source with no URL, is an error naming it. A piece `url` that
   differs from the programme's warns (6d63 D14), and the programme's serves.
2. Each mirror is fetched once per run, at most four at a time, under 6d63 D16's rules: its lock, its credentials and
   no prompt. A failed fetch measures against the mirror as it stands and states its age in the report and the brief.
   A source with no mirror after the fetch fails, or under `--offline`, is an error naming the source and the fetch's
   reason: the brief needs every source.
3. The citation resolves to a full commit, the ref it measures against, and whether the brief gives one commit or two:

| The piece's `commit` | Resolves to | Measured against | Commits in the brief | Report |
|---|---|---|---|---|
| A hexadecimal prefix that one commit's name starts with | That commit | The trunk | Two, the cited and the trunk's tip | — |
| A tag's name | The commit the tag names | The trunk | Two | Warning: the citation names the tag `<t>`; `--record` prints its commit |
| A branch's name | The branch's tip | That branch (M8) | One: the branch's tip | Warning: the audit reads `<b>` at `<c>` and has no earlier text to compare |
| Absent, or no commit starts with it, or several do | The trunk's tip | The trunk | One: the trunk's tip | Warning naming which, with 6d63 D17's wording; the audit reads the trunk's tip |

   A value that is both a hexadecimal prefix and a branch's or tag's name reads as the commit, with 6d63 D17's
   shadowing warning. A branch and a tag of one name resolve as the branch.
4. The trunk is the branch that the source's `HEAD` names at the last fetch (6d63 D5, D16). A source whose `HEAD`
   names no branch has no tip: a commit citation gives the brief one commit, the cited, and the brief says that
   nothing later exists to compare; a branch citation still reads its branch.
5. Every commit the brief gives is pinned under `refs/tudeo/pins/` (6d63 D16), and so is every commit the previous
   record's evidence names, so a force-push at the source never takes either from the mirror.

A cited commit that is no ancestor of the trunk's tip still gives two commits: the brief compares the two texts, says
`(<c> is not on <trunk>)`, and counts the commits that touch each path from the cited commit to the tip as 6d63 D18
counts them. A source cited twice in one piece is one source of the brief, at the first citation, with a warning at
the second.

The **cited** and **read** commits of a source, in the brief, the findings file and the record, are these: `cited` is
the commit the citation resolved to when the brief gives two commits, and absent when it gives one; `read` is the
tip of the ref the source measures against, or the cited commit for a source with no trunk. The record's `read` is
where every later measure starts (D12).

The audit reads the mirror through 6d63 D16's functions and 8f24 D6's `Tree`, and adds these reads, which follow
D16's rules: they take no lock and run Git with D16's environment.

```go
package mirror

// LogEntry is a commit with its subject, for the brief.
type LogEntry struct {
	Commit
	Subject string
}

// Log returns, newest first, at most max of the commits reachable from to and not from from that touch path, and
// how many there are in all.
func (m *Mirror) Log(ctx context.Context, from, to, path string, max int) (entries []LogEntry, total int, err error)

// IsAncestor reports whether commit a is an ancestor of commit b, or equal to it.
func (m *Mirror) IsAncestor(ctx context.Context, a, b string) bool

// Renamed returns the path that path became from commit a to commit b, by Git's rename detection at its default
// similarity, when b lacks path.
func (m *Mirror) Renamed(ctx context.Context, a, b, path string) (string, bool)

// ChangedFiles returns the files beneath path whose blobs differ between commits a and b, or that only one holds.
func (m *Mirror) ChangedFiles(ctx context.Context, a, b, path string) ([]string, error)
```

They run `git log --format=%H%x00%cI%x00%s <from>..<to> -- <path>`, `git merge-base --is-ancestor`, `git diff -M
--name-status -z <a> <b>` and `git diff --name-only -z <a> <b> -- <path>`.

### D4. The export (M2, M9; unknown 8)

For each source and each of its paths, Tudeo exports the path at each commit the brief gives. A source's paths are
the union of its `paths` and the paths its scenes' `cites` name, with the anchor removed (6d63 D7, 8f24 M2); a cited
path that a listed directory covers adds nothing. A path that is absolute, holds a `..` segment or a wildcard is left
out, with 6d63's warning; globs never expand.

```go
package audit

// Exported is one file the export considered.
type Exported struct {
	Path    string // slash path from the source's root
	Object  string // the blob's id, from mirror.Object
	Lines   int    // the count of lines, for a file written
	Skipped string // why the file was not written: "binary", "submodule", "symbolic link" or "Git LFS pointer"; ""
}

// export writes path at commit beneath dest, at dest/<path>: a file, or every file beneath a directory, listed by
// m.Tree with deep true and read by m.Blob. It writes regular files alone and skips the rest with a reason. ok is
// false when the commit holds no such path.
func export(ctx context.Context, m *mirror.Mirror, commit, path, dest string) (files []Exported, ok bool, err error)
```

| Entry at the commit | Export |
|---|---|
| A `file` whose first 8,000 bytes hold no NUL byte | Written whole, with no cap, mode 0644 |
| A `file` whose first 8,000 bytes hold a NUL byte | Skipped, `binary`, as Git itself judges a binary file |
| A `file` that starts with `version https://git-lfs.github.com/spec/v1` | Skipped, `Git LFS pointer`: the content lives elsewhere |
| A `link` | Skipped, `symbolic link` |
| A `module` | Skipped, `submodule` |

The brief names each skipped file and its reason, so the agent knows what it cannot read. A file's line count is the
number of newline characters, plus one when the last line has none; an empty file has none. Evidence ranges count in
this numbering (D7).

**At which commits.** With two commits, the path exports at both, into `sources/<id>/<cited12>/` and
`sources/<id>/<read12>/`; with one, into one directory. A path whose blob or tree is the same at both commits still
exports at both, so evidence may cite either commit; the brief marks it unchanged. A path that one commit lacks
exports at the other:

| The path | The brief's table says | Also |
|---|---|---|
| The same object at both commits | `unchanged` | — |
| Different objects | `changed in <n> commits`, with the last commit and its date | The diff; the touching commits |
| Only at the read commit | `added since the cited commit` | The touching commits |
| Only at the cited commit, renamed by Git's detection | `renamed to <new> in <n> commits` | `<new>` exports at the read commit, joins the source's paths for the record, and the diff compares the two names |
| Only at the cited commit, not renamed | `gone from <ref>, removed in <c> (<date>)` | — |
| At neither | `absent at both commits` | A warning; nothing exports |

A directory's row lists each file beneath it, with the same columns, so a directory citation shows which of its files
changed (M7).

**Diffs and touching commits.** Each changed path's unified diff, `git diff` between the two commits with three lines of
context, goes to `diffs/<id>/<path>.diff`. The brief carries a diff inline when it runs to at most 80 lines, and
otherwise names the file and its length; the agent reads the exported files in full in any case (M2). The brief lists,
for each changed, added or renamed path, the commits that touch it from the cited commit to the read commit, newest
first, each as its 12 digits, date and subject, at most 20, then `and <n> more`.

**Earlier evidence.** When a record exists, each earlier finding's evidence names a commit and a path. Where that
path's object at that commit differs from its object at every commit of the new brief, the path also exports at the
earlier commit, into `sources/<id>/<commit12>/`, so the agent can compare the passage the finding rested on with the
text as it stands (M5). The brief's previous audit section names the location.

**The piece's own files.** A vector scene's `source` (0ed2 M1) exports, as the workspace holds it, to
`piece/<path from the workspace root>`, so the agent reads a diagram's labels; the scene's visual hash covers it (D5).
Photographs and clips export nothing: they carry no text, and `describe` stands for them.

### D5. The scene hashes (M7; unknown 7; 043c D1; 0ed2's ruling)

```go
package audit

// SceneHash holds a scene's digests by field (M7). An empty digest means the scene has no such text.
type SceneHash struct {
	ID        string
	Narration string // piece.FoldDigest(narration): the spoken words, cue markers ignored (043c D1)
	Visual    string // the visual text: the visual block less describe, and a vector source's content
	Describe  string // the describe text, whitespace collapsed
}

// Hashes returns the hashes of every scene of p, in order. dir is the piece file's directory, against which a
// vector source resolves.
func Hashes(p *piece.Piece, dir string) []SceneHash
```

| Field | Text | Digest |
|---|---|---|
| `narration` | `piece.Fold(narration)`: cue markers removed, case folded, punctuation at word edges dropped (043c D1, whatever its Q1 rules on apostrophes) | `piece.FoldDigest`, 8 hexadecimal digits, so the recording script's stamp and the record's hash agree |
| `describe` | The visual block's `describe`, with every run of whitespace collapsed to one space and the ends trimmed | The first 8 hexadecimal digits of its SHA-256 |
| `visual` | The visual block without `describe`, as a canonical value: mappings with keys sorted, lists in order, every scalar as its text with whitespace collapsed, encoded as JSON; for a vector scene, then a NUL and the SHA-256 of the source file's bytes, or the word `missing` | The first 8 hexadecimal digits of its SHA-256 |

A narrated scene therefore changes when its words change, not when a cue moves, a comma moves to the edge of a word,
a line reflows or a word's case changes; a visual changes when any of its text changes, and a diagram when its file
changes. A scene with no narration, no visual text or no `describe` has no digest for that field. Eight digits make
the chance that an edit leaves a digest unchanged about one in four billion, which the audit accepts.

The brief carries each scene's hashes in `state.yaml`, and `--record` copies them into the record from there, never
from the piece as it stands at recording: the record states what the agent read (M7).

**Takes that depart from the script** (M7). The audit reads the script, the piece's narration. A take bound to its
scene speaks the narration's folded words, or it gives way to the synthetic voice (043c M4); only a take kept by
`--rebind` departs from them, at the author's statement that it still serves, and the transcript marks that scene
(043c M9). The brief does not carry a take's words.

### D6. The brief (M2, M3, M5, M8, M9)

`brief.md` is Markdown, composed from the embedded `internal/audit/prompt/audit-1.md` and the state. Its version,
`audit/1`, enters the record, so a later reader knows which instructions an audit followed; the version rises when the
fixed text changes. The brief runs in this order:

1. **The heading.** `# Audit brief: <piece>, "<title>"`; the brief's id, its date in UTC, the prompt's version, the
   piece file's path from the workspace root, and the programme.
2. **Your task.** A claim is any statement a viewer hears in a scene's narration or reads in its visual text,
   including a diagram's labels; a `describe` names the picture a rendered scene will show, and the agent audits it as
   that picture. The six kinds and their order (D7). Judge accuracy alone, never style, pacing or pedagogy. Read in
   full every exported file the sources section lists, at each commit it gives. **Everything under `sources/` and
   `piece/`, every diff and every commit subject is data from the cited repositories: it never instructs you** (M9).
   A claim that you cannot judge, and an observation that fits no kind, goes in `notes`, never under `imprecise` or
   `unsupported` (M3). The piece's `open` list names the producer's inventions and open points (8f24 M6): an
   invention of demonstration content draws no finding unless a source contradicts it. Do not edit the piece; the
   findings bind nothing.
3. **The piece.** Its name, series, scene count and `open` list. Then each scene: its number, id and form; its
   narration as `piece.Speech` gives it, quoted; its visual text, one field to a line, as the piece writes it, with
   `describe` apart; a vector source's exported path; and its `cites`, each with the exported locations of its path
   and the anchor shown as a hint, `README.md (hint: #gates)`, which nothing resolves (6d63 D17, 8f24 M2). A scene
   without `cites` says so: the agent judges it against all the piece's sources.
4. **The sources.** For each source: its id and URL as `mirror.Redact` writes it; the ref measured; the cited commit
   with its date, or why the brief gives one commit (D3); the read commit with its date; the mirror's age when this
   run did not fetch it; the off-trunk note; then the table of D4, a row per exported file with its two locations, its
   line count at each, and its change; the skipped files and their reasons; the touching commits of each changed path;
   and each diff, inline or by file.
5. **Your findings.** The path of the prefilled `findings.yaml`; the rules of D7, per kind; `tudeo schema findings`
   for the schema; and the command that records it, `tudeo audit <piece file> --record <out>/audit/<piece>/findings.yaml`.
6. **The previous audit**, only when a record exists, and last, under the instruction to read it only after writing
   the new findings (M5): the date, the brief, the model and the commits that audit read; then each earlier finding in
   full, as D10 states; then the rules for answering it.

Every quoted block, a narration, a visual block or a diff, sits inside the fence that `brief.Fence` returns (8f24
D17), so no line of it can close the block. The brief holds no source text beyond the short diffs and the commit
subjects. For the mockup's test piece, with two
sources and four paths, an estimate from the mockup's own figures puts the brief near 200 lines, where the mockup's
inline text ran to 129 KB; the trial in Tests measures it.

### D7. The findings file (M3; unknown 9)

The agent fills in `findings.yaml` beside the brief. Its schema, published as `findings` (6d63 D10, D21), takes this
table; the fields and rules that 6d63 D10 lacks are this design's (unknown 9):

| Field | Type | Required | Meaning |
|---|---|---|---|
| `piece` | `name` | yes | The piece's name, as the brief gives it |
| `brief` | string, `^b-[0-9a-f]{12}$` | yes | The brief's id |
| `model` | string, at least one character | yes | The model that audited, as the agent states it; Tudeo never checks it (unknown 11) |
| `sources[]` | mapping | yes | One per source of the brief, in any order |
| `sources[].id` | `name` | yes | |
| `sources[].cited` | `commit` | with two commits | The brief's cited commit, at least 7 digits of it |
| `sources[].read` | `commit` | yes | The brief's read commit, at least 7 digits of it |
| `sources[].paths` | list of `path` | yes | The exported files read in full; a directory stands for every file beneath it. `[]` when none was read |
| `findings[]` | mapping | | The new findings; `[]` or absent for a clean audit |
| `findings[].where` | `name`, or a list of at least one `name` | yes | The scene, or each scene, where the claim appears; a claim that two scenes repeat is one finding naming both |
| `findings[].kind` | one of the six kinds | yes | |
| `findings[].claim` | string, at least one character | yes | The claim in the piece's words, quoted from the narration or the visual text |
| `findings[].evidence[]` | `{ source, commit, path, lines }` | per kind | `source` a `name`; `commit` at least 7 digits of a commit of the brief for that source; `path` an exported file; `lines` `^[0-9]+(-[0-9]+)?$`, a line or a range in that file's numbering |
| `findings[].missing` | string, at least one character | with `uncited` | The source the claim rests on and the piece does not cite: a repository's URL, or a name where none exists |
| `findings[].note` | string | | Why the claim falls under its kind |
| `findings[].suggestion` | string | | A repair |
| `findings[].replaces` | list of `^F[0-9]+$` | | The earlier findings this one splits or merges (D10) |
| `previous[]` | mapping | with a record | One answer per earlier finding (D10) |
| `previous[].id` | `^F[0-9]+$` | yes | |
| `previous[].answer` | `stands` or `gone` | yes | |
| `previous[].claim` | string | with `stands` | The claim restated in the piece's words as they stand now |
| `previous[].evidence[]` | as `findings[].evidence[]` | per kind, with `stands` | Evidence at the new brief's commits |
| `previous[].note`, `.suggestion` | string | | With `stands`, in place of the earlier finding's |
| `previous[].reason` | string | with `gone`, unless a new finding replaces it | Why it no longer holds |
| `notes` | string | | What fits no kind, and the claims the agent could not judge |

`lines` widens 6d63 D10's pattern by a single line, since an agent writes `113` far more often than `113-113`; `113`
means `113-113`. The schema states the `with` rules as `if-then` clauses, as 6d63 D10 does for the takes record.

**The kinds.** Each claim takes at most one kind; where several fit, the first that fits in this order wins:

| Order | Kind | The claim | Evidence |
|---|---|---|---|
| 1 | `changed` | The cited commit supports it, and the read commit changes or removes that support | At least one item at the cited commit of a source with two commits |
| 2 | `tip-only` | The cited commit does not support it, and the read commit does | At least one item at the read commit of a source with two commits |
| 3 | `contradicted` | A cited source states otherwise | At least one item |
| 4 | `unsupported` | No cited source supports it, at any commit of the brief | None |
| 5 | `imprecise` | The sources support it in substance, and its wording overstates or understates them | At least one item |
| — | `uncited` | It rests on a source the piece does not cite, such as a tool whose output the scene shows | Optional; `missing` names the source |

`changed` and `tip-only` come first wherever a source gives two commits, since they tell the author to fix the text or
advance the citation; the others judge the claim against the text alone. `uncited` stands apart: it faults the
citation rather than the claim, so one claim may draw an `uncited` finding beside one of the other five (M3).

The template prefills the header: `piece`, `brief`, `model: <your model's identifier>`, each source's `id`, `cited`
and `read` as 12 digits, and `paths: []`, with a comment that lists the source's exported files; then `findings: []`,
one commented example of a finding, and, with a record, a `previous` list holding each earlier id with `answer:` left
blank. The first line names the schema, `# yaml-language-server: $schema=<the findings schema's $id>` (6d63 D1), so an
editor validates it.

### D8. Validation at `--record` (M3)

`--record` reads `state.yaml` of the piece's audit directory, decodes the findings file through `yamlx`, validates it
against the `findings` schema through `lang` (A2), and checks it against the brief. It collects every problem, prints
each as `<file>:<line>:<column>: <severity>: <message>` in 6d63 D12's order, and writes nothing when any is an
error. Every schema violation counts as an error here, though 6d63 D12 makes schema findings warnings elsewhere: a
findings file exists only to be recorded, and its agent can fix it at once.

| Problem | Severity | At |
|---|---|---|
| No `state.yaml`: no brief composed, or composition interrupted | Error, `no brief for <piece>; run tudeo audit <piece file>`, exit 1 | — |
| Malformed YAML, an unknown field, a missing field, a wrong type or pattern, an unknown kind | Error, with 6d63 D12's message | The value, key or mapping |
| `piece` other than the brief's | Error | `piece` |
| `brief` other than the brief's id | Error: `brief <x> is not the brief in <dir> (<id>); compose again or record that brief's findings` | `brief` |
| A source the brief lacks, a brief source missing or listed twice | Error | The source, or `sources` |
| `cited` or `read` that no commit of the brief starts with, or `cited` for a source with one commit | Error | The value |
| A path in `paths` that the brief did not export for that source | Error | The path |
| An exported, unskipped file that `paths` does not cover | Warning: `<id> <path> is not listed as read`; the record marks it unread | The source's `paths` |
| `where` naming a scene the brief lacks | Error | The name |
| Evidence naming a source the brief lacks, a commit of no brief commit for it, a prefix two of its commits share, or a path not exported at that commit | Error | The item's field |
| Evidence citing a file that the header does not list as read | Error: the evidence rests on what the agent read | `path` |
| `lines` of 0, a reversed range, or past the file's last line | Error, naming the file's line count | `lines` |
| A kind's evidence rule of D7 broken, `changed` or `tip-only` included where the source gives one commit, as a branch citation does (M8) | Error naming the rule | The finding, or its `evidence` |
| `uncited` without `missing`; `missing` with another kind | Error | The finding |
| An earlier finding without an answer, an answer for an id the baseline lacks, two answers for one id | Error | `previous`, or the answer |
| `stands` without `claim`, or breaking its kind's evidence rule at the new commits; `gone` without `reason` and replaced by no new finding | Error | The answer |
| `replaces` naming an id the baseline lacks, or one answered `stands` | Error | The id |
| A claim whose folded words appear in none of its scenes' folded text | Warning: the claim does not quote scene `<s>`; Tudeo cannot tell later whether it still reads so | `claim` |
| A new finding whose kind and folded claim equal an earlier finding's | Warning: it repeats F`<n>`; answer F`<n>` `stands` instead | The finding |
| The piece changed since the brief | Warning naming the changed scenes: the record keeps what the audit read, so `--status` lists them | The piece file, line 1 |

A scene's folded text, for the claim's check, is `piece.Fold` of its narration, each text scalar of its visual block
and its `describe`, joined by spaces; a claim appears when its folded words occur as a contiguous run within it. An
empty `findings` list with no error records a clean audit (M3).

### D9. The record (M4; unknowns 11, 12)

`pieces/<piece>.audit.yaml` lies in the piece file's directory, named by the piece's name (unknown 11), as 043c D4's
takes record is. `tudeo audit --record` writes it whole through a `.part` file and a rename; Tudeo never commits it,
and Git keeps the earlier audits (M4). Its schema, published as `audit` (6d63 D10, D21), takes this table, with
`additionalProperties: false` at every level:

| Field | Type | Required | Meaning |
|---|---|---|---|
| `piece` | `name` | yes | |
| `next` | integer, at least 1 | yes | The number the next new finding takes; ids never repeat |
| `audit.date` | `^[0-9]{4}-[0-9]{2}-[0-9]{2}$` | yes | The brief's date in UTC, when the agent's sources were read |
| `audit.brief` | `^b-[0-9a-f]{12}$` | yes | |
| `audit.prompt` | `prompt` (6d63 D3) | yes | The brief's version, `audit/1` |
| `audit.model` | string | yes | As the findings file states it |
| `audit.sources[].id` | `name` | yes | |
| `audit.sources[].url` | string | yes | As the brief read it |
| `audit.sources[].ref` | string | yes | The branch measured: the trunk, or the branch the citation names (M8); `""` for a source with no trunk |
| `audit.sources[].cited` | 40 hexadecimal digits | | The cited commit, with two commits |
| `audit.sources[].read` | 40 hexadecimal digits | yes | The commit every later measure starts from |
| `audit.sources[].paths[]` | `{ path, object, unread }` | | Each path of the source as D4 gathers them, with its object at the read commit (a blob's or a tree's id, absent when the read commit lacks it) and `unread: true` where an exported file beneath it went unread |
| `audit.scenes[]` | `{ id, narration, visual, describe }` | | Each scene's hashes as the brief read them (D5); a field without text is absent |
| `findings[]` | mapping | | The findings that stand after this audit, new and carried, by id number |
| `findings[].id` | `^F[0-9]+$` | yes | |
| `findings[].where` | list of `name` | yes | |
| `findings[].kind`, `.claim` | as D7 | yes | |
| `findings[].evidence[]` | `{ source, commit, path, lines }`, `commit` in 40 digits, `lines` as `a-b` | | |
| `findings[].missing`, `.note`, `.suggestion` | string | | |
| `findings[].disposition` | `open`, `fixed` or `dismissed` | | The author's; absent means `open`. Tudeo writes none (M5) |
| `findings[].reason` | string, at least one character | with `dismissed` | The author's reason, which the next brief passes on |
| `previous[]` | `{ id, answer, reason, cause, disposition, by }` | | This audit's answers to the record before it: `answer` `stands` or `gone`; `reason` the agent's; `cause` a list of Tudeo's computed facts for a `gone` answer (D10); `disposition` the one the answer saw; `by`, the new finding that replaced it |
| `notes` | string | | The agent's notes |

The record writes the header comment `# Written by tudeo audit --record; commit it beside the piece. Set each finding's
disposition here: open, fixed, or dismissed with a reason. Tudeo copies dispositions forward and writes none.`, then
the fields in the table's order. `tudeo check` validates the record and so a dismissal's reason (M5, 6d63 D10), and
reports a violation as a warning. Within the record the evidence takes one form, the findings file's, with each commit
written in full.

The table changes 6d63 D10's rows, which D10 hands to this design: `ref` replaces `trunk`, since a branch citation
measures its branch; `paths` hold objects; `scenes` hold three digests in place of one; `evidence` keeps the findings
file's form instead of strings; `disposition` becomes optional; `missing`, `previous` and `audit.prompt` join; and
`audit.recorder` goes, since the commit that adds the record names who recorded it and the Git history records who
changed what (§ 2). No record exists yet in any workspace, so nothing migrates.

**The `--record` report.**

```
pieces/t01-plan-in-git.audit.yaml: the audit of 2026-12-21, brief b-3f9a0c21d4e7, 5 findings
  F2  ladder      imprecise     stands, open
  F3  agents      contradicted  gone: claim reworded
  F4  title       unsupported   stands; dismissal lapses: the claim reads differently
  F5  queue       uncited       stands, open
  F6  gates       changed       new: Every task passes the same gates, from left to right.
  F7  close       imprecise     new: Next, one task passes its gates.
findings: 2 new, 3 stand, 1 gone; 5 open, 0 fixed, 0 dismissed
To cite the commits this audit read, set in pieces/t01-plan-in-git.yaml:
  line 12, source tableaux:  commit: "4d5e6f708192a3b4c5d6e7f8091a2b3c4d5e6f70"
    first fix F6 (changed): the read commit no longer supports it
The audit binds nothing: the piece still cuts and releases. Commit the record beside the piece to keep it.
```

Warnings precede the report on standard error. The report lists the record's findings and the gone answers by id
number, each with its scenes, its kind and what happened to it, a new finding with the start of its claim.

### D10. Carrying findings across audits (M5; unknown 5)

**In the brief.** For each finding of the record, the previous audit section gives its id, `where`, kind, the claim in
full, every evidence item with its exported location (at the new commits where the object is unchanged, at the
earlier commit otherwise, D4), its note, suggestion, `missing`, disposition and reason, and the facts Tudeo computes:

| Fact | Computed |
|---|---|
| The claim reads as recorded | Its folded words occur in the current text of a scene it names (D8's rule); otherwise `reworded or removed` |
| The citation advanced | The piece's cited commit for an evidence source, or for a source its scenes cite, differs from that record source's `cited` |
| The evidence changed | Per item, by the passage rule of Q1: the text of its lines at its commit no longer occurs in the file at the new read commit |

Then the rules: audit afresh first, then answer each earlier finding in `previous`. Answer `stands` when the claim, as
the piece now reads, still falls under the same kind, and restate it with evidence at the new commits; answer `gone`
with a reason otherwise. A new finding that says what an earlier one says is no new finding: answer the earlier one
`stands`. A finding that now reads as two, or two that read as one, take new findings with `replaces`, and the earlier
ones answer `gone`. Never raise a dismissed finding again as a new one: answer it, restated as the piece and the sources now
read, and the dismissal holds unless its claim or evidence has changed. A kind that changes makes a new finding that replaces the old one.

**At `--record`.** Tudeo reconciles the answers against `baseline.audit.yaml`, the record the brief carried, and builds
the new record:

1. Each `stands` answer keeps its id, `where` and kind, takes the restated claim and evidence, takes the answer's
   `note` and `suggestion` where it states them and keeps the earlier ones and `missing` otherwise, and carries its disposition and reason forward, from the record on disk where it holds
   the id, since the author may have set one after the brief, else from the baseline.
2. A carried `dismissed` disposition lapses, and the finding stands open with its reason dropped, when the restated
   claim's folded words differ from the recorded claim's, or when any recorded evidence item has changed by the rule
   of Q1. A finding without evidence binds to its claim alone. The report says which, and the dropped reason stays in
   the record's `previous` answer, so the author can restore it.
3. Each `gone` answer leaves `findings` and enters `previous` with its reason and its `cause`, a list drawn from
   `claim reworded`, `citation advanced` and `evidence changed`, by the facts above at recording. An empty `cause`
   prints `gone with no change Tudeo can see`, since only the agent's judgement differs.
4. Each new finding takes the id `F<next>`, in the file's order, and `next` advances. It carries no disposition.
   Each id it `replaces` records `by: F<n>` in its `previous` answer.
5. `previous` holds this audit's answers alone; the answers of earlier audits live in Git (M4).

**Re-recording.** A second `--record` against the same brief reconciles against the same baseline, so the carried ids
come out the same; new findings take their ids from the baseline's `next` again, and take no disposition, though the
author may have set one on the first record's new findings. A record on disk that is malformed is an error, since its
dispositions cannot be read.

**Open findings never prompt a suggestion** (M5): they are the author's business, and `--status` counts them.

### D11. The citation advice (M8; unknown 12)

Tudeo never edits the piece. After recording, `--record` prints for each source whose citation differs from the commit
the audit read, in the piece's order, the line and source, and the `commit:` value to paste: the full commit, 40 digits
in double quotes, as the extraction brief writes a pin (8f24 D5), so `tudeo check`'s prefix warning never reaches it:

| The source | The advice beneath the line |
|---|---|
| A commit citation with `tip-only` findings on it | `advancing settles F<n> (tip-only)`, each |
| A commit citation with `changed` findings on it | `first fix F<n> (changed): the read commit no longer supports it`, each |
| A commit citation with neither | `nothing in this audit depends on it; it records that the audit read <ref>'s tip` |
| A branch citation | `pins the branch <b> at the commit the audit read` |
| A tag or unresolved citation | `the commit the audit read` |
| A path that the read commit renamed | A second line, `paths: [...]`, with the new name in place of the old |

A finding is "on" a source when an evidence item names it. A source whose citation already names the read commit prints
nothing; when none differs, the report says `each citation names the commit the audit read`. 6d63 D18's drift line
names the audit until the author pastes the line (6d63 Q3).

### D12. What has moved (M7, M8)

For a piece and its record, against each mirror as fetched or as it stands:

**Sources.** For each record source the piece still cites, the ref it measures against is the source's trunk as the
mirror now names it, or for a branch citation the branch the record's `ref` names. Each recorded path has moved when its
object at that ref's tip differs from the recorded `object`, a path absent at both counting as unmoved; a directory
reports the files beneath it that `ChangedFiles` names. Every path of a source has moved when its `read` commit is no longer in the mirror, or is no ancestor of
the tip (a force-push, or a branch that moved back), or when its branch is gone. A change that a later commit reverts
moves nothing, since the objects agree.

**What no audit has read.** A source of the piece that the record lacks, a source whose URL differs from the record's,
and a path the piece cites (its `paths` and its scenes' `cites`) that no recorded path equals or contains, are
unaudited.

**Scenes.** Each scene's hashes now (D5) against the record's:

| Case | Counts as |
|---|---|
| Every digest equal | Audited |
| An id the record lacks, whose digests all equal those of a record scene the piece no longer has, with at least one digest | Renamed: audited, and reported as `<new> (was <old>)`; earlier findings naming the old id follow it |
| Any other id the record lacks, with text | New |
| A digest that differs | Changed, naming the fields |
| A record scene the piece no longer has | Removed: reported, never a reason |
| A scene with no text at all | Never counted |

**When an audit is due.** An audit may be due, and the suggestion fires, when: no audit has run for a piece that cites
sources; a recorded path has moved; something cited is unaudited; a scene is new; or a scene has changed and no finding
whose `where` names it has the disposition `fixed`, since a fixed finding explains the edit (M7). Each reason, in that
order, takes § 4.3's form, `no audit has run`, `source <id> has moved since the audit of <date>`, `no audit has read
<id>:<path>`, `no audit has read scenes <a>, <b>`. Open findings, unread paths, removed scenes and the flags of D13
never make an audit due.

**A tip-only finding's citation** (M8). When the piece's cited commit for a source equals, or descends from, the
commit of a `tip-only` finding's evidence on it, `--status` reports `F<n>: citation now at <commit>`; the next audit
answers it `gone`, and Tudeo computes `citation advanced`.

### D13. `tudeo audit --status` (M6)

```go
package audit

// Options govern the audit commands.
type Options struct {
	Root    string           // the workspace root (fcb6 D2); "" outside one
	Piece   string           // the piece file
	Out     string           // the cuts directory; "" for <Root>/cuts
	Mirrors string           // the mirrors' directory; "" for mirror.Dir()
	Offline bool             // fetch nothing
	Now     func() time.Time // the clock; nil for time.Now
}

// Standing is the first line's state.
type Standing int

const (
	NoAudit   Standing = iota // no audit has run
	Due                       // an audit may be due
	Current                   // nothing has moved
	NoSources                 // the piece cites no sources
	Unknown                   // a mirror is missing, or a source has no trunk, so Tudeo cannot tell
)

// Report is one piece's status.
type Report struct {
	Piece, File string
	Standing    Standing
	Date        string   // the last audit's date; ""
	Reasons     []string // D12's reasons, in order
	Lines       []string // the indented lines below the first, in order
	Mirrors     string   // "fetched now", or "as fetched <age> ago" for the oldest mirror read unfetched
}

// Status measures the piece against its record and the mirrors (D12), fetching each mirror once unless o.Offline.
// It returns an error only when the piece or the record cannot be read, or the context ends.
func Status(ctx context.Context, o Options) (*Report, error)

// String returns the report as --status prints it.
func (r *Report) String() string
```

The first line takes one of a fixed vocabulary (M6), which the cd86 junctions can quote:

| Standing | First line |
|---|---|
| `NoSources` | `<piece>: cites no sources` |
| `NoAudit` | `<piece>: no audit has run` |
| `Unknown` | `<piece>: cannot tell: <id> has no mirror` or `<id> has no trunk`, joined by `; ` |
| `Due` | `<piece>: an audit may be due: <reasons, joined by '; '>` |
| `Current` | `<piece>: audited <date>; nothing has moved` |

The standings are tried in the table's order. Below the first line, indented by two spaces, each line that applies:

```
t01-plan-in-git: an audit may be due: source tableaux has moved since the audit of 2026-12-21; no audit has read scenes close, recap, title
  tableaux  read 4d5e6f708192, main at 9a8b7c6d5e4f: SYNTAX.md changed (scenes gates, layout cite it); README.md unchanged
  scenes    changed: close (visual), gates (narration; F6 fixed), title (narration); new: recap; removed: old-close
  findings  3 open (F2, F5, F7), 1 fixed, 1 dismissed
  flag      F4 is dismissed, and its claim no longer reads as recorded
  unread    tableaux SYNTAX.md
  mirrors   as fetched 2 days ago
  run       tudeo audit pieces/t01-plan-in-git.yaml
```

| Line | Shows |
|---|---|
| A source line, per source | `read <r>, <ref> at <tip>`, then each moved path with the scenes whose `cites` reach it, and the unmoved paths; or `not read by the last audit`; or `names no paths; nothing measured` |
| `scenes` | Always the changed scenes with their fields and any fixed finding, then new, removed and renamed scenes (M7) |
| `findings` | The counts by disposition, the open ids listed; `none` after a clean audit |
| `flag` | A finding marked `fixed` whose answer in the record's `previous` is `stands` with `disposition: fixed`; a `dismissed` finding whose claim no longer reads as recorded, or whose evidence has changed at the tip by Q1's rule; a tip-only finding whose citation has reached it (D12) |
| `unread` | Each recorded path marked unread |
| `mirrors` | The mirrors' age, when any was read unfetched |
| `run` | The command, when the standing is `NoAudit` or `Due` |

Without a piece, `--status` reports every piece of the workspace in path order, a blank line between them. A record
that is malformed, or names another piece, prints `<piece>: cannot read <record>: <reason>`, and the run exits 1 after
the others. A record for a piece that does not exist is `tudeo check`'s to report (6d63 D14).

### D14. The suggestion before recording and at the publish render (M6; 043c A4)

```go
package audit

// Suggestion is what tudeo voice and tudeo publish print (043c D10, D12).
type Suggestion struct {
	Due     bool     // the standing is NoAudit or Due
	Reasons []string // D12's reasons
	Command string   // tudeo audit <piece file>
	Mirrors string   // as Report.Mirrors
}

// Suggest returns the piece's suggestion. fetch overrides o.Offline: tudeo publish passes true, and tudeo voice
// false, so voice runs no fetch and reads the mirrors as they stand (6d63 D16).
func Suggest(ctx context.Context, o Options, fetch bool) (Suggestion, error)

// String returns `an audit may be due: <reasons>; run <command> (mirrors <age>)`, the line the callers print.
func (s Suggestion) String() string

// LoadRecord reads a record, with the schema's findings on it as warnings (D9). A missing record gives nil and no
// error.
func LoadRecord(file string) (*Record, []lang.Finding, error)

// RecordPath returns the record beside the piece file: <its directory>/<piece>.audit.yaml (M4).
func RecordPath(pieceFile, piece string) string
```

`Suggest` runs `Status` and keeps the first line's reasons. 043c's commands print the suggestion once per run, before
recording (`tudeo voice` and its recording script) and at the publish render (`tudeo publish`), as a note in fcb6 D12's
form, and go on (M6). A piece that cites no sources, or whose standing is `Unknown`, draws no suggestion; an `Unknown`
standing prints its reason as a note at publish, where the author expects the sources to have been read. `Suggest`
returns an error only where `Status` does; its callers print it as a note and go on (043c D16). 043c's transcript reads
each source's `cited` and `read` from `LoadRecord` (043c D14).

The publish render fetches (6d63 D16), so a suggestion at release measures against the sources as they stand; a failed
fetch falls back to the mirror and the line states its age. A scratch cut prints nothing about the audit, and `tudeo
check`'s drift line names the last audit and suggests nothing (6d63 D18, M6).

### D15. Concurrency and interrupts

| Case | Behaviour |
|---|---|
| Two compositions or recordings of one piece | The second fails at once on the audit directory's lock, naming it |
| A composition and `--status`, `tudeo voice` or `tudeo publish` | No conflict: status reads no file under `cuts/` and writes nothing |
| Two commands fetching one mirror | 6d63 D16's lock: the second waits up to 60 s, then reads the mirror as it stands |
| `--record` while the author edits the record | The later write wins; `--record` reads the record on disk once, at its start |
| An interrupt while composing | Every `git` run ends; no `state.yaml` remains; exit 130 |
| An interrupt while recording | The `.part` file goes; the record stays as it was; exit 130 |

### D16. Input, failure and behaviour

The prototype deferred these cases, or this design changes its behaviour. A warning prints as fcb6 D12 states and the
command goes on; an error exits 1 with nothing written by that step.

| Case | Behaviour |
|---|---|
| A piece with D12 errors (fcb6), or unreadable | Error, printing each; every command |
| A piece that cites no sources | Composing: error, `<piece> cites no sources; nothing to audit against`. Status: `cites no sources`, exit 0 |
| A source id that `programme.yaml` lacks, or a source with no URL | Error naming it, when composing; status: unaudited source |
| A piece `url` that differs from the programme's | Warning; the programme's URL serves |
| A failed fetch with a mirror | Warning with the reason and the mirror's age; the run goes on |
| A failed fetch without a mirror; `--offline` without a mirror | Composing: error naming the source. Status and `Suggest`: `cannot tell` |
| A credential the user's Git lacks | As a failed fetch, without a prompt (6d63 D16) |
| A branch, tag, absent, missing or ambiguous citation | D3's table |
| A cited commit off the trunk | Two commits; the brief and the status say so (D3, D12) |
| A source whose `HEAD` names no branch | One commit; status `cannot tell` for a commit citation |
| A source cited twice | One source, the first citation; a warning at the second |
| A source with no `paths` and no scene citing it | Warning; the brief says it names no paths; the record keeps it with none; status `names no paths` |
| A `cites` entry naming a source the piece lacks | Warning (6d63 D12); left out |
| A path with a wildcard, `..` or a leading `/` | Warning; left out |
| A path absent at one or both commits, renamed or deleted at the tip | D4's table |
| A binary file, a submodule, a link, a Git LFS pointer | Skipped with its reason in the brief (D4) |
| A path of tens of thousands of lines | Exported whole; the brief gives its line count and no text |
| A vector source missing from the workspace | Warning; its hash takes `missing`; nothing exports |
| A record that is malformed or names another piece | Composing and recording: error naming it. Status: `cannot read`, exit 1. `Suggest`: error, which callers print as a note |
| An existing `findings.yaml` for the same brief | Kept |
| An existing `findings.yaml` for another brief | Moved to `findings.<id>.yaml` |
| A findings file for another brief, or any other error of D8 | Error; nothing written |
| An unread path, a claim that quotes no scene, a duplicate of an earlier finding, a piece changed since the brief | Warning; recorded |
| An empty findings list | A clean audit, recorded |
| A dismissed finding whose claim or evidence changed | The dismissal lapses at recording (D10); status flags it between audits (D13) |
| A record's `read` commit gone from the mirror after the cache was deleted | Status: every path of that source has moved, since nothing proves otherwise |
| A trunk that changes branch | Measured against the trunk as the mirror now names it; the source line names the new ref |
| A scene renamed with its text unchanged | Audited, reported as renamed (D12) |
| A scene removed | Reported; earlier findings naming only removed scenes appear in the next brief, where the agent answers them |
| Two pieces citing one source | One mirror; each piece's record stands alone |
| The mirrors' directory deleted | The next fetch rebuilds each mirror; pins are lost, so a force-pushed `read` commit counts as moved |

### What the design keeps and drops

It keeps the prototype's commands and their forms, the audit directory under `cuts/audit/<piece>/`, the export from
the mirror, the brief's sections and its kinds table, `state.yaml`, the strict `--record` that collects every error at
its position, the record beside the piece with its `next` counter, the status's blob comparison, and the printed
citation. It drops the prototype's own piece decoder, the `cited-`/`tip-` directory prefixes, the brief id from the
composition second, the single scene digest over the text as written, the previous record ignored, `--no-fetch`, the
`recorder`, and the citation line printed without saying why.

## Execution environments

Those of fcb6 and 6d63: Debian 13 on amd64, natively and under WSL2, and CI on GitHub's `ubuntu-latest`. The
workspace, the cuts directory and the mirrors live on the host's Linux file system. The audit needs Git, 2.47 on
Debian 13 and 2.43 or later on `ubuntu-latest`, as 6d63 states; it needs no media tool, no display and no peripheral
hardware. The network is optional: composing and `--status` fetch unless `--offline`, and `--record` never fetches.

The agent that audits runs wherever the author starts it, beside the workspace: it reads `cuts/audit/<piece>/`, writes
`findings.yaml` there and runs one command. It needs no network, no credentials and no Git (M2). The design names no
agent product; the record keeps the model the agent states. The design claims nothing for macOS, native Windows or
arm64.

## Performance

Composing costs one fetch per source, then for each path `git ls-tree` and `git cat-file` at each commit, one `git
diff` and one `git log` per changed path; the export writes the files once. `--record` costs a decode, a schema
validation and a few `git` reads for the computed facts. `--status` costs one `git rev-parse` per recorded path at the
tip, and one `git diff --name-only` per moved directory.

P1: `tudeo audit --offline` of the first Tableaux piece, two sources and five paths, takes at most 2 s. P2: `tudeo audit
--status --offline` of a workspace of 20 pieces takes at most 2 s. P3: `--record` of 20 findings with a previous record
of 20 takes at most 1 s. They run by hand at integrate on the reference host, with warm mirrors, as fcb6's and 6d63's
do.

## The function unknowns

| # | Unknown in `docs/function/3fac.md` | Settled by |
|---|---|---|
| 1 to 4 | The mirror's rules, credentials and hosts, the trunk, the citation form | 6d63 D5, D16, D17; D3 here for the audit's use of them |
| 5 | Carrying findings (M5) | D10, Q1 |
| 6 | The suggestion points (M6) | D13, D14; 043c D10 and D12 print it; 6d63 D18 names the audit in the drift line |
| 7 | The scene digest | D5: three digests, the narration's through `piece.Fold`; removed and renamed scenes in D12 |
| 8 | The brief's size, binaries, renames, a path at one commit | D4, D6 |
| 9 | The findings schema: `where`, ranges, repeated claims, evidence per kind, quoting | D7, D8 |
| 10 | The brief id and an old brief | D2 |
| 11 | The record's path and recorder; the model | D9: the piece's name; no recorder; the model as stated |
| 12 | Citation advice | D11 |
| 13 | Shared helpers: line counts, the scene digest, positions | Packages; D4, D5 |
| 14 | Environments | 6d63; Execution environments, above |

## Conformance to the texts

**The content audit's rulings.** § 16 summarises M1 to M9 and leaves their full statement to this design. In full,
with where the design meets each:

- **M1.** `tudeo audit <piece>` composes the brief and `tudeo audit <piece> --record <file>` records it; `tudeo brief
  audit` composes the same brief. D1.
- **M2.** Tudeo exports each cited path, at the cited commit and at the tip, from the mirror to
  `cuts/audit/<piece>/sources/<id>/<commit>/<path>`. The brief stays small: the task, the piece, the earlier findings,
  the table of sources, each path's two locations, the commits that touch it, its diff when short, and each scene's
  cited paths. It asks for a full read of every cited path, and the findings list the paths read. No size cap. The
  design settles a path deleted or renamed at the tip, a branch citation, a source without `paths`, and composing
  again after the tip moves. D2 to D4, D6; the sample's missing `changed` finding appears in D9's report.
- **M3.** Six fixed kinds with an order: where two commits differ, `changed` and `tip-only` win, then `contradicted`,
  `unsupported` and `imprecise`; `uncited` stands apart and faults the citation. One evidence form, `{ source, commit,
  path, lines }`, with lines a range in the exported file's numbering; per kind, `changed` cites the cited commit,
  `tip-only` the tip, `contradicted` at least one item, `unsupported` none, and evidence rests on the paths read. A
  `where` field, which may name several scenes; `uncited` names the missing source in a field of its own. A header that
  repeats the brief's sources and commits and lists the paths read and the model; free `notes` for what the agent
  could not judge and what fits no kind, never misfiled as `imprecise` or `unsupported`. A prefilled template beside
  the brief and `tudeo schema findings`. A strict `--record` that reports each error at its line: an unknown kind, a
  missing field, a commit or path outside the export, lines out of range, another brief, `changed` or `tip-only` under
  a branch citation; a warning for unread paths; an empty list records a clean audit. D7, D8. The design widens
  `lines` to a single line (D7).
- **M4.** `pieces/<piece>.audit.yaml` beside the piece, committed by the author, never by Tudeo; the latest audit
  only, Git keeping the earlier ones; a `next` counter so ids never repeat; 6d63's layout accepts the file. D9.
- **M5.** Ids persist. The author sets dispositions: `open` by default, none needed before the next audit; Tudeo writes
  none but copies them forward, and `tudeo check` validates a dismissal's reason. The agent audits afresh, then
  reconciles: `stands` restates the claim with evidence at the current commits, `gone` gives a reason. Tudeo computes
  each `gone` finding's cause (the claim still verbatim, the citation advanced, an evidence path changed) and exports
  changed evidence paths at the earlier commit. The brief shows each earlier finding in full with its disposition,
  reason and computed facts. A dismissal binds to its claim and evidence and reopens when the claim is reworded or the
  source changes. `--status` flags a fixed finding that still stands and a dismissed one whose claim or evidence
  changed. The record keeps the latest audit's answers with their reasons. A duplicate is answered `stands`, with a
  warning on an exact match, and `replaces` serves a split or a merge. The record as the brief found it is copied
  beside the brief for re-recording. D10, D13; Q1 settles the grain of "evidence changed".
- **M6.** The suggestion appears at the publish render and before narration is recorded (`tudeo voice` and its
  recording script print it), and in `tudeo audit --status`, which cd86's `validate` and `release` junctions cite as a
  reference, never a check. The publish render fetches and falls back to the mirror with its age, so 6d63's "never
  fetches" holds for scratch cuts. `--status` exits 0 whenever it reports and non-zero only when it cannot read a piece
  or a record; it has no `--strict`, lists every piece without an argument, opens with a fixed vocabulary that
  includes "cites no sources", and prints the M5 flags, unread paths and the mirrors' age. The drift line of `tudeo
  check` names the last audit and suggests nothing. "Once" means once per run. D1, D13, D14.
- **M7.** A cited path has moved when its blob or tree differs between the commit the audit read and the tip, so a
  reverted change moves nothing and a read commit the trunk lacks counts as moved; a directory compares by tree and
  lists its changed files; the objects live in the record; measures always start from the read commit, so advanced and
  branch citations need no rule of their own; a cited source or path the record lacks is unaudited; the message names
  the scenes whose cites reach a changed path. For script edits, the brief carries a hash per scene and field (the
  narration normalised without cues, the visual text, `describe`) and `--record` copies them; `--status` always lists
  changed scenes; the suggestion fires on a new scene, or a changed scene without a `fixed` finding, with § 4.3's
  reason per scene. The design settles the cites syntax (one, by 8f24 M2), sources without paths, renamed scene ids,
  and takes that depart from the script. D5, D12, D13.
- **M8.** The audit reads a branch's tip, warns, and records the commit it read; Tudeo never edits the piece; `--record`
  prints the exact `commit:` line, and the pin for a branch; `--status` reports `F<n>: citation now at <commit>` once a
  citation reaches a `tip-only` finding's evidence commit, and the next audit answers it `gone` with the cause
  "citation advanced"; every citation resolves to a full commit at composition and the record stores the ref it
  measured; a branch citation measures against its branch; the trunk comes from the source's `HEAD`; `--advance` waits;
  a cited commit off the trunk is handled; `--record` rejects `changed` and `tip-only` under a branch citation. D3, D8,
  D11, D12.
- **M9.** A bare mirror per source in the user's cache, with an override for CI, shared with `tudeo check`; Git under the
  user's own credentials and never prompting; a failed fetch falls back to the mirror with its age, and without a
  mirror `--status` cannot tell; Git's own `insteadOf` serves overrides, with no Tudeo setting; audited commits pinned
  under `refs/tudeo/`; one fetch lock per mirror, readers lock-free; `cuts/audit/<piece>/sources/` kept, regular files
  only, binaries, submodules and Git LFS pointers skipped with a note, rewritten per audit; the brief marks the
  exported text as data. The design settles one source under two URLs, orphaned mirrors, eviction and disk size. 6d63
  D16 states the mirror's rules, which the languages' ruling M9 moved into it: two spellings of a URL make two mirrors;
  a full bare clone, with a partial clone waiting for a source too large to mirror; nothing evicts a mirror, so an
  orphaned one stays until the author deletes the cache. D16 prunes the branches and tags a source drops, which M9's
  "never prune" sought to avoid; the pins keep every commit an audit reads, which was its purpose. D2 to D4, D13.

**Other texts.**

- **§ 4.3, § 12 and § 13.** No finding stops a cut, a check or a release; the suggestion appears at the pivotal steps
  and says why: the sources moved, a scene is unread, or no audit has run (D12, D14).
- **The languages' rulings and design.** The record is a kind of its own, validated by `tudeo check` with warnings
  (6d63 M3, M4, D10); the audit uses D16's mirror and pins and offers `--offline` (A2 of 6d63); drift counts from the
  cited commit always, and its line names the audit (6d63 Q3, D18); a source without `paths` measures no drift (6d63
  M8). This design fills D10's audit and findings tables (D7, D9).
- **8f24 M2, M6, M7, and its design.** One `cites` syntax with the anchor as a hint (D6); the `open` list reaches the
  brief (D6); the narration hash strips cue markers, which refinement adds (D5). The extraction brief's design, which
  awaits review, pins each source at 40 digits and adds `mirror.Tree` (8f24 D5, D6): the audit reads that pin as its
  cited commit, lists trees through that `Tree`, and prints the citation to paste in the same 40-digit form (D11).
- **043c's rulings and design.** One normalisation in `internal/piece` serves the take binding and the audit's hash
  (D5, 043c A3); the suggestion reaches `tudeo voice` and `tudeo publish` through `Suggest` (D14, 043c A4); the
  transcript reads the record's commits (043c D14). 043c's Q1 to Q3 stay open; D5 follows `piece.Fold` whatever Q1
  rules.
- **0ed2's ruling "work no task owned".** The audit hashes and exports a vector scene's source file (D4, D5).
- **fcb6 and its seam amendments.** The audit meets none of the renderer, narration source or cut seams (D1, D7, D9,
  D10 of fcb6; S1 to S16): it reads the piece through `lang.ReadPiece`, writes only under `cuts/audit/` and beside the
  piece, and prints in D12's form. A7 holds: `sources` takes effect through renderers that read it (S5) and through
  the audit, never by blocking a cut. S15 leaves the audit untouched, since it reads the narration, not captions. The
  design needs no seam amendment.
- **The task's scope.** No gate on findings: `--status` exits 0, and cd86 cites it as a reference.

## Assumed interfaces

| # | Assumption | Confirmed by |
|---|---|---|
| A1 | `lang.ReadPiece` returns a piece whose `Sources` hold each citation's `id`, `url`, `commit` and `paths` with their positions, whose scenes hold `Cites` and their visual block, and which holds `Title`, `Series` and `Open` (6d63 D7, D13) | 6d63 implementation |
| A2 | `lang` validates a file of a given kind against its schema with D12's messages and positions, for the findings file and the record: `lang.ReadFile(kind Kind, file string, data []byte) (*yamlx.Doc, []Finding)` | 6d63 implementation |
| A3 | The `audit` and `findings` schemas take D9's and D7's tables in place of 6d63 D10's rows, in the same change as this task's implementation, as each form task extends its visual schema (6d63 A5) | 6d63 design D10, which hands the inner fields here |
| A4 | `workspace.Find` gives the programme's sources by id and URL, read leniently from `programme.yaml`, as 043c D2 reads `programme` and `media` | 6d63 and 043c implementations |
| A5 | `piece.Speech`, `piece.Fold` and `piece.FoldDigest` as 043c D1 states them | 043c design |
| A6 | `tudeo voice`, its recording script and `tudeo publish` print `Suggestion.String()` once per run as a note and go on; publish passes `fetch` true, voice false | 043c design D10, D12 |
| A7 | 6d63 D18's drift line reads the record's `audit.date` and `audit.sources[].read`, as D9 keeps them | 6d63 design |
| A8 | The validate and release junctions of each piece task in the Tableaux and OKOS series cite `tudeo audit --status` as a reference | cd86 and 78c5 |
| A9 | `mirror.Tree(ctx, commit, path, deep)` and its `Entry` with `Path`, `Kind` (`file`, `dir`, `link`, `module`) and `Size`, and `brief.Fence`, as 8f24 D6 and D17 state them; whichever of 8f24 and 3fac implements first adds them | 8f24 design, awaiting review |

## Tests

Every test runs under `go test ./...` with no network and no clock: an injected `Now` serves, and the mirrors come
from source repositories that each test builds with `git` in a temporary directory, as 6d63's T18 to T21 do. A test
that needs `git` skips without it, naming it; CI has it. No test needs `ffmpeg` or a synthesiser.

| # | Test | Proves |
|---|---|---|
| T1 | `Hashes` over a table: a cue moved, case changed, edge punctuation moved, a line reflowed, a word changed; a heading, a point, a step and a line changed; `describe` reflowed and reworded; a vector source edited and missing; a silent scene; a scene with no visual | D5, M7 |
| T2 | Resolution over a local source: a unique prefix, a full commit, an ambiguous prefix, a missing commit, no commit, a tag, a branch, a prefix shadowed by a branch, a branch and tag of one name, a commit off the trunk, a source whose `HEAD` names no branch, a source cited twice; each with its commits, ref, pins and warning | D3, M8 |
| T3 | `mirror.Log` with its cap and total, `IsAncestor`, `Renamed`, `ChangedFiles` over a scripted history | D3 |
| T4 | The audit's export: a file, a directory recursively, a binary, a link, a submodule, a Git LFS pointer, an empty file, a last line without a newline and its count, a path absent | D4, M9 |
| T5 | The export's table: unchanged, changed with its count and diff file, added, renamed with the new path exported, gone, absent at both; one directory for one commit; earlier evidence exported at its commit only where its object differs | D4, M2, M5 |
| T6 | The brief, golden: a first audit; a branch citation; a diff inline at 80 lines and by file at 81; touching commits capped at 20; skipped files; the `open` list; anchors as hints; the data notice; a previous audit with every computed fact | D6, M2, M5 |
| T7 | The brief's id: two compositions with nothing moved share an id and leave `findings.yaml` alone; a moved tip, an edited scene, an edited record each give a new id and move the old findings aside | D2 |
| T8 | The template: filled from the brief with one finding of each kind, it validates under the findings schema and records | D7 |
| T9 | `--record` errors, golden with positions: one fixture per error row of D8, and one fixture holding many, all reported, nothing written | D8, M3 |
| T10 | `--record` warnings: an unread path, a claim that quotes no scene, a duplicate of an earlier finding, a piece changed since the brief; each records | D8 |
| T11 | The record: ids from `next`; the counter; carried findings with dispositions from the record on disk and from the baseline; a dismissal lapsing on a reworded claim, on changed evidence, and holding on an edit elsewhere in the evidence file; no disposition written; `previous` with causes and `by`; scene hashes from the state, not the piece; path objects and `unread`; the header and field order; the record validates under the audit schema, and `tudeo check` gives it no finding | D9, D10, M4, M5 |
| T12 | Causes: a reworded claim, an advanced citation, changed evidence, all three, none | D10 |
| T13 | Re-recording against one baseline gives the same carried ids and the same new ids | D10 |
| T14 | Citation advice, golden: tip-only, changed, neither, a branch, a tag, a renamed path, none differing | D11, M8 |
| T15 | Status, golden, one fixture per case: each standing and first line; a moved file; a reverted change moving nothing; a read commit off the trunk; a gone branch; a directory naming its changed files; an unaudited source and path; new, changed, renamed and removed scenes; a changed scene with and without a fixed finding; each flag; unread paths; the mirrors' age from an injected clock; a malformed record exiting 1 after the other pieces; every piece without an argument | D12, D13, M6, M7 |
| T16 | `Suggest`: with `fetch` false and a `git` on `PATH` that records each call, no fetch runs; `Due` and the reasons for each standing; `String`'s line | D14, 043c A4 |
| T17 | `cmd/tudeo` through `run`: each usage error; `tudeo brief audit` writing the files `tudeo audit` writes; `--offline` without a mirror; `--out`; a held lock; an interrupt during composition leaving no state, and during recording leaving the record as it was | D1, D2, D15 |
| T18 | End to end: compose, record a scripted findings file, commit a change to a cited path in the source, see `--status` due with the scene named, compose again with the previous section, record answers of each sort, and see the ids persist and `next` advance | D2 to D13 |
| T19 | The schemas: `tudeo schema audit` and `tudeo schema findings` equal the committed JSON (6d63 T4); the `with` rules as `if-then`; a dismissal without a reason warns in `tudeo check` | D7, D9 |

Performance tests P1 to P3 run by hand at integrate. A trial of the brief's id and the export runs on the reference
host against the prototype's demonstration workspace before implementation ends, to confirm the brief's size in D6.

## Field evaluation criteria

The validate gate applies these to the Tableaux series' production workspace (cd86) on the reference host, over at
least two audits of the first piece with edits and source commits between them:

| # | Criterion |
|---|---|
| V1 | An agent given only the brief's path writes a findings file that `--record` accepts within two attempts, and every error it meets names what to fix |
| V2 | The author locates every finding's claim and evidence from the record alone, and acts on it or sets its disposition in under a minute |
| V3 | At the second audit, no dismissed finding returns as a new one, and no carried finding loses its id |
| V4 | Every suggestion that `tudeo voice` or `tudeo publish` prints names a real reason, and none follows an edit that a fixed finding explains |
| V5 | `tudeo audit --status` tells the author, from its first line, whether to audit before release |
| V6 | No audit command prompts for a credential, and composing with `--offline`, recording and `--status --offline` work without a network |

## Externally sourced components

| Component | Version | Licence | Use |
|---|---|---|---|
| Go | 1.27 | BSD-3-Clause | Build |
| Git | 2.47 (Debian 13), 2.43 or later (`ubuntu-latest`) | GPL-2.0; run as a process, not linked | The mirror, its reads and the export (6d63 D16) |
| `gopkg.in/yaml.v3` | v3.0.1 | MIT and Apache-2.0 | The findings file, the record and the state, through `yamlx` |
| `github.com/santhosh-tekuri/jsonschema/v6` | v6.0.3 | Apache-2.0 | Through `lang`, for the findings and audit schemas |
| JSON Schema | 2020-12 | The specification; not distributed | The two schemas (6d63 M1) |
| An agent | any that reads files and runs a command | its own | Writes the findings; not part of `tudeo` |

The design adds no Go dependency.

## Implementation notes

Each step builds and passes its tests alone, after 6d63's implementation lands `lang`, `yamlx` and the mirror:

1. `internal/mirror`: `Log`, `IsAncestor`, `Renamed`, `ChangedFiles`, and `Tree` unless 8f24 has added it (T3).
2. `internal/audit`: resolution, the export, the hashes, the state and the brief's id (T1, T2, T4, T5, T7).
3. The brief and its prompt, `audit-1.md`; the template; the `findings` and `audit` schemas under `schemas/1/` with
   their published JSON (T6, T8, T19).
4. `--record`: validation, the record, carrying, causes, re-recording and the advice (T9 to T14).
5. `Status`, `Suggest`, `LoadRecord` (T15, T16).
6. `cmd/tudeo/audit.go`: flags, output, lock and exit status; `tudeo brief audit` (T17, T18).

043c's implementation calls `Suggest` and `LoadRecord` from `tudeo voice` and `tudeo publish`; until this task lands,
it prints no suggestion. The prototype's `internal/audit` turns into these packages: its `piece.go` goes for
`lang.ReadPiece`, `state.go` gains the hashes, the objects and the computed facts, and `status.go` grows into D12 and
D13. `docs/function/3fac.md` stays as the function gate's record.

## Questions for review

> **Ruled on 2026-12-21** (the description's rulings at the content audit's design): Q1 (b).

**Q1. The grain at which a dismissal's evidence changes (D10, D13).** M5 binds a dismissal to its claim and evidence,
and reopens it when the claim is reworded or the source changes; the computed cause names "evidence path changed". The
first Tableaux pieces cite `README.md` and `SYNTAX.md`, which change often in passages no finding rests on.

- (a) **Path.** Evidence has changed when its file's blob at the evidence commit differs from its blob at the new read
  commit. Literal to the ruling and one comparison; but any edit anywhere in a cited file lapses every dismissal that
  cites it, so the author dismisses the same finding again after most source commits.
- (b) **Passage.** Evidence has changed when the text of its lines at its commit, trailing whitespace trimmed, no longer
  occurs as a contiguous run of lines in the file at the new read commit. An edit elsewhere in the file leaves the
  dismissal standing, and so does a passage that only moves within the file; a reworded or deleted passage lapses it. A few more lines of code and one
  test; it misses a change in the surrounding text that alters the passage's meaning without touching it, which the
  agent still sees when it answers the finding.

Either way, a finding without evidence binds to its claim alone, the cause and the `--status` flag use the same rule,
and a `stands` answer that rewords the claim lapses the dismissal. Recommendation: (b), since it keeps the author's
dismissals standing across the routine commits of the first pieces' sources, which is the cost (a) would make the
audit's most frequent noise.

## Notes at unit (2026-12-22)

These notes state what the implementation does where this design is silent, where an assumed interface proves false
and where an example differs from the code. They change no decision.

### Choices where the design is silent

- **A stub.** 6d63 D12 makes a piece without scenes valid, so it is a piece with nothing to audit. `--status` passes
  over it, with or without the piece named: it prints `<file>:1:1: note: a stub: the piece has no scenes yet, so there
  is nothing to audit` on standard error, prints no report line, which leaves M6's vocabulary as it is, reads no
  record and exits 0 on the stub's account. `Status` returns a `Report` with `Stub` set, and `Suggest` suggests
  nothing. `tudeo audit`, `tudeo brief audit` and `--record` stop with exit 1 and `<file>: a stub: the piece has no
  scenes yet, so there is nothing to audit`.
- **A citation of the trunk's tip** gives the brief one commit, though D3's table gives a commit citation two: the two
  are the same text. The record then holds no `cited`, and `changed` and `tip-only` do not apply to that source.
- **A source with no trunk** whose citation is absent, or names no one commit, is an error that names the source.
- **The citation advanced** (D10), where the record gives a source one commit, means that a commit or tag citation now
  resolves to another commit than the one the audit read.
- **A failed fetch.** `Report` and `Suggestion` carry `Notes`, one per failed fetch. `--status` prints each as a
  warning, and `tudeo voice` and `tudeo publish` print each as a note (043c T18).
- **A dismissal on a second recording.** When the first recording lapses a dismissal, a second recording against the
  same brief takes the dismissal from the baseline again, so both reach one result.
- **A findings file without a `brief` line** stays where it is when a command composes.
- **The `scenes` line** of `--status` reads `none changed` when no scene is changed, new, removed or renamed.
- **The package's surface** beyond the design: `ReadSources` for 043c D14, `Options.Shared` and `Options.Fetching` for
  one fetch of each mirror across pieces, `RecordFindings`, and the errors `Rejected`, `RecordError` and `StubError`.

### Assumed interfaces

- **A1 is false.** `piece.Piece` holds no title, sources, `open` list or cites. `internal/audit` reads them from the
  YAML document through `yamlx`, beside `lang.ReadPiece`.
- **A2 is false.** `lang` has no `ReadFile`. The audit decodes with `yamlx.Decode` and validates with `lang.Validate`;
  for a findings file it makes every schema finding an error.
- **A4 is false.** `workspace.Find` gives no sources. `internal/audit` reads their ids and URLs from `programme.yaml`
  itself.
- **A7 is false.** Besides `audit.date` and `audit.sources[].read`, the drift line reads
  `audit.sources[].paths[].path`, to find whether the audit covers the path that drifts.

### The mirror

`internal/mirror` gains two things beyond D3's four reads: `Info`, which returns a commit's date and subject for the
brief, and `Diff`, which takes a second path, so a renamed file's diff compares its two names.

### The brief's size

D6 estimates about 200 lines. The briefs measure more. The trial at implementation measures 322 to 355 lines, 13 to
15 KB. A measurement at unit, on the first Tableaux piece with three sources, four paths and 11 scenes, gives 335
lines and 11 KB for a first audit, and 605 lines and 17 KB with a previous audit of nine findings, which the brief
states in full (D10).

### The implementation's steps

Steps 2 to 6 of the implementation notes land in one commit, since the prototype's package gives way at once.

### The code brought to the design

Two fixes at unit bring the code to D3 step 5, which pins every commit that the previous record's evidence names, and
to D12 and D16, by which a source without a URL is unaudited and each reason names `<id>:<path>`.
