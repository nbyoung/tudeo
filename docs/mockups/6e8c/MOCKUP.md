# Platform support (6e8c): mockup

The mockup shows what platform support delivers: `tudeo` on Debian 13 natively and under WSL2 with WSLg, a
`tudeo doctor` that tells the author which tools stand on the host, which forms and fidelities they enable and what to
install next, and a setup through which `tudeo` in WSL2 drives OBS Studio on the Windows side (TQ9). It puts the task's
trade-offs before the owner for deliberation. It is scaffolding: the project does not maintain it after the gate, it
claims nothing about feasibility, and the decisions it provokes live in the task's design.

## What it holds

- [`doctor.md`](doctor.md): `tudeo doctor` as it would print on four hosts: (A) native Debian with a full kit, (B) the
  reference host under WSL2 as probes found it on 2026-12-14, (C) WSL2 in NAT mode with OBS answering and the workspace
  on the Windows drive, and (D) a fresh host that cannot cut. Then (E) the `--json` form for agents, and (F)
  `tudeo doctor obs` walking the link to OBS before and after a firewall rule.
- [`support.md`](support.md): the support matrix: platforms, release artefacts and proof; each tool's level, its
  Debian source, and the form and fidelity it raises; and what CI covers.
- [`obs-wsl2.md`](obs-wsl2.md): the setup the author follows once to let `tudeo` in WSL2 drive OBS on Windows, how
  `tudeo` finds the Windows host, and what crosses the boundary.
- [`config.yaml`](config.yaml): the configuration on a WSL2 host, with the proposed `tools` and `obs` keys.
- [`topology.svg`](topology.svg), from [`topology.dot`](topology.dot): what runs where under WSL2.

Nothing here runs. Nothing lives outside Git; `dot -Tsvg topology.dot -o topology.svg` in this directory regenerates
the one drawing.

## What it shows

**`tudeo doctor` reads as four parts.** The host line names the distribution, the architecture and, under WSL2, the
kernel, the WSLg version and the networking mode. The tools follow in two groups: required, which a cut needs (`ffmpeg`,
`ffprobe` and a synthesiser, DESCRIPTION.md § 13), and optional, whose absence lowers a form's fidelity and never stops
a cut (§ 10). A forms matrix then shows the highest fidelity each of the seven forms reaches on this host, and the
advice names, for each missing or old tool, why it matters and the command that installs it on Debian. A last line
says whether a cut runs here.

**The reference host shows why the report checks versions and features, not only presence.** Its `/usr/bin/vhs` is
VHS 0.11.0, which needs ttyd and a browser; the terminal-interactive form needs VHS 2 (TQ11), so the report marks it
`old` and the form stays at proxy. Its `ffmpeg` carries librsvg, so SVG reaches sketch fidelity without Graphviz or
ImageMagick. A doctor that only looked for `vhs` on the `PATH` would promise a terminal session the cut cannot deliver.

**WSL2 changes three things, and only three.** OBS runs on Windows and `tudeo` reaches it over the network; the
recording lands on a Windows drive and `tudeo` fetches it through `/mnt/c`; and a workspace kept on `/mnt/c` runs
slowly, so the report warns. Every other tool runs inside the Linux distribution exactly as on native Debian, and
the release ships one `linux/amd64` binary for both.

**Finding Windows from WSL2 depends on the networking mode.** Probes on the reference host found mirrored networking,
a default route to the LAN's router, and `10.255.255.254` in `/etc/resolv.conf`. Neither the default gateway nor the
resolver, the two heuristics older guides give, names the Windows host there; in mirrored mode OBS answers on
`127.0.0.1` instead. Under NAT the default gateway does name it, behind a firewall rule the author adds once.

## Interfaces with neighbouring tasks

| Task | Interface | What the mockup proposes |
|---|---|---|
| fcb6 | A6: "`tudeo doctor` reports from `media.Probe` and the registry" (design, assumed interfaces) | `media.Probe` grows feature detection (encoders, filters, librsvg); the registry answers which renderer each form reaches, through M5 |
| fcb6 | D1 `scene.Renderer`, `Lookup`; A4: "a missing tool is a render error, which falls back to proxy" | M5 adds an optional interface beside `Renderer`, so A4's per-scene fallback becomes a choice made once, before rendering; the doctor and the cut then agree |
| fcb6 | D12: `ffmpeg` missing stops a cut | Doctor's required level is exactly the set whose absence D12 makes an error, so doctor exits 1 where `tudeo cut` would fail (M2) |
| fcb6 | `internal/config` | Adds the `tools` and `obs` keys; the file and its search path stay |
| 6ad6 | OBS control (6e8c requires 6ad6 at function) | 6e8c owns the endpoint, authentication, the recording's path and `tudeo doctor obs`; 6ad6 owns OBS scenes, sources and the capture requests, and its renderer reports OBS through M5 |
| 082b | VHS 2 | The terminal renderer states the version it needs; doctor marks 0.11 `old` |
| 0ed2 | Graphviz, Manim | Static SVG needs only `ffmpeg`'s librsvg; Graphviz serves `.dot` sources; Manim only animation |
| 043c | Narration takes | Doctor reports the synthesiser; a piece whose every scene holds a take still cuts without one |
| 8f24, 3fac | Agent briefs | `tudeo doctor --json` tells an agent which fidelities it may ask for (M1) |

