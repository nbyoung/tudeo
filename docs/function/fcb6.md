# Functional prototype of `tudeo cut` (task fcb6)

This record covers the walking skeleton's `function` gate. The prototype turns a piece's YAML into a scratch cut and
demonstrates the rulings M1 to M9 in [`docs/DESCRIPTION.md`](../DESCRIPTION.md) § 16. The design need not grow from
this code.

## Technology choices

- **Language and layout.** Go 1.27, module `github.com/nbyoung/tudeo`. The executable is `cmd/tudeo`. The packages are
  `internal/piece` (parsing, resolution, cue handling), `internal/config` (configuration) and `internal/cut` (proxy
  card, cache, ffmpeg).
- **Dependencies.** `gopkg.in/yaml.v3` v3.0.1 and the standard library. The code uses no cgo.
- **YAML.** The parser decodes the piece into generic maps and compares each key with the known set at piece, scene and
  visual level. A key outside the set produces a warning on stderr, and the cut continues (M8). The known set holds
  the § 9 minimum, the sketch's `title`, `series`, `estimate`, `sources` and `fidelity` (accepted without effect), and
  the sketch's visual `source` field.
- **ffmpeg.** `tudeo` shells out to `ffmpeg` and `ffprobe`. For each scene it feeds a `lavfi` `color` source and the
  synthesised WAV into one ffmpeg call. A `drawbox` makes the caption strip, and four `drawtext` filters draw the
  header, the card body and the caption (all with `textfile=` and `expansion=none`, so the text needs no escaping).
  `apad` pads the audio, `-t` fixes the hold, and the output is H.264 (`libx264`, `veryfast`, yuv420p) with AAC at
  48 kHz stereo (M5). `ffmpeg -f concat -c copy` joins the cached segments.
- **Proxy card (M1, M3).** The card body follows the mockup's `card_text` per form. The strip occupies the bottom
  260 pixels and holds the narration, wrapped at 88 characters, with each cue as its literal `[[name]]` marker. A small
  header reads `n/total · id · form · proxy`. The synthesiser receives the narration with cue markers removed and
  whitespace collapsed.
- **Hold and pad (M2).** The hold is the WAV's duration plus the pad. The pad comes from the scene, then the piece,
  then the 0.6 s default, and parses with `time.ParseDuration` (`0.6s`, `2s`).
- **Voice (M7).** The voice comes from the scene, then the piece, then `default_voice` in the configuration. The series
  level waits for series files.
- **Synthesiser (M6).** The configuration file is YAML at `$TUDEO_CONFIG`, else `$XDG_CONFIG_HOME/tudeo/config.yaml`,
  else `~/.config/tudeo/config.yaml`; a missing file means the defaults. Its keys are:

  | Key | Default |
  |---|---|
  | `synth` | `piper -m {voices_dir}/{voice}.onnx -f {out}` |
  | `voices_dir` | `~/.local/share/piper-voices` |
  | `default_voice` | `en_US-bryce-medium` |

  `synth` is a shell command template that `tudeo` runs with `sh -c`. The placeholders `{voice}`, `{voices_dir}` and
  `{out}` are replaced by single-quoted values; the command reads the text on stdin and writes the WAV to `{out}`.
- **Cache (M4).** Each scene's segment lives at `<out>/.cache/<key>.mp4`, with `<out>` defaulting to `cuts/` (M9). The
  key is the first 16 hex digits of the SHA-256 of a JSON document holding: the cache-format version (`CacheVersion`,
  now 1), the scene's whole YAML content, the scene's position and the scene count (the header shows them), the
  resolved voice, the resolved pad, the output-format string, the synthesiser template and the voices directory.
  `--fresh` re-renders every scene and overwrites the entries. The final MP4 is `<out>/<piece>.mp4`. `cuts/` is in
  `.gitignore`.
- **Fonts.** DejaVu Sans and DejaVu Sans Mono sit at fixed paths under `/usr/share/fonts/truetype/dejavu/`.

## Running it

```sh
go build -o tudeo ./cmd/tudeo
./tudeo cut testdata/pieces/t01-plan-in-git.yaml            # writes cuts/t01-plan-in-git.mp4
./tudeo cut testdata/pieces/t01-plan-in-git.yaml --fresh    # ignores the cache
./tudeo cut testdata/pieces/t01-plan-in-git.yaml --out DIR  # writes DIR/ and DIR/.cache/
```

With `piper` off PATH, point the template at it:

