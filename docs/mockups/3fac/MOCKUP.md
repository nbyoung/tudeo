# Content audit (3fac): mockup

The mockup shows what the content audit delivers: `tudeo audit` composes a brief that gives an agent a piece's
narration and visual text with its cited sources at the cited commits and at their trunks' tips; the agent returns
findings; `tudeo` keeps a record of the audit's date, source commits and findings; and from that record `tudeo`
suggests an audit at release when the sources have moved, or when no audit has run
([description § 12](../../DESCRIPTION.md#12-content-audit), [§ 4.3](../../DESCRIPTION.md#43-forgiveness-before-permission)).
The audit binds nothing: no finding stops a cut or a release.

The mockup puts the audit's trade-offs before the owner for deliberation. It is scaffolding: the project does not
maintain it after the gate, it claims nothing about feasibility, and the decisions it provokes live in the audit's
design and in the description.

## What it holds

- [`transcript.md`](transcript.md): mocked sessions in a production workspace for Tableaux, from the first status
  through a brief, the agent's record, the author's response, and the suggestion once the sources move.
- [`brief.md`](brief.md): the brief `tudeo audit` composes for the walking skeleton's test piece,
  [`testdata/pieces/t01-plan-in-git.yaml`](../../../testdata/pieces/t01-plan-in-git.yaml), with its `tableaux`
  citation pinned at `6090e39`. The piece text and the source excerpts are exact; marked elisions stand for the
  numbered source text the real brief carries in full.
- [`findings.yaml`](findings.yaml): the findings an agent returns for that brief.
- [`t01-plan-in-git.audit.yaml`](t01-plan-in-git.audit.yaml): the record `tudeo` keeps beside the piece, as it stands
  after the author has acted on the findings.

The sources are real: `README.md` and `SYNTAX.md` of `https://github.com/nbyoung/tableaux`, cited at `6090e39`
(2026-11-06) with `main` at `cbcb3a2` (2026-12-10). One commit between them, `78831a6`, changes the cited paths. The
mockup's author, an agent, read both commits to write the findings; they show what each kind of finding looks like,
and an agent auditing the piece in earnest may find others. No `tudeo` run produced any of these files.

## Regenerating

Nothing lives outside Git. The source excerpts and the figures come from the public repository:

```sh
git clone https://github.com/nbyoung/tableaux && cd tableaux
git log --oneline 6090e39..cbcb3a2 -- README.md SYNTAX.md    # 78831a6 alone
git diff 6090e39 cbcb3a2 -- README.md SYNTAX.md              # the brief's changes section
git show cbcb3a2:SYNTAX.md | sed -n 215,229p                 # the risk ladder behind F1
```

## What it shows

**The brief.** One Markdown file under `cuts/audit/<piece>/`, regenerable and so ignored by Git. It states the task
and six kinds of finding (`unsupported`, `contradicted`, `changed`, `tip-only`, `imprecise`, `uncited`), lists each
scene's narration and visual text, gives each cited path in full at the tip with numbered lines and the diff from the
cited commit, and ends with the form the findings take and the command that records them. For the test piece it runs
to about 1,560 lines and 129 KB, almost all of it source text.

**The findings.** The sample holds one finding of each of five kinds. The most useful is F1: the `ladder` scene says
each gate "retires one dominant risk", which the cited commit does not support and the tip does, since `78831a6` adds
the risk ladder. The piece runs ahead of its citation, and advancing the citation settles it. F3 is a plain error that
predates the citation: the narration makes review opt-in where the sources make it opt-out. F4 shows a finding the
author dismisses as framing, and F5 shows a scene whose rendered output comes from a tool the piece does not cite.

**The record.** `pieces/<piece>.audit.yaml`, committed beside the piece. It names the date, the recorder, the commit
each source was cited at and the tip the brief read, and the findings with stable ids. The author sets each finding's
disposition by hand; `tudeo` never does, and never commits.

**The suggestion.** `tudeo audit --status` reports the audit's standing at any time. The publish render prints the
suggestion once, as notes in the walking skeleton's warning form, when a cited path has changed on its trunk since the
commit the audit read, or when no audit has run; then it renders as usual. A scratch cut prints nothing about the
audit.

**Its neighbours.**

- `6d63` (languages) owns the citation the audit reads: `sources` entries of `id`, `url`, `commit` and `paths`, with
  the URL resolvable from `programme.yaml`. `tudeo check` reports the citation's own drift (§ 8); the audit's
  suggestion measures from the record instead. The two share the source mirror (M9), and the workspace validation
  accepts the record file (M4).
- `8f24` (extraction brief) writes the first citation. The audit assumes it pins a commit rather than a branch (M8),
  and follows the same brief conventions: a Markdown file, and a command the agent runs to hand its work back (M1).
- `082b` (terminal scenes) and `6ad6` (screen-capture scenes) render output that a tool's release decides; F5 shows
  the `uncited` kind such a scene invites.
- `043c` (narration takes) names the publish render, where the suggestion appears. The audit reads the narration
  script, not the recorded take, so a take that departs from its script escapes the audit.
- `cd86` (Tableaux series) makes each piece a task. Its `validate` and `release` junction references can cite
  `tudeo audit --status`, so the Tableaux brief at those gates names it without `tudeo` reading Tableaux (M6).
- `fcb6` (walking skeleton): the audit adds no field to the piece, so A7 holds and the cut still accepts `sources`
  without effect. The notes take D12's `<file>:<line>:<column>:` form. The audit meets none of the renderer, narration
  source or captions seams (D1, D7, D9, D14).

## Trade-offs for review

Each trade-off states a recommendation. The owner settles or defers each one.

| # | Trade-off | Options | Recommendation |
|---|---|---|---|
| M1 | Who composes, who records | (a) `tudeo audit <piece>` writes the brief and `--record <file>` records, with `tudeo brief audit` writing the same brief, as § 10 lists; (b) `tudeo brief audit` writes the brief and `tudeo audit` only records; (c) `tudeo audit` runs an agent through a command template in the configuration, as the synthesiser runs (fcb6 M6), and records in one step | (a): any agent session takes the brief, and the agent hands back with one command; adopt (c) later if handing briefs over grows tedious |
| M2 | How much source text the brief carries | (a) each cited path in full at the tip, numbered, and the diff from the cited commit: 129 KB here; (b) both commits in full: about 180 KB; (c) the URLs, commits and `git` commands only, and the agent reads the sources: under 10 KB, but it needs a clone and the network; (d) the diff alone | (a), with a size cap above which the largest paths fall back to (c) and the brief says so: the agent judges claims against what viewers should hear now, and the diff tells it what moved |
| M3 | The form of the findings | (a) YAML with six fixed kinds and line evidence, which `--record` reads; (b) Markdown prose that `tudeo` stores whole; (c) YAML with free-text kinds | (a): the kinds tell the author what to do (advance a citation, fix a claim, add a citation), and the record and the next brief need fields to track |
| M4 | Where the record lives | (a) `pieces/<piece>.audit.yaml` beside the piece, committed, holding the latest audit, with Git keeping the earlier ones; (b) the same file, appending every audit; (c) an `audit` block inside the piece YAML; (d) under `cuts/`, ignored by Git | (a): the record travels with the piece and reaches CI, it never mixes with the author's YAML, and Git holds the history without a second record (§ 2); (c) would also draw the walking skeleton's unknown-field warning (§ 9) until `6d63` |
| M5 | How findings carry across audits | (a) each audit stands alone; (b) ids persist per piece, the author sets a disposition (`open`, `fixed`, `dismissed` with a reason), and the next brief lists the previous findings and asks which still stand; (c) `tudeo` matches findings across audits by scene and claim text | (b): the author dismisses a finding once rather than at every audit, and the agent, not a text match, judges whether a finding still stands. Open findings never prompt a suggestion |
| M6 | When and where the suggestion appears | (a) at the publish render and in `tudeo audit --status`, which the production repository's `validate` and `release` junctions cite (`cd86`); (b) as (a), and at every `tudeo check` beside the drift note; (c) `tudeo` reads the piece task's Tableaux status and suggests when its next gate is `validate` or `release`; (d) at every cut | (a): the suggestion arrives at the pivotal steps § 4.3 names and nowhere else, so it keeps its weight, and `tudeo` stays independent of the Tableaux tools |
| M7 | What counts as sources that have moved | (a) a commit on the trunk, since the commit the audit read, that changes, renames or deletes a cited path; (b) any commit on the trunk; (c) as (a), past a size threshold; (d) as (a), or a change to the piece's narration or visual text since the audit | (a): `tableaux` moved 48 commits in the sample and one touched the cited paths. (d) extends § 4.3's two reasons and would fire after every fix the author makes |
| M8 | A citation that names a branch, and who advances a citation | (a) the audit reads the branch's tip, warns that it has nothing earlier to compare, and records the commit it read; the citation changes only when the author edits it; (b) `--record` rewrites each citation to the commit the audit read; (c) the audit declines a branch citation until the author pins it | (a): the test piece cites `main`, and the audit still runs; the extraction brief (`8f24`) pins a commit, and the author advances a citation as F1 shows, so `tudeo` never edits the piece |
| M9 | Where the sources come from | (a) a bare mirror per source URL in the user's cache, fetched at each audit and shared with `tudeo check` (`6d63`); (b) local clones that the configuration names; (c) the agent fetches them, as M2 (c) needs | (a): nothing to configure, and the author's own clones stay untouched; without the network `tudeo` reads the mirror as last fetched and says when that was |

The test piece's script is the walking skeleton's sample, and its content belongs to the Tableaux series (`cd86`): the
review judges the audit's brief, findings, record and suggestion, not the findings about this script.
