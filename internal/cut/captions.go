package cut

import (
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/piece"
)

// Caption strip geometry and colours (D4).
const (
	stripY       = 820
	stripH       = 260
	stripColour  = "0x11151d"
	capColour    = "0xc9d1e0"
	capSize      = 34
	capSpacing   = 12
	capX, capY   = 60, 850
	capWidth     = 1800
	linesPerPage = 4
)

// Page is a screenful of caption lines and the time from which it shows.
type Page struct {
	Lines []string
	At    time.Duration
}

const nbsp = " "

// protectCues keeps a cue marker whole while the layout wraps at spaces.
func protectCues(caption string) string {
	return piece.CueRe().ReplaceAllStringFunc(caption, func(c string) string {
		return strings.ReplaceAll(c, " ", nbsp)
	})
}

// spokenWords counts the words of a line that the synthesiser speaks; a cue marker alone counts as none.
func spokenWords(line string) int {
	n := 0
	for _, w := range strings.Fields(strings.ReplaceAll(line, nbsp, "\x00")) {
		if piece.Speech(w) != "" {
			n++
		}
	}
	return n
}

// Pages lays the caption out at the strip's width and splits it into pages of four lines (D6). If s is the number of
// spoken words before a page's first word, S the spoken words in the caption and n the narration's duration, the page
// appears at ceil30(n × s / S). A caption of no spoken words spreads its pages evenly over the hold.
func Pages(caption string, narration, hold time.Duration) []Page {
	if caption == "" {
		return nil
	}
	lines, _, _ := fonts.Fit(fonts.Sans, []string{protectCues(caption)}, capSize, capSize, capWidth, 1<<30, capSpacing)
	words := make([]int, len(lines)) // spoken words per line, counted while cue markers are whole
	total := 0
	for i, l := range lines {
		words[i] = spokenWords(l)
		total += words[i]
		lines[i] = strings.ReplaceAll(l, nbsp, " ")
	}
	var pages []Page
	for i := 0; i < len(lines); i += linesPerPage {
		pages = append(pages, Page{Lines: lines[i:min(i+linesPerPage, len(lines))]})
	}
	before := 0
	for i := range pages {
		switch {
		case i == 0:
		case total == 0:
			pages[i].At = ceil30(hold * time.Duration(i) / time.Duration(len(pages)))
		default:
			s := min(before, total)
			pages[i].At = ceil30(narration * time.Duration(s) / time.Duration(total))
		}
		for j := i * linesPerPage; j < min((i+1)*linesPerPage, len(lines)); j++ {
			before += words[j]
		}
	}
	return pages
}
