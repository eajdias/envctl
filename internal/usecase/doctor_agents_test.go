package usecase

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/infra/filesystem"
)

func collectAGENTSRulesDiags(t *testing.T, home string) []entity.Diagnostic {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	uc := &DoctorAuditUseCase{
		fsManager: filesystem.NewFileSystemManager(),
		logger:    &mockLogger{},
	}
	var diags []entity.Diagnostic
	uc.auditAGENTSRules(func(d entity.Diagnostic) { diags = append(diags, d) })
	return diags
}

// A missing global AGENTS.md is already reported once, as ERROR, by the
// generic ConfigFile manifest audit — this audit must stay silent so
// doctor does not double-count the same absence.
func TestAuditAGENTSRulesMissingIsSilent(t *testing.T) {
	if diags := collectAGENTSRulesDiags(t, t.TempDir()); len(diags) != 0 {
		t.Errorf("missing global rules must be silent here (ConfigFile owns the ERROR), got %+v", diags)
	}
}

func TestAuditAGENTSRulesPresentIsOK(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".config", "opencode", "AGENTS.md")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# global rules\n"), 0644); err != nil {
		t.Fatal(err)
	}
	diags := collectAGENTSRulesDiags(t, home)
	if len(diags) != 1 || diags[0].Category != entity.DiagOK || diags[0].Target != "AGENTS.md (global rules)" {
		t.Errorf("present global rules must be a single OK, got %+v", diags)
	}
}
