package usecase

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// A downloaded Playwright Chromium without its shared libraries cannot launch;
// doctor and provisioning rely on this parser to detect the "not found" lines
// reported by ldd.
func TestParseLddMissingLibraries(t *testing.T) {
	out := "\tlinux-vdso.so.1 (0x00007ffd)\n" +
		"\tlibatk-1.0.so.0 => not found\n" +
		"\tlibnss3.so => /lib/x86_64-linux-gnu/libnss3.so (0x00007f)\n" +
		"\tlibgbm.so.1 => not found\n" +
		"\tlibatk-1.0.so.0 => not found\n" +
		"\tlibc.so.6 => /lib/x86_64-linux-gnu/libc.so.6 (0x00007f)\n"
	got := parseLddMissingLibraries(out)
	want := []string{"libatk-1.0.so.0", "libgbm.so.1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseLddMissingLibraries() = %v, want %v", got, want)
	}
	if missing := parseLddMissingLibraries("\tlibc.so.6 => /lib/libc.so.6 (0x00007f)\n"); len(missing) != 0 {
		t.Fatalf("resolved ldd output reported missing libs: %v", missing)
	}
}

func TestPlaywrightChromiumBinary(t *testing.T) {
	cacheDir := t.TempDir()
	if got := playwrightChromiumBinary(cacheDir); got != "" {
		t.Fatalf("empty cache returned %q, want empty", got)
	}

	binDir := filepath.Join(cacheDir, "chromium-1246", "chrome-linux64")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(binDir, "chrome")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := playwrightChromiumBinary(cacheDir); got != bin {
		t.Fatalf("playwrightChromiumBinary() = %q, want %q", got, bin)
	}
	if usable, missing := playwrightChromiumUsable(cacheDir); !usable || len(missing) != 0 {
		t.Fatalf("playwrightChromiumUsable() = (%v, %v), want (true, nil)", usable, missing)
	}
}

func TestPlaywrightChromiumHeadlessShellFallback(t *testing.T) {
	cacheDir := t.TempDir()
	binDir := filepath.Join(cacheDir, "chromium_headless_shell-1259", "chrome-headless-shell-linux64")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(binDir, "chrome-headless-shell")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := playwrightChromiumBinary(cacheDir); got != bin {
		t.Fatalf("playwrightChromiumBinary() = %q, want %q", got, bin)
	}
}
