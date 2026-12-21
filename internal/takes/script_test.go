package takes

import (
	"os"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/piece"
)

// T12: Script against a golden file. Run with TUDEO_UPDATE_GOLDEN=1 to write it.
func TestScript(t *testing.T) {
	p, _, err := piece.Parse([]byte(`piece: demo
scenes:
  - { id: title, form: text, visual: { heading: A plan that lives in Git }, narration: "Most plans live elsewhere: [[a]] a sheet, a tracker. Tableaux keeps it." }
  - { id: layout, form: terminal-static, visual: { lines: ["$ tree .tableaux", ".tableaux"] }, narration: "A project lives in a directory." }
  - { id: queue, form: terminal-interactive, visual: { steps: [{ type: tabloio queue }, { wait: 3s }] }, narration: "Ask what to do next." }
  - { id: authority, form: vector, visual: { describe: "A task tree with the owner at the root" }, narration: "Tasks form a tree." }
  - { id: pause, form: text, visual: { heading: Pause } }
  - { id: shot, form: screen-capture, visual: { source: https://example.org/page }, narration: "Here is the page." }
  - { id: done, form: text, visual: { heading: Done }, narration: "That is all." }
`), "pieces/demo.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m := Measurement{Reached: -16.1}
	sts := []Status{
		{Scene: "title", Spoken: piece.Speech(p.Scenes[0].Narration), State: Placed, Take: "title.2.wav", Final: true, Next: "title.3", Level: &m},
		{Scene: "layout", Spoken: "A project lives in a directory.", State: Stale, Take: "layout.1.wav", Next: "layout.2"},
		{Scene: "queue", Spoken: "Ask what to do next.", State: Unrecorded, Next: "queue.1"},
		{Scene: "authority", Spoken: "Tasks form a tree.", State: Unrecorded, Final: true, Next: "authority.1"},
		{Scene: "pause", State: Silent, Next: "pause.1"},
		{Scene: "shot", Spoken: "Here is the page.", State: Rebound, Take: "shot.1.wav", Next: "shot.2"},
		{Scene: "done", Spoken: "That is all.", State: Placed, Take: "done.1.wav", Next: "done.2", Level: &m},
	}
	pace := map[string]time.Duration{"title": 11200 * time.Millisecond, "queue": 2 * time.Second}
	got := Script(p, "A plan that lives in Git", "/media/demo/takes/demo", sts, pace)
	const golden = "../../testdata/takes/script.golden.md"
	if os.Getenv("TUDEO_UPDATE_GOLDEN") != "" {
		os.WriteFile(golden, []byte(got), 0o644)
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("script differs from %s:\n%s", golden, got)
	}
}
