# Design fcb6: Walking skeleton

`tudeo cut` turns a piece's YAML into a scratch cut: each scene's narration is synthesised through the command template
(M6), each visual renders as a proxy card (M1; the caption strip goes under S15), each scene holds for its
narration plus its pad (M2), and `ffmpeg` joins the cached segments into one MP4 (M4, M5, M9). The design keeps the
functional prototype's pipeline and settles the thirteen unknowns that
[`docs/function/fcb6.md`](../function/fcb6.md) leaves for this gate. Seven choices shape it:

- **A scene renderer seam** (D1). Every form renders through one Go interface and a registry keyed by form and
  fidelity. The proxy renderer serves every form, so a scene without a better renderer still cuts. The later form
  tasks plug into this seam.
- **Two caches with narrow keys** (D7, D8). Narration WAVs and scene segments are cached apart. Each key hashes only
  the inputs that change the output, so reordering scenes, editing an unknown field, or changing only a visual costs
  no synthesis.
- **Embedded fonts and measured layout** (D4, D5). The DejaVu fonts ship inside the binary, and text wraps by its
  measured width, so a card never overflows and nothing needs discovering.
- ~~**Captions in pages** (D6).~~ Withdrawn by S15: a cut burns in no captions.
- ~~**Captions follow the voice** (D14).~~ Withdrawn by S15, with the `captions` setting and `--captions`.
- **Warnings over errors** (D12). Only input that leaves no cut to make, or makes the output ambiguous, stops a cut.
  Every warning names a file, a line and a column.
- **Concurrent rendering** (D10). Scenes render on up to four workers, and the output stays the same whatever the
  order of completion.

## The model

### Packages

| Path | Holds |
|---|---|
| `cmd/tudeo` | The command line: `cut`, `version`, `help`; flags, exit codes, signals |
| `internal/config` | The configuration file (kept from the prototype, plus a warning for unknown keys) |
| `internal/workspace` | The workspace root and the series files (D2, D3) |
| `internal/piece` | Parsing, positions, warnings, voice, pad and captions resolution, speech and caption text |
| `internal/scene` | The renderer interface, the fidelity ladder, the registry (D1) |
| `internal/proxy` | The proxy card renderer for every form (D4) |
| `internal/fonts` | The embedded fonts and text layout (D4, D5) |
| `internal/narrate` | The synthesiser template and the narration source seam (D9) |
| `internal/media` | `ffmpeg` and `ffprobe`: discovery, version, runs, durations, segments, concatenation (D11) |
| `internal/cut` | Planning, keys, cache, workers, lock, pruning, assembly (D7, D8, D10) |

Every package stays under `internal/`: the form renderers live in this module, so no package needs exporting.

### D1. The scene renderer seam

> **Amended by S19 (2026-12-21).** `Scene` gains `Bookend`, true for the first and the last scene of the piece, and
> holds no other position.

```go
// Package scene defines the seam between a cut and the renderers of the visual forms.
package scene

// Fidelity is a rung of the fidelity ladder (DESCRIPTION.md § 4.2).
type Fidelity int

const (
	Proxy Fidelity = iota
	Sketch
	Rendered
	Final
)

// ParseFidelity reads a scene's `fidelity` field; "" means Proxy.
func ParseFidelity(s string) (Fidelity, error)

// String returns the field's spelling: proxy, sketch, rendered or final.
func (f Fidelity) String() string

// Scene is what a renderer sees of one scene.
type Scene struct {
	ID       string
	Form     string
	Fidelity Fidelity       // the fidelity the piece requests
	Visual   map[string]any // the visual block as YAML decodes it; nil when absent
	Dir      string         // the piece file's directory, against which a relative source resolves
}

// Env holds what every renderer may use. Later tasks add fields, such as the theme (a214).
type Env struct {
	Fonts  *fonts.Set
	FFmpeg *media.FFmpeg
	Work   string // a scratch directory of this render alone, removed after it
}

// Output is a rendered visual.
type Output struct {
	Path     string        // a 1920×1080 PNG, or an MP4 holding one H.264 stream at 1920×1080 and 30 fps
	Duration time.Duration // 0 for a still; the clip's own length otherwise
}

// A Renderer renders one form at one fidelity.
type Renderer interface {
	// Name identifies the renderer and its version in the cache key, such as "proxy/1".
	Name() string
	// Check returns the path, within the visual block, of each field the renderer does not know,
	// such as "steps[1].pause". The cut turns each into a warning with its position.
	Check(s Scene) []string
	// Key returns what outside the visual block changes the output, such as a source file's digest
	// or a tool's version. The proxy renderer returns "".
	Key(ctx context.Context, s Scene, env Env) (string, error)
	// Render writes the visual into env.Work.
	Render(ctx context.Context, s Scene, env Env) (Output, error)
}

// Register adds the renderer of a form at a fidelity. Registering a pair twice panics.
func Register(form string, f Fidelity, r Renderer)

// Lookup returns the renderer registered for the form at the highest fidelity not above f, and the
// fidelity it delivers. It falls back to the proxy renderer for every form, a form never registered included.
func Lookup(form string, f Fidelity) (Renderer, Fidelity)
```

Registration happens in each renderer package's `init`, and `cmd/tudeo` imports the packages. A renderer error is no
cut error: the cut warns and renders the scene's proxy card in its place (DESCRIPTION.md § 5).

### D2. The workspace

The workspace root is the nearest directory, from the piece file's own directory upward, that holds `programme.yaml`.
Without one, the current directory is the root, as in the prototype. Cuts go to `<root>/cuts` unless `--out` names
another directory, which resolves against the current directory (M9).

```go
// Package workspace finds a piece's production workspace and its series.
package workspace

type Workspace struct {
	Root      string
	Programme bool // Root holds programme.yaml
}

// Find returns the workspace of the piece at piecePath, falling back to cwd.
func Find(piecePath, cwd string) (Workspace, error)

// Series holds what the cut reads of a piece's series (D3).
type Series struct {
	Name     string // "" when the piece has no series
	Voice    string
	Captions piece.Captions
}

// Series returns the piece's series.
func (w Workspace) Series(p *piece.Piece) (Series, []piece.Warning)
```

### D3. The series voice and captions (M7, Q9)

> **Amended by the visual motifs' design (a214 D11, 2026-12-20).** The series also supplies the piece's theme:
> `workspace.Series` gains `File`, `Theme` and `ThemePos`.

> **Superseded by S15 (2026-12-18).** The cut reads no `captions` field; the series file supplies the voice alone.

A piece's series is `<root>/series/<name>.yaml` when the piece states `series: <name>`. Otherwise it is the series
file under `<root>/series/` whose `pieces` list names the piece. When two files name it, the first by file name wins,
with a warning. The cut reads only `series`, `pieces`, `voice` and `captions` from a series file, and ignores the rest without
warning, since `tudeo check` validates series files (6d63). An unreadable or malformed series file warns and supplies
no voice. The voice resolves from the scene, then the piece, then the series, then `default_voice`. An empty result is
an error.

