package brief

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// Pin returns the commit a local clone's HEAD names. The mirror of § 12 does not exist yet, so the prototype pins from
// a clone the author names.
func Pin(clone string) (string, error) {
	out, err := exec.Command("git", "-C", clone, "rev-parse", "--verify", "HEAD^{commit}").Output()
	if err != nil {
		return "", fmt.Errorf("pin %s: %w", clone, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// ReadRef splits a `goals.read` entry, `<id>:<path>#<anchor>`, into its parts; the anchor is a hint.
func ReadRef(s string) (id, p, anchor string, ok bool) {
	id, rest, ok := strings.Cut(s, ":")
	if !ok || id == "" || rest == "" {
		return "", "", "", false
	}
	p, anchor, _ = strings.Cut(rest, "#")
	return id, p, anchor, p != ""
}

// Export writes a source's top-level files, and the extra paths, at commit into dir, and returns the paths written. A
// path that the commit lacks is an error.
func Export(clone, commit, dir string, extra []string) ([]string, error) {
	out, err := exec.Command("git", "-C", clone, "ls-tree", "-z", commit).Output()
	if err != nil {
		return nil, fmt.Errorf("list %s at %s: %w", clone, commit, err)
	}
	want := map[string]bool{}
	var order []string
	add := func(p string) {
		if !want[p] {
			want[p] = true
			order = append(order, p)
		}
	}
	for _, e := range strings.Split(string(out), "\x00") {
		meta, name, ok := strings.Cut(e, "\t")
		if ok && strings.Fields(meta)[1] == "blob" {
			add(name)
		}
	}
	for _, p := range extra {
		add(path.Clean(p))
	}
	for _, p := range order {
		if strings.HasPrefix(p, "../") || path.IsAbs(p) {
			return nil, fmt.Errorf("path %q leaves the source", p)
		}
		b, err := exec.Command("git", "-C", clone, "show", commit+":"+p).Output()
		if err != nil {
			return nil, fmt.Errorf("%s: no %s at %s", clone, p, commit[:12])
		}
		dst := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return nil, err
		}
	}
	return order, nil
}
