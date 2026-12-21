package cut

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/nbyoung/tudeo/internal/scene"
)

// CacheVersion rises with every change to rendering or to the cache layout (D8). Version 2 differs from the
// prototype's layout; version 3 caches each visual apart from its segment (S12); version 4 draws no caption strip (S15).
const CacheVersion = 4

// Output format (M5), part of every segment key.
const (
	format = "1920x1080@30 h264/yuv420p aac/48000/2 mp4"
	fps    = 30
)

// visualInput is what a visual's key hashes (S12). The scene's id and requested fidelity are in, because the proxy
// card draws them. The scene's position, its unknown fields, its YAML formatting and its narration stay out, and so
// does its Timing unless the renderer reads it.
type visualInput struct {
	ID       string
	Fidelity string // the fidelity the piece requests, as written
	Form     string
	Visual   map[string]any
	Renderer string
	Delivers string
	RendKey  string
	Fonts    string
	Theme    string        // the theme digest; empty at proxy fidelity, which reads no theme (S13)
	Timing   *scene.Timing // nil unless the renderer's Timed returns true
}

// visualKey returns the first 16 hexadecimal digits of the SHA-256 of the canonical JSON of the input.
func visualKey(in visualInput) string {
	doc := map[string]any{
		"version":  CacheVersion,
		"scene":    map[string]any{"id": in.ID, "fidelity": in.Fidelity},
		"form":     in.Form,
		"visual":   jsonSafe(in.Visual),
		"renderer": map[string]any{"name": in.Renderer, "delivers": in.Delivers, "key": in.RendKey},
		"fonts":    in.Fonts,
	}
	if in.Theme != "" {
		doc["theme"] = in.Theme
	}
	if t := in.Timing; t != nil {
		cues := map[string]string{}
		for k, d := range t.Cues {
			cues[k] = d.String()
		}
		doc["timing"] = map[string]any{"narration": t.Narration.String(), "hold": t.Hold.String(), "cues": cues}
	}
	return hash(doc)
}

// keyInput is what a segment's key hashes (D8, S12). The scene's position, its unknown fields and its YAML
// formatting stay out.
type keyInput struct {
	ID        string
	Visual    string // the visual's key; it holds the form and the fidelity delivered
	Narration string
	Pad       time.Duration
	FFmpeg    string
}

// segmentKey returns the first 16 hexadecimal digits of the SHA-256 of the canonical JSON of the input.
func segmentKey(in keyInput) string {
	return hash(map[string]any{
		"version":   CacheVersion,
		"format":    format,
		"scene":     in.ID,
		"visual":    in.Visual,
		"narration": in.Narration,
		"pad":       in.Pad.String(),
		"ffmpeg":    in.FFmpeg,
	})
}

func hash(doc map[string]any) string {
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

// round30 returns d rounded to the nearest whole frame.
func round30(d time.Duration) time.Duration {
	return fromFrames((int64(d)*fps + int64(time.Second)/2) / int64(time.Second))
}

func fromFrames(n int64) time.Duration { return time.Duration(n * int64(time.Second) / fps) }

// secs formats d in seconds, truncated to microseconds, so a time that is a whole frame never rounds past it.
func secs(d time.Duration) string {
	us := d.Microseconds()
	return fmt.Sprintf("%d.%06d", us/1e6, us%1e6)
}