### D4. The proxy card

The proxy renderer draws a 1920×1080 PNG in one `ffmpeg` run: a `color` source of `0x1e2430` and `drawtext` filters
reading text files with `expansion=none`. The geometry and the colours are the prototype's:

| Element | Font and size | Colour | Box (x, y, width, height) |
|---|---|---|---|
| Header | Sans 30 | `0x8a93a6` | 60, 50, 1800, one line |
| Body | per form, below | `0xf2f2f2` | 60, 110, 1800, 680, centred both ways |
| ~~Caption strip (drawn by the cut, D6)~~ Withdrawn by S15 | Sans 34, line spacing 12 | `0xc9d1e0` on `0x11151d` | strip 0, 820, 1920, 260; text 60, 850, 1800, 4 lines |

The header reads `<id> · <form> · proxy`, or `<id> · <form> · proxy (sketch requested)` when the piece requests a
fidelity that no renderer delivers yet. It omits the scene's position, which the prototype showed, so reordering scenes
renders nothing (D8, Q3).

| Form | Fields it knows | Body | Face, start size |
|---|---|---|---|
| `text` | `heading`, `subheading`, `points` | `heading`; a blank line and `subheading`; a blank line and `•  <point>` for each of `points` | Sans 64 |
| `terminal-static` | `lines` | each of `lines` | Mono 44 |
| `terminal-interactive` | `steps`, each a mapping of `type` and `wait` | `$ <type>` for each step that has `type`; a blank line; `[a scripted terminal session]` | Mono 48 |
| any other, an unknown form included | `describe`, `source` | `describe`, else `source: <source>`, else the scene id | Sans 52 |

`Check` reports every field outside the form's set, at any depth. A field of the wrong shape, such as a
mapping where text belongs, warns and is ignored; a number or a Boolean reads as its text. A text scene without a
heading and points, or a form with nothing to show, shows its id and warns that the scene has no visual.

> **Amended by S16 (2026-12-20).** The generic row reads `source` only where the form's schema names it, and the
> schemas, not `Check`, report unknown fields to the author.

### D5. Fonts and layout

`internal/fonts` embeds DejaVu Sans and DejaVu Sans Mono 2.37 (`go:embed`, 1.1 MB), unmodified, taken from the
upstream DejaVu release rather than Debian's package, with their licence in `internal/fonts/LICENSE`. On the first cut
it writes them to `<out>/.cache/fonts/<digest>-sans.ttf` and `-mono.ttf` for `ffmpeg`, and the licence beside them as
`<digest>-LICENSE`, since the licence asks for its notice with every copy. Text is measured with
`golang.org/x/image/font/opentype` at 72 dpi, where a size in points equals `drawtext`'s `fontsize` in pixels.

```go
// Package fonts embeds the proxy cards' typefaces and lays text out with them.
package fonts

// Face is one embedded typeface.
type Face int

const (
	Sans Face = iota // DejaVu Sans
	Mono             // DejaVu Sans Mono
)

// Set holds the installed font files.
type Set struct{ dir string }

// Install writes the embedded fonts under dir, unless they exist there, and returns the set.
func Install(dir string) (*Set, error)

// Path returns the file of a face, for drawtext's fontfile.
func (s *Set) Path(f Face) string

// Digest returns the SHA-256 of both fonts, for the segment key.
func Digest() string

// Fit lays paragraphs out in a box of width×height pixels. It wraps each paragraph at word boundaries (Sans)
// or at characters (Mono), breaking a word wider than the box at characters. While the lines overflow the
// height, it shrinks the size by a tenth, rounded down, to no less than minSize. If they still overflow, it keeps
// the lines that fit and ends the last of them with "…", and truncated is true.
func Fit(f Face, paras []string, size, minSize, width, height, spacing int) (lines []string, used int, truncated bool)
```

The body fits with `minSize` 24 and spacing 12; a truncated body warns. ~~The caption fits at a fixed 34 (`minSize` 34)
in unbounded height, and D6 pages it.~~ Under S15 D5 fits no caption, and the body's box takes the whole frame. The
measurement trial shows why measured wrapping is necessary: 88 characters at 34 points measure from 832 to 2959 pixels, so the prototype's fixed width of 88 characters can overflow the
1800-pixel strip.

### D6. The hold and the caption pages (M2, M3, TQ5)

> **Superseded by S15 (2026-12-18).** The hold stands; the caption pages and the strip (the second paragraph) go,
> and the cut draws nothing over the visual.

A scene's hold is `ceil30(max(visual, narration) + pad)`, where `ceil30` rounds up to a whole frame. A proxy card's
visual lasts 0 s. The audio is the narration followed by silence, cut at the hold; a scene without narration is
silent and holds for its pad. Each scene therefore ends in at least its pad of silence, so every seam joins silence to
silence.

Where D14 shows a scene's caption, the cut draws the strip of D4 over the visual, whatever renderer delivers it. The
caption is `Caption(narration)` laid out by D5. Up to four lines make one page, shown for the whole hold. A longer
caption splits into pages of four lines. If `s` is the number of spoken words before a page's first word, `S` the
spoken words in the scene and `n` the narration's duration, the page appears at `ceil30(n × s / S)`. It stays until
the next page appears; the last page stays to the end of the hold. A `[[cue]]` marker counts as no spoken word. The
segment's `drawtext` filters carry `enable='gte(t,a)*lt(t,b)'` with these times. Where D14 omits the caption, the
cut draws neither the strip nor the text, and the proxy card's body keeps its box, so a card looks the same either way
above the strip's place.

### D7. The narration cache and the narration source (M4, M6)

```go
// Package narrate yields a scene's narration audio.
package narrate

// Narration identifies one scene's narration.
type Narration struct {
	Piece, Scene string
	Text         string // Speech(narration): cue markers removed, whitespace collapsed
	Voice        string
}

// A Source yields narration audio. Synth is the only source here; a recorded take is another (043c).
type Source interface {
	// Key returns what changes the audio.
	Key(n Narration) string
	// Audio writes a WAV to out.
	Audio(ctx context.Context, n Narration, out string) error
	// Synthetic reports a synthetic voice, which a caption in `auto` mode accompanies (D14). Synth returns true.
	Synthetic() bool
}

// Synth runs the command template under `sh -c`. It replaces {voice}, {voices_dir} and {out} with single-quoted
// values and passes every other character, `${HOME}` included, to the shell unchanged. The text goes on stdin.
type Synth struct{ Template, VoicesDir string }
```

