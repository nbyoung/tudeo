package vector

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/nbyoung/tudeo/internal/scene"
)

// version holds dot's version line for the process: the probe reads it, or else the first Key.
var version struct {
	sync.Mutex
	line string
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return strings.TrimSpace(s)
}

func setDotVersion(line string) {
	version.Lock()
	defer version.Unlock()
	version.line = line
}

// DotVersion returns dot's version line, such as "dot - graphviz version 2.42.4 (0)", or "" when dot does not run.
func DotVersion(ctx context.Context) string { return dotVersion(ctx) }

// dotVersion returns dot's version line, or "" when dot does not run.
func dotVersion(ctx context.Context) string {
	version.Lock()
	defer version.Unlock()
	if version.line == "" {
		var errb bytes.Buffer
		cmd := exec.CommandContext(ctx, "dot", "-V")
		cmd.Stderr = &errb
		cmd.WaitDelay = time.Second
		if cmd.Run() == nil {
			version.line = firstLine(errb.String())
		}
	}
	return version.line
}

// Key returns the digest of D11's lines: the source, each image it names, dot's version for a DOT source, and
// ffmpeg's. It never fails on the scene's content; a file that does not resolve keys as missing.
func (Renderer) Key(ctx context.Context, s scene.Scene, env scene.Env) (string, error) {
	name, _ := s.Visual["source"].(string)
	within := bound(s.Dir)
	h := sha256.New()
	line := func(k, v string) { fmt.Fprintf(h, "%s=%s\n", k, v) }
	sum := func(ref string) (string, []byte) {
		if ref != "" {
			if p, err := resolve(within, s.Dir, ref); err == nil {
				if data, err := os.ReadFile(p); err == nil {
					d := sha256.Sum256(data)
					return hex.EncodeToString(d[:]), data
				}
			}
		}
		return "missing", nil
	}
	digest, src := sum(name)
	line("source", digest)
	dot := kindOf(name) == "dot"
	for _, ref := range references(src, dot) {
		digest, _ := sum(ref)
		line("image "+ref, digest)
	}
	if dot {
		line("dot", dotVersion(ctx))
	}
	ff := ""
	if env.FFmpeg != nil {
		ff = env.FFmpeg.Version
	}
	line("ffmpeg", ff)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
