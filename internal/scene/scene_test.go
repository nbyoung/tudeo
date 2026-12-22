package scene

import (
	"context"
	"fmt"
	"image"
	"math"
	"testing"
)

type fake struct{ name string }

func (f fake) Name() string                                     { return f.name }
func (fake) Check(Scene) []string                               { return nil }
func (fake) Key(context.Context, Scene, Env) (string, error)    { return "", nil }
func (fake) Render(context.Context, Scene, Env) (Output, error) { return Output{}, nil }

// T9: ParseFidelity, Lookup fallback, and registration twice panicking.
func TestParseFidelity(t *testing.T) {
	for i, s := range []string{"proxy", "sketch", "rendered", "final"} {
		f, err := ParseFidelity(s)
		if err != nil || f != Fidelity(i) || f.String() != s {
			t.Errorf("%s: %v %v", s, f, err)
		}
	}
	if f, err := ParseFidelity(""); err != nil || f != Proxy {
		t.Errorf("empty: %v %v", f, err)
	}
	if _, err := ParseFidelity("glossy"); err == nil {
		t.Error("glossy parsed")
	}
}

func TestLookup(t *testing.T) {
	Register(Anyform, Proxy, fake{"proxy"})
	Register("zz-form", Sketch, fake{"zz-sketch"})
	Register("zz-form", Final, fake{"zz-final"})
	defer func() {
		Unregister(Anyform, Proxy)
		Unregister("zz-form", Sketch)
		Unregister("zz-form", Final)
	}()
	cases := []struct {
		form string
		f    Fidelity
		name string
		got  Fidelity
	}{
		{"zz-form", Proxy, "proxy", Proxy},
		{"zz-form", Sketch, "zz-sketch", Sketch},
		{"zz-form", Rendered, "zz-sketch", Sketch}, // the highest not above the request
		{"zz-form", Final, "zz-final", Final},
		{"never-registered", Final, "proxy", Proxy},
	}
	for _, c := range cases {
		r, got := Lookup(c.form, c.f, nil)
		if r.Name() != c.name || got != c.got {
			t.Errorf("Lookup(%s, %v) = %s at %v", c.form, c.f, r.Name(), got)
		}
	}
}

func TestRegisterTwicePanics(t *testing.T) {
	Register("zz-twice", Sketch, fake{"a"})
	defer Unregister("zz-twice", Sketch)
	defer func() {
		if recover() == nil {
			t.Error("a second registration did not panic")
		}
	}()
	Register("zz-twice", Sketch, fake{"b"})
}

type probed struct {
	fake
	err error
}

func (p probed) Probe(context.Context, Env) error { return p.err }

// T25 (seam half): Lookup skips a renderer that usable rejects and falls to the next lower fidelity.
func TestLookupUsable(t *testing.T) {
	Register(Anyform, Proxy, fake{"proxy"})
	Register("zz-use", Sketch, fake{"zz-sketch"})
	Register("zz-use", Final, fake{"zz-final"})
	defer func() {
		Unregister(Anyform, Proxy)
		Unregister("zz-use", Sketch)
		Unregister("zz-use", Final)
	}()
	notFinal := func(r Renderer) bool { return r.Name() != "zz-final" }
	if r, f := Lookup("zz-use", Final, notFinal); r.Name() != "zz-sketch" || f != Sketch {
		t.Errorf("got %s at %v", r.Name(), f)
	}
	none := func(Renderer) bool { return false }
	if r, f := Lookup("zz-use", Final, none); r.Name() != "proxy" || f != Proxy {
		t.Errorf("got %s at %v", r.Name(), f)
	}
	var _ Prober = probed{}
}

func TestRenderers(t *testing.T) {
	Register(Anyform, Proxy, fake{"proxy"})
	Register("zz-rs", Sketch, fake{"zz-sketch"})
	Register("zz-rs", Final, fake{"zz-final"})
	defer func() {
		Unregister(Anyform, Proxy)
		Unregister("zz-rs", Sketch)
		Unregister("zz-rs", Final)
	}()
	var names []string
	for _, r := range Renderers("zz-rs") {
		names = append(names, r.Name())
	}
	if got := fmt.Sprint(names); got != "[zz-final zz-sketch proxy]" {
		t.Errorf("got %s", got)
	}
	if rs := Renderers("never"); len(rs) != 1 || rs[0].Name() != "proxy" {
		t.Errorf("never: %v", rs)
	}
}

// T7 (0ed2): Fit places a picture as large as the box allows, centred, and never outside it.
func TestFit(t *testing.T) {
	box := image.Rect(115, 65, 1805, 1015) // 1690×950
	for _, c := range []struct {
		name string
		w, h float64
		want image.Rectangle
		s    float64
	}{
		{"wide", 3380, 950, image.Rect(115, 302, 1805, 777), 0.5},
		{"tall", 500, 1900, image.Rect(835, 65, 1085, 1015), 0.5},
		{"tiny, enlarged", 16.9, 9.5, box, 100},
		{"exact", 1690, 950, box, 1},
		// 1689 pixels wide leave one spare pixel, which falls to the right margin.
		{"odd spare pixel", 1689, 950, image.Rect(115, 65, 1804, 1015), 1},
	} {
		got, s := Fit(c.w, c.h, box)
		if got != c.want || math.Abs(s-c.s) > 1e-9 {
			t.Errorf("%s: %v at %g, want %v at %g", c.name, got, s, c.want, c.s)
		}
	}
	for _, p := range [][2]float64{{100, 50}, {5000, 100}, {100, 5000}, {1e-3, 1e3}, {1e6, 1}, {1691, 951}} {
		got, s := Fit(p[0], p[1], box)
		if !got.In(box) || got.Empty() || s <= 0 {
			t.Errorf("%v: placed %v at %g", p, got, s)
		}
		if l, r := got.Min.X-box.Min.X, box.Max.X-got.Max.X; r-l < 0 || r-l > 1 {
			t.Errorf("%v: not centred across, %d and %d", p, l, r)
		}
		if u, d := got.Min.Y-box.Min.Y, box.Max.Y-got.Max.Y; d-u < 0 || d-u > 1 {
			t.Errorf("%v: not centred down, %d and %d", p, u, d)
		}
	}
}
