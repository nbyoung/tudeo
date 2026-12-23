package doctor

import (
	"context"
	"os"
	"os/exec"
	"testing"
)

// T21
func TestProbeEnv(t *testing.T) {
	ctx := context.Background()
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		env, done, err := ProbeEnv(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if env.Fonts == nil || env.FFmpeg == nil || env.Work == "" {
			t.Fatalf("ProbeEnv with ffmpeg on PATH: fonts %v, ffmpeg %v, work %q", env.Fonts, env.FFmpeg, env.Work)
		}
		done()
		if _, err := os.Stat(env.Work); !os.IsNotExist(err) {
			t.Fatalf("the cleanup left %s: %v", env.Work, err)
		}
	}
	t.Setenv("PATH", t.TempDir())
	env, done, err := ProbeEnv(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	if env.Fonts == nil || env.FFmpeg != nil {
		t.Fatalf("ProbeEnv without ffmpeg: fonts %v, ffmpeg %v", env.Fonts, env.FFmpeg)
	}
}
