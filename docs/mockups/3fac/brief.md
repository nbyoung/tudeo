<!--
  Mockup sample: the brief that `tudeo audit pieces/t01-plan-in-git.yaml` composes on 2026-12-14, with the piece's
  tableaux citation pinned at 6090e39. The piece text and the source excerpts are exact; the elisions marked [mockup]
  stand for text the real brief carries in full. tudeo writes the brief to cuts/audit/t01-plan-in-git/brief.md.
-->

# Audit brief: t01-plan-in-git, "A plan that lives in Git"

`tudeo audit` composed this brief at 2026-12-14T10:42:07Z for the piece `pieces/t01-plan-in-git.yaml` of the
production workspace for the programme `tableaux`. The piece has no earlier audit.

## Your task

You audit the piece's claims against the sources it cites. A claim is any statement a viewer hears in a scene's
narration or reads in its visual text. A visual's `describe` names what the scene will show once rendered; audit it as
the intended picture.

Read each scene, then report each claim that falls under one of these kinds:

| Kind | The claim |
|---|---|
| `unsupported` | No cited source supports it, at the cited commit or at the tip |
| `contradicted` | A cited source states otherwise |
| `changed` | The cited commit supports it, and the tip changes or removes that support |
| `tip-only` | The cited commit does not support it, and the tip does |
| `imprecise` | The sources support it in substance, and its wording overstates or understates them |
| `uncited` | It rests on a source the piece does not cite, such as a tool whose output the scene shows |

Report nothing for a claim that the sources support at both commits. Judge accuracy only: leave style, pacing and
pedagogy to the author. Cite evidence as source id, commit, path and line numbers from this brief. Do not edit the
piece. Your findings bind nothing: the author decides which to act on, and the piece still cuts and releases.

When you finish, write your findings to `cuts/audit/t01-plan-in-git/findings.yaml` in the form at the end of this
brief, and run:

```sh
tudeo audit pieces/t01-plan-in-git.yaml --record cuts/audit/t01-plan-in-git/findings.yaml
```

## Previous audit

None. (A later brief lists the previous audit's findings here, each with the author's disposition, and asks whether
each still stands.)

## The piece

`t01-plan-in-git`, series `tableaux-technical`, ten scenes. Cue markers such as `[[queue]]` mark timing, not speech.

### 1. `title` (text)

- Heading: A plan that lives in Git
- Subheading: Tableaux, part 1
- Narration: Most project plans live somewhere other than the work they plan: a spreadsheet, a ticket tracker, a
  slide. Tableaux keeps the plan in the project's own Git repository, beside the work.

### 2. `one-history` (text)

- Heading: One repository
- Points: One history; One set of branches; One set of identities
- Narration: The plan and the work then share one history, one set of branches and one set of identities. Git already
  records who did what, and when. Tableaux reads the plan from that record instead of keeping a second one.

### 3. `layout` (terminal-static)

- Lines:

  ```
  $ tree .tableaux
  .tableaux
  ├── version.yaml
  ├── gates.yaml
  ├── tasks/9f31.yaml
  └── status/9f31.yaml
  ```

- Narration: A project lives in a dot-tableaux directory at the repository's root. A version file names the language,
  a gates file names the ladder every task climbs, and each task and each status is one small YAML file.

### 4. `task` (terminal-static)

- Lines:

  ```
  $ cat .tableaux/tasks/9f31.yaml
  title: Sensor board
  description: >
    The PCB that carries the barometer, hygrometer and thermometer
  assignee: ada@example.org
  parent: { id: "4e2b", order: 1 }
  ```

- Narration: A task file states a title, a description and an assignee, identified by the email they commit with. Its
  id is four random hexadecimal digits, so contributors on separate branches never collide.

### 5. `ladder` (vector)

- Describe: The gate ladder: defined, mockup, function, design, implementation, unit, integrate, validate, release;
  each rung labelled with the risk it retires
- Narration: Every task climbs the same ladder of gates: defined, mockup, functional prototype, design,
  implementation, unit, integrate, validate and release. Each gate retires one dominant risk, from building the wrong
  thing to shipping something nobody can reproduce.

### 6. `authority` (vector)

- Describe: A task tree: the owner at the root, assignees beneath, each authority's subtree shaded; a commit on the
  trunk marked as the authorisation
- Narration: Tasks form a tree. Assigning a task delegates authority over its subtree, and a commit by an authority on
  the trunk authorises a task. No server enforces this. Git's history is the record, and an audit reports where the
  files and the history disagree.

### 7. `queue` (terminal-interactive)

- Steps: type `tabloio queue`; wait 3s
- Narration: Ask what to do next, and [[queue]] tabloio answers from the files and the history: the work ready at your
  junctions, the reviews you owe, and the statuses due for reaffirmation.

### 8. `agents` (text)

- Heading: People and agents
- Points: Each commits under its own identity; A Model: trailer names the model; A person reviews where the plan says
  so
- Narration: Agents take part as people do, under their own identity, and each commit records the model that made it.
  A person reviews the agent's work wherever the plan says so.

### 9. `front-ends` (screen-capture)

