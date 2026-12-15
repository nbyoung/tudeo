# Extraction brief (8f24): mockup

The mockup shows what the extraction brief delivers: `tudeo brief extract` reads a piece's stub, its series and its
programme, and writes a brief that leads an agent from the subject's artefacts to the piece's YAML, every visual at
proxy fidelity, ready for `tudeo cut`. It follows one real case through: the second piece of the Tableaux series,
"One task climbs the ladder", extracted from the public Tableaux repositories under `github.com/nbyoung`
([DESCRIPTION.md § 14](../../DESCRIPTION.md#14-subject-projects)). It puts the brief's trade-offs before the owner.
It is scaffolding: the project does not maintain it after the gate, it claims nothing about feasibility, and the
decisions it provokes live in the task's design.

## What it holds

- [`workspace/`](workspace): the inputs, as the author writes them in a production workspace.
  - [`programme.yaml`](workspace/programme.yaml): the five Tableaux repositories as sources, by id and URL.
  - [`series/tableaux-technical.yaml`](workspace/series/tableaux-technical.yaml): the series, with its `audience`
    and `thread`, the series-level half of the author's goals.
  - [`pieces/t02-gates.yaml`](workspace/pieces/t02-gates.yaml): the stub of the piece: title, estimate and a `goals`
    block of aim, takeaways, what to show, what to avoid and where to read.
  - [`pieces/t03-roles.yaml`](workspace/pieces/t03-roles.yaml): the next piece's stub, whose aim the brief quotes.
    The previous piece, `t01-plan-in-git`, is the walking skeleton's mockup piece,
    [`docs/mockups/fcb6/piece.yaml`](../fcb6/piece.yaml).
- [`transcript.txt`](transcript.txt): the author's session: the command's invocation and its report, two variants,
  the agent's cut and its reply. The `tudeo brief extract` lines are drawn; the `tudeo cut` lines are the walking
  skeleton's real output.
- [`brief.md`](brief.md): the brief the command writes for `t02-gates`, in full.
- [`t02-gates.yaml`](t02-gates.yaml): the piece an agent returns: the stub completed with `sources` and eleven
  scenes in five forms. The mockup's author wrote it by following the brief against the sources at the pinned
  commits, so it samples what the brief yields; its script belongs to the series (`cd86`), and the review judges
  the brief, not the script.
- [`flow.svg`](flow.svg): the inputs, the command, the agent, the piece and the cut, with each neighbouring task at
  the interface it meets.

## Regenerating the cut

The scratch cut stays outside Git. From a clone of `main`:

```sh
go build -o tudeo ./cmd/tudeo
ws=$(mktemp -d)
cp -r docs/mockups/8f24/workspace/. "$ws"
cp docs/mockups/8f24/t02-gates.yaml "$ws/pieces/"
cp docs/mockups/fcb6/piece.yaml "$ws/pieces/t01-plan-in-git.yaml"
(cd "$ws" && "$OLDPWD/tudeo" cut pieces/t02-gates.yaml)    # writes $ws/cuts/t02-gates.mp4
```

`tudeo` needs `ffmpeg` and Piper as [`docs/function/fcb6.md`](../../function/fcb6.md) describes.

## What it shows

**The inputs.** The author writes one stub per piece. Its `goals` state the aim, two to four takeaways a viewer can
repeat, what to show, what to avoid, and where in the sources to start reading. The series file states the audience
and the series' thread once for every piece. The programme file already names the sources. The command reads all
three, plus the neighbouring pieces' files.

**The command.** `tudeo brief extract pieces/t02-gates.yaml` writes the brief to standard output, as
`tabloio queue --brief` does, and a short report to standard error. It pins each source at its trunk's tip with
`git ls-remote`, so the brief names one commit per source and the agent reads and cites exactly that. A stub that
already holds scenes stops the command: revising a piece belongs to the refinement brief, outside this task.

**The brief.** Six sections, 191 lines: the task; the author's goals; the series, with the previous piece's narration
and the next piece's aim; the pinned sources and where to start reading; what to write (the shape, a scene and word
budget, the seven forms and each proxy's fields, narration for the ear, invented terminal text, the YAML rules); and
what to hand back. The brief leaves to the agent what the piece says: which facts to select, the scene order, each
scene's form and every word of the narration. It fixes the piece's frame: the goals, the commits, the fields, and the
limits a proxy card sets.

**The piece.** Eleven scenes in five forms (text, vector, terminal-static, terminal-interactive, screen-capture), 380
spoken words, cut by the walking skeleton to 2 minutes 49 seconds against a 3-minute estimate. Nine of the eleven
scenes cite a section of a source; the title and the closing card cite nothing.

**Findings from the first cut.** Writing and cutting the sample turned up what the brief must state:

1. The skeleton warns of `goals` once and of `cites` once per scene: ten warnings on a clean piece, until the
   languages task (`6d63`) adds the fields to the schema (M2, M3). The brief tells the agent to leave those warnings.
2. A five-sentence narration overflowed the caption strip, and a 71-character terminal line touched the card's edge.
   The design of the walking skeleton pages long captions and measures text (fcb6 D5, D6), so neither breaks a cut
   there; the brief still asks for 50 words a scene and 64-character lines, since a proxy card reads better within
   them. The proxy font holds no emoji, so the brief asks for an emoji's name in angle brackets (the gate symbols).
3. Plain YAML scalars bit in two ways: a comma inside braces (`subheading: "Tableaux, part 2"`, assumption A8 of
   [`docs/design/fcb6.md`](../../design/fcb6.md)), and a colon followed by a space, which turns a list item or a
   flow value into a key (`"Date: the deciding commit's author date"`, `"Next: who may do what"`, and every terminal
   line of a YAML file). The brief states both quoting rules, with the comma as its first example.
4. Reading at the pinned commit corrected a fact: the first piece names `tableaud` at `localhost:8080`, and
   `tableaud`'s README at `77580a8` serves at `127.0.0.1:8642`. The audit (`3fac`) compares claims against the same
   commits.
5. The agent's open points carry the inventions a demonstration repository would otherwise settle: the weather
   station's other children and every status the piece shows (M6).

**The neighbours.** The piece schema (`6d63`) owns every field the brief introduces: `goals` on the piece,
`audience` and `thread` on the series, `cites` on the scene. The walking skeleton (`fcb6`) cuts the piece and sets
the proxy's limits; the brief writes nothing its renderer seam (D1) or captions setting (D14) does not already read.
The audit (`3fac`) takes the pinned commits as its baseline and `cites` as its map from claims to sources. The visual
motifs (`a214`) give the brief nothing, since a proxy takes no theme. The two series (`cd86`, `78c5`) use the brief
once it reaches function; OKOS's sources include its published site, a source with no commit to pin (M1).

## Trade-offs for review

Each trade-off states a recommendation. The owner settles or defers each one.

| # | Trade-off | Options | Recommendation |
|---|---|---|---|
| M1 | How the brief carries the sources | (a) pointers: each source's URL, its pinned commit and the author's `read` list, and the agent reads the sources itself; (b) inline: `tudeo` copies the `read` sections' text at the commit into the brief; (c) pointers, plus the `read` sections inline up to a size limit | (a): the brief stays near 190 lines whatever the subject, and an agent in a coding session reads Git readily. A source with no commit, such as a published site (`78c5`), appears as its URL and the date `tudeo` read it |
| M2 | How scenes cite their sources | (a) the piece-level `sources` alone (§ 9; fcb6 A7); (b) those, plus a scene-level `cites` list of `source:path#anchor`; (c) a YAML comment on each scene | (b): the author's review and the audit (`3fac`) both need to know where each scene's claims come from. `6d63` adds the field; until then the cut warns once per scene |
| M3 | Where the author's goals live | (a) a `goals` block in the piece's stub, which the agent completes and keeps; (b) a separate goals file that the piece never holds; (c) command-line flags and free text | (a): one file holds the whole input, and the goals stay beside the scenes for the review, refinement and audit briefs. `6d63` adds `goals` to the piece schema |
| M4 | How much of the series the brief carries | (a) the audience, the thread, and each piece's title and aim; (b) those, plus the previous piece's full narration; (c) those, plus every earlier piece's narration | (b): the seam between pieces reads as one series (t01 ends "Next, one task climbs the ladder"), and a long series does not grow the brief |
| M5 | How big a piece the brief aims for | (a) a budget from the estimate: 9 to 12 scenes for 3 minutes, about 140 words a minute, 50 words a scene at most, three forms at least; (b) the estimate alone, judged by the agent; (c) counts the author states in `goals` | (a) as guidance, not a rule: the sample lands at 11 scenes and 2 minutes 49 seconds. A goal may override it |
| M6 | Terminal text at extraction | (a) commands as the sources document them, output as they imply it, the demonstration repository's content invented and each invention listed; (b) the agent runs the commands in a demonstration repository and pastes the real output; (c) commands only, until refinement | (a): no demonstration repository exists yet (`cd86` builds it), and the terminal task (`082b`) replaces the text with a real run at sketch fidelity. The open points flag what the scratch cut may show wrongly |
| M7 | Cues at extraction | (a) none: the refinement brief adds them with the visuals they align; (b) the agent places a cue wherever it foresees a visual event | (a): a proxy has no visual event, and a cue there only shows as its `[[name]]` marker in the caption (M3 of fcb6) |
| M8 | Who owns the prompt | (a) the prompt is embedded in `tudeo` and versioned (`extract/1`); the workspace supplies only the goals; (b) a template file in the workspace that the author edits and `tudeo` fills; (c) the embedded prompt, plus an optional workspace file of house rules appended to it | (a): one prompt improves for every programme, the goals carry what differs, and the brief's header names the prompt that made a piece. Add (c) when a programme needs house rules |
| M9 | What the agent does before it hands back | (a) return the YAML alone, and the author cuts; (b) cut the piece where `tudeo`, `ffmpeg` and Piper stand, fix the warnings, and return the cut's path, its duration and the open points; (c) (b), plus `tudeo check` once `6d63` delivers it | (b) now and (c) later: a cut costs minutes and catches what the author would otherwise meet first, such as A8's comma, and the open points tell the author where to look |
