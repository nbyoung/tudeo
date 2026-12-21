package main

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/scene"
)

// reported reports whether a path, or an ancestor of it, is among the paths that a renderer names unknown.
func reported(unknown []string, path string) bool {
	for _, u := range unknown {
		if u == path || strings.HasPrefix(path, u+".") || strings.HasPrefix(path, u+"[") {
			return true
		}
	}
	return false
}

// T7: for each form, every renderer that serves it reports the sentinel at every depth and every field that the form's
// schema lacks, and the renderers together know every field of the schema. The renderers register as main links them.
func TestRenderersAgreeWithSchemas(t *testing.T) {
	// A decoy is a field that another form's schema names and this form's lacks.
	decoys := map[string]bool{}
	for _, f := range lang.Forms {
		for _, d := range lang.ProbeFormFields(f) {
			decoys[d] = true
		}
	}
	for _, form := range lang.Forms {
		t.Run(form, func(t *testing.T) {
			block, fields := lang.Probe(form)
			if len(fields) == 0 {
				t.Fatalf("the probe of %s holds no field", form)
			}
			own := map[string]bool{}
			for _, f := range lang.ProbeFormFields(form) {
				own[f] = true
			}
			var wantDecoys []string
			for d := range decoys {
				if !own[d] {
					block[d] = 1
					wantDecoys = append(wantDecoys, d)
				}
			}
			sort.Strings(wantDecoys)
			var sentinels []string
			for _, f := range append([]string{""}, fields...) {
				// A sentinel stands in each mapping of the block: the root, and each field whose value the probe closed.
				_ = f
			}
			sentinels = sentinelPaths(block, "")
			known := map[string]bool{}
			rs := scene.Renderers(form)
			if len(rs) == 0 {
				t.Fatalf("no renderer serves %s", form)
			}
			for _, r := range rs {
				unknown := r.Check(scene.Scene{ID: "probe", Form: form, Visual: block})
				for _, s := range sentinels {
					if !reported(unknown, s) { // 1: each Check looks at every depth
						t.Errorf("%s does not report the sentinel %s (it reports %v)", r.Name(), s, unknown)
					}
				}
				for _, d := range wantDecoys { // 2: no renderer knows a field that the schema lacks
					if !reported(unknown, d) {
						t.Errorf("%s knows %s, which the %s schema lacks", r.Name(), d, form)
					}
				}
				for _, f := range fields {
					if !reported(unknown, f) {
						known[f] = true
					}
				}
			}
			for _, f := range fields { // 3: together they know every field of the schema
				if !known[f] {
					t.Errorf("no renderer of %s knows %s, which its schema names", form, f)
				}
			}
		})
	}
}

// sentinelPaths returns the path of each sentinel in a probe block.
func sentinelPaths(v any, path string) []string {
	var out []string
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			p := k
			if path != "" {
				p = path + "." + k
			}
			if k == lang.Sentinel {
				out = append(out, p)
				continue
			}
			out = append(out, sentinelPaths(t[k], p)...)
		}
	case []any:
		for i, c := range t {
			out = append(out, sentinelPaths(c, fmt.Sprintf("%s[%d]", path, i))...)
		}
	}
	return out
}

// T8 (registry): every form that has a renderer is in the one list of forms; with a214's T24, the theme swatch is not
// registered and `tudeo theme` is an unknown command.
func TestRegistryFormsAreListed(t *testing.T) {
	listed := map[string]bool{}
	for _, f := range lang.Forms {
		listed[f] = true
	}
	for _, f := range scene.Forms() {
		if !listed[f] {
			t.Errorf("a renderer serves %q, which lang.Forms lacks", f)
		}
	}
}

// T24: no `theme-swatch` form is registered, and `tudeo theme` is an unknown command (a214 Q1 (a)).
func TestT24NoSwatch(t *testing.T) {
	for _, f := range scene.Forms() {
		if f == "theme-swatch" {
			t.Error("the swatch form is registered")
		}
	}
	var out, errb bytes.Buffer
	if code := run([]string{"theme", "."}, &out, &errb); code != exitUsage || !strings.Contains(errb.String(), `unknown command "theme"`) {
		t.Errorf("tudeo theme = %d\n%s", code, errb.String())
	}
	if strings.Contains(usage, "tudeo theme") {
		t.Error("the usage names tudeo theme")
	}
}
