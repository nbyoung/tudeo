package cut

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"
)

// CacheVersion rises with every change to rendering or to the cache layout (D8). The layout differs from the
// prototype's, so it starts at 2.
const CacheVersion = 2

// Output format (M5), part of every segment key.
const (
	format = "1920x1080@30 h264/yuv420p aac/48000/2 mp4"
	fps    = 30
)

// keyInput is what a segment's key hashes (D8). The scene's position, its unknown fields and its YAML
// formatting stay out.
type keyInput struct {
	ID        string
	Form      string
	Fidelity  string
	Visual    map[string]any
	Renderer  string
	Delivers  string
	RendKey   string
	Narration string
	Caption   string
	Pad       time.Duration
	FFmpeg    string
	Fonts     string
}

// SegmentKey returns the first 16 hexadecimal digits of the SHA-256 of the canonical JSON of the input.
func segmentKey(in keyInput) string {
	doc := map[string]any{
		"version": CacheVersion,
		"format":  format,
		"scene": map[string]any{
			"id": in.ID, "form": in.Form, "fidelity": in.Fidelity, "visual": jsonSafe(in.Visual),
		},
		"renderer":  map[string]any{"name": in.Renderer, "delivers": in.Delivers, "key": in.RendKey},
		"narration": in.Narration,
		"caption":   in.Caption,
		"pad":       in.Pad.String(),
		"ffmpeg":    in.FFmpeg,
		"fonts":     in.Fonts,
	}
	b, err := json.Marshal(doc) // encoding/json sorts object keys, so the document is canonical
	if err != nil {
		panic("cut: key document does not marshal: " + err.Error())
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))[:16]
}

// jsonSafe turns YAML's decoded values into ones that encoding/json marshals: mapping keys become text.
func jsonSafe(v any) any {
	switch x := v.(type) {
	case map[string]any:
		if x == nil {
			return nil
		}
		m := make(map[string]any, len(x))
		for k, e := range x {
			m[k] = jsonSafe(e)
		}
		return m
	case map[any]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			m[fmt.Sprint(k)] = jsonSafe(e)
		}
		return m
	case []any:
		l := make([]any, len(x))
		for i, e := range x {
			l[i] = jsonSafe(e)
		}
		return l
	case time.Time:
		return x.Format(time.RFC3339Nano)
	}
	return v
}

// Frames returns d rounded up to a whole number of frames.
func frames(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	return (int64(d)*fps + int64(time.Second) - 1) / int64(time.Second)
}

// ceil30 rounds d up to a whole frame.
func ceil30(d time.Duration) time.Duration { return fromFrames(frames(d)) }

func fromFrames(n int64) time.Duration { return time.Duration(n * int64(time.Second) / fps) }

// secs formats d in seconds, truncated to microseconds, so a time that is a whole frame never rounds past it.
func secs(d time.Duration) string {
	us := d.Microseconds()
	return fmt.Sprintf("%d.%06d", us/1e6, us%1e6)
}
