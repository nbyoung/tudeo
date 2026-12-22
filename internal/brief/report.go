package brief

import (
	"fmt"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/lang"
)

func (r *runner) pieceLine(st *stub, rel string, sv *seriesView) string {
	line := fmt.Sprintf("piece %s (%s)", st.Name, rel)
	switch {
	case sv == nil:
		return line + ", no series"
	case sv.Listed:
		return fmt.Sprintf("%s, %d of %d in series %s", line, sv.Index, sv.Count, sv.Name)
	}
	return fmt.Sprintf("%s, not yet in series %s", line, sv.Name)
}

func goalsLine(g Goals) string {
	var parts []string
	if g.Aim != "" {
		parts = append(parts, "aim")
	}
	for _, c := range []struct {
		n    int
		what string
	}{{len(g.Takeaways), "%d takeaways"}, {len(g.Show), "%d to show"}, {len(g.Avoid), "%d to avoid"}, {len(g.Read), "%d to read"}} {
		if c.n > 0 {
			parts = append(parts, fmt.Sprintf(c.what, c.n))
		}
	}
	if len(parts) == 0 {
		return "goals: none"
	}
	return "goals: " + strings.Join(parts, ", ")
}

func seriesLine(v *view, haveSeries bool) string {
	if v.Series == nil {
		return "series: none"
	}
	var parts []string
	if v.Series.Audience != "" {
		parts = append(parts, "audience")
	}
	if v.Series.Thread != "" {
		parts = append(parts, "thread")
	}
	if v.Style != nil {
		parts = append(parts, "style "+v.Style.File)
	}
	if pv := v.Series.Previous; pv != nil {
		if pv.Note == "" {
			parts = append(parts, fmt.Sprintf("previous piece %s quoted (%s)", pv.Name, plural(len(pv.Scenes), "scene")))
		} else {
			parts = append(parts, fmt.Sprintf("previous piece %s not quoted", pv.Name))
		}
	}
	if len(parts) == 0 {
		return "series: " + v.Series.Name
	}
	return "series: " + strings.Join(parts, ", ")
}

// sourcesBlock writes the sources line and one line a pinned source (D15).
func sourcesBlock(pins []Pin, offline bool, now time.Time) string {
	if len(pins) == 0 {
		return "tudeo: sources: the programme declares none"
	}
	var fetched, parts []string
	var oldest time.Time
	for _, p := range pins {
		if p.Fetched {
			fetched = append(fetched, p.ID)
		}
		switch {
		case p.Commit == "":
			parts = append(parts, fmt.Sprintf("%s unpinned (%s)", p.ID, p.Why))
		case p.Fetched:
		case offline:
			if oldest.IsZero() || p.Age.Before(oldest) {
				oldest = p.Age
			}
		default:
			parts = append(parts, fmt.Sprintf("%s not fetched (%s), pinned from its mirror as fetched %s ago", p.ID, p.Err, lang.AgeText(now.Sub(p.Age))))
		}
	}
	var head []string
	if offline && !oldest.IsZero() {
		head = append(head, fmt.Sprintf("--offline; pinned from the mirrors as fetched %s ago", lang.AgeText(now.Sub(oldest))))
	}
	if len(fetched) > 0 {
		head = append(head, "fetched "+strings.Join(fetched, ", "))
	}
	var b strings.Builder
	b.WriteString("tudeo: sources: " + strings.Join(append(head, parts...), "; "))
	idw, refw := 0, 0
	for _, p := range pins {
		if p.Commit != "" {
			idw, refw = max(idw, len(p.ID)), max(refw, len(p.Ref))
		}
	}
	for _, p := range pins {
		if p.Commit == "" {
			continue
		}
		out := ""
		if n := len(p.Export.Skipped); n > 0 {
			out = fmt.Sprintf("   %d left out", n)
		}
		fmt.Fprintf(&b, "\n  %-*s  %-*s  %s  %3d %-5s %4d KB%s", idw, p.ID, refw, p.Ref, p.Commit[:12], len(p.Export.Files), fileWord(len(p.Export.Files)),
			(p.Export.Bytes+1023)/1024, out)
	}
	return b.String()
}

func fileWord(n int) string {
	if n == 1 {
		return "file"
	}
	return "files"
}
