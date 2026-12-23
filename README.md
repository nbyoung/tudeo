# Tudeo

Tudeo produces instructional videos about technical programmes, quickly. An agent extracts a piece from a project's
artefacts as YAML: scenes in seven visual forms, from title cards and terminal sessions to diagrams and screen captures,
each under a narration script. One executable, `tudeo`, turns that YAML into a scratch cut in minutes, with synthetic
narration over rough visuals, and the author then refines each scene and records the narration as far as the piece
deserves.

Tudeo favours expedience: approximate timing, end-to-end results before polish, and an optional audit of the content
against its sources rather than a gate before every cut.

- [Description](docs/DESCRIPTION.md): purpose, principles, workflow, languages, tools and rulings
- [Tableau](TABLEAUX.md): how the plan stands, regenerated on every push to `main`

## Status

Tudeo is in planning. Its plan lives in [`.tableaux/`](.tableaux) as a [Tableaux](https://github.com/nbyoung/tableaux)
project, and no release exists yet. The first milestone is a scratch cut of one real piece about Tableaux.

## Installing

`tudeo` builds from source on Debian 13 or a derivative, natively or under WSL2. These steps give it every tool it
runs:

1. Install the packages, and `chromium` too where no Windows browser serves (Debian and Linux Mint package it; Ubuntu
   ships it as a snap):

   ```sh
   sudo apt install git ffmpeg graphviz fonts-noto-color-emoji python3-venv wget
   ```

2. Install Go 1.27 from [go.dev](https://go.dev/doc/install). A derivative's own Go package may be older.
3. Install VHS 2, which lands in `$(go env GOPATH)/bin`; put that directory on `PATH`:

   ```sh
   go install charm.land/vhs/v2@latest
   ```

4. Install Piper 1.9.1 in a virtual environment, and either put its `bin` directory on `PATH` or name `piper` in the
   `synth` template of the configuration:

   ```sh
   python3 -m venv ~/piper
   ~/piper/bin/pip install piper-tts==1.9.1
   ```

   Then download the two voices into `~/.local/share/piper-voices`:

   ```sh
   mkdir -p ~/.local/share/piper-voices
   cd ~/.local/share/piper-voices
   voices=https://huggingface.co/rhasspy/piper-voices/resolve/main/en/en_US
   for voice in bryce ljspeech; do
     wget "$voices/$voice/medium/en_US-$voice-medium.onnx" "$voices/$voice/medium/en_US-$voice-medium.onnx.json"
   done
   ```

5. In a clone of this repository, build and install `tudeo`:

   ```sh
   go install ./cmd/tudeo
   ```

6. Where a default does not suit, write `~/.config/tudeo/config.yaml`; [`schemas/1/config.schema.yaml`](schemas/1/config.schema.yaml)
   states its keys. Under WSL2, `browser` names a Windows Chromium-family browser, such as
   `/mnt/c/Program Files/Google/Chrome/Application/chrome.exe`; `synth` names `piper` where its `bin` is not on
   `PATH`; `media_root` holds recorded takes and other media.
7. Run `tudeo doctor`. Its rows say what is still missing, and give the command that installs it where one command
   serves.

A series' own tools, such as the Tableaux series' `tabloio` and `tableaud`, belong to its repository, which says how to
install them.

OBS Studio records application captures by hand. It is optional, and you install it yourself.

## Building

`go build -o tudeo ./cmd/tudeo` (or `go install ./cmd/tudeo`) builds the executable; `tudeo cut <piece.yaml>` needs
`ffmpeg` and Piper. [`docs/design/fcb6.md`](docs/design/fcb6.md) describes the command, its flags and its configuration.

`tudeo init [DIR]` writes the skeleton of a production workspace, and `tudeo check` validates one against the schemas of
language 1 and reports how far the sources that its pieces cite have moved; `tudeo check` fetches those sources with
`git`, unless `--offline` stops it. `tudeo schema` prints the schemas, which `schemas/1/` also holds.
[`docs/design/6d63.md`](docs/design/6d63.md) describes the languages and these commands.

`tudeo brief extract <piece.yaml>` turns a piece's stub into the brief that leads an agent to the piece's scenes: it
pins every source of the programme from its mirror, exports the files the agent reads under `cuts/extract/<piece>/`,
and writes `brief.md` beside them. It fetches the sources with `git`, unless `--offline` stops it, and measures the
pace of the piece's voice once with the synthesiser. [`docs/design/8f24.md`](docs/design/8f24.md) describes the
command.

`tudeo brief refine <piece.yaml>` lists each scene of a piece with the fidelity it can reach on this host and what it
needs. With scene ids, it writes `cuts/refine/<piece>/brief.md`, the brief that leads an agent to raise those scenes to
rendered fidelity, keeping the producer's words; `--direct SCENE=TEXT` adds the producer's direction for one of them.
[`docs/design/1caa.md`](docs/design/1caa.md) describes the command.

## Contributing

Agents contribute at every gate of the plan, and the owner reviews at the strategic gates. With the Tableaux tools
installed, `tabloio queue` in a clone lists the work ready for the identity in `git config user.email`, and
`tabloio queue --brief <id> <gate>` writes one item as a brief for an agent's session.

## Licence

[MIT](LICENSE)
