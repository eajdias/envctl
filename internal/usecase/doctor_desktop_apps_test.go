package usecase

import (
	"testing"

	"github.com/eajdias/envctl/internal/domain/entity"
)

func TestLoginShellForUserParsesPasswd(t *testing.T) {
	data := "noteserver:x:1000:1000::/home/noteserver:/usr/bin/fish\nroot:x:0:0::/root:/bin/bash\n"
	if got := loginShellForUser("noteserver", data); got != "/usr/bin/fish" {
		t.Fatalf("shell = %q, want /usr/bin/fish", got)
	}
	if got := loginShellForUser("ghost", data); got != "" {
		t.Fatalf("unknown user shell = %q, want empty", got)
	}
	if got := loginShellForUser("root", "malformed"); got != "" {
		t.Fatalf("malformed passwd shell = %q, want empty", got)
	}
}

func TestAuditDesktopAppsNeverWarns(t *testing.T) {
	add, got := collectDesktopDiags()
	cachyosDoctor().auditDesktopApps(add)
	for _, d := range *got {
		if d.Category == entity.DiagWarning || d.Category == entity.DiagError {
			t.Fatalf("apps audit must never warn: got %+v", d)
		}
	}
	if len(*got) != 3 {
		t.Fatalf("want 3 INFO/OK lines (flags, mimeapps, shell), got %+v", *got)
	}
}

func TestLoginShellAcceptsUsrMergedBin(t *testing.T) {
	// /bin/fish and /usr/bin/fish are hardlinks on Arch; getent may
	// report either. Both satisfy the kit's fish decision.
	for _, shell := range []string{"/usr/bin/fish", "/bin/fish"} {
		if !isFishShell(shell) {
			t.Fatalf("shell %q must count as fish", shell)
		}
	}
	if isFishShell("/bin/bash") {
		t.Fatal("/bin/bash must not count as fish")
	}
}

func TestAuditDesktopAppsSkipsNonCachyOS(t *testing.T) {
	uc := &DoctorAuditUseCase{platform: func() entity.PlatformInfo {
		return entity.PlatformInfo{GOOS: "linux", Family: entity.DistroDebian, ID: "ubuntu", VersionID: "24.04"}
	}}
	add, got := collectDesktopDiags()
	uc.auditDesktopApps(add)
	if len(*got) != 0 {
		t.Fatalf("non-CachyOS host: want no lines, got %+v", *got)
	}
}
