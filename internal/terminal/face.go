package terminal

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/nbyoung/tudeo/internal/fonts"
)

// Family is the family name of tudeo's installed copy of DejaVu Sans Mono, which no host font bears (D4).
const Family = "Tudeo Mono"

// emojiPaths are the places a distribution puts the font; a test empties it.
var emojiPaths = []string{
	"/usr/share/fonts/truetype/noto/NotoColorEmoji.ttf", "/usr/share/fonts/noto/NotoColorEmoji.ttf",
	"/usr/share/fonts/google-noto-color-emoji-fonts/Noto-COLR.ttf", "/usr/share/fonts/google-noto-emoji/NotoColorEmoji.ttf",
}

// EmojiFont returns the host's colour emoji font file, or "": Debian's path,
// /usr/share/fonts/truetype/noto/NotoColorEmoji.ttf, when it exists, else the first file `fc-list` names for
// "Noto Color Emoji" when fc-list is on PATH.
func EmojiFont() string {
	for _, p := range emojiPaths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if out, err := exec.Command("fc-list", "-f", "%{file}\n", "Noto Color Emoji").Output(); err == nil {
		if l, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n"); l != "" {
			return l
		}
	}
	return ""
}

var (
	faceMu   sync.Mutex
	faceDone = map[string]bool{}
)

// installFace writes, once per process, a copy of the embedded DejaVu Sans Mono whose family name is Family, with the
// fonts' licence beside it, into <fonts dir>/<prefix>-terminal/, and returns that directory. The fonts dir and
// prefix are fcb6 D5's; each file arrives through a .part name and a rename.
func installFace(set *fonts.Set) (dir string, err error) {
	if set == nil {
		return "", fmt.Errorf("no installed fonts")
	}
	mono := set.Path(fonts.Mono)
	fontsDir := filepath.Dir(mono)
	prefix := strings.TrimSuffix(filepath.Base(mono), "-mono.ttf")
	dir = filepath.Join(fontsDir, prefix+"-terminal")
	faceMu.Lock()
	defer faceMu.Unlock()
	if faceDone[dir] {
		return dir, nil
	}
	src, err := os.ReadFile(mono)
	if err != nil {
		return "", err
	}
	ttf, err := renameFamily(src, Family)
	if err != nil {
		return "", err
	}
	licence, err := os.ReadFile(filepath.Join(fontsDir, prefix+"-LICENSE"))
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for _, f := range []struct {
		name string
		data []byte
	}{{"tudeo-mono.ttf", ttf}, {"LICENSE", licence}} {
		path := filepath.Join(dir, f.name)
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, f.data) {
			continue
		}
		part := fmt.Sprintf("%s.%d.part", path, os.Getpid())
		if err := os.WriteFile(part, f.data, 0o644); err != nil {
			return "", err
		}
		if err := os.Rename(part, path); err != nil {
			os.Remove(part)
			return "", err
		}
	}
	faceDone[dir] = true
	return dir, nil
}

// writeFontsConf writes <tape>/fonts.conf: the face's directory, the emoji link's directory when the host has the
// font, and a cache directory under tape. It returns the file's path.
func writeFontsConf(tape string, faceDir string) (string, error) {
	dirs := []string{faceDir}
	if e := EmojiFont(); e != "" {
		ed := filepath.Join(tape, "emoji")
		if err := os.MkdirAll(ed, 0o755); err != nil {
			return "", err
		}
		link := filepath.Join(ed, filepath.Base(e))
		os.Remove(link)
		if err := os.Symlink(e, link); err != nil {
			return "", err
		}
		dirs = append(dirs, ed)
	}
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\"?>\n<!DOCTYPE fontconfig SYSTEM \"fonts.dtd\">\n<fontconfig>\n")
	for _, d := range dirs {
		fmt.Fprintf(&b, "  <dir>%s</dir>\n", d)
	}
	fmt.Fprintf(&b, "  <cachedir>%s</cachedir>\n</fontconfig>\n", filepath.Join(tape, "fc-cache"))
	path := filepath.Join(tape, "fonts.conf")
	return path, os.WriteFile(path, []byte(b.String()), 0o644)
}

