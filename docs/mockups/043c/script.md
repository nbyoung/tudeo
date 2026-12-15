# Recording script: A plan that lives in Git

Piece `t01-plan-in-git`, 10 scenes. Save each take in the piece's takes directory under the name shown, as WAV or FLAC, mono, 48 kHz, 24 bit. Record every take of a piece with the same microphone in the same room. Leave about half a second of silence before and after the words: `tudeo voice` trims it and levels every take to the same loudness. A later attempt takes the next number and serves in place of the earlier one.

A ▸ marks a cue, where the picture changes; a short beat there helps. The pace line gives the synthetic voice's length, a guide and not a target.

## 1. title → `title.1.wav`

On screen: A plan that lives in Git

> Most project plans live somewhere other than the work they plan: a spreadsheet, a ticket tracker, a slide. Tableaux keeps the plan in the project's own Git repository, beside the work.

Pace: 31 words, 12.9 s synthetic (144 words a minute)

## 2. one-history → `one-history.1.wav`

On screen: One repository

> The plan and the work then share one history, one set of branches and one set of identities. Git already records who did what, and when. Tableaux reads the plan from that record instead of keeping a second one.

Pace: 39 words, 16.8 s synthetic (140 words a minute)

## 3. layout → `layout.1.wav`

On screen: $ tree .tableaux

> A project lives in a dot-tableaux directory at the repository's root. A version file names the language, a gates file names the ladder every task climbs, and each task and each status is one small YAML file.

Pace: 37 words, 15.8 s synthetic (140 words a minute)

## 4. task → `task.1.wav`

On screen: $ cat .tableaux/tasks/9f31.yaml

> A task file states a title, a description and an assignee, identified by the email they commit with. Its id is four random hexadecimal digits, so contributors on separate branches never collide.

Pace: 32 words, 14.5 s synthetic (133 words a minute)

## 5. ladder → `ladder.1.wav`

On screen: The gate ladder: defined, mockup, function, design, implementation, unit, integrate, validate, release; each rung labelled with the risk it retires

> Every task climbs the same ladder of gates: defined, mockup, functional prototype, design, implementation, unit, integrate, validate and release. Each gate retires one dominant risk, from building the wrong thing to shipping something nobody can reproduce.

Pace: 36 words, 19.4 s synthetic (111 words a minute)

## 6. authority → `authority.1.wav`

On screen: A task tree: the owner at the root, assignees beneath, each authority's subtree shaded; a commit on the trunk marked as the authorisation

> Tasks form a tree. Assigning a task delegates authority over its subtree, and a commit by an authority on the trunk authorises a task. No server enforces this. Git's history is the record, and an audit reports where the files and the history disagree.

Pace: 44 words, 19.4 s synthetic (136 words a minute)

## 7. queue → `queue.1.wav`

On screen: $ tabloio queue

> Ask what to do next, and ▸ tabloio answers from the files and the history: the work ready at your junctions, the reviews you owe, and the statuses due for reaffirmation.

Pace: 30 words, 12.2 s synthetic (148 words a minute)

## 8. agents → `agents.1.wav`

On screen: People and agents

> Agents take part as people do, under their own identity, and each commit records the model that made it. A person reviews the agent's work wherever the plan says so.

Pace: 30 words, 12.9 s synthetic (140 words a minute)

## 9. front-ends → `front-ends.1.wav`

On screen: tableaud serve in a browser: the global tableau, then one task's view

> The same views appear on the command line with tabloio, in a terminal with tablotui, and in a browser with tableaud.

Pace: 21 words, 8.3 s synthetic (152 words a minute)

## 10. close → `close.1.wav`

On screen: The plan lives in Git

> The plan lives in Git, and the history is its record. Next, one task climbs the ladder.

Pace: 17 words, 5.3 s synthetic (191 words a minute)
