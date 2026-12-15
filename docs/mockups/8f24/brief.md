# Extraction brief: t02-gates, "One task climbs the ladder"

`tudeo brief extract` composed this brief on 2026-12-14 from `pieces/t02-gates.yaml` in the `tableaux` production
workspace, with prompt `extract/1` of tudeo 0.1.0. It stands alone: everything you need is here or at the sources it
pins.

## 1. Your task

You write one piece of an instructional video as YAML. A piece is an ordered list of scenes; each scene shows one
visual and carries the narration a synthetic voice reads over it. Every visual starts as a proxy: a text card that
names what the scene will show. The author watches the scratch cut that `tudeo cut` makes from your YAML within
minutes, and directs the next round from it, so a complete, coherent first piece matters more than a polished one.

Complete the file `pieces/t02-gates.yaml`. Keep every field the author wrote (`piece`, `title`, `series`, `estimate`,
`goals`), and add `sources` and `scenes` after them. Change no other file.

## 2. The author's goals

These come from the piece's `goals` and the series file. They bind you; where a source suggests more, the goals win.

- **Audience.** Engineers and technical leads who use Git every day and plan their work in a tracker today. They know
  branches, commits and trailers; they know nothing of Tableaux beyond the series' earlier pieces.
- **Aim.** A practitioner sees how one task moves from gate to gate, and what Git records at each step.
- **Takeaways.** By the end, a viewer can say:
  1. The gates file defines one ladder for every task, and each gate names the risk it retires.
  2. A status file records the last gate a task completed and its state towards the next.
  3. Git supplies the date, the recorder and the review; no file stores them.
- **Show.** The status file of the sensor board, task 9f31; `tabloio record` and `tabloio review` operating it; a
  parent's status rolled up from its children.
- **Avoid.** The physical gates; subprojects and recursive junctions; language versions.
- **Estimate.** 3 minutes. It guides and never binds: a piece that needs four minutes to land its takeaways takes four.

## 3. The series

The piece is number 2 of 3 in **Tableaux for practitioners** (`tableaux-technical`). The series' thread: each piece
takes one structure of the method, shows the file that holds it, then the command that operates it, over one small
demonstration repository: a weather station (task 4e2b) whose first child is a sensor board (9f31).

| # | Piece | Title | Aim |
|---|---|---|---|
| 1 | `t01-plan-in-git` | A plan that lives in Git | (no `goals` in the file) |
| 2 | `t02-gates` | One task climbs the ladder | **This piece** |
| 3 | `t03-roles` | Who may do what | A practitioner sees who answers for a task, who does each gate's work, and who reviews it: assignees, contributors and reviewers, people and agents alike |

Leave the roles to piece 3: name a contributor or a reviewer where the story needs one, and explain no more of them.

The previous piece's narration, so that you continue it and repeat no more than a one-scene recap:

> **title.** Most project plans live somewhere other than the work they plan: a spreadsheet, a ticket tracker, a
> slide. Tableaux keeps the plan in the project's own Git repository, beside the work.
>
> **one-history.** The plan and the work then share one history, one set of branches and one set of identities. Git
> already records who did what, and when. Tableaux reads the plan from that record instead of keeping a second one.
>
> **layout.** A project lives in a dot-tableaux directory at the repository's root. A version file names the
> language, a gates file names the ladder every task climbs, and each task and each status is one small YAML file.
>
> **task.** A task file states a title, a description and an assignee, identified by the email they commit with. Its
> id is four random hexadecimal digits, so contributors on separate branches never collide.
>
> **ladder.** Every task climbs the same ladder of gates: defined, mockup, functional prototype, design,
> implementation, unit, integrate, validate and release. Each gate retires one dominant risk, from building the wrong
> thing to shipping something nobody can reproduce.
>
> **authority.** Tasks form a tree. Assigning a task delegates authority over its subtree, and a commit by an
> authority on the trunk authorises a task. No server enforces this. Git's history is the record, and an audit
> reports where the files and the history disagree.
>
> **queue.** Ask what to do next, and tabloio answers from the files and the history: the work ready at your
> junctions, the reviews you owe, and the statuses due for reaffirmation.
>
> **agents.** Agents take part as people do, under their own identity, and each commit records the model that made
> it. A person reviews the agent's work wherever the plan says so.
>
> **front-ends.** The same views appear on the command line with tabloio, in a terminal with tablotui, and in a
> browser with tableaud.
>
> **close.** The plan lives in Git, and the history is its record. Next, one task climbs the ladder.

## 4. The sources

Read each source at the commit below and at no other; `tudeo` resolved each from its trunk's tip just now. Cite these
commits, not a later one: a later audit compares the piece against them (`tudeo audit`).

| Id | Repository | Commit |
|---|---|---|
| `tableaux` | https://github.com/nbyoung/tableaux | `cbcb3a20dfd2400c228087fa4f6f796ced7fb03c` |
| `tablo` | https://github.com/nbyoung/tablo | `001b5ad4158cdb8f858ef0062f861b162eec6407` |
| `tabloio` | https://github.com/nbyoung/tabloio | `78f9da041b9a708c7282ae3b9fe57a6c8ca7848b` |
| `tablotui` | https://github.com/nbyoung/tablotui | `f547905b8d788df9a9621985bca64374a21a07fe` |
| `tableaud` | https://github.com/nbyoung/tableaud | `77580a837a60a86b2b4076d1a1f79cfa3c5e2028` |

