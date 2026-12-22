package audit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/lang"
)

// gitEnv fixes the authors and the dates, so that a scripted history has the same commit ids on every run.
func gitEnv(when string) []string {
	return append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.org", "GIT_COMMITTER_NAME=T",
		"GIT_COMMITTER_EMAIL=t@example.org", "GIT_AUTHOR_DATE="+when, "GIT_COMMITTER_DATE="+when,
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
}

// repo is a scripted source repository.
type repo struct {
	t   *testing.T
	dir string
	day int
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is absent")
	}
	r := &repo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.dir}, args...)...)
	cmd.Env = gitEnv(time.Date(2026, 12, 1+r.day, 12, 0, 0, 0, time.UTC).Format(time.RFC3339))
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes the files, a value of "" removing one, and commits them; it returns the commit.
func (r *repo) commit(subject string, files map[string]string) string {
	r.t.Helper()
	r.day++
	for name, text := range files {
		p := filepath.Join(r.dir, filepath.FromSlash(name))
		if text == "" {
			os.Remove(p)
			continue
		}
		put(r.t, p, text)
	}
	r.git("add", "-A")
	r.git("commit", "-q", "-m", subject)
	return r.git("rev-parse", "HEAD")
}

func (r *repo) url() string { return "file://" + r.dir }

func put(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// bench is a workspace whose piece cites a scripted source.
type bench struct {
	t     *testing.T
	root  string
	piece string
	o     Options
	now   time.Time
}

// newBench makes a workspace with a programme naming the sources, and the piece p.
func newBench(t *testing.T, sources map[string]string, piece string) *bench {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	b := &bench{t: t, root: t.TempDir(), now: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)}
	prog := "programme: demo\nlanguage: 1\n"
	if len(sources) > 0 {
		prog += "sources:\n"
		for _, id := range sortedNames(sources) {
			prog += "  - { id: " + id + ", url: '" + sources[id] + "' }\n"
		}
	}
	put(t, filepath.Join(b.root, "programme.yaml"), prog)
	b.piece = filepath.Join(b.root, "pieces", "p.yaml")
	put(t, b.piece, piece)
	b.o = Options{Root: b.root, Piece: b.piece, Mirrors: t.TempDir(), Now: func() time.Time { return b.now }}
	return b
}

func (b *bench) dir() string { return filepath.Join(b.root, "cuts", "audit", "p") }

func (b *bench) edit(old, new string) {
	b.t.Helper()
	s := read(b.t, b.piece)
	if !strings.Contains(s, old) {
		b.t.Fatalf("the piece lacks %q", old)
	}
	put(b.t, b.piece, strings.Replace(s, old, new, 1))
}

func (b *bench) compose() *Composed {
	b.t.Helper()
	c, err := Compose(context.Background(), b.o)
	if err != nil {
		b.t.Fatalf("compose: %v", err)
	}
	return c
}

func (b *bench) state() *state {
	b.t.Helper()
	s, err := loadState(b.dir())
	if err != nil {
		b.t.Fatal(err)
	}
	return s
}

// findingsFile writes findings.yaml with the brief's header and the body, where BRIEF is the brief's id and
// CITED:<id> and READ:<id> the commits of a source.
func (b *bench) findingsFile(body string) string {
	b.t.Helper()
	st := b.state()
	r := []string{"BRIEF", st.Brief}
	for _, s := range st.Sources {
		r = append(r, "CITED:"+s.ID, `"`+short(s.Cited)+`"`, "READ:"+s.ID, `"`+short(s.Read)+`"`)
	}
	file := filepath.Join(b.dir(), "findings.yaml")
	put(b.t, file, strings.NewReplacer(r...).Replace(body))
	return file
}

func (b *bench) record(body string) *Recorded {
	b.t.Helper()
	res, err := RecordFindings(context.Background(), b.o, b.findingsFile(body))
	if err != nil {
		var rej *Rejected
		if ok := asRejected(err, &rej); ok {
			b.t.Fatalf("record: %v\n%s", err, lines(rej.Findings))
		}
		b.t.Fatalf("record: %v", err)
	}
	return res
}

func (b *bench) recorded() *Record {
	b.t.Helper()
	r, found, err := LoadRecord(RecordPath(b.piece, "p"))
	if err != nil || r == nil || len(found) > 0 {
		b.t.Fatalf("LoadRecord: %v %v %v", r, found, err)
	}
	return r
}

func (b *bench) status(o Options) *Report {
	b.t.Helper()
	r, err := Status(context.Background(), o)
	if err != nil {
		b.t.Fatal(err)
	}
	return r
}

var posRe = regexp.MustCompile(`(?m)^\S+findings\.yaml:`)

// lines prints findings, the findings file named findings.yaml.
func lines(fs []lang.Finding) string {
	var b strings.Builder
	for _, f := range fs {
		b.WriteString(posRe.ReplaceAllString(f.String(), "findings.yaml:") + "\n")
	}
	return b.String()
}