`Synth.Key` hashes the text, the voice, the template and the voices directory. The WAV goes to
`<out>/.cache/narration/<key>.wav` through a `.part.wav` file and a rename. A WAV must show an audio stream of positive
duration to `ffprobe`. The template stays a shell command: no native Windows build exists (TQ9), and a remote
synthesiser is a template such as `ssh host piper …` whose quoting is the author's. A voice model's content is not
hashed; `--fresh` re-renders after replacing a model in place.

### D8. The segment cache

> **Amended by S17 (2026-12-21).** `cut.Lock` offers this cache's lock to `tudeo voice`.

A key is the first 16 hexadecimal digits of the SHA-256 of a canonical JSON document, its object keys sorted:

```json
{ "version": 2, "format": "1920x1080@30 h264/yuv420p aac/48000/2 mp4",
  "scene": { "id": "...", "form": "...", "fidelity": "...", "visual": { } },
  "renderer": { "name": "proxy/1", "delivers": "proxy", "key": "" },
  "narration": "<narration key>", "caption": "<caption text, or empty when omitted>", "pad": "600ms",
  "ffmpeg": "<first line of ffmpeg -version>", "fonts": "<font digest>" }
```

The scene's position, its unknown fields and its YAML formatting stay out of the key. The `version` field rises with
every change to rendering or to the cache layout, and starts here at 2, since the layout differs from the prototype's.
The cache lives under `<out>/.cache/`:

| Path | Holds |
|---|---|
| `fonts/` | The embedded fonts and their licence (D5) |
| `narration/<key>.wav` | Narration (D7) |
| `segments/<key>.mp4` | A scene's segment: video and audio at the cut's format |
| `pieces/<piece>.keys` | The narration and segment keys of the piece's last successful cut |
| `pieces/<piece>.concat` | The concat list of that cut |
| `lock` | The `flock` that one cut at a time holds on this directory |

Every file arrives through a `.part` name and a rename, so an interrupted cut leaves no partial entry. After a
successful cut, `tudeo` writes the piece's `.keys` and removes every narration and segment file that no `.keys` file in
the directory names. `--fresh` renders every scene and narration again and overwrites the entries.

### D9. Narration source selection

Every scene's narration comes from `Synth` here. The cut asks a `func(Narration) Source` for the source, and 043c
replaces that function to choose a take where one exists.

### D10. The cut

> **Amended by S17 (2026-12-21).** `Result` gains `Scenes`, and the package gains `Lock`.

```go
// Package cut renders a piece's scenes and assembles a scratch cut.
package cut

type Options struct {
	Out      string // "" means <workspace root>/cuts
	Fresh    bool
	Jobs     int            // 0 means min(4, runtime.NumCPU())
	Captions piece.Captions // CaptionsUnset means no override (D14)
	Config   config.Config
	Log      io.Writer // progress
}

type Result struct {
	Path             string
	Duration         time.Duration
	Rendered, Cached int             // segments
	Synthesised      int             // narrations
	Warnings         []piece.Warning // rendering's warnings, such as a fallback or a truncated body
}

// Run cuts the piece, or stops at the first error after the scenes in progress finish or are cancelled.
func Run(ctx context.Context, p *piece.Piece, ws workspace.Workspace, o Options) (Result, error)
```

`Run` takes the lock, probes `ffmpeg` (D11), installs the fonts, and plans every scene: the voice, the pad, the
renderer, the narration source, the captions mode, the narration key and the segment key. It then renders the missing segments on `Jobs` workers. A worker
synthesises the narration if its WAV is missing, renders the visual, and encodes the segment in one `ffmpeg` run:
a still loops (`-loop 1 -framerate 30`) and a clip extends its last frame (`tpad=stop_mode=clone`); the strip and the
caption pages are drawn where D14 shows the caption; `apad` and `-t <hold>` fix the length; `libx264 -preset veryfast
-pix_fmt yuv420p` and `aac -ar 48000 -ac 2` encode it. When every segment exists, the concat demuxer joins them with
`-c copy` into `<out>/<piece>.mp4.part`, renamed into place. Progress prints one line per scene in scene order, each
as soon as it and every earlier scene are done, so the log is the same for every `Jobs`:

```
 3/10 queue          12.5s  rendered
```

A last line gives the cut's path and length. The prototype's elapsed time moves to `--verbose`, the only clock reading
in the output.

### D11. Media

`media.Probe` finds `ffmpeg` and `ffprobe` on `PATH` before any scene renders and reads `ffmpeg -version`'s first line
for the key. Each run passes `-hide_banner -loglevel error`, uses `exec.CommandContext`, and returns the last 400 bytes of
its standard error on failure. Durations come from `ffprobe -show_entries format=duration`.

Concatenation copies streams. Measured on the function demonstration's ten segments, each segment's audio and video
differ by 14 ms at most, and the joined cut differs by 18 ms (`-c copy`) or 37 ms (audio re-encoded). The concat
demuxer starts each file's streams together, so the differences do not accumulate. The pad's silence makes the seams
inaudible (D6).

### D12. Input, failure and behaviour

The functional prototype deferred these cases. A warning prints to standard error as `<file>:<line>:<column>: warning:
<message>`, in document order, and the cut goes on. An error prints `tudeo: <message>` and exits 1. Usage errors exit
2, and an interrupt exits 130. The parser decodes into `yaml.Node` to keep positions.

| Case | Behaviour |
|---|---|
| Piece file unreadable, invalid YAML, or not a mapping at the top | Error, with the position `yaml.v3` reports |
| `piece` missing or empty | Warning; the file's base name without extension names the cut |
| `piece` holding `/`, `\` or a leading `.` | Error |
| `scenes` missing, empty or not a list; a scene not a mapping | Error |
| A scene's `id` missing or repeated | Error, naming both positions for a repeat |
| `form` missing or not a known form | Warning; the generic proxy card |
| `fidelity` not one of the four rungs | Warning; proxy |
| `fidelity` above every registered renderer | No warning; the header notes the request (D4) |
| An unknown field, at any level | Warning (M8) |
| A field of the wrong shape | Warning; the field is ignored (D4) |
| Narration empty, or only cue markers | Warning; the scene is silent and holds for its pad |
| `pad` not a non-negative duration | Warning; the next level's pad applies |
| `captions` not `auto`, `on` or `off` | Warning; the next level's setting applies |
| `--captions` not `auto`, `on` or `off` | Usage error |
| No voice after resolution | Error |
| Series file unreadable or malformed; two series name the piece | Warning (D3) |
| Configuration file malformed | Error; an unknown key warns |
| `ffmpeg` or `ffprobe` not on `PATH` | Error before any scene renders |
| Lock held by another cut | Error naming the directory |
| Synthesiser exits non-zero, writes nothing, or writes no audio | Error naming the scene, the voice and the template, with its standard error's tail |
| A renderer fails | Warning; the scene renders as its proxy card |
| `ffmpeg` fails on a segment or the concatenation | Error, with its standard error's tail |
| Interrupt (SIGINT, SIGTERM) | Cancels every run, removes `.part` files, keeps finished cache entries, exits 130 |

### D13. Command line

`tudeo cut <piece.yaml> [--fresh] [--out DIR] [--jobs N] [--captions auto|on|off] [--verbose]`, with flags before or after the piece;
`tudeo version`, which prints the module version from the build information; `tudeo help`. `tudeo init`, `check`,
`scene` and `doctor` stay with their tasks.

### D14. The captions setting (Q9)

> **Superseded by S15 (2026-12-18).** No `captions` setting exists: the field warns as unknown at scene and piece
> level, `--captions` is gone, and the segment key holds no caption. Caption files and the transcript stay with 043c.

```go
package piece

