# Visual motifs (a214): mockup

The mockup shows what the visual motifs task delivers: a brand and a theme as files, a theme's roles resolved against
its brand, and the same scenes styled under two themes. It puts the task's trade-offs before the owner for
deliberation. It is scaffolding: the project does not maintain it after the gate, it claims nothing about feasibility,
and the decisions it provokes live in the task's design and in the [description](../../DESCRIPTION.md).

## The outcome

A programme's **brand** names its colours, typefaces and marks; a series' **theme** assigns the brand's colours to the
slots every renderer draws with, and sets saturation, contrast and framing (§ 6). `tudeo` resolves the theme once per
cut, hands the result to every renderer through `scene.Env`, and the renderers of 38b5, 082b, 0ed2, 6ad6 and d28b draw
with it. The proxy card ignores it. The task delivers four files: a minimal Tableaux brand, a Tableaux technical theme,
and an OKOS brand and technical theme. It designs no mark.

## What it holds

- [`motifs/tableaux.brand.yaml`](motifs/tableaux.brand.yaml): a minimal Tableaux brand. Tableaux publishes none, so
  every colour comes from the stylesheet that `tableaud` serves, in its light and dark schemes, cited by commit. It has
  no mark.
- [`motifs/okos.brand.yaml`](motifs/okos.brand.yaml): the OKOS brand, drawn from [okos.foundation](https://okos.foundation)
  alone: the colours and their names from the site's stylesheet, the wordmark and the three marks with the meaning the
  home page gives each, and no typeface, since the site publishes none.
- [`motifs/tableaux-technical.theme.yaml`](motifs/tableaux-technical.theme.yaml) and
  [`motifs/okos-technical.theme.yaml`](motifs/okos-technical.theme.yaml): the two themes. Every value names a brand
  role, never a colour.
- [`resolve.txt`](resolve.txt): each theme resolved against its brand, the contrast of each text pair, the warnings
  that `tudeo check` (6d63) might print, and what `scene.Env.Theme` might carry.
- [`stills/`](stills): SVG stills at 1920×1080, drawn from the resolved themes.
- [`gen.py`](gen.py): a throwaway Python script that resolves the themes and draws the stills. It stands in for `tudeo`
  and proves nothing about it.

## Regenerating it

```sh
python3 docs/mockups/a214/gen.py > docs/mockups/a214/resolve.txt
```

The script needs PyYAML and nothing else; it rewrites `stills/` and prints `resolve.txt`. Nothing lives outside Git.

## What it shows

### The same scenes under two themes

Three scenes from the first Tableaux piece, under each theme. The content stays the same, so only the theme differs.
Each rendered scene carries the caption strip of fcb6 D6 in the theme's colours, without its `[[cue]]` markers
(fcb6 A9).

| Scene | `tableaux-technical` | `okos-technical` |
|---|---|---|
| `title`, text (38b5) | ![title, Tableaux](stills/title-tableaux.svg) | ![title, OKOS](stills/title-okos.svg) |
| `files`, terminal-static (082b) | ![files, Tableaux](stills/files-tableaux.svg) | ![files, OKOS](stills/files-okos.svg) |
| `ladder`, vector (0ed2) | ![ladder, Tableaux](stills/ladder-tableaux.svg) | ![ladder, OKOS](stills/ladder-okos.svg) |

The dashed box on the OKOS title card stands for the published wordmark, which the mockup does not copy (M1, M6).

### The proxy card stays unstyled

At proxy fidelity the `files` scene draws fcb6 D4's card under every theme, `tableaux-technical`, `okos-technical` or
none: the same colours, the same header, and the caption strip with its `[[gates]]` marker.

![files, proxy under every theme](stills/files-proxy.svg)

A proxy card therefore never re-renders for a theme edit (M8), and a scratch cut looks the same in every programme.

### Roles and their resolution

A theme names a scheme, a brand role for each slot, and the knobs of § 6. The OKOS technical theme:

```yaml
theme: okos-technical
brand: okos
scheme: light
background: surface
text: ink
heading: primary
emphasis: secondary         # resolves to the role's text shade wherever it colours text (M4)
muted: muted
rule: line
panel: paper
underline: accent
caption: { background: primary, text: paper }
terminal: { palette: stock-dark, background: ink, text: paper, prompt: accent, font: mono }
saturation: 0.8
contrast: high
framing: { margin: 6%, border: none, logo: title }
```

Resolution replaces each role with the brand's value, taking the brand's `dark` set when the scheme is `dark`, and
checks every text pair against the contrast the theme asks for. Each chip below shows a slot's resolved colour, and
red marks a pair below 7:1:

![Each theme's slots resolved against its brand](stills/roles.svg)

Under `contrast: high`, three OKOS pairs fall short, and `tudeo check` might say so:

```
motifs/okos-technical.theme.yaml:10:11: warning: emphasis secondary (#00756A) on background surface (#EBECEF) gives 4.7:1, below 7:1 for contrast high
motifs/okos-technical.theme.yaml:11:8: warning: muted muted (#5B6575) on background surface (#EBECEF) gives 5.0:1, below 7:1 for contrast high
motifs/okos-technical.theme.yaml:16:72: warning: terminal.prompt accent (#F2994A) on terminal.background ink (#1D2733) gives 6.8:1, below 7:1 for contrast high
```

The site meets the same problem: its stylesheet darkens Open Teal to `#00756A` "for text contrast", and the brand
carries that shade as the `secondary` role's `text` value.

Saturation, applied to the brand's colours, moves them off their published values:

![OKOS colours as published and at saturation 0.8](stills/saturation.svg)

### How a theme reaches a renderer

The series names its theme (§ 9), and the cut reads `theme` from the series file beside the `voice` and `captions` that
fcb6 D3 reads today. The cut resolves the theme once, while it plans the scenes, and every renderer finds it in
`scene.Env`, as fcb6 A3 assumes:

```go
// Package motif loads brands and themes and resolves a theme's roles against its brand.
package motif

// Theme is a resolved theme: every slot holds a colour, so no renderer reads a brand.
type Theme struct {
	Name, Brand string
	Colours     Colours  // background, text, heading, emphasis, muted, rule, panel, underline
	Caption     Pair     // the strip a scene above proxy fidelity carries (fcb6 A9)
	Terminal    Terminal // ground, text, prompt and a stock palette (M9)
	Faces       Faces    // font files: the embedded DejaVu faces where the brand names none (M5)
	Saturation  float64  // imported imagery alone (M3)
	MinContrast float64  // 7 for high, 4.5 for normal (M4)
	Framing     Framing  // margin, border, logo placement (M6)
	Logo        string   // the wordmark's path in the workspace, or ""
	Digest      string   // of everything above, for the segment key (M8)
}

// Plain stands in where a piece's series names no theme: fcb6's colours and the DejaVu faces.
var Plain *Theme

// Load resolves the named theme from <root>/motifs, with warnings in the form of fcb6 D12.
func Load(root, name string) (*Theme, []piece.Warning)
```

```go
package scene

type Env struct {
	Fonts  *fonts.Set
	FFmpeg *media.FFmpeg
	Work   string
	Theme  *motif.Theme // never nil; the proxy renderer ignores it
}
```

A theme that fails to load warns and gives way to `motif.Plain`, so a cut never stops for a theme (fcb6 D12). The
segment key of fcb6 D8 gains one field, `"theme"`: the digest for a scene that a renderer delivers above proxy
fidelity, and empty at proxy fidelity (M8).

### Interfaces with neighbouring tasks

| Task | What it meets here |
|---|---|
| 6d63 Tudeo languages | The brand and theme schemas follow these files: fixed colour roles, an optional `dark` set, `{ value, text }` for a role with a text shade, a fixed set of slots. `tudeo check` reports the contrast warnings. `tudeo init` copies a programme's motifs into the workspace (M1) |
| fcb6 Walking skeleton | `scene.Env.Theme` (A3), the series' `theme` beside `voice` and `captions` (D3), the `theme` field of the segment key (D8), the themed caption strip (A9) |
| 38b5, 082b, 0ed2, 6ad6, d28b | Each renderer reads the resolved slots and never a brand. 082b passes the terminal slots and the stock palette to its tape or its CVT renderer (M9); 6ad6 and d28b apply saturation to their imagery (M3) and frame it by `framing` |
| 043c Narration takes | The caption strip above proxy fidelity takes `Theme.Caption` (A9) |
| cd86 Tableaux series | Uses `tableaux-technical` as delivered |
| 78c5 OKOS series | Uses `okos-technical`, and adds a governance or commercial theme on the same brand (M2) |

## Trade-offs for review

Each trade-off states a recommendation. The owner settles or defers each one.

| # | Trade-off | Options | Recommendation |
|---|---|---|---|
| M1 | Where the delivered motifs and the marks live | (a) built into `tudeo`, so any workspace can name `okos-technical`; (b) YAML in `tudeo`'s `motifs/`, which `tudeo init` (6d63) copies into a workspace, where the copy governs; the marks fetched from their published URLs into the workspace's `brand/`, never into `tudeo`; (c) only in each production repository (cd86, 78c5) | (b): `tudeo` stays under MIT with no third-party mark in it (the site licenses its prose CC-BY-4.0 and its code BSD-3-Clause, and states no licence for its marks), and each workspace may adjust its copy |
| M2 | How a brand keys its colours | (a) fixed roles, `primary`, `secondary`, `accent`, `surface`, `paper`, `ink`, `muted`, `line`, with the published names as comments, as § 6's sample does; (b) the brand's own names, such as `foundation-blue` and `open-teal`, which each theme maps | (a): one theme's mapping applies to any brand, and 78c5's second OKOS theme starts from the first; the comments keep the published names |
| M3 | What a theme's saturation acts on | (a) every brand colour before use: Foundation Blue `#1B3F63` becomes `#223F5C` at 0.8; (b) imported imagery alone: photographs, video and screen captures (d28b, 6ad6), with every brand colour exact; (c) no saturation in a theme | (b): a brand's published values stay exact, and the theme's intensity shows where § 6 wants a thematic thread, in the imagery |
| M4 | A text pair below the theme's contrast | (a) a warning from `tudeo check` and the cut, drawing the colours as resolved; (b) the resolver darkens or lightens the text colour until it passes; (c) an error. In each case a brand may give a role a `text` shade, as the site does for Open Teal | (a) with the `text` shade: the author decides, and no colour changes unseen. `okos-technical` then takes `contrast: normal`, 4.5:1, which each of its pairs meets |
| M5 | Typefaces | (a) the embedded DejaVu faces (fcb6 D5) unless a brand names font files in its workspace, with their licence; (b) a brand names families, which `tudeo` finds on the host through fontconfig; (c) Inter and JetBrains Mono for OKOS, as § 6's sample shows, embedded in `tudeo` | (a): neither site publishes a typeface (both set `system-ui`), a cut stays the same on every host, and both brands here use DejaVu |
| M6 | Which marks a scene carries | (a) the OKOS wordmark on title cards alone, and no mark in a corner; (b) the colour mark in every rendered scene's corner, as § 6's `logo: corner`; (c) no mark at all. Tableaux has no mark under any option, and its title card names it in type | (a): each OKOS mark states a status (outline: proposed for ratification; black: ratified by the Foundation; colour: community work, at okos.dev), and a corner mark would claim one for the video; the wordmark names the Foundation and claims none |
| M7 | The ground of each technical theme | (a) Tableaux dark, from `tableaud`'s dark scheme, and OKOS light, from the site's System Gray, so the two series look apart; (b) both light, as each site shows by default; (c) both dark, as a terminal does. A brand may carry a `dark` set of the same roles, and a theme names its `scheme` | (a): each ground comes from its programme's own material, and a viewer tells the series apart at a glance |
| M8 | How a theme reaches renderers and the cache | (a) `scene.Env.Theme`, never nil, and a `theme` field in the segment key that holds the digest above proxy fidelity and stays empty at proxy; (b) the same field of `Env`, with each styled renderer folding the digest into its `Key`, and fcb6 D8 unchanged; (c) the digest in every scene's key | (a): a theme edit re-renders the styled scenes and the themed caption strips, which the cut draws outside any renderer, and leaves every proxy card cached; (b) misses the strip, and (c) re-encodes proxy cards that do not change |
| M9 | A terminal's colours | (a) a stock ANSI palette (Tango here) on a neutral ground the theme picks from the brand, OKOS `ink` and Tableaux `surface`, with the prompt in a brand colour; (b) the stock palette on a brand-coloured ground: on Foundation Blue, stock blue gives 1.8:1 and bold blue 3.9:1; (c) sixteen colours derived from the brand | (a): program output stays legible whatever it colours, and the brand shows in the ground, the prompt and the frame |

The scenes' content is a sample from the Tableaux series (cd86), and `gen.py` lays the stills out by hand; the review
judges the motifs, not the layout of each form, which 38b5, 082b and 0ed2 own.
