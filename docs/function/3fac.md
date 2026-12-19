# Functional prototype of `tudeo audit` (task 3fac)

This record covers the content audit's `function` gate. The prototype proves the path from a piece's citations to a
recorded audit: a mirror of each source, a brief with the cited paths exported at the cited commit and at the tip, a
findings file that `--record` validates and keeps beside the piece, and a status that reports moved sources and
unaudited scenes. An agent followed one composed brief and recorded its findings. It demonstrates the rulings at the
content audit's mockup ([`docs/DESCRIPTION.md`](../DESCRIPTION.md) § 16): M1 to M4, M6 and M7 in part, M8 and M9. It
leaves M5 and the suggestions before narration and at the publish render to the design. The design need not grow from
this code.

## Technology choices

- **Language and layout.** Go, in the module of the walking skeleton. `internal/mirror` holds the mirror and
  `internal/audit` the brief, the record and the status. `cmd/tudeo/audit.go` holds the command, `cmd/tudeo/main.go`
  gains one case, and `tudeo brief audit` takes a three-line branch in `cmd/tudeo/brief.go`. The code adds no
  dependency; it reads YAML with `gopkg.in/yaml.v3`, already in the module, to keep line positions.
- **The mirror (M9).** The system's `git` runs against a bare repository under `<user cache>/tudeo/mirrors/`, one per
  source URL, named from the URL and a short hash. A fetch runs `git fetch --prune` with `+refs/heads/*`,
  `+refs/tags/*` and `+HEAD:refs/tudeo/trunk`, so the trunk is the branch that the source's `HEAD` names. Git uses the
  user's own credentials, and the environment turns every prompt off (`GIT_TERMINAL_PROMPT=0`,
  `GCM_INTERACTIVE=never`, ssh in batch mode). A commit that an audit reads gets a ref under `refs/tudeo/pins/`, so a
  force-push at the source cannot lose it. Without the network, or with `--no-fetch`, the audit reads the mirror as
  last fetched and says when that was.
- **The brief (M1, M2).** `tudeo audit <piece>` writes `cuts/audit/<piece>/brief.md`, `findings.template.yaml`,
  `state.yaml` and `sources/<id>/cited-<sha7>/<path>` and `sources/<id>/tip-<sha7>/<path>`. When the cited commit is the
  tip, one directory serves both. The brief carries each scene's narration and visual (the visual block as written,
  one field to a line), its cites, a table of each cited path with its line counts and whether it changed, and the
  unified diff of each changed path. It asks the agent to read each path in full, and sets no size cap.
  `tudeo brief audit <piece>` writes the same files and prints the brief.
- **The findings (M3).** YAML with a header (`piece`, `brief`, `model`, and for each source its `cited` and `read`
  commits and the `paths` read in full), `findings` (each with `where`, `kind`, `claim`, `evidence`, `note`,
  `suggestion`) and `notes`. The kinds, in order of precedence, are `contradicted`, `changed`, `tip-only`,
  `unsupported`, `uncited` and `imprecise`. Evidence is `{ source, commit, path, lines }`, the commit the cited or the
  tip commit, and the lines a range that lies inside the exported file. `--record` collects every error, each at
  `<file>:<line>:<column>:`, and writes nothing when there is one. It rejects a file for another brief by the brief
  id, which is the composition time in UTC, kept in `state.yaml`.
- **The record (M4).** `pieces/<piece>.audit.yaml` holds the date, the brief id, the recorder (`git config
  user.email`), the model, each source's URL, trunk, paths, cited commit and read commit, a digest of each scene's text,
  the findings with ids `F1` onward and `disposition: open`, and the `next` id counter. `--record` prints the
  `sources` line to paste when a citation differs from the commit the audit read (M8), and never edits the piece.
- **Status (M6, M7).** `--status` fetches (or not), compares each recorded path's blob at the read commit with the
  tip's, and lists the scenes absent from the record or whose digest differs. It exits 0 whenever it reports, and
  suggests `tudeo audit <piece>` when a path moved, a scene is unaudited, no audit exists or a mirror is unreadable.
- **Branch citations (M8).** A source whose `commit` names a branch, or none, reads the branch's tip, warns that nothing
  earlier exists to compare, and records the commit it read.

## Running it

```sh
go build -o tudeo ./cmd/tudeo
cd <workspace>        # programme.yaml, pieces/<piece>.yaml with `sources` and scenes' `cites`
tudeo audit pieces/<piece>.yaml                       # fetches the mirrors, writes cuts/audit/<piece>/
# an agent follows cuts/audit/<piece>/brief.md and writes findings.yaml, then:
tudeo audit pieces/<piece>.yaml --record cuts/audit/<piece>/findings.yaml
tudeo audit pieces/<piece>.yaml --status
```

## The demonstration

The prototype ran on this host (Debian 13 under WSL2, Go 1.27.1, Git from the distribution) against the public
repositories `https://github.com/nbyoung/tableaux` and `https://github.com/nbyoung/tabloio`. The workspace is the 8f24
demonstration's `t02-passes-gates` piece with its `programme.yaml`. The piece cites `tableaux` at `1cabc00` and
`tabloio` at `f17540e`, each also the trunk's tip on 2026-12-19. The author of the prototype acted as the auditing
agent and followed the brief to the letter: it read the exported `README.md` and `SYNTAX.md`, wrote 11 findings (eight
`imprecise`, three `unsupported`, in seven scenes), and recorded them. A copy of the file
with a wrong brief id, an unknown kind and an out-of-range line was rejected with five errors, each at its line and column, and
wrote nothing. `--status` then reported both sources unchanged and no audit suggested.

