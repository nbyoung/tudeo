# Support matrix

The matrix states what the first release supports, as the mockup recommends (M9). "Supported" means the release
promises it and validate checks it; nobody has run a released `tudeo` anywhere yet.

## Platforms

| Platform | Status | Artefact | Proof | Notes |
|---|---|---|---|---|
| Debian 13 on amd64, native | Supported | `tudeo_<v>_linux_amd64.tar.gz` | CI in a `debian:13` container; by hand at validate | OBS Studio for Linux on the same host, at `127.0.0.1` |
| Debian 13 on amd64 under WSL2 with WSLg | Supported | The same archive | By hand on the reference host at validate | OBS Studio on the Windows side ([`obs-wsl2.md`](obs-wsl2.md)) |
| Debian 13 under WSL2 without WSLg | Not supported; cuts expected | The same archive | None | A cut needs no display (fcb6, execution environments); OBS still captures Windows windows, but no Linux window shows on Windows to capture |
| Ubuntu on amd64 (GitHub's `ubuntu-latest`) | Tested, not supported | The same archive | CI runs `go test` | The archive's binary is static, so other distributions likely run it; tool advice names Debian packages |
| Debian 13 on arm64 | Not supported | None at first | None | `GOARCH=arm64` builds it; no host tests it |
| WSL1 | Not supported | None | None | WSL1 lacks a real Linux kernel; `tudeo doctor` says so and still reports the tools |
| Native Windows | Out of scope (TQ9) | None | None | The synthesiser template runs under `sh -c` (fcb6 D7) |
| macOS | Not supported | None | None | Nothing in the plan asks for it |

`go install github.com/nbyoung/tudeo/cmd/tudeo@<v>` builds the same binary on any of these from source.

## Tools, forms and fidelities

Each row names a tool, what a Debian host installs it from, and which form and fidelity it raises. On WSL2 every tool
but OBS runs inside the Linux distribution.

| Tool | Level | Debian 13 | Where under WSL2 | Raises | Without it |
|---|---|---|---|---|---|
| `ffmpeg`, `ffprobe` with libx264, AAC, drawtext | Required | `ffmpeg` | Linux | Every form at every fidelity; SVG through librsvg | No cut (fcb6 D12) |
| A synthesiser (Piper by default) | Required | `pipx install piper-tts` | Linux | Every scene's synthetic narration | No cut, unless every scene holds a recorded take (043c) |
| Graphviz `dot` | Optional | `graphviz` | Linux | vector: sketch and rendered from `.dot` sources | SVG sources still render; a `.dot` source shows as a proxy card |
| VHS 2 | Optional | `go install charm.land/vhs/v2@latest` (Debian ships 0.11) | Linux | terminal-interactive: sketch and rendered | A proxy card listing the commands |
| `freeze` | Optional | `go install github.com/charmbracelet/freeze@latest` | Linux | terminal-static: an alternative rendered look | `tudeo` renders styled terminal text itself |
| Manim | Optional | `pipx install manim` | Linux | vector: animation at rendered fidelity | Static SVG with `ffmpeg` pan and zoom |
| Chromium, headless | Optional | `chromium` | Linux, headless, no display needed | screen-capture of web interfaces: still and recording | An author-supplied still, or OBS |
| OBS Studio 28 or later | Optional | `obs-studio` natively | Windows, over WebSocket | screen-capture of any application: recording | Chromium for web interfaces; else a still or a proxy card |

photograph and video need only `ffmpeg`; text reaches rendered fidelity in `tudeo` itself, styled by the theme (a214).

## What CI covers

| Job | Runs on | Proves |
|---|---|---|
| `test` | `ubuntu-latest`, as today | `go vet`, `go test ./...` with `ffmpeg` |
| `debian` | A `debian:13` container on `ubuntu-latest`, with `ffmpeg` from Debian | The same tests against the supported distribution's `ffmpeg` |
| `obs` | Within `go test` | A fake obs-websocket 5 server in the test proves the handshake, authentication, `GetRecordDirectory` and the path translation, with a fake `wslpath` |
| `release` | Tags only | `CGO_ENABLED=0 GOOS=linux GOARCH=amd64` builds the archive with the third-party notices (fcb6 implementation notes) |

No CI job runs WSL2 or a real OBS: GitHub's hosted runners offer no Windows host with WSL2 and OBS, and a self-hosted
runner on the reference host costs more upkeep than a check by hand at validate.
