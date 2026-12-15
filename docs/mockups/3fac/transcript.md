# Content audit (3fac): mocked transcripts

Hand-written sessions in a production workspace for the programme `tableaux`, whose `pieces/t01-plan-in-git.yaml` is
the walking skeleton's test piece. No `tudeo audit` exists yet: every line below is a mockup. The commits and the source
text are real, from `https://github.com/nbyoung/tableaux` as its `main` stood on 2026-12-14; sessions 6 and 7 move that
trunk forward for illustration, and write `<tip>` for a commit that does not exist.

## 1. The test piece as it stands: a citation that names a branch

The test piece cites `commit: main`. `tudeo audit` reads the branch's tip and says what that costs (M8).

```console
$ tudeo audit --status pieces/t01-plan-in-git.yaml
t01-plan-in-git: no audit has run
  tableaux  cited main (a branch), now cbcb3a2

$ tudeo audit pieces/t01-plan-in-git.yaml
pieces/t01-plan-in-git.yaml:9:63: warning: source tableaux cites the branch main, not a commit; the brief reads main at cbcb3a2 and gives no earlier text to compare
fetching https://github.com/nbyoung/tableaux into ~/.cache/tudeo/sources ... main at cbcb3a2 (2026-12-10)
wrote cuts/audit/t01-plan-in-git/brief.md (1,236 lines, 103 KB)
...
```

The rest of this transcript pins the citation where an extraction (`8f24`) would have left it, at the commit that last
changed the cited paths before the piece was written:

```diff
 sources:
-  - { id: tableaux, url: https://github.com/nbyoung/tableaux, commit: main, paths: [README.md, SYNTAX.md] }
+  - { id: tableaux, url: https://github.com/nbyoung/tableaux, commit: 6090e39, paths: [README.md, SYNTAX.md] }
```

## 2. Composing the brief

```console
$ tudeo audit pieces/t01-plan-in-git.yaml
fetching https://github.com/nbyoung/tableaux into ~/.cache/tudeo/sources ... main at cbcb3a2 (2026-12-10)
source tableaux: cited 6090e39, tip cbcb3a2; 1 of 48 commits changes README.md or SYNTAX.md (78831a6)
wrote cuts/audit/t01-plan-in-git/brief.md (1,560 lines, 129 KB)

Hand the brief to an agent. It writes cuts/audit/t01-plan-in-git/findings.yaml and runs
  tudeo audit pieces/t01-plan-in-git.yaml --record cuts/audit/t01-plan-in-git/findings.yaml
```

[`brief.md`](brief.md) shows the brief. The author hands it to an agent session of their choice, for example by
pasting its path into the prompt.

## 3. The agent records its findings

The agent writes [`findings.yaml`](findings.yaml) and runs the command the brief names.

```console
$ tudeo audit pieces/t01-plan-in-git.yaml --record cuts/audit/t01-plan-in-git/findings.yaml
read 5 findings for the brief of 2026-12-14T10:42:07Z
  F1  ladder     tip-only      Each gate retires one dominant risk, ...
  F2  ladder     imprecise     Every task climbs the same ladder of gates: ...
  F3  agents     contradicted  A person reviews the agent's work wherever the plan says so.
  F4  title      unsupported   Most project plans live somewhere other than the work they plan: ...
  F5  queue      uncited       Steps: type tabloio queue (the output the rendered scene shows)
wrote pieces/t01-plan-in-git.audit.yaml (audit of 2026-12-14; 5 findings open)
The audit binds nothing: the piece still cuts and releases. Commit the record to keep it.
```

A findings file for another brief, or one that names a scene the piece lacks, records with a warning; a file that does
not parse records nothing and says why.

## 4. The author acts on the findings

The author rewrites the `agents` scene (F3), advances the citation (F1), dismisses F4 and leaves F2 and F5 open. The
author edits the piece and sets the dispositions in the record by hand; `tudeo` writes no disposition.

