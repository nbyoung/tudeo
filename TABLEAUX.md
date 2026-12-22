# Global tableau

**How does the whole project stand?** Tudeo · ref `main` · window 1 · level glance

Legend: `tabloio gates`.

| Id | Task | ❔ | 📝 | 📌 | 🔧 | 📐 | 🧱 | 📏 | 🔗 | 🌍 | 🚀 |
|---|---|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|
| [`2576`](.tableaux/tasks/2576.yaml) | **Tudeo** |  |  | 🟢 | 🤖 | 🤖👀 | 🤖 | 🤖 | 🤖 | 🤖👀 | 🤖👀 |
| [`fcb6`](.tableaux/tasks/fcb6.yaml) | &nbsp;&nbsp;Walking skeleton |  |  |  |  |  |  |  | 🟢 | 🤖👀 | 🤖👀 |
| [`6d63`](.tableaux/tasks/6d63.yaml) | &nbsp;&nbsp;Tudeo languages |  |  |  |  |  |  |  | 🟢 | 🤖👀 | 🤖👀 |
| [`a214`](.tableaux/tasks/a214.yaml) | &nbsp;&nbsp;Visual motifs |  |  |  |  |  |  | 🟢 | 🤖 | 🤖👀 | 🤖👀 |
| [`8f24`](.tableaux/tasks/8f24.yaml) | &nbsp;&nbsp;Extraction brief |  |  |  |  |  | 🟢 | 🤖 | 🤖 | 🤖👀 | 🤖👀 |
| [`38b5`](.tableaux/tasks/38b5.yaml) | &nbsp;&nbsp;Text scenes |  |  |  |  |  | 🟢 | 🤖 | 🤖 | 🤖👀 | 🤖👀 |
| [`082b`](.tableaux/tasks/082b.yaml) | &nbsp;&nbsp;Terminal scenes |  |  |  |  |  | 🟢 | 🤖 | 🤖 | 🤖👀 | 🤖👀 |
| [`0ed2`](.tableaux/tasks/0ed2.yaml) | &nbsp;&nbsp;Vector scenes |  |  |  |  |  | 🟢 | 🤖 | 🤖 | 🤖👀 | 🤖👀 |
| [`6ad6`](.tableaux/tasks/6ad6.yaml) | &nbsp;&nbsp;Screen-capture scenes |  |  |  |  |  | 🟢 | 🤖 | 🤖 | 🤖👀 | 🤖👀 |
| [`d28b`](.tableaux/tasks/d28b.yaml) | &nbsp;&nbsp;Photograph and video scenes |  |  | 🟢 | 🤖 | 🤖👀 | 🤖 | 🤖 | 🤖 | 🤖👀 | 🤖👀 |
| [`043c`](.tableaux/tasks/043c.yaml) | &nbsp;&nbsp;Narration takes |  |  |  |  |  | 🟢 | 🤖 | 🤖 | 🤖👀 | 🤖👀 |
| [`3fac`](.tableaux/tasks/3fac.yaml) | &nbsp;&nbsp;Content audit |  |  |  |  |  | 🟢 | 🤖 | 🤖 | 🤖👀 | 🤖👀 |
| [`6e8c`](.tableaux/tasks/6e8c.yaml) | &nbsp;&nbsp;Platform support |  |  |  | 🟢 | 🤖👀 | 🤖 | 🤖 | 🤖 | 🤖👀 | 🤖👀 |
| [`cd86`](.tableaux/tasks/cd86.yaml) | &nbsp;&nbsp;Tableaux series |  | ⚪ | 🪆 | 🪆 | 🪆 | 🪆 | 🪆 | 🪆 | 🪆 | 🪆 |
| [`78c5`](.tableaux/tasks/78c5.yaml) | &nbsp;&nbsp;OKOS series | ⚪⛔ | 🤖👀 | 🤖👀 | 🤖 | 🤖👀 | 🤖 | 🤖 | 🤖 | 🤖👀 | 🤖👀 |
| [`1caa`](.tableaux/tasks/1caa.yaml) | &nbsp;&nbsp;Refinement brief |  |  |  | 🟢 | 🤖👀 | 🤖 | 🤖 | 🤖 | 🤖👀 | 🤖👀 |

