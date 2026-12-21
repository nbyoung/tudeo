# Recording script: A plan that lives in Git

Piece `demo`, 7 scenes. Takes directory: `/media/demo/takes/demo`

- Save each take in the takes directory under the name shown, in any audio format that `ffprobe` reads.
- Record every take of a piece with one microphone in one quiet room.
- Leave about half a second of silence before and after the words; `tudeo` trims it and levels every take.
- A later attempt takes the next number and serves in place of the earlier one.
- Run `tudeo voice` after recording and before editing the words.
- A ▸ marks a cue, where the picture changes; a short beat there helps.

## 1. title → `title.3.<ext>`

On screen: text: A plan that lives in Git

> Most plans live elsewhere: ▸ a sheet, a tracker. Tableaux keeps it.

Words: 11, stamp 8676f42d, the synthetic voice takes 11.2 s

State: placed (`title.2.wav`), narration final

## 2. layout → `layout.2.<ext>`

On screen: terminal-static: $ tree .tableaux

> A project lives in a directory.

Words: 6, stamp 0b205bc5

State: stale (`layout.1.wav`), narration synthetic

## 3. queue → `queue.1.<ext>`

On screen: terminal-interactive: tabloio queue

> Ask what to do next.

Words: 5, stamp f3ad7d83, the synthetic voice takes 2.0 s

State: unrecorded, narration synthetic

## 4. authority → `authority.1.<ext>`

On screen: vector: A task tree with the owner at the root

> Tasks form a tree.

Words: 4, stamp 0527b5e5

State: unrecorded, narration final

## 5. pause

On screen: text: Pause

The scene has no narration.

## 6. shot → `shot.2.<ext>`

On screen: screen-capture: https://example.org/page

> Here is the page.

Words: 4, stamp 46919218

State: rebound (`shot.1.wav`), narration rendered

## 7. done → `done.2.<ext>`

On screen: text: Done

> That is all.

Words: 3, stamp f5f80c7d

State: placed (`done.1.wav`), narration rendered

