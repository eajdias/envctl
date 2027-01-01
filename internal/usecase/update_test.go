package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/eajdias/envctl/internal/domain/entity"
)

// fakeUpdateEnv stands in for the machine: it answers version probes from maps
// and records every apply, so the tests assert on decisions rather than on the
// network or on real package managers.
type fakeUpdateEnv struct {
	installed map[string]string // binary -> version
	latest    map[string]string // target -> version ("" means unknown)
	applied   []string          // targets, in call order
	failOn    map[string]error  // target -> error the apply should return
	appliedTo map[string]string // target -> version after the apply
	binaryOf  map[string]string // target -> binary, so a fake apply can move the
	// installed version the way a real toolchain would
}

func (f *fakeUpdateEnv) installedVersion(binary string) string { return f.installed[binary] }

func (f *fakeUpdateEnv) latestVersion(_ UpdateGroup, target, _ string) string {
	return f.latest[target]
}

func (f *fakeUpdateEnv) applyUpdate(_ context.Context, group UpdateGroup, target string) (string, error) {
	f.applied = append(f.applied, target)
	if err, ok := f.failOn[target]; ok {
		return "", err
	}
	version := f.appliedTo[target]
	if binary, ok := f.binaryOf[target]; ok {
		f.installed[binary] = version
	}
	return version, nil
}

func (f *fakeUpdateEnv) wasApplied(target string) bool {
	for _, a := range f.applied {
		if a == target {
			return true
		}
	}
	return false
}

// The manifest already carries "@latest" in some install_target values, so the
// command must not append a second one.
func TestUpdateCommandIsWellFormed(t *testing.T) {
	if got := updateCommand(GroupWinget, "OpenJS.NodeJS"); got != "winget upgrade --id OpenJS.NodeJS --exact --accept-package-agreements --accept-source-agreements" {
		t.Errorf("winget command = %q", got)
	}
	if got := updateCommand(GroupUV, "pytest"); got != "uv tool upgrade pytest" {
		t.Errorf("uv command = %q", got)
	}
	if got := updateCommand(GroupNpm, "typescript"); got != "npm install -g typescript@latest" {
		t.Errorf("npm command = %q", got)
	}
	if got := updateCommand(GroupNpm, "@playwright/cli"); got != "npm install -g @playwright/cli@latest" {
		t.Errorf("npm scoped command = %q", got)
	}
	if got := updateCommand(GroupNpm, "typescript@latest"); got != "npm install -g typescript@latest" {
		t.Errorf("npm @latest must not double: %q", got)
	}
}

// Winget joins the inventory only under the explicit --only winget opt-in,
// and only for entries that carry a check command (desktop apps without one
// have no binary to probe, so they stay out even then).
func TestUpdateCollectRequiresWingetOptIn(t *testing.T) {
	uc := NewUpdateUseCase(&fakeUpdateEnv{
		installed: map[string]string{}, latest: map[string]string{},
		failOn: map[string]error{}, binaryOf: map[string]string{},
	})
	pkgs := []entity.Package{
		{ID: "OpenJS.NodeJS", Type: entity.PackageTypeWinget, OS: "windows", CheckCommand: "node -v"},
		{ID: "Google.Chrome", Type: entity.PackageTypeWinget, OS: "windows"},
		{ID: "typescript", Type: entity.PackageTypeNpm, OS: "windows", CheckCommand: "tsc --version"},
	}

	without := uc.collect(pkgs, false)
	for _, c := range without {
		if c.Group == GroupWinget {
			t.Errorf("winget entry leaked into the default inventory: %+v", c)
		}
	}
	if len(without) != 1 || without[0].ID != "typescript" {
		t.Errorf("default candidates = %+v, want only typescript", without)
	}

	with := uc.collect(pkgs, true)
	found := false
	for _, c := range with {
		if c.ID == "OpenJS.NodeJS" && c.Group == GroupWinget {
			found = true
		}
		if c.ID == "Google.Chrome" {
			t.Errorf("winget entry without check_command leaked in: %+v", c)
		}
	}
	if !found {
		t.Errorf("opt-in candidates = %+v, want OpenJS.NodeJS as GroupWinget", with)
	}
}