## Trade-offs for review

Each trade-off states a recommendation. The owner settles or defers each one.

| # | Trade-off | Options | Recommendation |
|---|---|---|---|
| M1 | How `tudeo doctor` lays out its report | (a) one line per tool, found or missing; (b) a forms-by-fidelity matrix alone; (c) tools grouped by level, then the forms matrix, then advice, with `--json` for agents | (c): the author asks "what can I make here?", which the matrix answers, and "what do I install?", which the tool lines and advice answer; an agent reads the JSON |
| M2 | Levels and exit status | (a) informational only, always exit 0; (b) two levels, required and optional, and exit 1 only when a required tool is missing or broken; (c) exit non-zero whenever any tool is missing | (b): it mirrors fcb6 D12 and § 10, so a script can gate on doctor exactly where a cut would fail, and an optional gap never reads as a failure |
| M3 | How deeply doctor probes | (a) presence on the `PATH`; (b) presence, version and the features `tudeo` uses (encoders, filters), plus one connection to OBS when configured; (c) (b), and a trial of each tool: one synthesised word, one rendered frame | (b) by default, (c) behind `--deep`: the reference host's VHS 0.11 shows presence misleads, and a trial costs seconds that a routine check should not |
| M4 | What doctor advises for a missing tool | (a) the reason and the Debian install command, or the upstream command where Debian lacks the tool (VHS 2, `freeze`, OBS on Windows); (b) a link to one documentation page; (c) only "missing" | (a), with a link for OBS under WSL2, whose setup spans several steps: one supported distribution keeps the commands few and checkable |
| M5 | How the registry learns what a renderer needs (fcb6 D1, A4, A6) | (a) an optional `scene.Prober` interface that a renderer implements to name its tools and report availability; `Lookup` skips an unavailable renderer, so the cut chooses once and warns once per piece; (b) a static table in doctor of tools per form, apart from the renderers; (c) keep D1 as is: doctor dry-runs each renderer, and the cut falls back per scene when a render fails | (a): doctor and the cut cannot disagree, `Renderer` stays unchanged, and a missing tool costs one warning rather than one failed render per scene; it changes `Lookup` in fcb6 D1, so the 6e8c design states it as an assumed interface for the form tasks that confirm A4 |
| M6 | How `tudeo` finds Windows-side OBS from WSL2 | (a) an explicit `obs.host` only; (b) `auto` by default: `127.0.0.1` natively and under mirrored networking, the default route's gateway under NAT, with `obs.host` overriding; (c) the Windows host's name over mDNS | (b): it needs no setup on the common hosts, and the reference host shows that the mode must decide first; (c) depends on Windows' mDNS responder and the firewall |
| M7 | Where the OBS password lives | (a) in the user's `config.yaml`, which doctor checks is not readable by others, with `TUDEO_OBS_PASSWORD` overriding; (b) the environment variable alone; (c) none: the author turns off OBS's authentication | (a): the file sits in the author's account, never in a production repository, and the variable serves a shared shell; (c) opens OBS to the LAN under mirrored networking |
| M8 | How a recording reaches WSL2 | (a) OBS records to a Windows drive; `tudeo` translates the path `StopRecord` returns with `wslpath` and copies the clip into the cache; (b) OBS records straight into the Linux filesystem through `\\wsl.localhost\…`; (c) a shared directory under `/mnt/c` that the workspace names and the cut reads in place | (a): OBS writes at full speed to a local drive, the copy happens once after the recording stops, and the cache keeps owning its files (fcb6 D8); (b) streams live video over 9P |
| M9 | What the first release supports and what proves it | (a) one `linux/amd64` archive for Debian and WSL2 alike; CI as today on `ubuntu-latest`; (b) (a), plus a `debian:13` container job and a fake obs-websocket server in the tests; WSL2 and real OBS checked by hand on the reference host at validate; (c) `amd64` and `arm64` archives and a `.deb`, with a self-hosted Windows runner for WSL2 and OBS | (b): it proves the supported distribution's `ffmpeg` and the OBS protocol on every push, claims no platform nobody runs, and keeps WSL2 and OBS to the one host that has them |

The tool versions in samples A, C and D, and every OBS answer, are invented for the layout. The sample B tool lines
come from probes on the reference host; `tudeo doctor` itself does not exist yet.
