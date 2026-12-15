# Narration takes (043c): mockup

The mockup shows `tudeo voice` as the author meets it: the list of takes a piece needs, a recording script with
guidance per scene, the placement of recorded takes in place of the synthetic voice, and the caption files and the
transcript that every cut writes from the narration text. It puts the task's trade-offs before the owner for
deliberation. It is scaffolding: the project does not maintain it after the gate, it claims nothing about feasibility,
and the decisions it provokes live in the task's design and in the [description](../../DESCRIPTION.md).

## What it holds

- [`voice.md`](voice.md): a mocked session in eight steps, from an empty takes directory to narration accepted as
  final, with every command's output written by hand.
- [`piece.yaml`](piece.yaml): the walking skeleton's test piece with the fields this task adds: the piece's `takes`
  directory, `captions` at piece and scene level (fcb6 D14), and a scene's `take` pin.
- [`t01-plan-in-git.takes.yaml`](t01-plan-in-git.takes.yaml): the record `tudeo voice` writes beside the piece, as it
  stands at the end of the session.
- [`script.md`](script.md): the recording script, which `tudeo voice --script` would write to
  `cuts/<piece>.script.md`.
- [`t01-plan-in-git.srt`](t01-plan-in-git.srt), [`t01-plan-in-git.vtt`](t01-plan-in-git.vtt) and
  [`t01-plan-in-git.transcript.md`](t01-plan-in-git.transcript.md): the caption files and the transcript of the cut in
  step 6 of the session, with takes in seven scenes and the synthetic voice in three.
- [`frames.svg`](frames.svg): three proxy frames at the walking skeleton's geometry, one for each outcome of the
  captions setting. The dashed outline in the middle frame annotates the sketch; a cut draws nothing there.
- [`flow.svg`](flow.svg), drawn from [`flow.dot`](flow.dot): where the takes, the record and the outputs live, and how a
  take reaches a cut through the narration source seam.
- [`captions.py`](captions.py): a throwaway Python script that measures each scene's synthetic narration with Piper,
  stretches the seven recorded scenes by a tenth as a stand-in for a human pace, lays the scenes out by the hold rule
  (fcb6 D6), and writes the caption files, the transcript and the recording script.

## Running it

```sh
venv/bin/python docs/mockups/043c/captions.py docs/mockups/043c/piece.yaml <outdir> --piper venv/bin/piper
dot -Tsvg docs/mockups/043c/flow.dot -o docs/mockups/043c/flow.svg
```

The voices come from `~/.local/share/piper-voices` (`--voices` overrides it), and `ffprobe` stands on the `PATH`. The
script writes only text; it keeps no audio, and no media enters Git. Piper's lengths vary by a few hundredths of a
second between runs, so a second run moves the caption times slightly.

## What it shows

### The author's loop

`tudeo voice <piece>` both lists and places: it shows each scene's words, its synthetic length and the file name a take
needs, matches the files it finds in the takes directory to scenes, and reports what serves each scene now
([`voice.md`](voice.md), steps 2 and 5). The author records with any recorder (§ 11), runs `tudeo voice` again, and cuts.
Three options complete the command: `--script` writes the recording script, `--accept` raises a scene's narration to
final, and `--rebind` keeps a take after its words change.

### Where the takes live

The piece names its takes directory (TQ7) relative to a `takes_root` that each machine's configuration states, so the
public production repository names no machine's layout. Under WSL2 the root may sit on the Windows side, where a Windows
recorder saves straight into it (6e8c). `tudeo voice` reads the takes and never alters them; the trimmed and levelled
audio lives in the narration cache under `cuts/.cache/` (fcb6 D8).

### The seams of the walking skeleton

The take meets the accepted design where fcb6 left room for it ([`flow.svg`](flow.svg)):

- **The narration source (D7, A5).** A take is a `narrate.Source`. Its `Key` hashes the take file's content, the span
  between its leading and trailing silence, and the loudness target, but not the text; its `Audio` writes the trimmed,
  levelled WAV; its `Synthetic` returns false.
- **The source selector (D9).** The selector that 043c puts in place of fcb6's reads the takes record. It returns the
  take where one is bound to the scene's current spoken words, and `Synth` otherwise. The seam passes it the piece,
  the scene and the text, which suffices to find the record's entry and compare the words. It returns no warning,
  though, and a stale or missing take ought to warn (D12). M4 raises this.
- **The hold and the caption pages (D6).** A take's trimmed length is the narration's length, so the scene holds for
  the take plus the pad, and burned-in caption pages time themselves by word position over the take (TQ5).
- **The captions setting (D14, Q9).** Under `auto`, a scene with a take shows no burned-in caption, and a scene still
  under the synthetic voice keeps its caption. A scene or piece that states `on` keeps the caption under a take
  (`queue` in the sample, whose command names read better than they sound). In a cut that mixes takes and synthetic
  scenes, the strip comes and goes scene by scene ([`frames.svg`](frames.svg)); a producer who dislikes that states
  `on` or `off` for the piece.
- **Caption files and transcript (A5).** Both derive from the narration text, never from what a take says, and the cut
  writes them whatever the captions setting says.

### Caption files and transcript

Every cut writes `<piece>.srt`, `<piece>.vtt` and `<piece>.transcript.md` beside the MP4, since the times follow the
cut's holds. A cue holds at most two lines of 42 characters, cut at a sentence's end where it fits and else at a comma
or a colon past half way, and its time follows its word position within the scene. The files omit cue markers. The
WebVTT file names each cue after its scene (`title-1`, `queue-2`), so a cue leads back to the YAML. The transcript
gives one paragraph per scene with its start time, marks the scenes the synthetic voice reads, and lists the sources.

