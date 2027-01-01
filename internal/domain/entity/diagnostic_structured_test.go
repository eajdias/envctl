package entity

import (
	"reflect"
	"testing"
)

func TestDiagnosticStructuredLegacyConstructorsKeepZeroOptionalFields(t *testing.T) {
	d := Warn("OpenCode", "AGENTS.md", "identity coverage missing", "envctl run shell")

	if d.Category != DiagWarning || d.System != "OpenCode" || d.Target != "AGENTS.md" ||
		d.Details != "identity coverage missing" || d.FixHint != "envctl run shell" {
		t.Fatalf("legacy fields changed: %+v", d)
	}
	if d.Code != "" || d.DependsOn != nil || d.PrimaryAction != "" {
		t.Fatalf("optional structured fields must stay zero by default: %+v", d)
	}
}

func TestDiagnosticBuildersSetStructuredFieldsWithoutMutatingOriginal(t *testing.T) {
	base := Error("OpenCode", "Skills", "invalid frontmatter", "envctl run skills")

	got := base.
		WithCode("opencode.skills.frontmatter").
		WithDependsOn("providers.cli").
		WithPrimaryAction("envctl run skills")

	if base.Code != "" || base.DependsOn != nil || base.PrimaryAction != "" {
		t.Fatalf("builders mutated original diagnostic: %+v", base)
	}
	if got.Code != "opencode.skills.frontmatter" {
		t.Fatalf("Code = %q, want %q", got.Code, "opencode.skills.frontmatter")
	}
	if !reflect.DeepEqual(got.DependsOn, []string{"providers.cli"}) {
		t.Fatalf("DependsOn = %#v, want [providers.cli]", got.DependsOn)
	}
	if got.PrimaryAction != "envctl run skills" {
		t.Fatalf("PrimaryAction = %q, want %q", got.PrimaryAction, "envctl run skills")
	}
	if got.Category != base.Category || got.System != base.System || got.Target != base.Target ||
		got.Details != base.Details || got.FixHint != base.FixHint {
		t.Fatalf("builders dropped legacy fields: got %+v, base %+v", got, base)
	}
}

func TestSuppressDependentsDropsDownstreamAndPreservesOrder(t *testing.T) {
	root := Info("Providers", "cli", "mise ausente").WithCode("providers.cli")
	downstream := Warn("OpenCode", "Skills", "skill não carrega").WithCode("opencode.skills").WithDependsOn("providers.cli")
	other := OK("Git", "config", "ok").WithCode("git.config")
	unrelated := Warn("Shell", "profile", "drift").WithCode("shell.profile").WithDependsOn("missing.code")

	got := SuppressDependents([]Diagnostic{downstream, root, other, unrelated})

	want := []string{root.Code, other.Code, unrelated.Code}
	if len(got) != len(want) {
		t.Fatalf("len(SuppressDependents) = %d, want %d (%+v)", len(got), len(want), got)
	}
	for i, code := range want {
		if got[i].Code != code {
			t.Fatalf("got[%d].Code = %q, want %q", i, got[i].Code, code)
		}
	}
	if got[0].Code != "providers.cli" || got[2].Code != "shell.profile" {
		t.Fatalf("unexpected order/content: %+v", got)
	}
}

func TestSuppressDependentsEmptyAndNil(t *testing.T) {
	if got := SuppressDependents(nil); len(got) != 0 {
		t.Fatalf("SuppressDependents(nil) = %+v, want empty", got)
	}
	keep := OK("System", "PATH", "ok").WithCode("system.path")
	got := SuppressDependents([]Diagnostic{keep})
	if len(got) != 1 || got[0].Code != "system.path" {
		t.Fatalf("diagnostic without dependencies must be kept: %+v", got)
	}
}
