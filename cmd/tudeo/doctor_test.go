package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/lang"
)

// doctorRun runs tudeo doctor with nothing on PATH but what dir holds, under the configuration conf.
func doctorRun(t *testing.T, dir, conf string, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv("PATH", dir)
	t.Setenv("TUDEO_CONFIG", conf)
	var out, errb bytes.Buffer
	code := run(append([]string{"doctor"}, args...), &out, &errb)
	return code, out.String(), errb.String()
}

// T16: the findings on stderr and then the report, a malformed configuration, no configuration, and an argument.
func TestDoctorCommand(t *testing.T) {
	bin, dir := t.TempDir(), t.TempDir()
	conf := filepath.Join(dir, "config.yaml")

	code, out, errs := doctorRun(t, bin, conf)
	if code != exitError || !strings.Contains(out, "Config   "+conf+" (absent; the defaults serve)\n") ||
		!strings.Contains(out, "missing  ffmpeg") || errs != "" {
		t.Errorf("no file: exit %d\n%s%s", code, out, errs)
	}

	os.WriteFile(conf, []byte("voice_dir: x\n"), 0o644)
	code, out, errs = doctorRun(t, bin, conf)
	fs := lang.ConfigFindings(conf)
	if len(fs) != 1 || errs != fs[0].String()+"\n" || code != exitError || !strings.Contains(out, "Config   "+conf+"\n") {
		t.Errorf("unknown key: exit %d, stderr %q, findings %v\n%s", code, errs, fs, out)
	}

	os.WriteFile(conf, []byte("synth: [broken\n"), 0o644)
	code, out, errs = doctorRun(t, bin, conf)
	if code != exitError || out != "" || !strings.HasPrefix(errs, "tudeo: configuration "+conf+": ") {
		t.Errorf("malformed: exit %d, stdout %q, stderr %q", code, out, errs)
	}

	code, out, errs = doctorRun(t, bin, conf, "x")
	if code != exitUsage || out != "" || !strings.HasPrefix(errs, "tudeo: doctor takes no arguments\nusage: ") {
		t.Errorf("an argument: exit %d, stdout %q, stderr %q", code, out, errs)
	}
}

// T22: an interrupt cancels the running probe, and the command exits 130.
func TestDoctorInterrupt(t *testing.T) {
	bin, dir := t.TempDir(), t.TempDir()
	started := filepath.Join(dir, "started")
	os.WriteFile(filepath.Join(bin, "vhs"), []byte("#!/bin/sh\n: >"+started+"; exec /bin/sleep 30\n"), 0o755)
	go func() {
		for range 1000 {
			if _, err := os.Stat(started); err == nil {
				syscall.Kill(os.Getpid(), syscall.SIGINT)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	code, out, errs := doctorRun(t, bin, filepath.Join(dir, "absent.yaml"))
	if code != exitInterrupt || out != "" || errs != "tudeo: interrupted\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errs)
	}
}
