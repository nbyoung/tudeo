package vector

import (
	"context"
	"os/exec"
	"testing"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/theme"
)

func benchEnv(b *testing.B) scene.Env {
	b.Helper()
	if _, err := exec.LookPath("dot"); err != nil {
		b.Skip("dot is not on PATH")
	}
	ff, err := media.Probe(context.Background())
	if err != nil {
		b.Skip(err)
	}
	set, err := fonts.Install(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	return scene.Env{Fonts: set, FFmpeg: ff, Theme: theme.Default()}
}

// P1: a render of the task-tree fixture takes at most 1 s on the reference host.
func BenchmarkRender(b *testing.B) {
	env := benchEnv(b)
	s := vscene("testdata/pieces", "diagrams/tree.dot")
	for b.Loop() {
		env.Work = b.TempDir()
		if _, err := (Renderer{}).Render(context.Background(), s, env); err != nil {
			b.Fatal(err)
		}
	}
}

// P2: the probe takes at most 0.5 s on the reference host.
func BenchmarkProbe(b *testing.B) {
	env := benchEnv(b)
	for b.Loop() {
		if err := (Renderer{}).Probe(context.Background(), env); err != nil {
			b.Fatal(err)
		}
	}
}
