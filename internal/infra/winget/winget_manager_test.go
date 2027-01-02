package winget

import (
	"reflect"
	"testing"

	"github.com/eajdias/envctl/internal/domain/entity"
)

// A non-elevated shell must not force machine scope; an elevated one must pass
// --scope machine or user-scope portable packages fail with 0x8a15007d.
func TestWingetInstallArgsScope(t *testing.T) {
	base := []string{
		"install", "--id", "bootandy.dust", "--exact",
		"--accept-package-agreements", "--accept-source-agreements", "--silent",
	}
	pkg := entity.Package{ID: "bootandy.dust"}

	if got := wingetInstallArgs(pkg, false); !reflect.DeepEqual(got, base) {
		t.Errorf("non-elevated install args = %v, want %v", got, base)
	}
	wantElevated := append(append([]string{}, base...), "--scope", "machine")
	if got := wingetInstallArgs(pkg, true); !reflect.DeepEqual(got, wantElevated) {
		t.Errorf("elevated install args = %v, want %v", got, wantElevated)
	}

	pkg.Args = []string{"--custom", "x"}
	wantWithArgs := append(append([]string{}, wantElevated...), "--custom", "x")
	if got := wingetInstallArgs(pkg, true); !reflect.DeepEqual(got, wantWithArgs) {
		t.Errorf("elevated install args with extra args = %v, want %v", got, wantWithArgs)
	}
}
