# A plan that lives in Git

t01-plan-in-git · 2:36 · narrated by the author, with a synthetic voice in 3 of 10 scenes

**[0:00]** Most project plans live somewhere other than the work they plan: a spreadsheet, a ticket tracker, a slide. Tableaux keeps the plan in the project's own Git repository, beside the work.

**[0:14]** The plan and the work then share one history, one set of branches and one set of identities. Git already records who did what, and when. Tableaux reads the plan from that record instead of keeping a second one.

**[0:33]** A project lives in a dot-tableaux directory at the repository's root. A version file names the language, a gates file names the ladder every task climbs, and each task and each status is one small YAML file.

**[0:51]** A task file states a title, a description and an assignee, identified by the email they commit with. Its id is four random hexadecimal digits, so contributors on separate branches never collide.

**[1:08]** Every task climbs the same ladder of gates: defined, mockup, functional prototype, design, implementation, unit, integrate, validate and release. Each gate retires one dominant risk, from building the wrong thing to shipping something nobody can reproduce.

**[1:30]** Tasks form a tree. Assigning a task delegates authority over its subtree, and a commit by an authority on the trunk authorises a task. No server enforces this. Git's history is the record, and an audit reports where the files and the history disagree.

**[1:52]** Ask what to do next, and tabloio answers from the files and the history: the work ready at your junctions, the reviews you owe, and the statuses due for reaffirmation.

**[2:06]**† Agents take part as people do, under their own identity, and each commit records the model that made it. A person reviews the agent's work wherever the plan says so.

**[2:19]**† The same views appear on the command line with tabloio, in a terminal with tablotui, and in a browser with tableaud.

**[2:28]**† The plan lives in Git, and the history is its record. Next, one task climbs the ladder.

† A synthetic voice reads this scene.

## Sources

- https://github.com/nbyoung/tableaux at `main`: README.md, SYNTAX.md
