// Package mirror keeps a bare mirror of each source repository in the user's cache (§ 12, M9). A mirror fetches under
// the user's own Git credentials and never prompts; a commit that an audit reads stays pinned under refs/tudeo/pins.
package mirror

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Mirror is a bare repository that mirrors one source URL.
type Mirror struct {
	URL string
	Dir string
}

var nonName = regexp.MustCompile(`[^A-Za-z0-9]+`)

// CacheDir returns the directory that holds the mirrors: `<user cache>/tudeo/mirrors`.
func CacheDir() (string, error) {
	c, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(c, "tudeo", "mirrors"), nil
}

// Open returns the mirror of url under cache, which it does not create or fetch.
func Open(cache, url string) *Mirror {
	sum := sha256.Sum256([]byte(url))
	name := strings.Trim(nonName.ReplaceAllString(url, "-"), "-")
	if len(name) > 60 {
		name = name[len(name)-60:]
	}
	return &Mirror{URL: url, Dir: filepath.Join(cache, name+"-"+hex.EncodeToString(sum[:4])+".git")}
}

// git runs git in the mirror with prompts off. GIT_TERMINAL_PROMPT and GCM_INTERACTIVE stop credential prompts, and
// ssh runs in batch mode, so a missing credential fails instead of waiting for input.
func (m *Mirror) git(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--git-dir", m.Dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never",
		"GIT_SSH_COMMAND="+sshCommand())
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return out, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(ee.Stderr)))
		}
		return out, fmt.Errorf("git %s: %w", args[0], err)
	}
	return out, nil
}

func sshCommand() string {
	if s := os.Getenv("GIT_SSH_COMMAND"); s != "" {
		return s + " -o BatchMode=yes"
	}
	return "ssh -o BatchMode=yes"
}

// Fetch creates the mirror when it is missing and fetches the source's branches, tags and trunk into it. It prunes
// branches and tags that the source dropped, and leaves the pins alone.
func (m *Mirror) Fetch(ctx context.Context) error {
	if _, err := os.Stat(filepath.Join(m.Dir, "HEAD")); err != nil {
		if err := os.MkdirAll(m.Dir, 0o755); err != nil {
			return err
		}
		if _, err := m.git(ctx, "init", "--bare", "--quiet"); err != nil {
			return err
		}
		if _, err := m.git(ctx, "remote", "add", "origin", m.URL); err != nil {
			return err
		}
	}
	// The trunk is the branch the source's HEAD names.
	out, err := m.git(ctx, "ls-remote", "--symref", "origin", "HEAD")
	if err != nil {
		return err
	}
	trunk := ""
	for _, l := range strings.Split(string(out), "\n") {
		if r, ok := strings.CutPrefix(l, "ref: refs/heads/"); ok {
			trunk, _, _ = strings.Cut(r, "\tHEAD")
		}
	}
	if _, err := m.git(ctx, "fetch", "--quiet", "--prune", "--no-tags", "origin",
		"+refs/heads/*:refs/heads/*", "+refs/tags/*:refs/tags/*", "+HEAD:refs/tudeo/trunk"); err != nil {
		return err
	}
	if trunk != "" {
		if _, err := m.git(ctx, "config", "tudeo.trunk", trunk); err != nil {
			return err
		}
	}
	return nil
}

// LastFetched returns when the mirror last fetched, and false when it never did.
func (m *Mirror) LastFetched() (time.Time, bool) {
	st, err := os.Stat(filepath.Join(m.Dir, "FETCH_HEAD"))
	if err != nil {
		return time.Time{}, false
	}
	return st.ModTime(), true
}

// Trunk returns the name of the source's trunk branch as the last fetch saw it.
func (m *Mirror) Trunk(ctx context.Context) string {
	out, err := m.git(ctx, "config", "tudeo.trunk")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Tip returns the commit at the trunk's tip.
func (m *Mirror) Tip(ctx context.Context) (string, error) { return m.Resolve(ctx, "refs/tudeo/trunk") }

// Resolve returns the full commit that rev names, or an error when the mirror holds none.
func (m *Mirror) Resolve(ctx context.Context, rev string) (string, error) {
	out, err := m.git(ctx, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("%s: no commit %q in the mirror", m.URL, rev)
	}
	return strings.TrimSpace(string(out)), nil
}

// IsBranch reports whether name is a branch of the mirror.
func (m *Mirror) IsBranch(ctx context.Context, name string) bool {
	_, err := m.git(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+name)
	return err == nil
}

// Pin keeps a commit in the mirror whatever the source later does to its branches.
func (m *Mirror) Pin(ctx context.Context, commit string) error {
	_, err := m.git(ctx, "update-ref", "refs/tudeo/pins/"+commit, commit)
	return err
}

// Blob returns the content of path at commit, and false when the commit has no such file.
func (m *Mirror) Blob(ctx context.Context, commit, path string) ([]byte, bool) {
	out, err := m.git(ctx, "cat-file", "blob", commit+":"+path)
	if err != nil {
		return nil, false
	}
	return out, true
}

// BlobID returns the object id of path at commit, or "" when the commit has no such file. Equal ids mean equal content.
func (m *Mirror) BlobID(ctx context.Context, commit, path string) string {
	out, err := m.git(ctx, "rev-parse", "--verify", "--quiet", commit+":"+path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Diff returns the unified diff of path from commit a to commit b.
func (m *Mirror) Diff(ctx context.Context, a, b, path string) (string, error) {
	out, err := m.git(ctx, "diff", "--no-color", "--no-ext-diff", a, b, "--", path)
	return string(out), err
}
