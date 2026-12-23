package doctor

import (
	"context"
	"os"
	"path/filepath"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
)

// ProbeEnv returns what the renderers' probes read (fcb6 S2): the embedded fonts, installed in a temporary
// directory that Env.Work also names, and the probed ffmpeg, nil when media.Probe fails. The returned function
// removes the directory.
func ProbeEnv(ctx context.Context) (scene.Env, func(), error) {
	dir, err := os.MkdirTemp("", "tudeo-probe-")
	if err != nil {
		return scene.Env{}, nil, err
	}
	done := func() { os.RemoveAll(dir) }
	set, err := fonts.Install(filepath.Join(dir, "fonts"))
	if err != nil {
		done()
		return scene.Env{}, nil, err
	}
	env := scene.Env{Fonts: set, Work: dir}
	if ff, err := media.Probe(ctx); err == nil {
		env.FFmpeg = ff
	}
	return env, done, nil
}
