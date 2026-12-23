package main

import (
	"bytes"
	"context"
	"flag"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/takes"
)

// TestHelperServer is not a test: it is the subject of the screen capture in testdata/pieces/needs.yaml, since a
// session's empty environment passes no variable to a helper. It serves on the port that follows `--`.
func TestHelperServer(t *testing.T) {
	a := flag.Args()
	if len(a) == 0 {
		return
	}
	http.ListenAndServe("127.0.0.1:"+a[0], http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("<!doctype html><p>subject"))
	}))
	os.Exit(1)
}

// needsWorkspace writes a workspace around the fixture and returns the piece's path.
func needsWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	put := func(rel, body string) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	helper, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	put("programme.yaml", "programme: acme\nlanguage: 1\nbrand: acme\nseries: [calm]\n")
	put("series/calm.yaml", "series: calm\ntheme: calm\npieces: [needs]\n")
	put("motifs/acme.brand.yaml", read("../../testdata/theme/motifs/acme.brand.yaml")+"logo:\n  lockup: brand/lockup.svg\n")
	put("motifs/calm.theme.yaml", strings.Replace(read("../../testdata/theme/motifs/calm.theme.yaml"), "logo: none", "logo: lockup", 1))
	put("brand/lockup.svg", read("../../internal/text/testdata/lockup-square.svg"))
	put("pieces/needs.yaml", read("testdata/pieces/needs.yaml"))
	put("pieces/net.dot", "digraph { a -> b }\n")
	put("pieces/serve.sh", "exec '"+helper+"' -test.run='^TestHelperServer$' -- \"$1\"\n")
	return filepath.Join(dir, "pieces", "needs.yaml")
}

// graphNames returns the filters that a filtergraph names: it splits the graph at each ',' and ';' that is not escaped
// and not inside single quotes, drops leading [label]s, and takes each name up to '='.
func graphNames(graph string) []string {
	var parts []string
	var part strings.Builder
	quoted, escaped := false, false
	for _, c := range graph {
		switch {
		case escaped:
			escaped = false
		case c == '\'':
			quoted = !quoted
		case c == '\\' && !quoted:
			escaped = true
		case (c == ',' || c == ';') && !quoted:
			parts = append(parts, part.String())
			part.Reset()
			continue
		}
		part.WriteRune(c)
	}
	var names []string
	for _, p := range append(parts, part.String()) {
		p = strings.TrimSpace(p)
		for strings.HasPrefix(p, "[") {
			_, p, _ = strings.Cut(p, "]")
		}
		name, _, _ := strings.Cut(p, "=")
		name, _, _ = strings.Cut(name, "[")
		names = append(names, strings.TrimSpace(name))
	}
	return names
}

// runNames returns the encoders and filters that one ffmpeg run uses: those it names, and the encoder that its output
// implies. A .png output implies png, and a null output with audio implies pcm_s16le.
func runNames(args []string) (encoders, filters []string) {
	lavfi, video, audio, null := false, false, false, false
	for i := 0; i+1 < len(args); i++ {
		v := args[i+1]
		switch args[i] {
		case "-c:v", "-c:a", "-c":
			video = video || args[i] == "-c:v"
			audio = audio || args[i] != "-c:v"
			if v != "copy" {
				encoders = append(encoders, v)
			}
		case "-vf", "-af", "-filter_complex":
			filters = append(filters, graphNames(v)...)
		case "-f":
			lavfi = lavfi || v == "lavfi"
			null = null || v == "null"
		case "-i":
			if lavfi {
				filters = append(filters, graphNames(v)...)
				lavfi = false
			}
		}
	}
	if !video && len(args) > 0 && strings.HasSuffix(args[len(args)-1], ".png") {
		encoders = append(encoders, "png")
	}
	// Every null output of tudeo's carries audio alone.
	if null && !audio {
		encoders = append(encoders, "pcm_s16le")
	}
	return encoders, filters
}