The author points you first at these sections; read further wherever the story needs it:

- `tableaux:README.md#gates`
- `tableaux:README.md#status`
- `tableaux:README.md#history`
- `tableaux:SYNTAX.md#the-software-gate-set`
- `tableaux:SYNTAX.md#statusidyaml`
- `tabloio:README.md#what-it-does`

One way to read a source without a full clone:

```sh
git clone --filter=blob:none --no-checkout https://github.com/nbyoung/tableaux
git -C tableaux show cbcb3a20dfd2400c228087fa4f6f796ced7fb03c:README.md
```

## 5. What to write

### 5.1 The shape

```yaml
sources:
  - { id: tableaux, url: https://github.com/nbyoung/tableaux, commit: <full hash>, paths: [README.md, SYNTAX.md] }
scenes:
  - id: <a short kebab-case name, unique in the piece>
    form: <one of the seven forms below>
    cites: [<source id>:<path>#<heading anchor>, ...]
    visual: <the form's fields below>
    narration: |
      <one to four sentences, as spoken>
```

`sources` lists only the sources you drew on, each with the paths you read. Every scene that states a fact about the
subject cites where the fact comes from in `cites`; a title or a closing card that states none omits it. Write no
`fidelity` (every visual is a proxy), no `voice` and no `pad`: the series and the defaults supply them.

### 5.2 Scenes and forms

Aim for **9 to 12 scenes** and about **420 spoken words**: roughly one scene for every 15 to 20 seconds of the
estimate, at the synthetic voice's 140 words a minute. A scene holds one point. Use at least three forms, and choose
each by what the scene will finally show, not by what is easiest now: a proxy card stands in for every form alike.

| Form | Use it for | Its `visual` fields |
|---|---|---|
| `text` | A title, a section, a cited essential point | `heading`; optionally `subheading`; optionally `points`, three at most |
| `terminal-static` | A command and its output, a file's listing | `lines`, twelve at most and 64 characters each, the first usually `$ <command>` |
| `terminal-interactive` | A session that types commands and shows their output | `steps`, each `type: <command>` or `wait: <duration>` |
| `vector` | A block or graph diagram, an animated transformation | `describe`: what the diagram shows, precisely enough for someone to draw it |
| `screen-capture` | A graphical application, such as `tableaud` in a browser | `describe`: the application, the view and what it shows |
| `photograph` | A device, a place, a person | `describe` |
| `video` | Footage of a physical process, an external clip | `describe` |

This subject offers no photograph or video; leave those two forms out.

### 5.3 Narration

- Write for the ear: short sentences, one idea each, in the simple present tense and the active voice, in British
  spelling.
- Say file and command names as a person reads them aloud: "the gates file", "dot-tableaux", "tabloio record". Spell
  no punctuation, flag or path that the visual already shows.
- Keep each scene's narration to 50 words at most: the proxy card's caption strip shows four lines at a time.
- The narration expounds the visual; it does not read it out. A terminal scene's narration says what the command
  does and why it matters, not each line of its output.
- Write no `[[cue]]` markers. A cue aligns a visual event, and a proxy has none; the refinement brief adds cues with
  the visuals they align.

### 5.4 Terminal text and diagrams

Write each terminal scene's commands as the sources document them, and its output as the sources show it or as they
imply it. You need not run anything. The demonstration repository does not exist yet: invent its content where the
series thread needs it (the weather station 4e2b and the sensor board 9f31), consistently with the sources'
examples, and list each invention under "Open points" (§ 6). A later refinement replaces the text with a real run.

The proxy card draws DejaVu Sans and DejaVu Sans Mono, which hold no emoji. Where a source shows an emoji, write its
name in angle brackets, such as `<pushpin>`.

### 5.5 YAML rules

- Write each `narration` as a literal block scalar (`|`).
- Prefer block style for any list of sentences or any `describe` longer than a line.
- Inside a flow mapping or a flow sequence (`{ }` or `[ ]`), double-quote every scalar that holds a comma.
  Unquoted, `subheading: Tableaux, part 2` inside braces splits into two keys.
- Anywhere, double-quote every scalar that holds a colon followed by a space or a `#` after a space, or that starts
  with any of `` ! & * ? | > ' " % @ ` [ { `` or with `- `. Unquoted, the list item `- Date: the commit's date` becomes a
  key, and a terminal line such as `gate: mockup` becomes one too.
- Use the source ids of § 4 in `sources` and `cites`, and full 40-digit commit hashes.

## 6. Check and hand back

1. If `tudeo`, `ffmpeg` and `piper` stand on your `PATH`, run `tudeo cut pieces/t02-gates.yaml` and read its
   warnings. Fix every warning except those that name the fields `goals` and `cites`: the cut does not know them yet,
   and accepts them. If the tools are missing, say so and skip this step.
2. Reply with:
   - the completed `pieces/t02-gates.yaml`;
   - the cut's path and duration, or why you made none;
   - **Open points**: each fact you invented, each claim you could not cite, each takeaway you think the piece lands
     weakly, and each scene you would cut first if the piece runs long.

Commit nothing: the author reviews the cut first.