```diff
--- a/pieces/t01-plan-in-git.yaml
+++ b/pieces/t01-plan-in-git.yaml
@@ -8,2 +8,2 @@
 sources:
-  - { id: tableaux, url: https://github.com/nbyoung/tableaux, commit: 6090e39, paths: [README.md, SYNTAX.md] }
+  - { id: tableaux, url: https://github.com/nbyoung/tableaux, commit: cbcb3a2, paths: [README.md, SYNTAX.md] }
@@ -82,8 +82,8 @@
   - id: agents
     form: text
     visual:
       heading: People and agents
-      points: [Each commits under its own identity, "A Model: trailer names the model", A person reviews where the plan says so]
+      points: [Each commits under its own identity, "A Model: trailer names the model", A person reviews unless the plan waives it]
     narration: |
       Agents take part as people do, under their own identity, and each commit records the model that made it.
-      A person reviews the agent's work wherever the plan says so.
+      A person reviews the agent's work unless the plan waives review.

--- a/pieces/t01-plan-in-git.audit.yaml
+++ b/pieces/t01-plan-in-git.audit.yaml
@@
   - id: F1
-    disposition: open
+    disposition: fixed
@@
   - id: F3
-    disposition: open
+    disposition: fixed
@@
   - id: F4
-    disposition: open
+    disposition: dismissed
+    reason: Framing, not a claim about Tableaux

$ git commit -am 'Act on the audit of t01-plan-in-git'
```

[`t01-plan-in-git.audit.yaml`](t01-plan-in-git.audit.yaml) shows the record after this commit.

## 5. Status while the sources stand still

```console
$ tudeo audit --status pieces/t01-plan-in-git.yaml
t01-plan-in-git: last audit 2026-12-14; its sources have not moved
  tableaux  read cbcb3a2, main at cbcb3a2
  findings  2 open (F2, F5), 2 fixed, 1 dismissed
```

The status names open findings and suggests nothing: open findings are the author's business (M5).

## 6. The sources move: the suggestion at release (illustrative)

Later commits on `tableaux`'s `main` change `SYNTAX.md`. The publish render of the piece (`§ 7`, step 7; the mockup
writes it `tudeo cut --final`, a name `043c` settles) prints the suggestion once, as a note in the form of the walking
skeleton's warnings (fcb6 D12), and proceeds.

```console
$ tudeo cut pieces/t01-plan-in-git.yaml --final
pieces/t01-plan-in-git.yaml:8:1: note: an audit may be due before release: source tableaux has moved since the audit of 2026-12-14
pieces/t01-plan-in-git.yaml:8:1: note:   cbcb3a2..<tip>: 3 commits change SYNTAX.md; README.md unchanged
pieces/t01-plan-in-git.yaml:8:1: note:   run: tudeo audit pieces/t01-plan-in-git.yaml
cut t01-plan-in-git -> cuts/t01-plan-in-git.mp4
```

The same reasons appear in the status, which the production repository's `validate` and `release` junctions cite for
each piece task (`cd86`), so the Tableaux brief at those gates names it:

```console
$ tudeo audit --status pieces/t01-plan-in-git.yaml
t01-plan-in-git: an audit may be due: source tableaux has moved since the audit of 2026-12-14
  tableaux  read cbcb3a2, main at <tip>; 3 commits change SYNTAX.md
  findings  2 open (F2, F5), 2 fixed, 1 dismissed
```

A commit that changes no cited path moves the tip and suggests nothing (M7). With no network, `tudeo` reads the mirror
as last fetched and says when that was.

A scratch cut says nothing about the audit. `tudeo check` reports the drift of the citation itself, which is `6d63`'s:

```console
$ tudeo check pieces/t01-plan-in-git.yaml
pieces/t01-plan-in-git.yaml:9:63: note: source tableaux: main has moved past cbcb3a2; 3 commits change SYNTAX.md
```

## 7. The second audit's brief carries the first audit's findings

`tudeo audit` composes the next brief with the record's findings, so the agent need not raise a dismissed one again and
says which of the open and fixed ones still stand (M5). The section replaces "Previous audit: None" in `brief.md`:

```markdown
## Previous audit

2026-12-14, sources tableaux at cbcb3a2. For each finding below, report in `previous` whether it still stands at the
tip (`stands`) or not (`gone`). Do not raise a dismissed finding again unless the sources have changed what it rests on.

| Id | Scene | Kind | Claim | Disposition |
|---|---|---|---|---|
| F1 | ladder | tip-only | Each gate retires one dominant risk, ... | fixed |
| F2 | ladder | imprecise | Every task climbs the same ladder of gates: ... | open |
| F3 | agents | contradicted | A person reviews the agent's work wherever the plan says so. | fixed |
| F4 | title | unsupported | Most project plans live somewhere other than the work they plan: ... | dismissed: Framing, not a claim about Tableaux |
| F5 | queue | uncited | Steps: type tabloio queue (the output the rendered scene shows) | open |
```

The agent answers, for example, `previous: { F1: gone, F2: stands, F3: gone, F4: stands, F5: stands }`, and its new
findings take the next ids, from F6. Recording the second audit replaces the record; `git log -p` on the record shows
the first.