// Captions is a burned-in caption mode.
type Captions int

const (
	CaptionsUnset Captions = iota // the field is absent; the next level applies
	CaptionsAuto                  // a caption while the narration is synthetic
	CaptionsOn                    // a caption always
	CaptionsOff                   // no caption
)

// ParseCaptions reads a `captions` field or the --captions flag; "" means CaptionsUnset.
func ParseCaptions(s string) (Captions, error)

// ResolveCaptions returns the scene's mode: the override, then the scene, then the piece, then the series,
// then CaptionsAuto.
func (p *Piece) ResolveCaptions(s Scene, series, override Captions) Captions
```

`captions` is a field of the scene, the piece and the series. A scene shows its caption when its mode is `on`, or `auto`
with a source whose `Synthetic` is true. Every narration here is synthetic, so `auto` shows every caption, as M1 has
it. A recorded take (043c) turns `auto` off for its scene. The setting governs only captions burned into the picture;
caption files and transcripts (§ 7, Publish) stay with 043c, which writes them whatever the setting. Switching the mode
changes the segment key through its `caption` field alone, so it re-encodes segments and synthesises nothing.

### What the design keeps and drops

It keeps the configuration file and its defaults, the template's quoting and stdin, `drawtext` with `textfile` and
`expansion=none`, the geometry and colours, the per-scene encode, and the stream-copy concatenation. It drops the
position in the header and the key, the whole-YAML key, the fixed font paths, the 88-character wrap, the union of
visual fields, the error on a bad pad, the serial loop, and the tie between the strip and the proxy renderer.

### Execution environments

> **Amended by the owner (2026-12-21).** The native host may be Debian 13 or a derivative, as platform support's
> rulings state: the author's native host runs Linux Mint 22.3, whose `ffmpeg` is 6.1.1, the version on which CI's
> `ubuntu-latest` already runs every test. The integrate gate runs there.

Debian 13 on amd64, natively and under WSL2. The cut needs no display, so WSLg plays no part. Tools: `ffmpeg` as Debian 13 ships
it, with `libx264` and `libfreetype` (7.1.5 runs the demonstration; earlier versions are untested) and a synthesiser
reachable by the template (Piper, `piper-tts` 1.9.1, runs the demonstration). Building needs Go 1.27. CI runs the
tests on GitHub's `ubuntu-latest`. The design claims nothing for macOS, native Windows or arm64; 6e8c owns the platform
matrix.

> **Amended on 2026-12-22.** CI runs on GitHub's `ubuntu-24.04` (effc96f), which the designs that name `ubuntu-latest`
> assumed it to be (0ed2: Graphviz 2.42.2, `ffmpeg` 6.1.1). `ubuntu-latest` has moved to an image with Graphviz 14,
> whose SVG the vector tests do not accept; a later Graphviz waits, as platform support's rulings defer platform
> diversity. Where a design here names `ubuntu-latest` for CI, read `ubuntu-24.04`.

### Performance

A segment costs about one synthesiser start, plus synthesis in proportion to the text, plus an encode in proportion to
the hold. The prototype measures 4.4 s per scene serially on the reference host, 12 threads under WSL2. With four workers,
a cold cut of `n` scenes costs about `ceil(n / 4) × 4.4 s` plus a second to join. A re-cut costs one segment per changed
scene, and one narration per scene whose speech, voice or template changed.

> **Amended at integrate (2026-12-22).** The model above predates the rendered forms. On the native host a cold cut
> of the test piece at `--jobs 4` takes 32.1 to 32.9 s: synthesis dominates, since one Piper call spends about 10 s
> of CPU in 1.3 s, so four workers share the host's threads and do not run in parallel at full speed. See
> "Amendment at integrate (2026-12-22)".

## Conformance to the texts

- **DESCRIPTION.md § 4.1 and M2.** The hold follows the one rule; D6 adds the rounding to whole frames.
- **§ 4.2, § 5, M1 and M3.** The proxy card shows the intended visual and the caption strip, with cues as literal
  markers. Fidelity fallback gives § 5's guarantee that a cut never fails for want of one scene. § 5 is silent on
  captions too long for the strip; D6 pages them by § 4.1's word-position rule (TQ5).
- **§ 7, M4 and M9.** The scene cache, `--fresh`, `cuts/` and `--out`. M4 keys the cache "by the scene's content"; D8
  reads that as the content that changes the output.
- **M1 and Q9.** M1 puts the caption strip on every proxy card. Q9 keeps that as the default, `auto` with synthetic
  narration, and lets a producer turn it off.
- **§ 9 and M7, M8.** The minimum fields, with `captions` added by Q9, the voice and pad orders, and the warnings. § 9 lists `source` among the
  fields accepted without effect; the proxy card now shows it when `describe` is absent, which § 9 does not forbid.
- **§ 10, M5 and M6.** The format, the template and Piper as the default. § 10 says where cuts live within a
  workspace but not how `tudeo` finds the workspace; D2 decides.
- **§ 13.** No tool beyond `ffmpeg` and a synthesiser: the embedded fonts add no installed dependency.
- The mockup's header showed the scene's position; D4 drops it (Q3). The mockup stays as drawn.

## Assumed interfaces

No accepted design states a row about fcb6, since this is the project's first design.

| # | Assumption | Confirmed by |
|---|---|---|
| A1 | The piece schema keeps § 9's minimum fields, `captions` at scene, piece and series level included, with D4's, D12's and D14's meanings; `tudeo check` reuses `piece.Parse` and `piece.Warning`, and the schemas replace the cut's known-field sets | 6d63 design |
| A2 | `tudeo init` writes `programme.yaml` at the workspace root and lists `cuts/` in `.gitignore`, which D2 relies on | 6d63 design (Q6) |
| A3 | A theme reaches renderers as a field of `scene.Env`; the proxy card stays unstyled under every theme | a214 design |
| A4 | Each form's renderers implement `scene.Renderer` and register by form and fidelity; a missing tool is a render error, which falls back to proxy | 38b5, 082b, 0ed2, 6ad6, d28b designs |
| A5 | A recorded take is a `narrate.Source` keyed by the take file's digest, chosen through D9, whose `Synthetic` returns false; caption files and transcripts derive from `piece.Caption`, whatever D14's setting | 043c design |
| A9 | A caption burned over a visual above proxy fidelity omits the `[[cue]]` markers and takes its style from the theme; until then the cut draws D4's strip | 043c and a214 designs |
| A6 | `tudeo doctor` reports from `media.Probe` and the registry | 6e8c design |
| A7 | `sources` stays a piece-level field that the cut accepts without effect | 3fac and 6d63 designs |
| A8 | The extraction brief quotes YAML scalars that contain a comma inside a flow mapping | 8f24 design |

## Tests

Every test runs under `go test ./...` with no network and no clock: the end-to-end tests use
`testdata/fake-synth.sh` and skip without `ffmpeg`; the tests compare durations, counts and keys, never elapsed time.

| # | Test | Proves |
|---|---|---|
| T1 | `piece` table over `testdata/pieces/cases/*.yaml`, each with a golden `.warnings` file | Every row of D12 that the parser owns: errors, warnings, positions and document order |
| T2 | Voice resolution over scene, piece, series and default, with a workspace fixture holding `programme.yaml` and two series | D3, M7, the first-by-name rule and its warning |
| T3 | Pad resolution, a bad pad at each level included | M2 and its D12 row |
| T4 | `Speech` ~~and `Caption`~~ on cues, whitespace and markers at the edges | M3; S15 removes the `Caption` half |
| T5 | `workspace.Find` from nested directories, with and without `programme.yaml` | D2 |
| T6 | `config.Load`: the three paths, `~` expansion, an unknown key, a malformed file | The configuration's D12 rows |
| T7 | `Fit`: wrapping, a long word, Mono wrapping by characters, shrinking, the floor, truncation, with golden line sets | D5 |
| ~~T8~~ | ~~Caption pages: page times for one, two and three pages, cue markers among the words~~ | ~~D6~~ Removed by S15 |
| T9 | `ParseFidelity`, `Lookup` fallback, and registration twice panicking | D1 |
| T10 | Proxy `Check` per form, nested `steps` included, and the body text per form | D4 |
| T11 | Key stability: the same inputs give the same key; each input of D8 changes it; position, an unknown field and YAML formatting do not | D7, D8 |
| T12 | Synthesiser template: values with spaces and quotes, `${HOME}` passed through, a failing template, a template writing nothing or a non-WAV | D7 and its D12 rows |
| T13 | End-to-end cut of `t01-plan-in-git`: one video and one audio stream at M5's format; the length equals the sum of holds within one frame per scene | M5, D6, D10 |
| T14 | Re-cut after editing one narration: `Rendered` 1, `Synthesised` 1; after editing one visual: `Rendered` 1, `Synthesised` 0; after reordering: `Rendered` 0; with `--fresh`: all | M4, D7, D8 |
| T15 | Pruning: an edited scene's old entries go, another piece's entries stay | D8 |
| T16 | Seams: a 30-scene generated piece's cut has audio and video lengths within 43 ms (two AAC frames) | D11: no accumulation |
| T17 | `Jobs` 1 and 4 give the same keys, the same progress log and the same concat list | D10 |
| T18 | Cancelling the context when the first segment completes leaves no `.part` file, and a re-cut renders only the unfinished scenes | D8, D12 |
| T19 | A test renderer that fails falls back to the proxy card with a warning | D1, D12 |
| T20 | An empty `PATH` stops the cut before any scene; a held lock stops a second cut | D11, D12 |
| ~~T21~~ | ~~A caption of three pages renders, and the frames at each page's time differ in the strip~~ | ~~D6~~ Removed by S15 |
| ~~T22~~ | ~~Captions resolution: the override, the scene, the piece, the series and the default, an invalid value at each level; `auto` with a test source whose `Synthetic` is false~~ | ~~D14 and its D12 rows~~ Removed by S15 |
| ~~T23~~ | ~~A cut with `--captions off`: `Rendered` equals the scene count and `Synthesised` 0; a frame's strip region holds only the background colour~~ | ~~D6, D8, D14~~ Removed by S15 |

Performance tests run by hand at integrate, on the reference host with Piper and the test piece. P1: a cold cut at
`--jobs 4` takes at most 40 s (30 s before the amendment at integrate). P2: a one-narration edit re-cuts in at most 8 s.
P3: a re-cut with every segment cached takes at most 3 s. The legibility of cards and captions falls to validate, since
only eyes judge it.

Two trials back the design: the seam measurement in D11, on the function demonstration's segments with `ffmpeg`
7.1.5, and the measurement trial in D5, with `golang.org/x/image` v0.49.0 against DejaVu Sans 2.37. `gofmt` parses
every Go block here. No trial compiles the declarations against `main`, since they replace the prototype's packages
rather than extend them.

## Field evaluation criteria

The validate gate applies these to the first real Tableaux piece, cut on the reference host:

| # | Criterion |
|---|---|
| V1 | The author reaches a first scratch cut within five minutes of the piece's YAML existing |
| V2 | Every card and caption reads at full size and in a half-size window |
| V3 | The author judges the piece's direction from the cut alone |
| V4 | A one-scene edit returns a new cut within 30 s |
| V5 | No cut fails for a reason of content; every warning names a line the author can fix |
| V6 | No gap, click or drift is audible at a seam |

## Externally sourced components

| Component | Version | Licence | Use |
|---|---|---|---|
| Go | 1.27 | BSD-3-Clause | Build |
| `gopkg.in/yaml.v3` | v3.0.1 | MIT and Apache-2.0 | Parsing, kept |
| `golang.org/x/image` | v0.49.0 | BSD-3-Clause | Text measurement (Q2) |
| DejaVu Sans, Sans Mono | 2.37 | Bitstream Vera licence, DejaVu's changes in the public domain; free to embed and redistribute with the notice | Proxy cards (Q1) |
| FFmpeg with libx264 | 7.1 (Debian 13) | LGPL and GPL; run as a process, not linked | Every render |
| Piper (`piper-tts`) and its voices | 1.9.1 | GPL-3.0-or-later; each voice its own; run as a process, not distributed | The default synthesiser |

## Implementation notes

Each step builds and passes its tests alone:

1. `internal/fonts`: the embedded fonts with `LICENSE`, `Install`, `Fit` (T7).
2. `internal/piece` on `yaml.Node`, with `Warning` and `Captions` (T1, T3, T4, T22).
3. `internal/config` warning on unknown keys (T6); `internal/workspace` (T2, T5).
4. `internal/scene` and `internal/proxy` (T9, T10, T19).
5. `internal/media` and `internal/narrate` (T12).
6. `internal/cut`: keys, cache layout, lock, workers, pruning, captions, assembly (T11, T13 to T18, T20, T21, T23).
7. `cmd/tudeo`: `--jobs`, `--verbose`, exit codes, signals, `version` from the build information.

The prototype's packages turn into these; `internal/cut/card.go` moves to `internal/proxy`. The test piece and
`fake-synth.sh` stay. `go.mod` gains `golang.org/x/image`. CI keeps its `ffmpeg` install and drops `fonts-dejavu-core`.
The README's "Building" note changes to point at this design. The release task ships a third-party notices file in
each archive, holding the notices of the fonts, `yaml.v3`, `x/image` and Go's runtime. `docs/function/fcb6.md` stays as the function gate's record.

The plan shows two findings, which the owner accepts (Q5, Q6). The form tasks 38b5, 082b, 0ed2, 6ad6 and d28b, and 043c, require
fcb6 at function for "the scene renderer interface", but D1 and D9 fix that interface here, at design. Each needs
`{ id: "fcb6", from: design, to: design }`. And § 10 lists `tudeo init`, which no task's description claimed; 6d63 now
claims it. The plan carries both changes, with a reference to this design from each task they touch.

## Decisions at review

1. **Q1, embedded fonts (D5).** The binary embeds DejaVu Sans and Sans Mono 2.37, 1.1 MB, under their licence.
   Alternative: require Debian's `fonts-dejavu-core` at its fixed paths, a further package every host must install.
2. **Q2, `golang.org/x/image` (D5).** Measured wrapping, so a caption or a card never overflows. Alternative: wrap by
   characters at a width safe for the widest glyph, about 50 characters a line at 34 points.
3. **Q3, no position in the header (D4, D8).** Reordering scenes renders nothing. Alternative: keep `n/total`, as the
   mockup drew it, and re-render every scene whose position changes.
4. **Q4, caption pages (D6).** A caption past four lines pages by word position. Alternative: shrink the caption, then
   truncate it with a warning.
5. **Q5, `requires` edges.** Add `{ id: "fcb6", from: design, to: design }` to 38b5, 082b, 0ed2, 6ad6, d28b and 043c.
   Alternative: leave the edges at function, and let those designs read this one unbound.
6. **Q6, `tudeo init`.** 6d63 delivers `tudeo init` with the languages, since `programme.yaml` is its schema's file.
   Alternative: a new task under the root.
7. **Q7, workspace discovery (D2).** The nearest `programme.yaml` above the piece file marks the root, else the
   current directory. Alternative: always the current directory, as in the prototype.
8. **Q8, pruning (D8).** A successful cut removes cache entries that no piece's last cut names. Alternative: never
   prune, and leave deleting `cuts/` to the author.

9. **Q9, the captions setting (D14).** A `captions` field of `auto`, `on` or `off` at scene, piece and series level,
   with `--captions` as an override; `auto` shows a caption while the narration is synthetic. Alternative: the flag
   alone.

The decisions bind no other accepted design; Q5 and Q6 change the plan, which only the owner authorises.

The owner rules every decision as the text states it, on 2026-12-14: embedded fonts (Q1), `golang.org/x/image` (Q2),
no position in the header (Q3), caption pages (Q4), the six `requires` edges (Q5), `tudeo init` in 6d63 (Q6), workspace
discovery from the piece file (Q7) and pruning after each successful cut (Q8). The owner raises Q9 at review, since
release cuts with recorded narration need no caption to make up for a synthetic voice and some producers omit them,
and rules it as the text states it, on 2026-12-14. On Q1, the owner's question confirms that
embedding leaves `tudeo` under MIT: the fonts' licence is permissive, binds only the fonts, and asks for its notice
with every copy, which D5 and the implementation notes provide.

## Seam amendments (2026-12-15)

Eleven form and neighbouring tasks reached mockup on 2026-12-14 and 2026-12-15, and nine of them ask for changes to
D1's renderer seam or D9's selector. The implementation review found two more problems, in how a cut handles a failed
render. The owner rules twelve amendments, S1 to S12, each as recommended, on 2026-12-15. They bind this design and
every design that requires it at design. Each amendment names the mockup trade-offs it settles.

### The seam as amended

```go
package scene

// Stage is the part of the frame where a renderer above proxy puts everything the viewer must see (S4).
// A background may extend below it, under the caption strip.
var Stage = image.Rect(0, 0, 1920, 820)

// Timing places a scene's events in time, from the start of its segment (S3).
type Timing struct {
	Narration time.Duration            // the narration's length; 0 without narration
	Hold      time.Duration            // ceil30(Narration + pad): the scene's length unless the visual runs longer
	Cues      map[string]time.Duration // each [[cue]] at ceil30(Narration × s / S), the rule of D6's caption pages
}

// Source is a source the scene cites: its name in the piece, where it lives, and the cited commit (S5).
type Source struct {
	Name, URL, Commit string
}

// Scene is what a renderer sees of one scene.
type Scene struct {
	ID       string
	Form     string
	Fidelity Fidelity       // the fidelity the piece requests
	Visual   map[string]any // the visual block as YAML decodes it; nil when absent
	Dir      string         // the piece file's directory, against which a relative source resolves
	Sources  []Source       // the sources the scene cites (S5); 082b adds it
	Timing   *Timing        // set for Render alone; nil during Check, Key and Timed (S3)
}

// Env holds what every renderer may use.
type Env struct {
	Fonts  *fonts.Set
	FFmpeg *media.FFmpeg
	Work   string                 // a scratch directory of this render alone, removed after it
	Warn   func(path, msg string) // a warning about the visual; the cut adds the position
	Theme  *motif.Theme           // the resolved theme, never nil (S5); a214 adds it and defines its type
	Media  string                 // the resolved media directory, holding takes/, photos/ and clips/ (S5, S6)
}

// Output is a rendered visual.
type Output struct {
	Path     string        // a 1920×1080 PNG, or an MP4 holding one H.264 stream at 1920×1080 and 30 fps
	Duration time.Duration // 0 for a still; the clip's own length otherwise
	Sound    *float64      // the gain in dB at which the cut mixes the clip's own audio under the narration; nil mutes it (S7); d28b adds it
}

// A Prober reports whether a renderer can run on this host, such as whether its tools are present (S2).
type Prober interface {
	Probe(ctx context.Context, env Env) error
}

// A Timer reports whether a scene's visual depends on its Timing (S12). A renderer without the method reads none.
type Timer interface {
	Timed(s Scene) bool
}

// Lookup returns the renderer registered for the form at the highest fidelity not above f for which usable
// returns true, and the fidelity it delivers. It falls back to the proxy renderer (S2).
func Lookup(form string, f Fidelity, usable func(Renderer) bool) (Renderer, Fidelity)

// Renderers returns every renderer that serves the form, the proxy renderer included (S1).
func Renderers(form string) []Renderer
```

`Renderer` keeps its four methods. In `internal/cut`, the selector gains a warning function (S10):

```go
package cut

// SourceFunc chooses the narration source of a scene (D9). It reports a problem, such as a stale take, through warn,
// and the cut adds the scene's position.
type SourceFunc func(n narrate.Narration, warn func(msg string)) narrate.Source
```

### The amendments

- **S1, unknown fields.** The cut warns of a field in the visual block that no renderer serving the form knows: a
  field is unknown when every renderer from `Renderers` returns it from `Check`. A scene at proxy fidelity that already
  states a sketch renderer's fields draws no warning, and no form task extends the proxy renderer's known fields. The
  per-form schemas of 6d63 replace this rule when they land (A1, 6d63 M6). Settles 082b's and 38b5's request. S16 makes
  that replacement.
- **S2, availability.** A renderer that implements `Prober` is probed once per cut, before planning. `Lookup` skips a
  renderer whose probe fails, so its scenes go to the next lower fidelity, not straight to proxy, and the cut warns
  once per renderer, naming the form and the fidelity its scenes get. `tudeo doctor` (6e8c) reports from the same
  probes. A missing tool therefore no longer reaches the fallback, and A4 changes accordingly. Settles 6e8c M5.
- **S3, timing.** The cut fills `Scene.Timing` after it has the narration and before it calls `Render`. Cue times
  follow word position (TQ5) by D6's rule, so a take (043c) moves them through its own length. A renderer that finds no
  time for a cue its visual names, because an edit removed the marker, warns through `Env.Warn` and places the event at
  the scene's start. The first form that renders states, as 38b5 and 6ad6 do, adds a helper to `scene` that turns
  stills, each labelled by a cue, into a clip of the scene's hold. Settles 38b5 M7 (against its recommendation),
  0ed2 M8, 6ad6 M3, d28b M6 and the timing half of 082b M6.
- **S4, the stage.** A renderer above proxy keeps everything the viewer must see within `Stage`, at every captions
  setting; the band from 820 to 1080 belongs to the caption strip and reads as a lower margin when no caption shows.
  A captions toggle therefore re-encodes and never re-records or re-captures. Settles 38b5 M4, 082b M7, 6ad6 M9, the
  box of 0ed2 M8, and the box of d28b M3.
- **S5, resources.** `Env.Theme` arrives with a214, which defines its type, and D8's segment key gains a `theme`
  field holding the theme's digest above proxy and nothing at proxy (a214 M8 (a)). `Env.Media` holds the media
  directory of S6. `Scene.Sources` lists the sources the scene cites with their URLs and commits, so `sources` takes
  effect through the renderers that read it, and A7 changes. A renderer folds into its `Key` whatever it reads from
  these fields: a file's digest, a commit. Settles a214 M8 and 082b M4's seam need.
- **S6, the media directory.** Each machine's configuration states `media_root`. A `media` field, resolved from the
  scene's piece, its series or the programme, by default the programme's name, names a directory beneath that root,
  which holds `takes/`, `photos/` and `clips/`. The repository names no machine's layout, and one backed-up directory
  serves a programme. Settles 043c M1 and d28b M1.
- **S7, sound.** A clip may carry its own audio, which the cut mixes under the narration at `Output.Sound` dB where it
  pads the narration today. The cut alone owns the segment's audio. d28b M7 decides the scene field and its default.
- **S8, the fallback's key.** A segment that falls back to the proxy card is cached under the key of the renderer that
  delivered it, the proxy's. The next cut misses, retries the failed renderer, and warns again while the fault lasts.
- **S9, repeated warnings.** The cut stores the warnings a render raises beside the cache entry it produces, as the
  path within the visual and the message, and repeats them whenever a cut uses that entry, with the scene's current
  position. Pruning removes them with their entry. The same inputs give the same warnings, cached or not.
- **S10, selector warnings.** `SourceFunc` receives a warning function. Selection happens while the cut plans, so its
  warnings repeat on every cut. Settles the seam half of 043c M4.
- **S11, where the code lands.** The fcb6 implementation takes the parts that belong to the cut and need no other
  task's types, before unit and integrate: `Stage`, `Timing` and its filling, `Prober` with the new `Lookup`,
  `Renderers` and S1's check, S8's key, S9's stored warnings, S10's warning function, and S12's visual cache. The
  rest arrives with the task that defines its content: `Env.Theme` with a214, `Env.Media` and `media_root` with the
  first of 043c, 6ad6 and d28b to reach implementation, `Scene.Sources` with 082b, and `Output.Sound` with d28b. S18
  takes 6ad6 out of the `Env.Media` clause, and S20 withdraws `Scene.Sources` from 082b.
- **S12, the visual cache.** The cut caches each rendered visual apart from its segment, under a visual key: the
  scene's form, the visual block, the renderer's name and key, the fidelity it delivers, the fonts' digest, and the
  `Timing` only when the renderer's `Timed` returns true. The segment key holds the visual key in place of those
  fields, beside the narration key, the caption, the pad and the `ffmpeg` version, and `CacheVersion` rises to 3. A
  narration edit therefore re-renders only a visual that reads its timing; any other visual stays cached and its
  segment re-encodes. The cache gains `visuals/`, and each piece's `.keys` file lists visual keys beside segment keys,
  so D8's pruning covers both. The owner raises the question of producers' script edits, which the workflow expects
  from the first scratch cut (DESCRIPTION.md § 7, stages 3 and 4).

Three effects of script edits need no further ruling. A deleted cue warns (S3). A take whose words change gives way
to the synthetic voice with a warning (043c M4, S10), so producers settle the words before they record. And an agent
that refines a piece starts from the piece as it stands and keeps the producer's words (8f24).

### Tests

The amendments add tests to the fcb6 implementation, with a test renderer registered for a form of its own:

- T24: an unknown field counts only when no renderer of the form knows it (S1).
- T25: a renderer whose probe fails gives way to the next lower fidelity, with one warning per cut (S2).
- T26: `Timing` reaches `Render` with cue times by word position, and is nil during `Check` and `Key` (S3).
- T27: a fallback segment is cached under the proxy's key; the next cut retries and warns again (S8).
- T28: a cut that reuses a cached entry repeats its warnings at the scene's current position (S9).
- T29: a selector's warning reaches the result with the scene's position (S10).
- T30: a narration edit re-encodes the segment of an untimed visual without rendering the visual, and re-renders a
  timed one (S12).

## Implementation review (2026-12-15)

The implementation lands at `1439b06`. Its departures from the design, all accepted:

- `Env` gains `Warn` and the nil-safe `Warnf`, so a renderer can warn of a field of the wrong shape (D1, D12).
- `Synth` holds the `ffmpeg` handle and checks that the synthesiser wrote audio of positive length (D7, D12).
- `cut.Options` gains `Source`, the selector of D9, so 043c and tests replace it without a package variable.
- A still's segment converts the PNG once and repeats the frame (`format=yuv420p,loop=loop=-1:size=1,fps=30`), which
  costs far less than decoding the PNG per frame.
- A text scene counts as having no visual only when its heading, subheading and points are all empty.
- The cache lock uses `flock`, so `tudeo` builds for Unix alone, which § 10's hosts already are (TQ9).
- The fallback is cached under the failed renderer's key, and a render warning prints only in the cut that renders.
  S8 and S9 replace both behaviours.

The fonts match the upstream DejaVu 2.37 archive byte for byte. Every test, T1 to T23, passes, and CI passes. P1 takes
27.5 s against 30, P2 4.8 s against 8, and P3 0.7 s against 3.

## Seam amendment (2026-12-16)

The review of a214's mockup finds that S12 undoes part of S5. S5 puts the theme's digest in the segment key, but S12
moves the visual's inputs into a visual key that holds no theme. A theme edit therefore changes the segment key, finds
the visual cached under an unchanged visual key, and re-encodes the old visual. The owner rules on 2026-12-16:

- **S13, the theme in the keys.** The visual key holds the theme's digest above proxy and nothing at proxy, so a
  theme edit re-renders every styled visual and leaves every proxy card cached. The segment key drops S5's `theme`
  field and holds instead a digest of the caption strip's style, the theme's caption slots and their face, only when
  the cut draws a themed strip (A9). The code arrives with `Env.Theme` in a214's implementation (S11), and a214's
  tests cover both keys.

The review of 043c's mockup finds that S6 stops at `takes/`, which 043c's narration takes, 6ad6's capture takes and
d28b share. The owner rules on 2026-12-16:

- **S14, the takes layout.** A piece's takes live in `<media_root>/<media>/takes/<piece>/`; piece names are unique
  within a workspace (6d63 M4), so no two pieces share a directory. 043c's design names the files within it, and
  6ad6's capture takes follow the same naming. S18 strikes the capture takes.

## Amendment at the composite mock cut (2026-12-18)

A composite mock cut of the first piece shows every form under the Tableaux theme. The owner rules on 2026-12-18 that a
cut burns in no captions and that every scene has the whole frame:

- **S15, no burned-in captions.** The cut draws no caption strip. M1's and M3's strip and `[[cue]]` markers, D6's
  caption pages, D14's captions setting (the `captions` field and `--captions`), the caption row of D5's layout and
  A9's caption half go, and so does the caption-style digest that S13 puts in the segment key. The proxy card lays
  its text out across the whole frame. `Stage` becomes `image.Rect(0, 0, 1920, 1080)`, and S4's lower band and its
  captions toggle go; a theme's margin measures from the whole frame. `piece.Speech` still feeds the synthesiser, and
  `tudeo publish` (043c) still writes WebVTT and the transcript. The code change lands with fcb6's next gate, before
  unit; 6d63's schema drops `captions`, and a214's slot list drops the caption slots.
- **S16, the schemas own the known fields.** The per-form schemas of 6d63 replace S1's rule (6d63 D13, ruled
  2026-12-20). The schema of each scene's form, inside the piece schema, reports a visual block's unknown fields in
  `tudeo check` and `tudeo cut` alike; the cut stops calling `scene.Unknown`, which goes. D4's generic row reads
  `describe` for every form outside text and the terminals, and `source` only where the form's schema names it, so a
  screen-capture card reads `describe` alone (6ad6 M2). `Renderer.Check` keeps its signature; its result serves only
  the test that keeps each renderer's fields within its form's schema and the renderers together equal to it (6d63
  T7), and no longer reaches the cut's output.

## Amendments at the narration takes' design (2026-12-21)

The review of 043c's design finds that publishing needs the cut's placements and recording needs its lock, and that
no form records capture takes. The owner rules on 2026-12-21:

- **S17, the cut's placements and lock.** `Result` gains `Scenes []Placement`, set in scene order only when the cut
  succeeds; a `Placement` holds the scene's `ID`, its `Start` from the cut's start, its `Hold` in whole frames, its
  `Narration` length (0 for a silent scene) and whether that narration is `Synthetic`. `Lock(out)` takes the lock of
  the cache under `out` as a cut takes it (D8) and returns its release, failing at once, naming the directory, when
  another command holds it. Both are additive (043c D11); 043c's implementation lands them with their test.
- **S18, no capture takes.** S14's clause on 6ad6's capture takes goes, and 6ad6 leaves S11's `Env.Media` clause,
  since the screen-capture form reads no media. A later recording of a desktop application is a file the scene names
  under the piece's media directory, resolved as d28b resolves a clip (6ad6 M4, M6). The takes directory holds
  narration takes alone.

## Amendment at the text scenes' design (2026-12-21)

The review of 38b5's design finds that the lockup rule needs to know whether a scene opens or closes the piece, and that
the functional prototype added `Index` and `Count` to `Scene` without a ruling. The owner rules on 2026-12-21:

- **S19, the bookend.** `Scene` gains `Bookend bool`, true for the first and the last scene of the piece, and
  `Index` and `Count` go. A renderer learns whether its scene ends the piece and nothing more, so, as for the proxy
  header (Q3), a scene's position reaches no picture and a reordering of the middle scenes changes no renderer's input.
  The cut sets the field; 38b5's implementation lands the change.

## Amendment at the terminal scenes' design (2026-12-21)

The review of 082b's design finds that no terminal renderer reads a cited source, since the terminal scenes' rulings
forbid a session cloned at the cited commit and keep commits out of the key. The owner rules on 2026-12-21:

- **S20, `Scene.Sources` waits for a reader.** S11's assignment of `Scene.Sources` to 082b goes. The field arrives with
  the first renderer that reads a cited source, with S5's meaning unchanged.

## Amendment at integrate (2026-12-22)

The integrate gate, run on the native host (Linux Mint 22.3, Ryzen 7 2700X, 16 threads), measures a cold cut of the
test piece at `--jobs 4` at 32.1 to 32.9 s, over P1's 30 s; P2 (4.4 to 4.5 s) and P3 (1.2 s) meet their limits. The
owner rules on 2026-12-22 to record the difference:

- **P1 becomes "at most 40 s".** A first cut still arrives far inside V1's five minutes.
- **The model is restated.** A cold cut costs about the CPU time of its synthesis and rendering shared over the host's
  threads, not `ceil(n / 4) × 4.4 s`: one Piper call spends about 10 s of CPU, and a cold cut of the ten-scene test
  piece about 400 s, on about 12 of 16 threads. A re-cut keeps the per-segment model, as P2 confirms.

[`docs/integrate/fcb6.md`](../integrate/fcb6.md) holds the measurements.
