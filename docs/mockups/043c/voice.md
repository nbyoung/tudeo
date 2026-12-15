# `tudeo voice`: a mocked session

The author voices the first Tableaux piece, [`piece.yaml`](piece.yaml), over several days. Every transcript here is
written by hand: `tudeo voice` does not exist yet, and no human take exists either. The lengths come from Piper
readings of the narration, which [`captions.py`](captions.py) measures; a take's length is the synthetic length
stretched by a tenth, as a stand-in. The production workspace holds `programme.yaml`, so `tudeo` finds its root
(fcb6 D2), and the piece sits at `pieces/t01-plan-in-git.yaml`.

## 1. Where the takes go

The piece names its takes directory relative to a root that each machine's configuration states (M1). The root lies
outside every Git repository, and the author's own backup covers it (TQ7).

```console
$ grep takes pieces/t01-plan-in-git.yaml
takes: tableaux/t01-plan-in-git     # under takes_root in the configuration, outside Git (TQ7, M1)

$ cat ~/.config/tudeo/config.yaml
takes_root: ~/Takes
```

## 2. The takes the piece needs

With no argument beyond the piece, `tudeo voice` lists every scene, the take it needs, and the narration that serves
now. It creates the takes directory when it is missing.

```console
$ tudeo voice pieces/t01-plan-in-git.yaml
t01-plan-in-git: 10 scenes; takes in ~/Takes/tableaux/t01-plan-in-git (created, empty)

  #  scene        words  synthetic  take                         narration
  1  title           31      12.9s  record title.1.wav           synthetic
  2  one-history     39      16.8s  record one-history.1.wav     synthetic
  3  layout          37      15.8s  record layout.1.wav          synthetic
  4  task            32      14.5s  record task.1.wav            synthetic
  5  ladder          36      19.4s  record ladder.1.wav          synthetic
  6  authority       44      19.4s  record authority.1.wav       synthetic
  7  queue           30      12.2s  record queue.1.wav           synthetic
  8  agents          30      12.9s  record agents.1.wav          synthetic
  9  front-ends      21       8.3s  record front-ends.1.wav      synthetic
 10  close           17       5.3s  record close.1.wav           synthetic

0 of 10 takes placed; narration final in 0 of 10 scenes.
`tudeo voice --script` writes the recording script.
```

## 3. The recording script

```console
$ tudeo voice --script pieces/t01-plan-in-git.yaml
wrote cuts/t01-plan-in-git.script.md: 10 scenes, 317 words, 2 min 18 s at the synthetic pace
```

[`script.md`](script.md) shows the file (M7). The author reads it from a tablet beside the microphone and records with
whatever recorder suits: OBS Studio, Audacity, a phone. `tudeo` cares only about the files (§ 11).

## 4. The author records

Over two sessions the author records seven scenes, three of them more than once, and saves one file under a name that
matches no scene.

```console
$ ls ~/Takes/tableaux/t01-plan-in-git
authority.1.wav  ladder.1.wav   one-history.1.wav  queue.2.wav  title.1.wav  title.3.wav
close-final.wav  layout.1.flac  queue.1.wav        task.1.wav   title.2.wav
```

The piece pins `title` to its second attempt (`take: 2`), since the author prefers it to the third (M2).

## 5. Placing the takes

`tudeo voice` matches each file to its scene by name, measures it, finds the words between the leading and trailing
silence, and measures its loudness (M6). It never alters a file in the takes directory. It writes what it placed to
[`t01-plan-in-git.takes.yaml`](t01-plan-in-git.takes.yaml), beside the piece and under Git (M3).

```console
$ tudeo voice pieces/t01-plan-in-git.yaml
~/Takes/tableaux/t01-plan-in-git/close-final.wav: warning: the name matches no scene; name a take <scene>.<n>.wav or .flac

  #  scene        take               length  words between     loudness  narration
  1  title        title.2.wav         16.3s   0.71s–14.91s     -24.8 LUFS  rendered   pinned; title.3.wav unused
  2  one-history  one-history.1.wav   19.6s   0.52s–18.92s     -22.1 LUFS  rendered
  3  layout       layout.1.flac       18.9s   0.64s–18.04s     -23.5 LUFS  rendered
  4  task         task.1.wav          17.2s   0.48s–16.38s     -23.0 LUFS  rendered
  5  ladder       ladder.1.wav        23.0s   0.83s–22.23s     -25.6 LUFS  rendered
  6  authority    authority.1.wav     22.4s   0.40s–21.80s     -22.7 LUFS  rendered
  7  queue        queue.2.wav         14.9s   0.66s–14.06s     -24.1 LUFS  rendered   queue.1.wav superseded
  8  agents       -                       -                -           -   synthetic
  9  front-ends   -                       -                -           -   synthetic
 10  close        -                       -                -           -   synthetic

placed 7 takes; each plays at -16 LUFS in the cut.
wrote pieces/t01-plan-in-git.takes.yaml
narration final in 0 of 10 scenes; `tudeo voice --accept` raises a scene's narration to final.
```

