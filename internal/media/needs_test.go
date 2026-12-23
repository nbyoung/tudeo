package media

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// listing is a fake ffmpeg that prints the listings in the two formats: 6.1.1's three flags on a filter and 7.1.5's.
// Each name of the lists stands in one listing, but "drop" stands in a description alone.
func listing(t *testing.T, filterFlags, drop string) *FFmpeg {
	t.Helper()
	var enc, fil strings.Builder
	enc.WriteString("Encoders:\n V..... = Video\n A..... = Audio\n ------\n")
	fil.WriteString("Filters:\n  T.. = Timeline support\n  A = Audio input/output\n")
	for _, n := range Encoders {
		if n.Name != drop {
			enc.WriteString(" V....D " + n.Name + "              a codec\n")
		}
	}
	for _, n := range Filters {
		if n.Name != drop {
			fil.WriteString(" " + filterFlags + " " + n.Name + "          A->A       a filter\n")
		}
	}
	enc.WriteString(" V....D other                wraps " + drop + "\n")
	fil.WriteString(" " + filterFlags + " other            A->A       like " + drop + "\n")
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "enc"), []byte(enc.String()), 0o644)
	os.WriteFile(filepath.Join(dir, "fil"), []byte(fil.String()), 0o644)
	bin := filepath.Join(dir, "ffmpeg")
	script := "#!/bin/sh\ncase \"$*\" in *-encoders*) cat '" + dir + "/enc';; *-filters*) cat '" + dir + "/fil';; esac\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return &FFmpeg{ffmpeg: bin}
}

// T5
func TestLacks(t *testing.T) {
	for version, flags := range map[string]string{"6.1.1": "T.C", "7.1.5": "..C"} {
		for drop, want := range map[string][]string{
			"":         nil,
			"libx264":  {"encoder libx264"},
			"loudnorm": {"filter loudnorm"},
			"color":    {"filter color"},
		} {
			got, err := listing(t, flags, drop).Lacks(context.Background())
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%s without %q: %v, %v; want %v", version, drop, got, err, want)
			}
		}
	}
	// Both lists' absences come in the lists' order.
	f := listing(t, "...", "")
	os.WriteFile(filepath.Join(filepath.Dir(f.ffmpeg), "enc"), nil, 0o644)
	got, err := f.Lacks(context.Background())
	if err != nil || len(got) != len(Encoders) || got[0] != "encoder libx264" || got[len(got)-1] != "encoder pcm_f32le" {
		t.Errorf("no encoders: %v, %v", got, err)
	}
	if _, err := (&FFmpeg{ffmpeg: "/nonexistent/ffmpeg"}).Lacks(context.Background()); err == nil {
		t.Error("a listing that cannot run gives no error")
	}
}