❔ undefined · 📝 defined · 📌 mockup · 🔧 function · 📐 design · 🧱 implementation · 📏 unit · 🔗 integrate · 🌍 validate · 🚀 release · ⚪ undefined · 🟢 nominal · ⛔ blocked · 🤖 an agent contributes · 👀 a reviewer accepts · 🪆 a subproject does the work.

## Notes

| Rows | Date | Note | From |
|---|---|---|---|
| `2576` | 2026-12-17 | The owner accepted the mockup; docs/DESCRIPTION.md § 16 records the rulings | rolled up from `d28b` Photograph and video scenes |
| `fcb6` | 2026-12-22 | The suite passes on the native host (Linux Mint 22.3) at 5cef2cf; P1 32.1 to 32.9 s meets the 40 s of the design's amendment at integrate, P2 4.5 s and P3 1.2 s meet theirs; the Tableaux series' t01 cuts whole; the owner evaluates at validate |  |
| `6d63` | 2026-12-22 | The suite passes on the native host (Linux Mint 22.3) at 5cef2cf; P1 0.1 s, P2 0.65 s over three sources, not five, and P3 28 ms meet their limits; the Tableaux series' t01 checks clean and cuts whole; the owner evaluates at validate |  |
| `a214` | 2026-12-21 | T1 to T24 pass on Debian 13 under WSL2, none skipped; tudeo check on a fresh clone of tableaux-tudeo exits 0 with no finding |  |
| `8f24` | 2026-12-21 | internal/brief, mirror.Tree, lang.Pieces and tudeo brief extract implement docs/design/8f24.md D1 to D17 and A2 to A4; T1 to T18 pass on Debian 13 under WSL2 |  |
| `38b5` | 2026-12-21 | internal/text, media.SVG and DrawSVG, fonts.Missing and Scene.Bookend implement docs/design/38b5.md D1 to D15 as the vector scenes' rulings amend D11; T1 to T19 pass on Debian 13 under WSL2 |  |
| `082b` | 2026-12-21 | internal/terminal and internal/session implement docs/design/082b.md D1 to D15 and 6ad6 D2; T1 to T25 and 6ad6 T6, T7 pass on Debian 13 under WSL2 |  |
| `0ed2` | 2026-12-22 | internal/vector implements docs/design/0ed2.md D1 to D13 as vector/2, with scene.Fit and fonts.WriteConfig; T1 to T23 pass on Debian 13 under WSL2 |  |
| `6ad6` | 2026-12-22 | internal/capture implements docs/design/6ad6.md as capture/2, D9's doctor row left to 6e8c; T1 to T21 pass on Debian 13 under WSL2 with a Windows-side Chrome, and the native host waits for integrate |  |
| `d28b` | 2026-12-17 | The owner accepted the mockup; docs/DESCRIPTION.md § 16 records the rulings |  |
| `043c` | 2026-12-21 | internal/piece, internal/workspace, internal/takes, internal/publish, internal/cut and cmd/tudeo implement docs/design/043c.md D1 to D16 except the audit suggestion that 3fac supplies; T1 to T19 pass on Debian 13 under WSL2 |  |
| `3fac` | 2026-12-22 | internal/audit implements docs/design/3fac.md D1 to D16; T1 to T19 pass on Debian 13 under WSL2 |  |
| `6e8c` | 2026-12-21 | internal/doctor and tudeo doctor implement docs/mockups/6e8c rulings M1 to M5 in a fixed table of tools; their tests pass on Debian 13 under WSL2 with WSLg, where the demonstration ran as found and with PATH narrowed |  |
| `cd86` | 2026-12-19 |  | `b3e7` Tableaux series in `https://github.com/nbyoung/tableaux-tudeo.git` at `757682b`, at ❔ undefined |
| `78c5` | 2026-12-14 | The definition waits on the production repository its subproject field names (TQ7) |  |
| `1caa` | 2026-12-22 | tudeo brief refine lists each scene's reach and composes prompt refine/1; an agent followed one brief to a cut with three raised scenes (docs/function/1caa.md) |  |

Command: `tabloio tableau --ref main --window 1 --level glance`
