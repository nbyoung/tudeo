package scene

import (
	"context"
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
		r, got := Lookup(c.form, c.f)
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
