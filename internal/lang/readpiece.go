package lang

import (
	"errors"
	"strings"

	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/yamlx"
)

// ReadPiece decodes a piece for the cut and returns every finding that the file's own content determines: decoding
// issues, the decoder's errors, the schema's findings, the decoder-only warnings and the references within the
// piece. The piece is nil when any finding is an error. tudeo cut prints these findings and tudeo check reports them
// (D13); neither the references between files, nor file existence, nor drift belong to them.
func ReadPiece(file string, data []byte) (*piece.Piece, []Finding) {
	p, warns, err := piece.Parse(data, file)
	var out []Finding
	var errs []piece.Error
	var es *piece.Errors
	switch {
	case errors.As(err, &es):
		errs = es.List
	case err != nil:
		out = append(out, Finding{File: file, Line: 1, Col: 1, Sev: Error, Msg: err.Error()})
	}
	for _, e := range errs {
		out = append(out, Finding{File: file, Line: e.Line, Col: e.Col, Sev: Error, Msg: e.Msg, Loc: e.Loc})
	}
	for _, w := range warns {
		out = append(out, Finding{File: file, Line: w.Line, Col: w.Col, Sev: Warning, Msg: w.Msg})
	}
	doc, _ := yamlx.Decode(file, data)
	if doc != nil {
		for _, f := range Validate(file, "piece", doc) {
			if !rejected(f.Loc, errs) {
				out = append(out, f)
			}
		}
		out = append(out, pieceRefs(file, doc)...)
	}
	sortFindings(out)
	return p, out
}

// rejected reports whether an error drops a schema finding at loc: one at the error's own location, or inside a value
// that the error rejects whole, such as a scene that is not a mapping (D12).
func rejected(loc []string, errs []piece.Error) bool {
	for _, e := range errs {
		if len(loc) < len(e.Loc) {
			continue
		}
		prefix := true
		for i, s := range e.Loc {
			if loc[i] != s {
				prefix = false
				break
			}
		}
		if prefix && (e.Whole || len(loc) == len(e.Loc)) {
			return true
		}
	}
	return false
}

// isStub reports whether a finding is the cut's error for a piece without scenes, which tudeo check reads as a note.
func isStub(f Finding) bool {
	return f.Sev == Error && len(f.Loc) == 1 && f.Loc[0] == "scenes" &&
		(strings.HasPrefix(f.Msg, "the piece has no `scenes`") || strings.HasPrefix(f.Msg, "`scenes` is empty"))
}

const stubNote = "a stub: the piece has no scenes yet, so tudeo cut has nothing to cut"
