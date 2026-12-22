package vector

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/nbyoung/tudeo/internal/workspace"
)

var (
	errOutside = errors.New("lies outside the workspace")
	errDir     = errors.New("is a directory")
)

// bound returns the directory inside which a scene's files must lie: the workspace root that workspace.FindRoot
// finds from the piece's directory, else the piece's directory itself.
func bound(pieceDir string) string {
	if root, ok := workspace.FindRoot(pieceDir); ok {
		return root
	}
	return pieceDir
}

// resolve returns the absolute path of ref, a path relative to pieceDir, once symbolic links resolve. It fails for
// an absolute ref, for a path whose resolved form lies outside bound, for a missing file and for a directory.
func resolve(bound, pieceDir, ref string) (string, error) {
	if filepath.IsAbs(ref) {
		return "", errOutside
	}
	real := func(dir string) (string, error) {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", err
		}
		return filepath.EvalSymlinks(abs)
	}
	root, err := real(bound)
	if err != nil {
		return "", err
	}
	base, err := real(pieceDir)
	if err != nil {
		return "", err
	}
	// The path joins uncleaned, so that a `..` after a link climbs as the system climbs it, which dot does.
	p, err := filepath.EvalSymlinks(base + string(os.PathSeparator) + ref)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", errOutside
	}
	st, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		return "", errDir
	}
	return p, nil
}
