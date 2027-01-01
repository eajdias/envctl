package usecase

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/infra/executil"
)

// UpdateGroup identifies an install mechanism family. npm and uv updates are
// user-local and reversible; winget joins only as an explicit opt-in
// (`--only winget`), upgrading envctl-declared IDs one by one. apt/pacman/
// paru never belong here: upgrading a subset through pacman is a partial
// upgrade and Arch forbids those.
type UpdateGroup string

const (
	GroupNpm    UpdateGroup = "npm"
	GroupUV     UpdateGroup = "uv"
	GroupWinget UpdateGroup = "winget"
)

// automatableGroup maps a manifest install type to the group that can update
// it. Winget types count only when the caller opted in via --only winget.
func automatableGroup(installType entity.PackageType, includeWinget bool) (UpdateGroup, bool) {
	switch installType {
	case entity.PackageTypeNpm:
		return GroupNpm, true
	case entity.PackageTypePip:
		return GroupUV, true
	case entity.PackageTypeWinget:
		if includeWinget {
			return GroupWinget, true
		}
	}
	return "", false
}

// withLatestPin appends "@latest" unless the target already carries it.
// Several install_target values may carry the suffix, and doubling it produces
// an unrunnable command.
func withLatestPin(target string) string {
	if strings.HasSuffix(target, "@latest") {
		return target
	}
	return target + "@latest"
}

// updateCommand is the exact command a group runs to move a target to latest.
func updateCommand(group UpdateGroup, target string) string {
	pin := withLatestPin(target)
	switch group {
	case GroupNpm:
		return "npm install -g " + pin
	case GroupUV:
		return "uv tool upgrade " + target
	case GroupWinget:
		return "winget upgrade --id " + target + " --exact --accept-package-agreements --accept-source-agreements"
	default:
		return ""
	}
}

// UpdateEnv is the machine behind the use case. The real implementation calls
// the providers helpers (installedVersion, npmLatest, runWithToolchain)
// directly, so there is exactly one way to resolve a version in this codebase;
// tests fake the interface.
type UpdateEnv interface {
	installedVersion(binary string) string
	// latestVersion resolves the newest version of target. installed is the
	// version Execute already probed for the binary; the winget resolver
	// needs it to report "current" when winget lists no upgrade row.
	latestVersion(group UpdateGroup, target, installed string) string
	applyUpdate(ctx context.Context, group UpdateGroup, target string) (string, error)
}

// NewRealUpdateEnv wires the use case to the actual machine.
func NewRealUpdateEnv() UpdateEnv { return &realUpdateEnv{} }

// realUpdateEnv runs against the machine. It is a zero-field struct on
// purpose: every helper it needs already exists at package level (version.go,
// provision_providers.go), so injected fields would only be a second spelling
// of the same call.
type realUpdateEnv struct{}

func (e *realUpdateEnv) installedVersion(binary string) string {
	return installedVersion(context.Background(), binary)
}

func (e *realUpdateEnv) latestVersion(group UpdateGroup, target, installed string) string {
	switch group {
	case GroupNpm:
		return npmLatest(context.Background(), strings.TrimPrefix(target, "npm:"))
	case GroupUV:
		return uvToolVersionOf(context.Background(), target)
	case GroupWinget:
		out, err := runWithToolchain(context.Background(), "winget", "upgrade", "--id", target, "--exact", "--accept-source-agreements")
		if err != nil {
			return ""
		}
		if available := wingetAvailableVersion(out, target); available != "" {
			return available
		}
		// The query succeeded but listed no upgrade row: already current.
		return installed
	default:
		return ""
	}
}

// wingetAvailableVersion extracts the Available column for id from
// `winget upgrade` table output. The Id column is a single token; Version
// and Available follow it, so the parse survives localized headers and
// multi-word display names without column-position arithmetic.
func wingetAvailableVersion(out, id string) string {
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		for i, f := range fields {
			if f == id && i+2 < len(fields) {
				return fields[i+2]
			}
		}
	}
	return ""
}

func (e *realUpdateEnv) applyUpdate(ctx context.Context, group UpdateGroup, target string) (string, error) {
	var name string
	var args []string
	switch group {
	case GroupNpm:
		name, args = "npm", []string{"install", "-g", withLatestPin(target)}
	case GroupUV:
		name, args = "uv", []string{"tool", "upgrade", target}
	case GroupWinget:
		name, args = "winget", []string{"upgrade", "--id", target, "--exact", "--accept-package-agreements", "--accept-source-agreements"}
	default:
		return "", errUnautomatableGroup
	}
	out, err := runWithToolchain(ctx, name, args...)
	if group == GroupWinget && err == nil {
		// The upgraded runtime (Node, uv, ...) may have extended PATH in the
		// registry; reload it so later probes resolve the new binary.
		executil.RefreshWindowsPath(ctx)
	}
	return out, err
}

// errUnautomatableGroup guards a programming error rather than a machine
// condition: collect() only ever emits the groups above.
var errUnautomatableGroup = errors.New("install group is not automatable")