func TestWingetAvailableVersion(t *testing.T) {
	en := "Name     Id            Version Available Source\n------------------------------------------\nNode.js  OpenJS.NodeJS 22.0.0  24.1.0    winget\n"
	if got := wingetAvailableVersion(en, "OpenJS.NodeJS"); got != "24.1.0" {
		t.Errorf("en table: got %q, want 24.1.0", got)
	}
	pt := "Nome    Id            Versão Disponível Fonte\n------------------------------------------\nNode.js OpenJS.NodeJS 22.0.0 24.1.0    winget\n"
	if got := wingetAvailableVersion(pt, "OpenJS.NodeJS"); got != "24.1.0" {
		t.Errorf("pt table: got %q, want 24.1.0", got)
	}
	if got := wingetAvailableVersion("No newer package versions available.\n", "OpenJS.NodeJS"); got != "" {
		t.Errorf("current output: got %q, want empty", got)
	}
	if got := wingetAvailableVersion(en, "Other.Id"); got != "" {
		t.Errorf("unknown id: got %q, want empty", got)
	}
}

func TestUpdateWingetOptInApplies(t *testing.T) {
	env := &fakeUpdateEnv{
		installed: map[string]string{"node": "22.0.0"},
		latest:    map[string]string{"OpenJS.NodeJS": "24.1.0"},
		appliedTo: map[string]string{"OpenJS.NodeJS": "24.1.0"},
		failOn:    map[string]error{},
		binaryOf:  map[string]string{"OpenJS.NodeJS": "node"},
	}
	uc := NewUpdateUseCase(env)

	result, err := uc.Execute(context.Background(), UpdateInventory{
		Packages: []entity.Package{
			{ID: "OpenJS.NodeJS", Type: entity.PackageTypeWinget, OS: "windows", CheckCommand: "node -v"},
			{ID: "typescript", Type: entity.PackageTypeNpm, OS: "windows", CheckCommand: "tsc --version"},
		},
	}, UpdateOptions{Only: GroupWinget})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(result.Applied) != 1 || result.Applied[0].ID != "OpenJS.NodeJS" {
		t.Fatalf("applied = %+v, want only OpenJS.NodeJS", result.Applied)
	}
	if result.Applied[0].From != "22.0.0" || result.Applied[0].To != "24.1.0" {
		t.Errorf("applied outcome = %+v, want 22.0.0 -> 24.1.0", result.Applied[0])
	}
	if env.wasApplied("typescript") {
		t.Error("--only winget must not touch npm tools")
	}
}

// collect() reads packages only. A target already current must not be touched.
func TestUpdateCollectsOnlyAutomatableGroups(t *testing.T) {
	uc := NewUpdateUseCase(&fakeUpdateEnv{installed: map[string]string{}, latest: map[string]string{}, failOn: map[string]error{}, binaryOf: map[string]string{}})

	candidates := uc.collect([]entity.Package{
		{ID: "typescript", Type: entity.PackageTypeNpm, OS: "windows", CheckCommand: "tsc --version"},
		{ID: "pytest", Type: entity.PackageTypePip, OS: "arch,cachyos", CheckCommand: "pytest --version"},
		// Every OS package manager must stay out: upgrading a subset through
		// pacman is a partial upgrade, which Arch forbids outright.
		{ID: "ruff", Type: entity.PackageTypePacman, OS: "arch,cachyos", CheckCommand: "ruff --version"},
		{ID: "git", Type: entity.PackageTypeApt, OS: "debian,ubuntu", CheckCommand: "git --version"},
		{ID: "7zip", Type: entity.PackageTypeWinget, OS: "windows", CheckCommand: "7z --version"},
		{ID: "cachyos-settings", Type: entity.PackageTypeParu, OS: "arch,cachyos", CheckCommand: "cachyos-settings --version"},
	}, false)

	got := map[string]UpdateGroup{}
	for _, c := range candidates {
		got[c.ID] = c.Group
	}
	want := map[string]UpdateGroup{"typescript": GroupNpm, "pytest": GroupUV}
	if len(got) != len(want) {
		t.Fatalf("candidates = %v, want exactly %v", got, want)
	}
	for id, group := range want {
		if got[id] != group {
			t.Errorf("candidate %q group = %q, want %q", id, got[id], group)
		}
	}
}

