package cut

import (
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/scene"
)

const nbsp = "\u00a0"

// protectCues keeps a cue marker whole while the text splits at spaces.
func protectCues(text string) string {
	return piece.CueRe().ReplaceAllStringFunc(text, func(c string) string {
		return strings.ReplaceAll(c, " ", nbsp)
	})
}

// spokenWords counts the words of a text that the synthesiser speaks; a cue marker alone counts as none.
func spokenWords(text string) int {
	n := 0
	for _, w := range strings.Fields(strings.ReplaceAll(text, nbsp, "\x00")) {
		if piece.Speech(w) != "" {
			n++
		}
	}
	return n
}

// CueTimes places each [[cue]] of the narration at ceil30(n × s / S) from the start of the segment: s is the number
// of spoken words before the cue, S the spoken words in the narration and n the narration's duration (S3). A cue
// named twice keeps its first place.
func CueTimes(narration string, n time.Duration) map[string]time.Duration {
	text := strings.Join(strings.Fields(narration), " ")
	cues := map[string]time.Duration{}
	total := spokenWords(protectCues(text))
	for _, m := range piece.CueRe().FindAllStringIndex(text, -1) {
		name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text[m[0]:m[1]], "[["), "]]"))
		if _, dup := cues[name]; dup {
			continue
		}
		var at time.Duration
		if total > 0 {
			s := min(spokenWords(protectCues(text[:m[0]])), total)
			at = ceil30(n * time.Duration(s) / time.Duration(total))
		}
		cues[name] = at
	}
	return cues
}

// timingOf returns a scene's Timing from its narration, the narration's length and its pad (S3).
func timingOf(narration string, n, pad time.Duration) *scene.Timing {
	return &scene.Timing{Narration: n, Hold: ceil30(n + pad), Cues: CueTimes(narration, n)}
}
