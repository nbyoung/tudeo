# `tudeo doctor`: sample output

`tudeo doctor` does not exist yet. These transcripts lay out what it would print on four host configurations, drawn
as the mockup recommends (M1 to M4). Sample B takes its tool facts from probes run on the reference host, Debian 13
under WSL2, on 2026-12-14 (`ffmpeg -version`, `ffmpeg -encoders`, `wslinfo --networking-mode`,
`/mnt/wslg/versions.txt`, `vhs --version` and others); the other samples are invented. The forms matrix assumes every
form task has registered its renderers (38b5, 082b, 0ed2, 6ad6, d28b), as at the first release.

Each report has four parts: the host, the tools by level, the forms matrix, and the advice. A tool's level is
`required` when a cut needs it (DESCRIPTION.md § 13; fcb6 D12 stops a cut without `ffmpeg`) and `optional` when its
absence only lowers a form's fidelity (§ 10). Each tool line starts with its state:

| State | Meaning |
|---|---|
| `ok` | Found, and new enough with the features `tudeo` uses |
| `old` | Found, but too old or lacking a feature; counts as missing |
| `missing` | Not found on `PATH` or at the configured path |
| `down` | A service, OBS, that is configured but does not answer |
| `off` | A service that the configuration turns off |

## A. Debian 13, native, a full kit

The author's desktop: Debian 13 on amd64 with GNOME, OBS Studio installed and running, Manim absent.

```console
$ tudeo doctor
tudeo 0.1.0 on Debian GNU/Linux 13 (trixie), linux/amd64, native
Config     ~/.config/tudeo/config.yaml
Workspace  ~/work/tableaux-production (programme tableaux)

Required: a cut needs each of these
  ok       ffmpeg       7.1.5-0+deb13u1   /usr/bin/ffmpeg     libx264 aac drawtext librsvg
  ok       ffprobe      7.1.5-0+deb13u1   /usr/bin/ffprobe
  ok       synthesiser  piper 1.9.1       ~/.local/bin/piper  voices: en_US-bryce-medium, en_US-ljspeech-medium

Optional: each raises the fidelity of a form
  ok       graphviz     dot 2.42.4        /usr/bin/dot
  ok       vhs          2.0.1             ~/go/bin/vhs
  ok       freeze       0.2.2             ~/go/bin/freeze
  missing  manim
  ok       browser      chromium 143      /usr/bin/chromium   headless
  ok       obs          ws://127.0.0.1:4455 (auto: native)    OBS Studio 31, obs-websocket 5, authenticated

Forms: the highest fidelity each reaches on this host
  form                  proxy  sketch  rendered  through
  text                  ✓      ✓       ✓         tudeo
  terminal-static       ✓      ✓       ✓         tudeo, freeze
  terminal-interactive  ✓      ✓       ✓         vhs
  vector                ✓      ✓       ✓ static  ffmpeg librsvg, dot; animation needs manim
  screen-capture        ✓      ✓       ✓         chromium, obs
  photograph            ✓      ✓       ✓         ffmpeg
  video                 ✓      ✓       ✓         ffmpeg

Advice
  manim    Optional. Manim animates vector scenes at rendered fidelity; static SVG serves without it.
           sudo apt install libcairo2-dev libpango1.0-dev pipx && pipx install manim

A cut runs here. Every form reaches rendered fidelity; vector animation needs manim.
$ echo $?
0
```

## B. Debian 13 under WSL2 with WSLg: the reference host as found

The reference host on 2026-12-14: WSL 3.0.5 by `wslinfo --version`, WSLg 1.0.79, networking in mirrored mode, Piper in a virtual
environment that the configuration's template names. VHS 0.11.0 stands on the `PATH`, but not VHS 2; no browser, no
`freeze`, no Manim, and OBS not installed on the Windows side. A probe of `127.0.0.1:4455` timed out after 3 seconds.