// UpdateCandidate is one tool that envctl knows how to keep current. Target is
// the real install name, which can differ from the manifest id. Label keeps the
// inventory readable when the two share an id.
type UpdateCandidate struct {
	ID      string
	Label   string
	Group   UpdateGroup
	Target  string
	Binary  string
	Command string
}

// displayName prefers the target, which is what the user would type, and falls
// back to the id.
func (c UpdateCandidate) DisplayName() string {
	if c.Label != "" {
		return c.Label
	}
	if c.Target != "" {
		return c.Target
	}
	return c.ID
}

// UpdateOutcome is the record of a single tool after the run, whether it moved,
// was already current, or could not be resolved.
type UpdateOutcome struct {
	ID     string
	Group  UpdateGroup
	From   string
	To     string
	Detail string
}

// UpdateInventory is what the manifests declare, before any OS filtering.
type UpdateInventory struct {
	Packages []entity.Package
}

// UpdateOptions is the caller's intent.
type UpdateOptions struct {
	// DryRun reports what would run and touches nothing.
	DryRun bool
	// List reports the inventory without asking any registry for a version.
	List bool
	// Only narrows the run to a single group.
	Only UpdateGroup
}

// UpdateResult separates what happened from what could not, so one failure never
// reads as a failed run.
type UpdateResult struct {
	Planned []UpdateCandidate
	Applied []UpdateOutcome
	Current []UpdateOutcome
	Skipped []UpdateOutcome
	Failed  []UpdateOutcome
}

// UpdateUseCase keeps the global toolchain current.
type UpdateUseCase struct {
	env UpdateEnv
}

// NewUpdateUseCase builds the use case over a machine.
func NewUpdateUseCase(env UpdateEnv) *UpdateUseCase {
	return &UpdateUseCase{env: env}
}

// collect turns manifest entries into the automatable inventory. Winget
// entries join only when includeWinget is set (the caller opted in via
// --only winget); apt/pacman/paru never join.
func (uc *UpdateUseCase) collect(packages []entity.Package, includeWinget bool) []UpdateCandidate {
	var out []UpdateCandidate
	seen := map[string]bool{}

	add := func(id, label string, installType entity.PackageType, target, binary string) {
		group, ok := automatableGroup(installType, includeWinget)
		if !ok || target == "" || binary == "" || seen[target] {
			return
		}
		seen[target] = true
		out = append(out, UpdateCandidate{
			ID:      id,
			Label:   label,
			Group:   group,
			Target:  target,
			Binary:  binary,
			Command: updateCommand(group, target),
		})
	}

	for _, p := range packages {
		binary := p.CheckCommand
		if idx := strings.Index(binary, " "); idx > 0 {
			binary = binary[:idx]
		}
		// A package declared as an npm global has no separate target field: the
		// id is the npm package name, which is how the providers phase installs it.
		add(p.ID, p.ID, p.Type, p.ID, binary)
	}
	return out
}

// Execute reports the inventory and, unless asked not to, applies the updates.
func (uc *UpdateUseCase) Execute(ctx context.Context, inv UpdateInventory, opts UpdateOptions) (*UpdateResult, error) {
	result := &UpdateResult{}

	for _, c := range uc.collect(inv.Packages, opts.Only == GroupWinget) {
		if opts.Only != "" && c.Group != opts.Only {
			continue
		}
		result.Planned = append(result.Planned, c)
	}
	sort.SliceStable(result.Planned, func(i, j int) bool {
		if result.Planned[i].Group != result.Planned[j].Group {
			return result.Planned[i].Group < result.Planned[j].Group
		}
		return result.Planned[i].DisplayName() < result.Planned[j].DisplayName()
	})

	if opts.List || opts.DryRun {
		return result, nil
	}

	for _, c := range result.Planned {
		from := uc.env.installedVersion(c.Binary)
		if from == "" {
			result.Skipped = append(result.Skipped, UpdateOutcome{
				ID: c.ID, Group: c.Group,
				Detail: "not installed; run the provisioning that owns it",
			})
			continue
		}
		latest := uc.env.latestVersion(c.Group, c.Target, from)
		if latest == "" {
			// Without a version to compare against, applying would be a blind
			// reinstall, so report and move on.
			result.Skipped = append(result.Skipped, UpdateOutcome{
				ID: c.ID, Group: c.Group, From: from,
				Detail: "latest version unknown (registry unreachable?)",
			})
			continue
		}
		if !versionsDiffer(from, latest) {
			result.Current = append(result.Current, UpdateOutcome{
				ID: c.ID, Group: c.Group, From: from, To: latest,
			})
			continue
		}

		out, err := uc.env.applyUpdate(ctx, c.Group, c.Target)
		if err != nil {
			result.Failed = append(result.Failed, UpdateOutcome{
				ID: c.ID, Group: c.Group, From: from,
				Detail: fmt.Sprintf("%v (%s) — run: %s", err, strings.TrimSpace(out), c.Command),
			})
			continue
		}
		to := uc.env.installedVersion(c.Binary)
		if to == "" {
			to = latest
		}
		result.Applied = append(result.Applied, UpdateOutcome{
			ID: c.ID, Group: c.Group, From: from, To: to,
		})
	}
	return result, nil
}