### Neighbouring tasks

| Task | What it meets |
|---|---|
| fcb6, walking skeleton | The narration source and its selector (D7, D9, A5), the hold (D6), the captions setting (D14) and the narration cache (D8) |
| 6d63, Tudeo languages | Three new fields for its schemas: the piece's `takes`, the scene's `take`, and the takes record's own shape; `tudeo check` validates them |
| a214, visual motifs | The style of a caption burned over a visual above proxy fidelity (A9); the strip stays D4's until then |
| cd86, 78c5, the two series | A piece passes its `implementation` gate when every scene's narration is final (§ 15.3); `tudeo voice` counts the final scenes for the author |
| 6e8c, platform support | A takes root on the Windows side under WSL2; recording within `tudeo` (M7, option c) would rest on WSLg's audio |
| 3fac, content audit | Nothing: the audit reads the narration text, which the takes never change |

## Trade-offs for review

Each trade-off states a recommendation. The owner settles or defers each one.

| # | Trade-off | Options | Recommendation |
|---|---|---|---|
| M1 | Where the takes directory resolves | (a) the piece's `takes` is a path under a `takes_root` that each machine's configuration states, with `~` or an absolute path taken as written; (b) the piece states a literal path, `~` expanded; (c) no field by default: `<takes_root>/<programme>/<piece>`, with the field overriding it | (a): the public repository names no machine's layout, a second machine or a Windows-side recorder sets its own root, and the piece still names its directory (TQ7) |
| M2 | Matching takes to scenes, and retakes | (a) by file name, `<scene>.<n>.wav` or `.flac`; the highest `n` serves, and a scene's `take: n` pins an earlier attempt; (b) each scene names its file in the YAML; (c) one file, `<scene>.wav`, which a new attempt overwrites | (a): recording needs no YAML edit and earlier attempts survive; `tudeo voice` warns of a file that matches no scene, such as one left behind when a scene's id changes |
| M3 | What records which take serves | (a) a `<piece>.takes.yaml` that `tudeo voice` writes beside the piece, in Git, holding each take's digest, the digest of the words it stands for, its span, its loudness and its fidelity; (b) the same record in the takes directory, outside Git; (c) no record: every cut matches files afresh | (a): Git's history shows which take each cut used and when each scene's narration became final, which § 15.3 needs; `tudeo` writes the file, so it adds no ceremony for the author (§ 13) |
| M4 | A take that no longer fits: its words changed, its file changed or vanished, or the takes root is absent | (a) the synthetic voice reads the scene, with a warning, until a new take or `--rebind`; (b) the take stays, with a warning; (c) the cut stops | (a): the voice never contradicts the text or the captions unannounced, and a cut on a machine without the takes still succeeds (V5). The comparison ignores case, punctuation and cue markers, so a fixed comma or a moved cue keeps the take. D9's selector needs a way to return warnings, which the 043c design adds |
| M5 | When narration counts as final | (a) a placed take reads as a scratch read, rendered fidelity; `--accept` raises it to final, and accepts the synthetic voice as final for a scene (TQ4), in the takes record; (b) every placed take is final at once, and a scene field marks synthetic narration final; (c) `tudeo` records no narration fidelity, and the piece's gate alone says so | (a): it follows the ladder of § 4.2, and it gives the piece's `implementation` gate a count to read (cd86, 78c5); an edit to the words withdraws the acceptance |
| M6 | Trimming and levelling | (a) automatic for takes: trim to the words, level to -16 LUFS integrated, in the narration cache, the take file untouched; (b) none: the author trims and levels in the recorder; (c) as (a), and every narration, synthetic included, levelled in the segment encode | (a): the synthetic voices measure -16.4 and -17.8 LUFS on one sentence each, close to the target, while an untreated take often sits near -24; adopt (c) only if review hears a jump between synthetic and recorded scenes, since it changes fcb6's segment encode and key |
| M7 | The recording guidance | (a) a recording script per piece: each scene's file name, what shows on screen, the words with each cue marked as a beat, and the synthetic pace as a guide; (b) the terminal list alone; (c) a prompter, `tudeo voice --record`, that shows one scene at a time and records it | (a) now and (c) deferred: any recorder serves (§ 11), and recording within `tudeo` under WSL2 rests on WSLg's audio (6e8c) |
| M8 | The caption files | (a) SRT and WebVTT beside every cut, cues of at most two lines of 42 characters, sentence by sentence, timed by word position; (b) one format only: SRT for reach, or WebVTT with scene-named cues; (c) cues as the burned-in pages of D6, four lines of 1800 pixels | (a): each format costs a few lines, hosts accept one or the other, and two short lines follow subtitle convention, where D6's pages suit a full-width strip rather than a player's overlay |
| M9 | The transcript | (a) Markdown: the title, one paragraph per scene with its start time, a mark on scenes the synthetic voice reads, and the sources; (b) plain paragraphs with no times or marks; (c) every caption cue with its time | (a): a reader can jump to a scene, a listener learns where the voice is synthetic, and the sources travel with the text; (c) duplicates the caption files |

The piece's script and the takes' lengths are samples: the script belongs to the Tableaux series (`cd86`), and no human
take exists yet. The review judges `tudeo voice` and its outputs, not the narration.
