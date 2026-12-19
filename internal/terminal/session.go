package terminal

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
)

// session is a throwaway directory and an environment (M4). The runner stays private to this package: the rulings
// give the shared runner to whichever of 082b and 6ad6 reaches implementation first, and the design decides what moves.
type session struct {
	dir  string
	home string
	env  []string
}

// emojiFont returns the host's Noto Color Emoji file, or "" (M8).
func emojiFont() string {
	for _, p := range []string{
		"/usr/share/fonts/truetype/noto/NotoColorEmoji.ttf", "/usr/share/fonts/noto/NotoColorEmoji.ttf",
		"/usr/share/fonts/google-noto-color-emoji-fonts/Noto-COLR.ttf", "/usr/share/fonts/google-noto-emoji/NotoColorEmoji.ttf",
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if out, err := exec.Command("fc-list", "-f", "%{file}\n", "Noto Color Emoji").Output(); err == nil {
		if l, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n"); l != "" {
			return l
		}
	}
	return ""
}

// fontconfig writes a fontconfig file that holds the embedded faces and the emoji font alone, and returns its path.
func fontconfig(dir string, set *fonts.Set) (string, error) {
	var dirs []string
	if set != nil {
		dirs = append(dirs, filepath.Dir(set.Path(fonts.Mono)))
	}
	if e := emojiFont(); e != "" {
		ed := filepath.Join(dir, "emoji")
		if err := os.MkdirAll(ed, 0o755); err != nil {
			return "", err
		}
		link := filepath.Join(ed, filepath.Base(e))
		os.Remove(link)
		if err := os.Symlink(e, link); err != nil {
			return "", err
		}
		dirs = append(dirs, ed)
	}
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\"?>\n<!DOCTYPE fontconfig SYSTEM \"fonts.dtd\">\n<fontconfig>\n")
	for _, d := range dirs {
		fmt.Fprintf(&b, "  <dir>%s</dir>\n", d)
	}
	fmt.Fprintf(&b, "  <cachedir>%s</cachedir>\n</fontconfig>\n", filepath.Join(dir, "fc-cache"))
	path := filepath.Join(dir, "fonts.conf")
	return path, os.WriteFile(path, []byte(b.String()), 0o644)
}

// newSession makes the directory under env.Work and the environment: PATH, a HOME of its own, TZ=UTC,
// LANG=C.UTF-8, a fontconfig file that names the embedded face and the emoji font, the piece's directory, and the
// scene's own variables. 6ad6's runner will add the Windows interop socket for a Windows browser; VHS 2 needs none.
func newSession(env scene.Env, pieceDir string, extra map[string]string) (*session, error) {
	s := &session{dir: filepath.Join(env.Work, "session")}
	s.home = filepath.Join(s.dir, "home")
	if err := os.MkdirAll(s.home, 0o755); err != nil {
		return nil, err
	}
	fc, err := fontconfig(env.Work, env.Fonts)
	if err != nil {
		return nil, err
	}
	m := map[string]string{
		"PATH": os.Getenv("PATH"), "HOME": s.home, "TZ": "UTC", "LANG": "C.UTF-8", "FONTCONFIG_FILE": fc,
		"TUDEO_PIECE_DIR": pieceDir,
	}
	for k, v := range extra {
		m[k] = v
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		s.env = append(s.env, k+"="+m[k])
	}
	return s, nil
}

func (s *session) write(name, content string) error {
	return os.WriteFile(filepath.Join(s.dir, name), []byte(content), 0o644)
}

// run writes the tape and runs VHS in the session directory, in a process group of its own so that any helper ends with it.
func (s *session) run(ctx context.Context, vhs, tape string) error {
	if err := s.write("scene.tape", tape); err != nil {
		return err
	}
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, vhs, "scene.tape")
	cmd.Dir, cmd.Env = s.dir, s.env
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("vhs: %v: %s", err, media.Tail(out.String()))
	}
	// A normal exit leaves no helper behind; end the group in case VHS left a helper.
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	return nil
}