```console
$ tudeo doctor
tudeo 0.1.0 on Debian GNU/Linux 13 (trixie), linux/amd64, WSL2
Host       kernel 6.18.58.1-microsoft-standard-WSL2, WSLg 1.0.79, networking mirrored
Config     ~/.config/tudeo/config.yaml
Workspace  ~/work/tableaux-production (programme tableaux)

Required: a cut needs each of these
  ok       ffmpeg       7.1.5-0+deb13u1   /usr/bin/ffmpeg     libx264 aac drawtext librsvg
  ok       ffprobe      7.1.5-0+deb13u1   /usr/bin/ffprobe
  ok       synthesiser  piper 1.9.1       ~/.venvs/piper/bin/piper (from the template)
                        voices: en_US-bryce-medium, en_US-ljspeech-medium

Optional: each raises the fidelity of a form
  ok       graphviz     dot 2.42.4        /usr/bin/dot
  old      vhs          0.11.0            /usr/bin/vhs        VHS 2 needed
  missing  freeze
  missing  manim
  missing  browser                                            looked for chromium, google-chrome
  down     obs          ws://127.0.0.1:4455 (auto: WSL2 mirrored)   no answer within 3 s

Forms: the highest fidelity each reaches on this host
  form                  proxy  sketch  rendered  through
  text                  ✓      ✓       ✓         tudeo
  terminal-static       ✓      ✓       ✓         tudeo
  terminal-interactive  ✓      ·       ·         needs vhs 2
  vector                ✓      ✓       ✓ static  ffmpeg librsvg, dot; animation needs manim
  screen-capture        ✓      ✓ still ·         a still the author supplies; recording needs a browser or obs
  photograph            ✓      ✓       ✓         ffmpeg
  video                 ✓      ✓       ✓         ffmpeg

Advice
  vhs      Terminal sessions need VHS 2, which runs on CVT without ttyd or a browser. Debian 13 packages
           no VHS 2. go install charm.land/vhs/v2@latest, then put ~/go/bin before /usr/bin on PATH,
           or name it in the configuration: tools: { vhs: ~/go/bin/vhs }
  browser  Browser screenshots and recordings need Chromium inside WSL2; it runs headless and needs no
           display. sudo apt install chromium
  obs      Screen recording under WSL2 drives OBS Studio on the Windows side. Install OBS Studio on
           Windows, start it, and enable Tools > WebSocket Server Settings > Enable WebSocket server.
           Then run tudeo doctor obs. The steps: docs/platform.md#obs-studio-from-wsl2
  freeze   Optional. tudeo renders styled terminal text without it.
  manim    Optional. Static SVG serves vector scenes without it.

A cut runs here. Four forms reach rendered fidelity; terminal-interactive stays at proxy, and
screen-capture at a still.
$ echo $?
0
```

## C. Debian 13 under WSL2, NAT networking, OBS reachable, workspace on the Windows drive

A laptop on Windows 10 with WSL2's default NAT networking. OBS answers on the Windows host's address on the WSL
virtual switch, which `tudeo` takes from the default route. The workspace lies under `/mnt/c`, so `tudeo` warns.

```console
$ tudeo doctor
tudeo 0.1.0 on Debian GNU/Linux 13 (trixie), linux/amd64, WSL2
Host       kernel 5.15.167.4-microsoft-standard-WSL2, WSLg 1.0.65, networking nat
Config     ~/.config/tudeo/config.yaml
Workspace  /mnt/c/Users/author/tableaux-production (programme tableaux)
  warning  The workspace lies on the Windows drive, which WSL2 reaches through 9P; each cut reads and
           writes there several times slower. Clone the production repository inside WSL2, such as
           under ~/work, and keep only recorded takes on the Windows drive if OBS records them.

Required: a cut needs each of these
  ok       ffmpeg       7.1.5-0+deb13u1   /usr/bin/ffmpeg     libx264 aac drawtext librsvg
  ok       ffprobe      7.1.5-0+deb13u1   /usr/bin/ffprobe
  ok       synthesiser  piper 1.9.1       ~/.local/bin/piper  voices: en_US-bryce-medium

Optional: each raises the fidelity of a form
  ok       graphviz     dot 2.42.4        /usr/bin/dot
  ok       vhs          2.0.1             ~/go/bin/vhs
  missing  freeze
  missing  manim
  missing  browser                                            looked for chromium, google-chrome
  ok       obs          ws://172.29.16.1:4455 (auto: WSL2 nat, default route)
                        OBS Studio 31 on Windows, obs-websocket 5, authenticated
                        records to C:\Users\author\Videos, read as /mnt/c/Users/author/Videos

Forms: the highest fidelity each reaches on this host
  form                  proxy  sketch  rendered  through
  text                  ✓      ✓       ✓         tudeo
  terminal-static       ✓      ✓       ✓         tudeo
  terminal-interactive  ✓      ✓       ✓         vhs
  vector                ✓      ✓       ✓ static  ffmpeg librsvg, dot; animation needs manim
  screen-capture        ✓      ✓       ✓         obs; scripted browser capture needs a browser
  photograph            ✓      ✓       ✓         ffmpeg
  video                 ✓      ✓       ✓         ffmpeg

Advice
  browser  Optional while OBS answers: OBS records a browser window by hand-driven capture, and Chromium
           adds scripted, repeatable browser capture. sudo apt install chromium
  freeze   Optional. tudeo renders styled terminal text without it.
  manim    Optional. Static SVG serves vector scenes without it.

A cut runs here, with one warning. Every form reaches rendered fidelity; vector animation needs manim.
```