```yaml
# ~/.config/tudeo/config.yaml
synth: /path/to/venv/bin/piper -m {voices_dir}/{voice}.onnx -f {out}
```

`go test ./...` runs the unit tests and an end-to-end test that uses `testdata/fake-synth.sh` in place of Piper (the
test skips without ffmpeg). CI (`.github/workflows/ci.yml`) runs `go vet` and `go test` on ubuntu-latest.

## Demonstration

Environment: Debian 13 under WSL2, Go 1.27.1, Piper from `/home/nbyoung/Projects/Tudeo/venv/bin/piper`, voices
`en_US-bryce-medium` (piece) and `en_US-ljspeech-medium` (the `close` scene). The test piece has ten scenes, a
piece-level voice and pad, and on `close` a scene-level voice and a `2s` pad. The cut sits outside Git at
`/home/nbyoung/Projects/Tudeo/cuts/fcb6-function/out/t01-plan-in-git.mp4`.

| Run | Result |
|---|---|
| Full cut (empty cache) | 145.6 s of video in 44.2 s (ten scenes rendered) |
| Re-cut after editing one scene's narration (scratch copy) | 5.1 s: one scene rendered, nine cached |
| `--fresh` re-cut | 45.0 s: ten scenes rendered |

`ffprobe` reports one H.264 video stream at 1920×1080, yuv420p, 30/1 fps, and one AAC audio stream at 48000 Hz with
two channels. The scene holds range from 7.4 s (`close`, which includes its 2 s pad) to 20.3 s (`ladder`).

Frames extracted at 3 s (`title`) and 110 s (`queue`) show the header in grey at top left, the card centred in the
area above the strip (the heading and subheading in DejaVu Sans; the typed command and the placeholder line in DejaVu
Sans Mono) and the caption strip in three wrapped lines. The `queue` caption reads "Ask what to do next, and [[queue]]
tabloio answers ..." with the marker literal and legible, and the narration did not speak it. All text is legible at
full size.

One finding: the mockup's piece wrote `subheading: Tableaux, part 1` inside a flow mapping, where the comma splits the
value. The unknown-field warning exposed this on the first cut, and the test piece quotes the value.

## Unknowns left for the design gate

1. **Workspace discovery.** The current directory stands as the workspace, and `cuts/` resolves against it. There is no
   `tudeo init` and no search for a programme root.
2. **Font discovery.** The paths of DejaVu Sans and Sans Mono are fixed. The design decides how to find fonts, which
   fonts to require, and what to do when they are missing.
3. **Caption wrapping and overflow.** The strip wraps at 88 characters and never truncates or shrinks. A long
   narration overflows the 260-pixel strip. Long lines in `terminal-static` and long headings are not wrapped either.
4. **Series-level voice.** Resolution stops at the piece. The series level arrives with series files.
5. **`tudeo doctor` and the template.** Nothing checks that the template runs, that the voice exists, or that the
   synthesiser writes a WAV before a cut. A failure surfaces as an error during the first scene.
6. **Cache eviction.** Entries accumulate under `cuts/.cache/`, and nothing removes the stale ones. Deleting `cuts/`
   resets them. The key also includes the scene's position, so reordering scenes re-renders the moved ones.
7. **Cache-key scope.** The key hashes the scene's whole YAML, including fields that do not affect the output
   (`fidelity`). The design decides which fields count, and how a font or ffmpeg version enters the key.
8. **Template quoting and portability.** The template runs under `sh -c`. The design decides whether a template needs a
   non-shell form, and how Windows-side or remote synthesisers fit.
9. **Concatenation seams.** The segments join with stream copy. The prototype checks the total duration only, not
   audio continuity at the seams.
10. **Visual fields.** The known set is a union across forms, so a field legal for one form does not warn in another.
    A `steps` entry's `wait` is accepted and ignored at proxy fidelity, and any other step key passes unchecked.
    Schemas belong to `tudeo check`.
11. **Error handling.** Malformed YAML, a missing voice, a failed ffmpeg call and a non-WAV output receive one error
    line each and no recovery. Pads reject non-durations; the design defines the rest.
12. **Performance.** Rendering takes about 4.4 s per scene (mostly the Piper start-up and `libx264` at 1920×1080).
    The design decides whether to render scenes concurrently.
13. **Environments.** Only Debian 13 under WSL2 ran the demonstration; CI on ubuntu-latest covers the end-to-end test.