func TestUpdateAppliesBehindVersionsAndSkipsCurrent(t *testing.T) {
	env := &fakeUpdateEnv{
		installed: map[string]string{"tsc": "5.4.2", "prettier": "3.1.0", "pytest": "9.0.0"},
		latest:    map[string]string{"typescript": "5.9.2", "prettier": "3.1.0", "pytest": "9.1.1"},
		appliedTo: map[string]string{"typescript": "5.9.2", "pytest": "9.1.1"},
		failOn:    map[string]error{},
		binaryOf:  map[string]string{"typescript": "tsc", "pytest": "pytest"},
	}
	uc := NewUpdateUseCase(env)

	result, err := uc.Execute(context.Background(), UpdateInventory{
		Packages: []entity.Package{
			{ID: "typescript", Type: entity.PackageTypeNpm, CheckCommand: "tsc --version"},
			{ID: "prettier", Type: entity.PackageTypeNpm, CheckCommand: "prettier --version"},
		},
	}, UpdateOptions{})

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(result.Applied) != 1 || result.Applied[0].ID != "typescript" {
		t.Fatalf("applied = %+v, want only npm:typescript", result.Applied)
	}
	if env.wasApplied("prettier") {
		t.Error("prettier is already current and must not be touched")
	}
	if result.Applied[0].From != "5.4.2" || result.Applied[0].To != "5.9.2" {
		t.Errorf("applied outcome = %+v, want 5.4.2 -> 5.9.2", result.Applied[0])
	}
}

func TestUpdateDryRunNeverApplies(t *testing.T) {
	env := &fakeUpdateEnv{
		installed: map[string]string{"tsc": "5.4.2"},
		latest:    map[string]string{"typescript": "5.9.2"},
		appliedTo: map[string]string{"typescript": "5.9.2"},
		failOn:    map[string]error{},
		binaryOf:  map[string]string{"typescript": "tsc", "pytest": "pytest"},
	}
	uc := NewUpdateUseCase(env)

	result, err := uc.Execute(context.Background(), UpdateInventory{
		Packages: []entity.Package{{ID: "typescript", Type: entity.PackageTypeNpm, CheckCommand: "tsc --version"}},
	}, UpdateOptions{DryRun: true})

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(env.applied) != 0 {
		t.Errorf("dry run applied %v, want nothing", env.applied)
	}
	if len(result.Planned) != 1 || !strings.Contains(result.Planned[0].Command, "npm install -g typescript@latest") {
		t.Fatalf("planned = %+v, want one npm install -g command", result.Planned)
	}
}

// An unknown latest must never be treated as "behind": without a version to
// compare, applying would be a blind reinstall of everything.
func TestUpdateUnknownLatestUpdatesNothing(t *testing.T) {
	env := &fakeUpdateEnv{
		installed: map[string]string{"tsc": "5.4.2"},
		latest:    map[string]string{}, // registry unreachable
		appliedTo: map[string]string{},
		failOn:    map[string]error{},
		binaryOf:  map[string]string{"typescript": "tsc", "pytest": "pytest"},
	}
	uc := NewUpdateUseCase(env)

	result, err := uc.Execute(context.Background(), UpdateInventory{
		Packages: []entity.Package{{ID: "typescript", Type: entity.PackageTypeNpm, CheckCommand: "tsc --version"}},
	}, UpdateOptions{})

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(env.applied) != 0 {
		t.Errorf("applied %v with an unknown latest, want nothing", env.applied)
	}
	if len(result.Skipped) == 0 {
		t.Error("a tool with an unknown latest must be reported as skipped")
	}
}

