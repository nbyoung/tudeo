package cut

import (
	"testing"
	"time"
)

// A cue marker of several words counts as none, and a narration of cues alone places every cue at the start.
func TestCueTimesEdges(t *testing.T) {
	got := CueTimes("One [[a long cue name]] two three four.", 4*time.Second)
	if want := ceil30(time.Second); got["a long cue name"] != want || len(got) != 1 {
		t.Errorf("cues %v, want %v", got, want)
	}
	got = CueTimes("[[a]] [[b]]", 4*time.Second)
	if got["a"] != 0 || got["b"] != 0 || len(got) != 2 {
		t.Errorf("cue-only %v", got)
	}
	if len(CueTimes("", time.Second)) != 0 {
		t.Error("an empty narration has cues")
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
