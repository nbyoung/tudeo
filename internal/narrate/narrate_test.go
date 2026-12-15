package narrate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/media"
)

func fakeSynth(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs("../../testdata/fake-synth.sh")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// T12: template values with spaces and quotes, ${HOME} passed through, a failing template, a template writing
// nothing or a non-WAV.
func TestCommand(t *testing.T) {
	s := Synth{Template: "synth -m {voices_dir}/{voice}.onnx -f {out} --home ${HOME}", VoicesDir: "/v d/it's"}
	got := s.Command(Narration{Voice: "a b'c"}, "/o u/t.wav")
	want := `synth -m '/v d/it'\''s'/'a b'\''c'.onnx -f '/o u/t.wav' --home ${HOME}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestKey(t *testing.T) {
	s := Synth{Template: "t", VoicesDir: "d"}
	n := Narration{Piece: "p", Scene: "s", Text: "hello", Voice: "v"}
	k := s.Key(n)
	if len(k) != 16 || k != s.Key(n) {
		t.Fatalf("key %q", k)
	}
	same := n
	same.Piece, same.Scene = "other", "other"
	if s.Key(same) != k {
		t.Error("the piece and scene name change the key")
	}
	for name, other := range map[string]string{
		"text":  Synth{Template: "t", VoicesDir: "d"}.Key(Narration{Text: "bye", Voice: "v"}),
		"voice": Synth{Template: "t", VoicesDir: "d"}.Key(Narration{Text: "hello", Voice: "w"}),
		"tmpl":  Synth{Template: "u", VoicesDir: "d"}.Key(n),
		"dir":   Synth{Template: "t", VoicesDir: "e"}.Key(n),
	} {
		if other == k {
			t.Errorf("%s does not change the key", name)
		}
	}
	// Moving a character between fields changes the key.
	if (Synth{Template: "t", VoicesDir: "d"}).Key(Narration{Text: "ab", Voice: "c"}) == (Synth{Template: "t", VoicesDir: "d"}).Key(Narration{Text: "a", Voice: "bc"}) {
		t.Error("fields blur")
	}
	if !s.Synthetic() {
		t.Error("synthetic")
	}
}

func TestAudio(t *testing.T) {
	ff, err := media.Probe(context.Background())
	if err != nil {
		t.Skip("no ffmpeg")
	}
	ctx := context.Background()
	dir := t.TempDir()
	n := Narration{Piece: "p", Scene: "s1", Text: "Fifteen chars..", Voice: "my voice"}

	good := Synth{Template: fakeSynth(t) + " {out}", FFmpeg: ff}
	out := filepath.Join(dir, "a b.wav")
	if err := good.Audio(ctx, n, out); err != nil {
		t.Fatal(err)
	}
	if d, err := ff.AudioDuration(ctx, out); err != nil || d.Seconds() < 0.9 || d.Seconds() > 1.1 {
		t.Errorf("duration %v %v", d, err)
	}

	// The shell sees ${HOME} and quoted values with spaces and quotes.
	echo := Synth{Template: `test "$HOME" = "${HOME}" && test {voice} = 'my voice' && ` + fakeSynth(t) + " {out}", FFmpeg: ff}
	if err := echo.Audio(ctx, n, filepath.Join(dir, "e.wav")); err != nil {
		t.Errorf("quoting: %v", err)
	}

	cases := map[string]string{
		"exit 3":                          "failed",
		"echo boom >&2; exit 1":           "boom",
		"true":                            "wrote no file",
		"echo not a wav > {out}":          "wrote no audio",
		": > {out}":                       "wrote no file",
		"cat > {out}; echo x >&2; exit 0": "wrote no audio",
	}
	for tmpl, want := range cases {
		err := Synth{Template: tmpl, FFmpeg: ff}.Audio(ctx, n, filepath.Join(dir, "f.wav"))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", tmpl, err, want)
			continue
		}
		for _, name := range []string{"scene s1", "my voice", tmpl} {
			if !strings.Contains(err.Error(), name) {
				t.Errorf("%q: the error omits %q: %v", tmpl, name, err)
			}
		}
	}

	// The text arrives on stdin.
	var stdin string
	check := Synth{Template: `cat > '` + filepath.Join(dir, "in.txt") + `'; ` + fakeSynth(t) + ` {out} < /dev/null`, FFmpeg: ff}
	if err := check.Audio(ctx, n, filepath.Join(dir, "s.wav")); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "in.txt"))
	if stdin = string(b); stdin != n.Text {
		t.Errorf("stdin %q", stdin)
	}

	// A cancelled context stops the synthesiser.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if err := (Synth{Template: "sleep 5", FFmpeg: ff}).Audio(cctx, n, filepath.Join(dir, "c.wav")); err == nil {
		t.Error("cancelled")
	}
}
