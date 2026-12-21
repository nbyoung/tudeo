package terminal

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/fonts"
	"golang.org/x/image/font/sfnt"
)

type ttfTable struct {
	sum         uint32
	off, length int
}

func tables(t *testing.T, b []byte) map[string]ttfTable {
	t.Helper()
	n := int(binary.BigEndian.Uint16(b[4:]))
	out := map[string]ttfTable{}
	for i := 0; i < n; i++ {
		e := 12 + 16*i
		out[string(b[e:e+4])] = ttfTable{binary.BigEndian.Uint32(b[e+4:]), int(binary.BigEndian.Uint32(b[e+8:])), int(binary.BigEndian.Uint32(b[e+12:]))}
	}
	return out
}

// T10: renameFamily renames the records, keeps every other table, and recomputes the checksums.
func TestRenameFamily(t *testing.T) {
	set, err := fonts.Install(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(set.Path(fonts.Mono))
	if err != nil {
		t.Fatal(err)
	}
	out, err := renameFamily(src, Family)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := renameFamily(src, Family)
	if !bytes.Equal(out, again) {
		t.Error("two runs differ")
	}
	f, err := sfnt.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	var buf sfnt.Buffer
	for id, want := range map[sfnt.NameID]string{sfnt.NameIDFamily: "Tudeo Mono", sfnt.NameIDFull: "Tudeo Mono", sfnt.NameIDPostScript: "TudeoMono", sfnt.NameIDTypographicFamily: "Tudeo Mono"} {
		got, err := f.Name(&buf, id)
		if id == sfnt.NameIDTypographicFamily && err != nil {
			continue // DejaVu holds no record 16
		}
		if err != nil || got != want {
			t.Errorf("name %d = %q, %v; want %q", id, got, err, want)
		}
	}
	if got, _ := f.Name(&buf, sfnt.NameIDCopyright); got == "" {
		t.Error("the copyright is gone")
	}
	so, st := tables(t, src), tables(t, out)
	if len(so) != len(st) {
		t.Fatalf("%d tables, want %d", len(st), len(so))
	}
	for tag, a := range so {
		b := st[tag]
		if tag != "name" && tag != "head" && !bytes.Equal(src[a.off:a.off+a.length], out[b.off:b.off+b.length]) {
			t.Errorf("table %s differs", tag)
		}
		if tag == "head" {
			ha := append([]byte(nil), src[a.off:a.off+a.length]...)
			hb := append([]byte(nil), out[b.off:b.off+b.length]...)
			for i := 8; i < 12; i++ {
				ha[i], hb[i] = 0, 0
			}
			if !bytes.Equal(ha, hb) {
				t.Error("head differs beyond checkSumAdjustment")
			}
		}
		// Each table's recorded checksum matches its bytes (head's with a zero adjustment).
		data := append([]byte(nil), out[b.off:b.off+b.length]...)
		if tag == "head" {
			copy(data[8:12], []byte{0, 0, 0, 0})
		}
		if checksum(data) != b.sum {
			t.Errorf("table %s checksum", tag)
		}
		if b.off%4 != 0 {
			t.Errorf("table %s unaligned", tag)
		}
	}
	if checksum(out) != 0xB1B0AFBA {
		t.Errorf("whole-file checksum %08x, want B1B0AFBA", checksum(out))
	}
}

func TestInstallFace(t *testing.T) {
	dir := t.TempDir()
	set, err := fonts.Install(dir)
	if err != nil {
		t.Fatal(err)
	}
	d, err := installFace(set)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(d, "-terminal") || filepath.Dir(d) != dir {
		t.Errorf("dir %s", d)
	}
	b, err := os.ReadFile(filepath.Join(d, "tudeo-mono.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d, "LICENSE")); err != nil {
		t.Error(err)
	}
	st1, _ := os.Stat(filepath.Join(d, "tudeo-mono.ttf"))
	if d2, err := installFace(set); err != nil || d2 != d {
		t.Errorf("second call: %s %v", d2, err)
	}
	st2, _ := os.Stat(filepath.Join(d, "tudeo-mono.ttf"))
	if !st1.ModTime().Equal(st2.ModTime()) {
		t.Error("the face was written twice")
	}
	f, err := sfnt.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	var buf sfnt.Buffer
	if n, _ := f.Name(&buf, sfnt.NameIDFamily); n != Family {
		t.Errorf("family %q", n)
	}
	// The directory holds no leftover .part file, and the embedded bytes stay unmodified.
	es, _ := os.ReadDir(d)
	for _, e := range es {
		if strings.HasSuffix(e.Name(), ".part") {
			t.Errorf("leftover %s", e.Name())
		}
	}
	orig, _ := os.ReadFile(set.Path(fonts.Mono))
	if bytes.Equal(orig, b) {
		t.Error("the copy equals the original")
	}
}

func TestFontsConf(t *testing.T) {
	tape := t.TempDir()
	p, err := writeFontsConf(tape, "/x/face-terminal")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	s := string(b)
	if !strings.Contains(s, "<dir>/x/face-terminal</dir>") || !strings.Contains(s, "<cachedir>"+tape+"/fc-cache</cachedir>") {
		t.Errorf("fonts.conf:\n%s", s)
	}
	if e := EmojiFont(); e != "" && !strings.Contains(s, "<dir>"+tape+"/emoji</dir>") {
		t.Errorf("no emoji dir:\n%s", s)
	}
}
