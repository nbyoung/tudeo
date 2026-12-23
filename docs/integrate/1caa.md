# Integration of the refinement brief (task 1caa)

This record covers the refinement brief's `integrate` gate, on the native host (Linux Mint 22.3). Every test passes,
both limits hold, and the brief's hand-back commands write the three stills under ffmpeg 6.1.1. The design is
[`docs/design/1caa.md`](../design/1caa.md).

## The assembly

- **`tudeo`** builds from `7c6bf91`, in a clean detached worktree. One module holds every task's package, so that commit
  fixes the version of each neighbouring component. Photograph and video scenes (d28b) stand at mockup and take no part.
- **The workspace** is `github.com/nbyoung/tableaux-tudeo` at `3452302`, a fresh clone, with
  `docs/mockups/1caa/t02-passes-gates.yaml` added to its `pieces/` and never pushed.
- **The configuration** is a file that holds `browser: /usr/bin/chromium`, named by `TUDEO_CONFIG`; the host's own
  `~/.config/tudeo` stays untouched.
- **The tools**, from `tudeo doctor`, which exits 0 with every row `ok`:

  | Tool | Version |
  |---|---|
  | Host | Linux Mint 22.3, amd64, native |
  | ffmpeg and ffprobe | 6.1.1 |
  | Synthesiser | Piper 1.9.1, voices `en_US-bryce-medium` and `en_US-ljspeech-medium` |
  | SVG decoder | librsvg |
  | Graphviz `dot` | 2.43.0 |
  | VHS | 2.0.1 |
  | Emoji font | Noto Color Emoji |
  | Browser | Chromium 159.0.8154.58 |
  | Git | 2.43.0 |
  | OBS Studio | 30.0.2.1 |

## The tests

`go test -count=1 -v -timeout 30m ./...` at `7c6bf91` on this host, with Chromium configured, passes: 452 tests and
subtests pass, none fails or skips, in 187 s. T13 and T14, the hand-back's stills and the round trip, are among them.

## Performance

Each run is one fresh process, at a one-minute load of 2 or less, on a Ryzen 7 2700X with 16 threads, with the owner's
desktop session beside it. `pieces/` stands on `PATH`. The design names "the Tableaux piece": t01
(`pieces/t01-plan-in-git.yaml`) holds scenes of all five covered forms, and t02, added for this gate, holds four, with
no screen capture. Both have 11 scenes.

| # | Measurement | Limit | Design's model | Result, three runs | |
|---|---|---|---|---|---|
| P1 | The listing of t01 | 2 s | well under a second | 0.36, 0.35, 0.37 s | Met |
| P1 | The listing of t02 | 2 s | well under a second | 0.30, 0.28, 0.32 s | Met |
| P2 | The brief of all 11 scenes of t01, five form sections | 2 s | well under a second | 0.40, 0.42, 0.40 s | Met |
| P2 | The brief of all 11 scenes of t02, four form sections | 2 s | well under a second | 0.36, 0.37, 0.39 s | Met |

The model states its figure for the reference host; the native host agrees with it.

## The hand-back

In a fresh copy of the workspace with t02, `tudeo brief refine` composes the brief for `gate-row`, `risk` and `record`,
and its standard output equals `brief.md`. `tudeo cut` cuts the piece as it stands. The brief's `sh` block, taken from
section 7 and run by `sh` from the workspace's root, then exits 0, writes `cut.log` and writes `gate-row.png`,
`risk.png` and `record.png`, each under its own id in `cuts/refine/t02-passes-gates/` and each 1920×1080. No agent
revises the piece: this proves the commands on this host, not the prompt. A look at each still finds:

- `gate-row`: the proxy card with the scene's `describe`, since the piece names `diagrams/gate-row.dot`, which no round
  has written. The cut warns so, for `gate-row` and for `roll-up`.
- `risk`: the proxy card with the heading and its three points, the fidelity the piece requests.
- `record`: the session at rendered fidelity, with both typed commands and their output under the sample identity, and
  no setup output.

## Evidence

The native host keeps the outputs under `cuts/native-integrate/wave11/`: `test.txt`, the timings and briefs in `perf/`,
the hand-back's script and outputs in `hand-block*`, and its workspace in `ws-hand/`.

## Differences from the design

None. The host's ffmpeg 6.1.1 stands in the design's "Execution environments", and the design's "Notes at
implementation" already record `refine/3` and `-nostdin`.

## Field evaluation

The validate gate runs the design's criteria V1 to V7. The arrangement:

- **Evaluator:** the owner.
- **Site:** the native host (Linux Mint 22.3), as installed for this gate.
- **Use cases:** refinement rounds on the Tableaux series' pieces, from t01 on.
- **Conditions:** the design applies the criteria on both hosts, so the WSL2 reference host runs rounds too. Each round
  runs an agent session beside the workspace; V1 times the whole, and V7 gives one brief to a second model.
