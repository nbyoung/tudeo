package cut

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Lock takes the lock of the cache under out, <out>/.cache/lock, as a cut takes it (fcb6 D8), and returns its release.
// It fails at once, naming the directory, when another command holds it (S17).
func Lock(out string) (unlock func(), err error) {
	out, err = filepath.Abs(out)
	if err != nil {
		return nil, err
	}
	cache := filepath.Join(out, ".cache")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return nil, err
	}
	return lockFile(filepath.Join(cache, "lock"), out)
}

// lockFile takes the exclusive lock on the cache directory, or fails naming the directory.
func lockFile(path, dir string) (unlock func(), err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("another command holds the lock on %s", dir)
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}
