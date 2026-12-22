# Integration of the content audit (task 3fac)

This record covers the content audit's `integrate` gate, on the native host (Linux Mint 22.3). Every test passes and
every measurement meets its limit. The design is [`docs/design/3fac.md`](../design/3fac.md).

## The assembly

- **`tudeo`** builds from `cb59082`, in a clean detached worktree. One module holds every task's package, so that commit
  fixes the version of each neighbouring component. Photograph and video scenes (d28b) stand at mockup and take no part.
- **The workspace** is `github.com/nbyoung/tableaux-tudeo` at `3452302`, a fresh clone.
- **The configuration** is a file that holds `browser: /usr/bin/chromium`, named by `TUDEO_CONFIG`; the host's own
  `~/.config/tudeo` stays untouched.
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

`go test ./...` at `cb59082` on this host, with Chromium configured, passes: 424 tests and subtests pass, none fails or
skips. That run precedes this gate, at the same commit. `go test -count=1 -v ./internal/audit`, run again at this gate,
passes all 19 tests and subtests and skips none. The design names no test beyond the suite.

## Performance

Each measurement runs alone, on a Ryzen 7 2700X with 16 threads, after the one-minute load falls to 2 or less. The
owner's desktop session runs beside them. The mirrors are warm, and every command runs with `--offline` or needs no
fetch.

| # | Measurement | Limit | Result, three runs | |
|---|---|---|---|---|
| P1 | `tudeo audit --offline` of the first piece | 2 s | 0.16, 0.16, 0.16 s | Met |
| P2 | `tudeo audit --status --offline` of 20 recorded pieces | 2 s | 1.80, 1.84, 1.74 s | Met |
| P3 | `--record` of 20 new findings and 20 answers over a record of 20 | 1 s | 0.15, 0.15, 0.16 s | Met |

- **P1** composes a brief of about 335 lines. The first piece now cites three sources and four paths, not the two
  sources and five paths of the design.
- **P2's workspace** holds 20 copies of the first piece, each with a record of 20 findings that a script writes. It
  takes about 0.09 s a piece and leaves a margin of 0.16 s at 20 pieces; a larger series exceeds 2 s in proportion.
- **P3** records a heavier case than the design names: 40 findings in the result. Every finding cites three lines of one
  source.

## The series cut

`tudeo cut pieces/t01-plan-in-git.yaml --jobs 4`, with `pieces/` on `PATH` and an empty cache, runs 149.1 s and takes
47.1 s of wall time. All 11 scenes render with no warning: text, static and interactive terminal, vector and
screen-capture scenes. A still from the middle of each scene shows legible text on the dark ground and the emoji in
colour, with no caption strip, host name, home path or identity outside `@example.org`.

`tudeo audit` composes from the same workspace: the brief, the findings template and the three sources' files.

## Differences from the design

1. The host runs Linux Mint 22.3 with ffmpeg 6.1.1, not Debian 13 with 7.1.5, the designs' reference host, as the owner
   accepts on 2026-12-21.
2. P1 and P2 measure the first piece as it stands, with three sources and four paths, as above.

## Field evaluation

The validate gate runs the design's criteria V1 to V6. The arrangement:

- **Evaluator:** the owner.
- **Site:** the native host (Linux Mint 22.3), as installed for this gate.
- **Use cases:** the Tableaux series' production workspace (cd86), from t01 on, over at least two audits of the first
  piece with edits and source commits between them.
- **Conditions:** An agent session beside the workspace writes each findings file from the brief's path alone. V6 runs
  without a network.