// One failure must not take the rest of the list down: each update is unit-level.
func TestUpdateFailureIsIsolatedPerTool(t *testing.T) {
	env := &fakeUpdateEnv{
		installed: map[string]string{"pytest": "9.0.0", "tsc": "5.4.2"},
		latest:    map[string]string{"pytest": "9.1.1", "typescript": "5.9.2"},
		appliedTo: map[string]string{"typescript": "5.9.2"},
		failOn:    map[string]error{"pytest": errors.New("network down")},
		binaryOf:  map[string]string{"typescript": "tsc", "pytest": "pytest"},
	}
	uc := NewUpdateUseCase(env)

	result, err := uc.Execute(context.Background(), UpdateInventory{
		Packages: []entity.Package{
			{ID: "pytest", Type: entity.PackageTypePip, CheckCommand: "pytest --version"},
			{ID: "typescript", Type: entity.PackageTypeNpm, CheckCommand: "tsc --version"},
		},
	}, UpdateOptions{})

	if err != nil {
		t.Fatalf("a per-tool failure must not fail the run: %v", err)
	}
	if len(result.Applied) != 1 || result.Applied[0].ID != "typescript" {
		t.Errorf("applied = %+v, want npm:typescript to still go through", result.Applied)
	}
	if len(result.Failed) != 1 || result.Failed[0].ID != "pytest" {
		t.Errorf("failed = %+v, want pytest", result.Failed)
	}
	if !strings.Contains(result.Failed[0].Detail, "network down") {
		t.Errorf("failure detail = %q, want the underlying error surfaced", result.Failed[0].Detail)
	}
}

func TestUpdateFilterNarrowsToOneGroup(t *testing.T) {
	env := &fakeUpdateEnv{
		installed: map[string]string{"tsc": "5.4.2", "pytest": "9.0.0"},
		latest:    map[string]string{"typescript": "5.9.2", "pytest": "9.1.1"},
		appliedTo: map[string]string{"typescript": "5.9.2", "pytest": "9.1.1"},
		failOn:    map[string]error{},
		binaryOf:  map[string]string{"typescript": "tsc", "pytest": "pytest"},
	}
	uc := NewUpdateUseCase(env)

	_, err := uc.Execute(context.Background(), UpdateInventory{
		Packages: []entity.Package{
			{ID: "typescript", Type: entity.PackageTypeNpm, CheckCommand: "tsc --version"},
			{ID: "pytest", Type: entity.PackageTypePip, CheckCommand: "pytest --version"},
		},
	}, UpdateOptions{Only: GroupUV})

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !env.wasApplied("pytest") {
		t.Error("--only uv must still update pytest")
	}
	if env.wasApplied("typescript") {
		t.Error("--only uv must not touch npm tools")
	}
}

func TestUpdateListDoesNotQueryLatest(t *testing.T) {
	queried := map[string]bool{}
	env := &countingUpdateEnv{fakeUpdateEnv: fakeUpdateEnv{installed: map[string]string{"tsc": "5.4.2"}}, queried: queried}
	uc := NewUpdateUseCase(env)

	if _, err := uc.Execute(context.Background(), UpdateInventory{
		Packages: []entity.Package{{ID: "typescript", Type: entity.PackageTypeNpm, CheckCommand: "tsc --version"}},
	}, UpdateOptions{List: true}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(queried) != 0 {
		t.Errorf("--list queried latest for %v, want no network at all", queried)
	}
}

type countingUpdateEnv struct {
	fakeUpdateEnv
	queried map[string]bool
}

func (c *countingUpdateEnv) latestVersion(_ UpdateGroup, target, _ string) string {
	c.queried[target] = true
	return ""
}
