# Integration of the walking skeleton (task fcb6)

This record covers the walking skeleton's `integrate` gate, on the native host (Linux Mint 22.3). Every test passes and
every measurement meets its limit, P1 as the owner amends it on 2026-12-22. The design is
[`docs/design/fcb6.md`](../design/fcb6.md).

## The assembly

- **`tudeo`** builds from `5cef2cf`. One module holds the skeleton and the neighbouring tasks' packages, so that commit
  fixes the version of each. Photograph and video scenes (d28b) stand at mockup and take no part.
- **The tools**, from `tudeo doctor`, which exits 0 with every row `ok`:

  | Tool | Version |
  |---|---|
  | Host | Linux Mint 22.3, native, amd64 |
  | ffmpeg and ffprobe | 6.1.1, with librsvg |
  | Piper | 1.9.1, voices `en_US-bryce-medium` and `en_US-ljspeech-medium` |
  | Git | 2.43.0 |
  | Graphviz | 2.43.0 |
  | VHS and ttyd | 2.0.1 and 1.7.7 |
  | Chromium | 159.0.8154.58 |
  | Emoji font | Noto Color Emoji |

## The tests

`gofmt` and `go vet ./...` report nothing. `go test -count=1 -timeout 30m ./...` passes in every package: 407 tests
and subtests pass, none fails and four skip. The four are `internal/capture`'s real-browser tests
(`TestT14PageFillsFrame`, `TestT15ServedPage`, `TestT16NoProfile`, `TestT17DarkScheme`), which need a `browser` key in
the machine configuration. With `TUDEO_CONFIG` naming a file that holds `browser: /usr/bin/chromium`, all four pass.

## Performance

Each measurement cuts a copy of `testdata/pieces/t01-plan-in-git.yaml`, ten scenes at proxy fidelity, with Piper and
`--jobs 4`, three runs each, on a Ryzen 7 2700X with 16 threads.

| # | Measurement | Limit | Design's model | Result | |
|---|---|---|---|---|---|
| P1 | A cold cut, empty cache | 40 s, amended from 30 s | about 33 s, restated from 14.2 s | 32.9, 32.1, 32.5 s | Met |
| P2 | A re-cut after one narration changes | 8 s | 4.4 s and the join | 4.5, 4.4, 4.5 s | Met |
| P3 | A re-cut with every segment cached | 3 s | the join, about 1 s | 1.2, 1.2, 1.2 s | Met |

- **P1 repeats.** An earlier set at `babb59d`, on an idle machine, takes 32.8, 32.7 and 32.5 s. The six runs exceed the
  first limit, 30 s, by 2.1 to 2.9 s, and stand at least 7.1 s inside the amended one.
- **P1 departs from the first model** and agrees with the restated one. The first, `ceil(n / 4) × 4.4 s` plus a second,
  supposes that four workers cost each scene no more than one does. Here a cold cut uses about 400 s
  of processor time in 32.7 s, about 12 of the 16 threads, and one Piper call alone uses about 9.7 s of it in 1.3 s: the
  workers compete for the processor. The reference host's 27.5 s at the implementation review departs from the first
  model too. The restated model shares the processor time over the threads in use, 400 s over 12, and these runs are
  its source.
- **P2 agrees with the model**, since it renders one scene alone.

## The series cut

The Tableaux series' first piece (`github.com/nbyoung/tableaux-tudeo` at `3452302`), cut with `pieces/` on `PATH`,
runs 149.0 s, against 149.6 s under WSL2. The cold cut takes 45.0 s. All 11 scenes render with no warning, and Chromium
serves the two screen captures. The output is H.264 at 1920×1080 and 30 fps, with AAC. A still from the middle of each
scene shows legible text on the dark ground and the emoji in colour, with no caption strip, host name, home path or
identity outside `@example.org`.

## Differences from the design

1. P1 exceeds the design's first limit, 30 s, and its first model, as above. The difference is recorded by the design's
   [amendment at integrate (2026-12-22)](../design/fcb6.md#amendment-at-integrate-2026-12-22): the limit
   becomes 40 s, and the model is restated around the processor time of synthesis and rendering.
2. The host runs Linux Mint 22.3 with ffmpeg 6.1.1, not Debian 13 with 7.1, as the design's amendment of 2026-12-21
   admits.
3. CI runs on `ubuntu-24.04`, not `ubuntu-latest` (`effc96f`), because `ubuntu-latest` carries Graphviz 14.
4. The first assembly, at `babb59d`, fails five tests of `internal/terminal`, and the series cut's `layout` scene falls
   to its proxy card: VHS 2.0.1 records one frame of a static scene, and its encode of that frame never ends under
   ffmpeg 6.1.1. `5cef2cf` makes VHS record several frames, and every test and scene passes.

## Field evaluation

The validate gate runs the design's criteria V1 to V6. The arrangement:

- **Evaluator:** the owner.
- **Site:** the native host (Linux Mint 22.3), as installed for this gate.
- **Use cases:** the Tableaux series' pieces, from t01 on.
- **Conditions:** V2 reads each cut at full size and in a half-size window, and judges cards alone, since S15 removes
  the captions. V6 needs the cut heard through, at its seams.