// renameFamily returns a TrueType file whose name records 1, 3, 4 and 16 read family and record 6 reads family
// without spaces, in every platform's encoding the file holds. Every other name record (the copyright, the licence,
// the version) and every other table stay byte for byte; the table checksums and head's checkSumAdjustment are
// recomputed. The result is deterministic.
func renameFamily(ttf []byte, family string) ([]byte, error) {
	if len(ttf) < 12 {
		return nil, fmt.Errorf("font: file too short")
	}
	be := binary.BigEndian
	n := int(be.Uint16(ttf[4:]))
	type table struct {
		tag         string
		off, length int
		data        []byte
	}
	var tables []table
	for i := 0; i < n; i++ {
		e := 12 + 16*i
		if e+16 > len(ttf) {
			return nil, fmt.Errorf("font: truncated table directory")
		}
		t := table{tag: string(ttf[e : e+4]), off: int(be.Uint32(ttf[e+8:])), length: int(be.Uint32(ttf[e+12:]))}
		if t.off < 0 || t.length < 0 || t.off+t.length > len(ttf) {
			return nil, fmt.Errorf("font: table %s lies outside the file", t.tag)
		}
		t.data = ttf[t.off : t.off+t.length]
		tables = append(tables, t)
	}
	sort.SliceStable(tables, func(i, j int) bool { return tables[i].off < tables[j].off })
	haveName, haveHead := false, false
	for i := range tables {
		switch tables[i].tag {
		case "name":
			nm, err := renameTable(tables[i].data, family)
			if err != nil {
				return nil, err
			}
			tables[i].data = nm
			haveName = true
		case "head":
			if tables[i].length < 54 {
				return nil, fmt.Errorf("font: head table too short")
			}
			h := append([]byte(nil), tables[i].data...)
			be.PutUint32(h[8:], 0)
			tables[i].data = h
			haveHead = true
		}
	}
	if !haveName || !haveHead {
		return nil, fmt.Errorf("font: no name or head table")
	}
	// Lay the tables out in their original order, each at a four-byte boundary.
	dirEnd := 12 + 16*n
	out := make([]byte, dirEnd)
	copy(out, ttf[:12])
	offsets := map[string]int{}
	for _, t := range tables {
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		offsets[t.tag] = len(out)
		out = append(out, t.data...)
	}
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	// The directory keeps the original entries' order (sorted by tag, as the format requires).
	for i := 0; i < n; i++ {
		e := 12 + 16*i
		tag := string(ttf[e : e+4])
		var data []byte
		for _, t := range tables {
			if t.tag == tag {
				data = t.data
			}
		}
		copy(out[e:], ttf[e:e+4])
		be.PutUint32(out[e+4:], checksum(data))
		be.PutUint32(out[e+8:], uint32(offsets[tag]))
		be.PutUint32(out[e+12:], uint32(len(data)))
	}
	be.PutUint32(out[offsets["head"]+8:], 0xB1B0AFBA-checksum(out))
	return out, nil
}

// checksum sums the data as big-endian 32-bit words, the last word padded with zeros.
func checksum(b []byte) (sum uint32) {
	for i := 0; i < len(b); i += 4 {
		var w [4]byte
		copy(w[:], b[i:])
		sum += binary.BigEndian.Uint32(w[:])
	}
	return sum
}

// renameTable rebuilds a name table with the family records rewritten.
func renameTable(nm []byte, family string) ([]byte, error) {
	be := binary.BigEndian
	if len(nm) < 6 {
		return nil, fmt.Errorf("font: name table too short")
	}
	format, count, strOff := int(be.Uint16(nm)), int(be.Uint16(nm[2:])), int(be.Uint16(nm[4:]))
	if format > 1 {
		return nil, fmt.Errorf("font: name table format %d", format)
	}
	rec := 6
	type record struct {
		platform, enc, lang, id uint16
		str                     []byte
	}
	var recs []record
	for i := 0; i < count; i++ {
		e := rec + 12*i
		if e+12 > len(nm) {
			return nil, fmt.Errorf("font: truncated name table")
		}
		r := record{platform: be.Uint16(nm[e:]), enc: be.Uint16(nm[e+2:]), lang: be.Uint16(nm[e+4:]), id: be.Uint16(nm[e+6:])}
		l, o := int(be.Uint16(nm[e+8:])), int(be.Uint16(nm[e+10:]))
		if strOff+o+l > len(nm) {
			return nil, fmt.Errorf("font: name string outside the table")
		}
		r.str = nm[strOff+o : strOff+o+l]
		recs = append(recs, r)
	}
	var tagRecs [][]byte
	end := rec + 12*count
	if format == 1 {
		if end+2 > len(nm) {
			return nil, fmt.Errorf("font: truncated name table")
		}
		tc := int(be.Uint16(nm[end:]))
		for i := 0; i < tc; i++ {
			e := end + 2 + 4*i
			if e+4 > len(nm) {
				return nil, fmt.Errorf("font: truncated name table")
			}
			l, o := int(be.Uint16(nm[e:])), int(be.Uint16(nm[e+2:]))
			if strOff+o+l > len(nm) {
				return nil, fmt.Errorf("font: language tag outside the table")
			}
			tagRecs = append(tagRecs, nm[strOff+o:strOff+o+l])
		}
		end += 2 + 4*tc
	}
	encode := func(r record, s string) []byte {
		if r.platform == 0 || r.platform == 3 {
			u := utf16.Encode([]rune(s))
			b := make([]byte, 2*len(u))
			for i, c := range u {
				be.PutUint16(b[2*i:], c)
			}
			return b
		}
		return []byte(s)
	}
	nospace := strings.ReplaceAll(family, " ", "")
	for i := range recs {
		switch recs[i].id {
		case 1, 3, 4, 16:
			recs[i].str = encode(recs[i], family)
		case 6:
			recs[i].str = encode(recs[i], nospace)
		}
	}
	var store []byte
	hdr := make([]byte, end)
	be.PutUint16(hdr[0:], uint16(format))
	be.PutUint16(hdr[2:], uint16(len(recs)))
	be.PutUint16(hdr[4:], uint16(end))
	for i, r := range recs {
		e := rec + 12*i
		be.PutUint16(hdr[e:], r.platform)
		be.PutUint16(hdr[e+2:], r.enc)
		be.PutUint16(hdr[e+4:], r.lang)
		be.PutUint16(hdr[e+6:], r.id)
		be.PutUint16(hdr[e+8:], uint16(len(r.str)))
		be.PutUint16(hdr[e+10:], uint16(len(store)))
		store = append(store, r.str...)
	}
	if format == 1 {
		be.PutUint16(hdr[rec+12*count:], uint16(len(tagRecs)))
		for i, t := range tagRecs {
			e := rec + 12*count + 2 + 4*i
			be.PutUint16(hdr[e:], uint16(len(t)))
			be.PutUint16(hdr[e+2:], uint16(len(store)))
			store = append(store, t...)
		}
	}
	return append(hdr, store...), nil
}
