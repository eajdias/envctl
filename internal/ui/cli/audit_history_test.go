package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/eajdias/envctl/internal/infra/filesystem"
)

func TestDoctorFlagsIncludeLastAndDiff(t *testing.T) {
	cmd := newDoctorCmd()
	for _, name := range []string{"last", "diff"} {
		fl := cmd.Flags().Lookup(name)
		if fl == nil {
			t.Fatalf("doctor flag --%s not registered", name)
		}
		if fl.DefValue != "false" {
			t.Fatalf("doctor flag --%s default = %q, want false", name, fl.DefValue)
		}
	}
}

func TestAuditHistoryDirResolvesUnderEnvctlState(t *testing.T) {
	prev := appCtx
	appCtx = &AppContext{FSManager: filesystem.NewFileSystemManager()}
	t.Cleanup(func() { appCtx = prev })

	dir := auditHistoryDir()
	if dir == "" {
		t.Fatal("auditHistoryDir() returned empty")
	}
	if filepath.Base(filepath.Clean(dir)) != ".envctl" {
		t.Fatalf("auditHistoryDir() = %q, want a path ending in .envctl", dir)
	}
	if !strings.HasSuffix(dir, ".envctl") {
		t.Fatalf("auditHistoryDir() = %q, want suffix .envctl", dir)
	}
}
