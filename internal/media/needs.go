package media

import (
	"context"
	"strings"
)

// Need is one encoder or filter that tudeo passes to ffmpeg, and the packages that pass it.
type Need struct {
	Name  string
	Users string
}

// Encoders names every encoder that tudeo's ffmpeg runs use, an output's implicit encoder included.
var Encoders = []Need{
	{"libx264", "cut, terminal"},
	{"aac", "cut, takes"},
	{"png", "proxy, terminal, media.DrawSVG"},
	{"pcm_f32le", "takes"},
	{"pcm_s16le", "takes"}, // implicit: the null muxer's audio encoder, where takes measures a level
}

// Filters names every filter that tudeo's ffmpeg runs use, the lavfi sources included.
var Filters = []Need{
	{"color", "proxy"}, {"drawtext", "proxy"},
	{"anullsrc", "cut"}, {"apad", "cut"}, {"format", "cut, terminal, media.DrawSVG"}, {"fps", "cut, terminal"},
	{"loop", "cut"}, {"tpad", "cut"},
	{"pad", "terminal, media.DrawSVG"},
	{"aformat", "takes"}, {"areverse", "takes"}, {"ebur128", "takes"}, {"loudnorm", "takes"},
	{"silenceremove", "takes"}, {"volume", "takes"},
}

// Trace, when set, receives the program and the arguments of every ffmpeg and ffprobe run, before it starts. Tests
// alone set it; it must be safe for concurrent use, since a cut runs scenes on several workers.
var Trace func(bin string, args []string)

func trace(bin string, args []string) {
	if Trace != nil {
		Trace(bin, args)
	}
}

// Lacks returns each entry of Encoders and Filters that this ffmpeg's `-encoders` and `-filters` listings do not
// hold, as "encoder libx264" or "filter loudnorm", in the lists' order. A listing names an entry when one of its
// lines has the name as its second field.
func (f *FFmpeg) Lacks(ctx context.Context) ([]string, error) {
	var lacks []string
	for _, l := range []struct {
		kind, listing string
		needs         []Need
	}{{"encoder", "-encoders", Encoders}, {"filter", "-filters", Filters}} {
		out, err := run(ctx, f.ffmpeg, "-hide_banner", l.listing)
		if err != nil {
			return nil, err
		}
		have := map[string]bool{}
		for _, line := range strings.Split(string(out), "\n") {
			if fields := strings.Fields(line); len(fields) >= 2 {
				have[fields[1]] = true
			}
		}
		for _, n := range l.needs {
			if !have[n.Name] {
				lacks = append(lacks, l.kind+" "+n.Name)
			}
		}
	}
	return lacks, nil
}