func TestRunNames(t *testing.T) {
	enc, fil := runNames([]string{"-f", "lavfi", "-i", "color=c=0x1:s=2x2", "-vf",
		`[in]drawtext=x=a\,b:text='c,d';[x]pad=1[out]`, "-c:a", "copy", "out.png"})
	if !slices.Equal(enc, []string{"png"}) || !slices.Equal(fil, []string{"color", "drawtext", "pad"}) {
		t.Errorf("%v %v", enc, fil)
	}
	enc, fil = runNames([]string{"-i", "take.wav", "-af", "ebur128=peak=true", "-f", "null", "-"})
	if !slices.Equal(enc, []string{"pcm_s16le"}) || !slices.Equal(fil, []string{"ebur128"}) {
		t.Errorf("a null output: %v %v", enc, fil)
	}
}

var fellBack = regexp.MustCompile(`(?m)^.*(renderer \S+ (is unavailable|failed)|does not load|synthetic voice).*$`)

// T6: every name that a cut's ffmpeg runs use is in media.Encoders or media.Filters; when every form renders and the
// take levels, the runs use every entry.
func TestNeeds(t *testing.T) {
	ctx := context.Background()
	ff, err := media.Probe(ctx)
	if err != nil {
		t.Skip("no ffmpeg: ", err)
	}
	host, _, err := config.Load() // the host's browser key, for the screen capture
	if err != nil {
		t.Fatal(err)
	}
	path := needsWorkspace(t)
	synth, err := filepath.Abs("../../testdata/fake-synth.sh")
	if err != nil {
		t.Fatal(err)
	}
	mediaRoot := t.TempDir()
	conf := filepath.Join(t.TempDir(), "config.yaml")
	body := "synth: " + synth + " {out}\nvoices_dir: /voices\ndefault_voice: test-voice\nmedia_root: " + mediaRoot + "\n"
	if host.Browser != "" {
		body += "browser: " + host.Browser + "\n"
	}
	os.WriteFile(conf, []byte(body), 0o644)
	t.Setenv("TUDEO_CONFIG", conf)

	take := filepath.Join(mediaRoot, "acme", "takes", "needs", "spoken.1.wav")
	os.MkdirAll(filepath.Dir(take), 0o755)
	if out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i",
		"sine=frequency=300:duration=2:sample_rate=44100", "-af", "tremolo=f=5:d=0.6,volume=-12dB,adelay=500:all=1,apad=pad_dur=0.5",
		take).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	p, _, err := piece.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	record := &takes.Record{Entries: []takes.Entry{{Scene: "spoken", Take: "spoken.1.wav", Text: "A recorded take reads this card."}}}
	if err := record.Save(p); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	usedEncoders, usedFilters := map[string]bool{}, map[string]bool{}
	media.Trace = func(bin string, args []string) {
		if filepath.Base(bin) != "ffmpeg" {
			return
		}
		enc, fil := runNames(args)
		mu.Lock()
		defer mu.Unlock()
		for _, n := range enc {
			usedEncoders[n] = true
		}
		for _, n := range fil {
			usedFilters[n] = true
		}
	}
	defer func() { media.Trace = nil }()
	var out, errb bytes.Buffer
	if code := run([]string{"cut", path, "--out", t.TempDir()}, &out, &errb); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out.String(), errb.String())
	}
	lacks, err := ff.Lacks(ctx)
	if err != nil || len(lacks) != 0 {
		t.Logf("this ffmpeg lacks %v (%v)", lacks, err)
	}
	for _, l := range []struct {
		kind  string
		needs []media.Need
		used  map[string]bool
	}{{"encoder", media.Encoders, usedEncoders}, {"filter", media.Filters, usedFilters}} {
		listed := map[string]bool{}
		for _, n := range l.needs {
			listed[n.Name] = true
		}
		for n := range l.used {
			if !listed[n] {
				t.Errorf("the cut uses the %s %s, which the list lacks", l.kind, n)
			}
		}
	}

	t.Run("every entry is used", func(t *testing.T) {
		if fallbacks := fellBack.FindAllString(errb.String(), -1); fallbacks != nil {
			t.Skip("fell back:\n" + strings.Join(fallbacks, "\n"))
		}
		for _, n := range media.Encoders {
			if !usedEncoders[n.Name] {
				t.Errorf("no run uses the encoder %s", n.Name)
			}
		}
		for _, n := range media.Filters {
			if !usedFilters[n.Name] {
				t.Errorf("no run uses the filter %s", n.Name)
			}
		}
	})
}
