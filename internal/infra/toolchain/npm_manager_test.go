package toolchain

import (
	"reflect"
	"testing"

	"github.com/eajdias/envctl/internal/domain/entity"
)

func TestNpmPackageManager_Type(t *testing.T) {
	nm := NewNpmManager()
	if nm == nil {
		t.Fatal("Expected NpmManager to not be nil")
	}
	if nm.Type() != entity.PackageTypeNpm {
		t.Errorf("Expected package manager type %s, got %s", entity.PackageTypeNpm, nm.Type())
	}
}

// Windows installs into npm's default prefix (%APPDATA%\npm), which survives
// Node updates; Linux pins ~/.local because distro npm's default prefix is
// root-owned.
func TestNpmInstallArgs(t *testing.T) {
	cases := []struct {
		name   string
		id     string
		goos   string
		prefix string
		want   []string
	}{
		{"windows default prefix", "typescript", "windows", "", []string{"install", "-g", "typescript"}},
		{"windows ignores prefix", "typescript", "windows", `C:\whatever`, []string{"install", "-g", "typescript"}},
		{"linux user-local prefix", "prettier", "linux", "/home/u/.local", []string{"install", "-g", "--prefix", "/home/u/.local", "prettier"}},
		{"linux without prefix", "prettier", "linux", "", []string{"install", "-g", "prettier"}},
		{"scoped package", "@playwright/cli", "windows", "", []string{"install", "-g", "@playwright/cli"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := npmInstallArgs(tc.id, tc.goos, tc.prefix); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("npmInstallArgs(%q, %q, %q) = %v, want %v", tc.id, tc.goos, tc.prefix, got, tc.want)
			}
		})
	}
}

// IsInstalled probes the same user-local prefix Install uses on Linux; without
// --prefix the probe read the root-owned /usr/lib tree and reported packages
// like @taplo/cli as missing even after a successful install.
func TestNpmListArgs(t *testing.T) {
	cases := []struct {
		name   string
		id     string
		goos   string
		prefix string
		want   []string
	}{
		{"windows default prefix", "typescript", "windows", "", []string{"list", "-g", "--depth=0", "typescript"}},
		{"windows ignores prefix", "typescript", "windows", `C:\whatever`, []string{"list", "-g", "--depth=0", "typescript"}},
		{"linux user-local prefix", "@taplo/cli", "linux", "/home/u/.local", []string{"list", "-g", "--prefix", "/home/u/.local", "--depth=0", "@taplo/cli"}},
		{"linux without prefix", "prettier", "linux", "", []string{"list", "-g", "--depth=0", "prettier"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := npmListArgs(tc.goos, tc.prefix, tc.id); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("npmListArgs(%q, %q, %q) = %v, want %v", tc.goos, tc.prefix, tc.id, got, tc.want)
			}
		})
	}
}

func TestNpmGlobalInstalled(t *testing.T) {
	out := "C:\\Users\\u\\AppData\\Roaming\\npm\n" +
		"├── @playwright/cli@1.50.0\n" +
		"├── prettier@3.4.0\n" +
		"└── typescript@5.7.0\n"
	cases := map[string]bool{
		"prettier":        true,
		"@playwright/cli": true,
		"typescript":      true,
		"pnpm":            false,
		"playwright/cli":  false,
	}
	for id, want := range cases {
		if got := npmGlobalInstalled(out, id); got != want {
			t.Errorf("npmGlobalInstalled(out, %q) = %v, want %v", id, got, want)
		}
	}
	// A scoped sibling must never satisfy a bare-name probe.
	if npmGlobalInstalled("└── @foo/prettier@1.0.0\n", "prettier") {
		t.Error("scoped @foo/prettier satisfied a bare prettier probe")
	}
	if npmGlobalInstalled("", "prettier") {
		t.Error("empty output reported installed")
	}
	// npm 11 on Windows uses the ASCII tree marker `-- instead of ├──/└──.
	if !npmGlobalInstalled("`-- @taplo/cli@0.7.0\n", "@taplo/cli") {
		t.Error("ASCII npm tree marker did not match scoped package")
	}
}
