package cut

import (
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/piece"
)

func words(n int, cueEvery int) string {
	var b []string
	for i := 0; i < n; i++ {
		b = append(b, "narration")
		if cueEvery > 0 && i%cueEvery == cueEvery-1 {
			b = append(b, "[[cue number "+string(rune('a'+i%26))+"]]")
		}
	}
	return strings.Join(b, " ")
}

func lineCount(caption string) int {
	lines, _, _ := fonts.Fit(fonts.Sans, []string{protectCues(caption)}, 34, 34, 1800, 1<<30, 12)
	return len(lines)
}

// T8: page times for one, two and three pages, with cue markers among the words.
func TestPages(t *testing.T) {
	narr, hold := 30*time.Second, 31*time.Second
	for _, tc := range []struct {
		name  string
		words int
		cue   int
		pages int
	}{{"one page", 30, 0, 1}, {"two pages", 70, 0, 2}, {"three pages", 105, 0, 3}, {"cues among the words", 70, 7, 3}} {
		t.Run(tc.name, func(t *testing.T) {
			caption := words(tc.words, tc.cue)
			pages := Pages(caption, narr, hold)
			if want := (lineCount(caption) + 3) / 4; len(pages) != want || len(pages) != tc.pages {
				t.Fatalf("pages %d, lines %d", len(pages), lineCount(caption))
			}
			total := len(strings.Fields(piece.Speech(caption)))
			if total != tc.words {
				t.Fatalf("spoken words %d", total)
			}
			before := 0
			for i, pg := range pages {
				if len(pg.Lines) > 4 || len(pg.Lines) == 0 {
					t.Errorf("page %d holds %d lines", i, len(pg.Lines))
				}
				want := ceil30(narr * time.Duration(before) / time.Duration(total))
				if pg.At != want {
					t.Errorf("page %d at %v, want %v (s=%d)", i, pg.At, want, before)
				}
				if pg.At != fromFrames(frames(pg.At)) {
					t.Errorf("page %d at %v is no whole frame", i, pg.At)
				}
				if i > 0 && pg.At <= pages[i-1].At {
					t.Errorf("page %d does not follow page %d", i, i-1)
				}
				// The words shown on a page, cue markers excluded, are the words before the next page.
				before += len(strings.Fields(piece.Speech(strings.Join(pg.Lines, " "))))
			}
			if before != total {
				t.Errorf("pages hold %d spoken words of %d", before, total)
			}
			if strings.Contains(strings.Join(pages[0].Lines, "\n"), nbsp) {
				t.Error("a protected space leaks into the text")
			}
		})
	}
}

func TestPagesEdges(t *testing.T) {
	if Pages("", time.Second, time.Second) != nil {
		t.Error("empty caption has pages")
	}
	// A caption of cue markers alone has no spoken word: its pages spread over the hold.
	pages := Pages(strings.Repeat("[[a very long cue marker with many words inside it]] ", 40), time.Second, 9*time.Second)
	if len(pages) < 2 || pages[1].At <= 0 || pages[len(pages)-1].At >= 9*time.Second {
		t.Errorf("cue-only pages %+v", pages)
	}
}

func TestFrames(t *testing.T) {
	for d, want := range map[time.Duration]int64{
		0: 0, time.Nanosecond: 1, time.Second: 30, 3 * time.Second: 90,
		3*time.Second + time.Millisecond: 91, 2100 * time.Millisecond: 63,
	} {
		if got := frames(d); got != want {
			t.Errorf("frames(%v) = %d, want %d", d, got, want)
		}
	}
	if d := ceil30(time.Second + time.Millisecond); d != 1033333333*time.Nanosecond {
		t.Errorf("ceil30 %v", d)
	}
	if s := secs(2066666666 * time.Nanosecond); s != "2.066666" {
		t.Errorf("secs %s", s)
	}
}
