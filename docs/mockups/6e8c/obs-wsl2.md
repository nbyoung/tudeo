# OBS Studio from WSL2: the author's setup

This page drafts the setup an author follows once, so that `tudeo` in WSL2 drives OBS Studio on the Windows side for
screen-capture scenes (TQ9). It shows the steps the mockup proposes; nobody has run them with `tudeo`, and the
functional prototype proves or corrects them. The [topology](topology.svg) shows what runs where.

OBS only captures; `ffmpeg` in WSL2 composes (TQ10). The screen-capture form's renderer (6ad6) decides which OBS scene
and source a capture uses and which requests it sends. This task decides how `tudeo` reaches OBS, authenticates, and
fetches the recording, and how `tudeo doctor` reports all three.

## Why the Windows side

OBS Studio for Linux inside WSL2 sees at most the Linux windows that WSLg composes, never the Windows desktop. OBS
Studio for Windows sees the whole desktop: a browser on Windows, a WSLg window, which Windows shows as one of its own,
or a display. The ruling (TQ9) places OBS on Windows; on native Debian,
OBS runs beside `tudeo` and the same configuration reaches it at `127.0.0.1`.

## Steps

1. **Install OBS Studio on Windows**, version 28 or later, which carries the WebSocket server (obs-websocket 5).
2. **Enable the WebSocket server.** In OBS, open Tools > WebSocket Server Settings, tick Enable WebSocket server, keep
   port 4455, keep Enable Authentication ticked, and press Show Connect Info to copy the password.
3. **Give `tudeo` the password.** Put it in `~/.config/tudeo/config.yaml` under `obs.password` (see
   [`config.yaml`](config.yaml)) and run `chmod 600` on the file, or export `TUDEO_OBS_PASSWORD` in the shell profile.
4. **Let WSL2 reach the port.** WSL2 networking runs in one of two modes, which `wslinfo --networking-mode` prints:
   - **mirrored** (Windows 11 22H2 and later, `networkingMode=mirrored` in `%UserProfile%\.wslconfig`): WSL2 shares
     the Windows host's addresses, and OBS answers on `127.0.0.1:4455`. No firewall rule applies to loopback.
   - **nat** (the default): WSL2 sits behind a virtual switch, and the Windows host answers on the switch's gateway,
     the default route inside WSL2. Windows Defender Firewall classes that interface as public and drops inbound
     connections, so allow the port once, in an administrator PowerShell:

     ```powershell
     New-NetFirewallRule -DisplayName "OBS WebSocket from WSL2" -Direction Inbound `
       -InterfaceAlias "vEthernet (WSL)" -Protocol TCP -LocalPort 4455 -Action Allow
     ```
5. **Choose the recording directory.** Leave OBS's recording path on a local Windows drive, such as
   `C:\Users\<you>\Videos`. `tudeo` asks OBS for the path of each finished recording, translates it with `wslpath`, and
   copies the clip into the scene cache (M8).
6. **Check the link.** Start OBS and run `tudeo doctor obs` in WSL2. It prints each step, endpoint, TCP, handshake,
   authentication, version and recording directory, and the advice for the first step that fails
   ([sample F](doctor.md#f-checking-the-link-to-obs)).

`tudeo` never starts or stops OBS: the author starts it before a capture, and a capture that finds OBS down falls back
to a still or a proxy card with a warning, as any missing tool does (fcb6 A4).

## How `tudeo` finds the Windows host

With `obs.host: auto`, `tudeo` decides as follows:

| Host | Signal | Endpoint |
|---|---|---|
| Native Debian | No `WSL_INTEROP`, no `microsoft` in `/proc/version` | `127.0.0.1` |
| WSL2, mirrored | `wslinfo --networking-mode` prints `mirrored` | `127.0.0.1` |
| WSL2, NAT | `wslinfo --networking-mode` prints `nat`, or `wslinfo` is absent | The gateway of the default route (`/proc/net/route`) |
| Any | `obs.host` names a host | That host |

Two older heuristics fail on current WSL2, as probes on the reference host on 2026-12-14 show: in mirrored mode the
default route leads to the LAN's router, not to Windows, and with DNS tunnelling `/etc/resolv.conf` names
`10.255.255.254`, not the Windows host. Hence the mode decides first.

## What crosses the boundary

| Crossing | Direction | How |
|---|---|---|
| Control | WSL2 to Windows | WebSocket on port 4455: `GetVersion`, `GetRecordDirectory`, then 6ad6's scene and recording requests |
| Recording | Windows to WSL2 | `StopRecord` returns a Windows path; `wslpath -u` turns it into `/mnt/c/…`; `tudeo` copies the file into `cuts/.cache/` |
| Screen | Windows | OBS captures Windows windows, WSLg windows among them, or a display; nothing of the screen crosses into WSL2 but the recording |