- Describe: tableaud serve in a browser: the global tableau, then one task's view
- Narration: The same views appear on the command line with tabloio, in a terminal with tablotui, and in a browser with
  tableaud.

### 10. `close` (text)

- Heading: The plan lives in Git
- Subheading: github.com/nbyoung/tableaux
- Narration: The plan lives in Git, and the history is its record. Next, one task climbs the ladder.

## The sources

### `tableaux`: https://github.com/nbyoung/tableaux

| | Commit | Date |
|---|---|---|
| Cited | `6090e39` Open README with a getting-started section | 2026-11-06 |
| Tip of `main` | `cbcb3a2` Regenerate TABLEAUX.md | 2026-12-10 |

Paths: `README.md`, `SYNTAX.md`. Of the 48 commits from the cited commit to the tip, one changes a cited path:
`78831a6` Define the gate conditions at language 0.5.0 (2026-12-07).

The brief gives each path in full at the tip, then the changes from the cited commit to the tip. The text at the cited
commit is the tip's text with the changes reversed.

#### `README.md` at `cbcb3a2` (255 lines)

```
   1  # Tableaux
   2  
   3  The Tableaux distributed planning and tracking system facilitates human and agentic collaboration on technical
   4  projects by leveraging Git's existing mechanisms for implementing work definition, authorisation, delegation,
```

[mockup: lines 5 to 255 follow in full, numbered]

#### `SYNTAX.md` at `cbcb3a2` (847 lines)

```
   1  # Tableaux syntax
   2  
   3  This document defines the syntax of each [Tableaux](README.md) file. Each section gives the file's schema (JSON Schema 2020-12, written in YAML), a field summary and an example.
```

[mockup: lines 4 to 847 follow in full, numbered]

#### Changes from `6090e39` to `cbcb3a2` (`README.md` +7 −3, `SYNTAX.md` +230 −24)

~~~~diff
diff --git a/README.md b/README.md
--- a/README.md
+++ b/README.md
@@ -71,11 +71,11 @@ The owner is the root task's assignee ([Roles](#roles)). No command starts a pro
 - `version.yaml` names the language version and the trunk:
 
   ```yaml
-  tableaux: 0.4.0
+  tableaux: 0.5.0
   trunk: main
   ```
 
-- `gates.yaml` copies the software gate set from [SYNTAX.md](SYNTAX.md#gatesyaml). A project whose deliverable has physical properties to prove adds the performance or reliability gate there.
+- `gates.yaml` copies the software gate set from [SYNTAX.md](SYNTAX.md#the-software-gate-set). A project whose deliverable has physical properties to prove adds the performance or reliability gate from [the physical gates](SYNTAX.md#the-physical-gates) there.
 - `tasks/<id>.yaml` holds the root task, under four random hexadecimal digits that `openssl rand -hex 2` gives. Its assignee is the owner's email:
 
   ```yaml
@@ -99,7 +99,7 @@ The **trunk** is the branch on which the project accepts tasks and statuses: aut
 `version.yaml` names the semantic version of the Tableaux language that every other file in the project follows:
 
 - **major** changes when a file's syntax changes incompatibly;
-- **minor** changes when a file or field appears that older content still satisfies;
+- **minor** changes when a file or field appears that older content still satisfies, as a gate's `risk`, `conditions` and `guidance` do at 0.5.0 ([Gates](#gates));
 - **patch** changes when only meaning is clarified.
 
 A tool accepts a project whose major version equals its own and whose minor version does not exceed it. While the language is under development the major version is `0`. Each additional structural dimension raises the minor version.
@@ -110,6 +110,10 @@ A subproject follows its parent's language. A validator warns of a project that
 
 `gates.yaml` defines the ordered gates every task passes through, the states a task takes with respect to its current gate, and the reasons that explain a state. [...]
 
+A gate states what completes it in up to four fields. `criteria` is the one-line summary: every gate states it and every view shows it. `risk` names the dominant risk the gate retires. [...]
+
+`risk`, `conditions` and `guidance` are optional, and they belong to the language from 0.5.0. [...]
+
 ## Tasks
 
diff --git a/SYNTAX.md b/SYNTAX.md
--- a/SYNTAX.md
+++ b/SYNTAX.md
@@ -72,7 +72,7 @@ properties:
 ### Example
 
 ```yaml
-tableaux: 0.4.0
+tableaux: 0.5.0
 trunk: main
 ```
 
~~~~

[mockup: the remaining 290 or so lines of the diff follow in full; the mockup shortens three long README lines with [...]]

## The form of your findings

```yaml
piece: t01-plan-in-git
brief: 2026-12-14T10:42:07Z        # copy this line: tudeo matches your findings to this brief
findings:                          # an empty list when you find nothing
  - scene: <scene id>
    claim: <the words of the claim, quoted from the narration or the visual text>
    kind: <unsupported | contradicted | changed | tip-only | imprecise | uncited>
    evidence:                      # none for unsupported or uncited
      - { source: <id>, commit: <short commit>, path: <path>, lines: <n or n-m> }
    note: <why, in a sentence or two>
    suggestion: <optional: what the author might change>
previous: {}                       # for each finding of the previous audit: stands | gone
```