A second piece, `t02-older`, cites `tableaux` at `bfdf4c9`, before the commit that rewords `SYNTAX.md` at the tip. Its
brief carried the diff of `SYNTAX.md` and the table marked it `changed`; the agent recorded no finding, because no
scene uses the reworded sentences. To show a moved source without waiting for the trunk, the demonstration edits the
record's `read` commit to `bfdf4c9` by hand; `--status` then reports `moved: SYNTAX.md` and suggests an audit. Editing
a scene's narration instead reported `unaudited scenes: title (text changed)`.

The files sit outside Git, under `cuts/3fac-function/` in the Tudeo directory: `workspace/` holds the pieces, the
records and `cuts/audit/<piece>/` (the brief, the sources, the template, the findings and the rejected copy), and
`tudeo` is the build. No cut or video belongs to this task.

## Tests

`go test ./internal/mirror ./internal/audit ./cmd/tudeo` proves the function and no more, against a local source
repository, so it needs `git` and no network. The mirror test fetches, resolves a tip, pins a commit, reads blobs and a
diff, and follows a source that drops a commit. The audit tests prove that the brief exports both commits and carries
the diff, the scene text and the cites; that a branch citation warns and reads the tip; that `--record` rejects another
brief, an unknown kind, a missing evidence list, a bad commit and a range outside the file, each with a position, and
writes nothing; that a good file yields the record, the id counter, the evidence form and the line to paste, and leaves
the piece alone; and that `--status` reports a moved path and unaudited scenes, and works without the network.

## Unknowns for the design

1. **The mirror's rules.** Where the cache lives on each host (`os.UserCacheDir` here), the directory name, which refs
   the mirror fetches, how it handles a source that rewrites history, force-pushes or deletes the trunk, a lock for
   two commands that fetch at once, and when a mirror is stale. `tudeo check` shares the package; its rules belong to
   the languages' design. The prototype fetches every branch and tag and prunes them.
2. **Credentials and hosts.** The prototype reads public GitHub repositories over HTTPS and relies on Git's own
   credential helpers, with prompts off. A private source, an SSH URL, a host that rate-limits, a shallow or partial
   mirror, and a source with no commit (a published site) have no tested path.
3. **The trunk.** The trunk is whichever branch the source's `HEAD` names at the last fetch. The languages' schema may
   name it in `programme.yaml`, and a source with a detached or missing `HEAD` has no tip.
4. **The citation form.** The prototype reads `sources` (`id`, `url`, `commit`, `paths`) and the scenes' `cites`
   (`<id>:<path>#<anchor>`) with its own small structs, as `6d63`'s schema will define them. A directory, a glob, a tag,
   an abbreviation that two commits share, and an anchor are unhandled; an anchor is dropped, so the brief does not point
   the agent at a section.
5. **Carrying findings (M5).** `--record` numbers each audit's findings from the counter and drops the previous ones.
   The design owns `stands` and `gone`, the dispositions, the dismissals that bind to a claim and its evidence, and the
   cause of each `gone` finding. The brief says only that an earlier record exists.
6. **The suggestion points (M6).** Only `--status` suggests. The suggestion before narration is recorded and at the
   publish render, and the drift note of `tudeo check`, wait for `043c` and `6d63`. The publish render fetches; the
   prototype's `--status` fetches unless `--no-fetch` says not.
7. **The scene digest (M7).** The digest hashes the narration and the visual block as written, so a changed cue marker
   or a reflowed `describe` counts as a change. The design decides which text counts and whether the hash ignores the
   markers. A scene removed from the piece is not reported.
8. **The brief's size.** The brief lists the diffs inline and sets no cap, as M2 rules; the exported sources stay out
   of the brief. A path of tens of thousands of lines, a binary file, a renamed or deleted path (the diff shows only
   the path given) and a path that exists at one commit only get the table and little more.
9. **The findings schema.** Errors stop at the first-level checks the prototype wrote: field names, kinds, scenes,
   evidence and ranges. The design decides whether `where` also names narration or visual, whether `lines` may span
   files, how a finding cites a claim that two scenes repeat, the evidence an `unsupported` or `uncited` finding may
   carry, and whether `claim` must quote the piece. An evidence item that points at the other commit's file than its
   `commit` names is not detected beyond the line count.
10. **The brief id and an old brief.** The id is the composition second, so two briefs in one second collide, and one
    state file serves one brief per piece: composing again discards the earlier brief, and a findings file for it
    fails. The design decides whether briefs keep their own directories.
11. **The record's path and recorder.** The record sits beside the piece, found by the piece's file name rather than
    its `piece` field. The recorder comes from `git config user.email` in the workspace, and falls back to `unknown`.
    The prototype writes the model as the agent states it, unchecked.
12. **Citation advice (M8).** `--record` prints a `sources` line for each source whose citation differs from the commit
    read, even when the findings need no advance. It does not distinguish a finding that wants the new citation (such as
    `tip-only`) from one that wants a fix to the text.
13. **Shared helpers.** `internal/mirror` is the shared mirror. The file line counts, the scene digest and the
    YAML position errors stay private to `internal/audit`; the extraction brief's
    `brief.Export` could read the mirror and drop its local-clone pin. The design assigns each helper.
14. **Environments.** Only Debian 13 under WSL2 ran the demonstration. The tests need `git` and skip without it; CI
    on ubuntu-latest has it. macOS and Windows, a different Git version and a credential helper that insists on a prompt
    are untried.