## D. A fresh host that cannot cut

A new Debian 13 container with only `tudeo` installed. The two required tools are missing, so `tudeo doctor` exits 1,
the same condition that stops `tudeo cut` before any scene renders (fcb6 D12). No optional tool can help until they
arrive, so the report folds the optional lines into one.

```console
$ tudeo doctor
tudeo 0.1.0 on Debian GNU/Linux 13 (trixie), linux/amd64, native (container)
Config     none; the defaults apply
Workspace  none here; tudeo init creates one

Required: a cut needs each of these
  missing  ffmpeg
  missing  ffprobe
  missing  synthesiser  piper (the default template)          looked on PATH
                        voices: ~/.local/share/piper-voices does not exist

Optional: 0 of 6 found (graphviz, vhs, freeze, manim, browser, obs off)

Advice
  ffmpeg   Required: ffmpeg renders and assembles every scene. sudo apt install ffmpeg
  piper    Required: the default synthesiser. pipx install piper-tts, then
           python3 -m piper.download_voices en_US-bryce-medium --data-dir ~/.local/share/piper-voices
           Any synthesiser serves through the template in the configuration (synth:).

No cut runs here until ffmpeg, ffprobe and a synthesiser stand on this host.
$ echo $?
1
```

## E. The same report for an agent

`--json` prints the report as one JSON document, so an agent writing a refine brief (`tudeo brief`) learns which
fidelities it may ask for. An excerpt of sample B:

```json
{
  "tudeo": "0.1.0",
  "host": { "os": "debian 13", "arch": "amd64", "wsl": { "version": 2, "wslg": "1.0.79", "networking": "mirrored" } },
  "cut": true,
  "tools": [
    { "name": "ffmpeg", "level": "required", "state": "ok", "version": "7.1.5-0+deb13u1",
      "path": "/usr/bin/ffmpeg", "features": ["libx264", "aac", "drawtext", "librsvg"] },
    { "name": "vhs", "level": "optional", "state": "old", "version": "0.11.0", "need": "2.0" },
    { "name": "obs", "level": "optional", "state": "down", "endpoint": "ws://127.0.0.1:4455", "via": "wsl2-mirrored" }
  ],
  "forms": {
    "text": "rendered", "terminal-static": "rendered", "terminal-interactive": "proxy",
    "vector": "rendered", "screen-capture": "sketch", "photograph": "rendered", "video": "rendered"
  }
}
```

## F. Checking the link to OBS

`tudeo doctor obs` walks the link to OBS step by step, for the author setting it up (see
[`obs-wsl2.md`](obs-wsl2.md)). Two runs on a WSL2 host in NAT mode: first before the firewall rule, then after.

```console
$ tudeo doctor obs
Endpoint     auto: WSL2, networking nat, default route 172.29.16.1 → ws://172.29.16.1:4455
TCP          no answer within 3 s
  advice     Windows Defender Firewall drops connections from WSL2's virtual switch by default. In an
             administrator PowerShell on Windows:
               New-NetFirewallRule -DisplayName "OBS WebSocket from WSL2" -Direction Inbound `
                 -InterfaceAlias "vEthernet (WSL)" -Protocol TCP -LocalPort 4455 -Action Allow
             Or switch WSL2 to mirrored networking, where OBS answers on 127.0.0.1.
OBS unreachable; screen-capture scenes fall back to a still or a proxy card.

$ tudeo doctor obs
Endpoint     auto: WSL2, networking nat, default route 172.29.16.1 → ws://172.29.16.1:4455
TCP          connected in 1 ms
Hello        obs-websocket 5, RPC version 1, authentication required
Identify     ok, with the password from the configuration
Version      OBS Studio 31 on Windows (windows-x86_64)
Record dir   C:\Users\author\Videos
  from WSL2  /mnt/c/Users/author/Videos (wslpath), readable
OBS reachable; screen-capture scenes reach rendered fidelity.
```