## 6. The cut with takes

`tudeo cut` asks the narration source selector of fcb6 D9 for each scene's source. The selector reads the takes record
and returns a take where one serves; the take's `Synthetic` is false, so `auto` drops the burned-in caption (D14,
Q9). `queue` keeps its caption because the scene states `captions: on`. The seven scenes with a new narration key
render again; the three synthetic scenes come from the cache. Beside the MP4 the cut writes the caption files and the
transcript (M8, M9).

```console
$ tudeo cut pieces/t01-plan-in-git.yaml
 1/10 title          14.8s  rendered  take title.2.wav         no caption (auto)
 2/10 one-history    19.0s  rendered  take one-history.1.wav   no caption (auto)
 3/10 layout         18.0s  rendered  take layout.1.flac       no caption (auto)
 4/10 task           16.5s  rendered  take task.1.wav          no caption (auto)
 5/10 ladder         22.0s  rendered  take ladder.1.wav        no caption (auto)
 6/10 authority      22.0s  rendered  take authority.1.wav     no caption (auto)
 7/10 queue          14.0s  rendered  take queue.2.wav         caption (on)
 8/10 agents         13.5s  cached    synthetic                caption (auto)
 9/10 front-ends      8.9s  cached    synthetic                caption (auto)
10/10 close           7.4s  cached    synthetic                caption (auto)
cuts/t01-plan-in-git.mp4  2:36  7 rendered, 3 cached, 0 synthesised
cuts/t01-plan-in-git.srt  cuts/t01-plan-in-git.vtt  35 cues
cuts/t01-plan-in-git.transcript.md
```

[`frames.svg`](frames.svg) shows a frame of each kind: `agents` under the synthetic voice with its caption strip, and
`title` under its take without one. The samples [`t01-plan-in-git.srt`](t01-plan-in-git.srt),
[`t01-plan-in-git.vtt`](t01-plan-in-git.vtt) and [`t01-plan-in-git.transcript.md`](t01-plan-in-git.transcript.md) are
what [`captions.py`](captions.py) writes for this cut.

## 7. The narration changes after a take

At review the author shortens a phrase of `task`. The take still says the old words, so it no longer fits (M4).

```console
$ git diff --word-diff pieces/t01-plan-in-git.yaml
@@ -55,5 +55,5 @@ scenes:
      Its id is four random [-hexadecimal-]{+hex+} digits, so contributors on separate branches never collide.

$ tudeo voice pieces/t01-plan-in-git.yaml
pieces/t01-plan-in-git.yaml:58:7: warning: scene task: the narration changed after task.1.wav was placed; the synthetic voice reads it until a new take or --rebind

  #  scene        take               length  words between     loudness  narration
  ...
  4  task         task.1.wav (stale)  17.2s   0.48s–16.38s     -23.0 LUFS  synthetic  record task.2.wav
     the take says:  Its id is four random hexadecimal digits,
     the text says:  Its id is four random hex digits,
  ...

$ tudeo cut pieces/t01-plan-in-git.yaml
pieces/t01-plan-in-git.yaml:58:7: warning: scene task: stale take task.1.wav; the synthetic voice reads the scene
 4/10 task           15.1s  rendered  synthetic                caption (auto)
 ...
```

The cut stays truthful to the text: the captions and the transcript say "hex", and so does the voice. Where an edit
leaves the spoken words alone, such as a fixed comma or a moved cue, the take stays bound without any action, since the
record compares only the spoken words. Where the author keeps the take despite a change of words, `--rebind` binds it
to the new text, and the captions then differ from what the take says:

```console
$ tudeo voice --rebind task pieces/t01-plan-in-git.yaml
task: task.1.wav now stands for the edited text; its captions and transcript follow the text, not the take
```

Here the author records `task.2.wav` instead, and the next `tudeo voice` places it.

## 8. Accepting narration as final

A placed take reads as a human scratch read, rendered fidelity on the ladder of § 4.2. The author accepts a take as
final, and may accept the synthetic voice as final for a scene where it suffices (TQ4) (M5).

```console
$ tudeo voice --accept title,one-history,layout,task,ladder,authority,queue,close pieces/t01-plan-in-git.yaml
accepted 7 takes as final narration
close: accepted the synthetic voice (en_US-ljspeech-medium) as final narration
wrote pieces/t01-plan-in-git.takes.yaml
narration final in 8 of 10 scenes; agents and front-ends still read with the synthetic voice, not accepted.
```

A piece in the series' production repository passes its `implementation` gate when every scene's narration is final
(§ 15.3); this line tells the author how far the piece stands from it (cd86, 78c5).
