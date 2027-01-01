package usecase

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// AuditSnapshotSchema is the JSON schema version for saved audit snapshots.
const AuditSnapshotSchema = 1

// AuditSnapshot is the persisted result of a doctor audit, written under
// <state>/audits/ so `envctl doctor --last` and future features can consult
// the latest (or historical) findings without re-running the audit.
type AuditSnapshot struct {
	Schema        int          `json:"schema"`
	GeneratedAt   time.Time    `json:"generated_at"`
	EnvctlVersion string       `json:"envctl_version"`
	Report        *AuditReport `json:"report"`
}

func auditsDir(stateDir string) string {
	return filepath.Join(stateDir, "audits")
}

// SaveAuditSnapshot writes the report to <stateDir>/audits/audit-<stamp>.json
// (history kept across runs) and refreshes <stateDir>/audits/latest.json.
// It returns the timestamped file path.
func SaveAuditSnapshot(stateDir string, report *AuditReport, version string, now time.Time) (string, error) {
	if stateDir == "" {
		return "", errors.New("audit snapshot: empty state dir")
	}
	if report == nil {
		return "", errors.New("audit snapshot: nil report")
	}
	dir := auditsDir(stateDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("audit snapshot: create %s: %w", dir, err)
	}
	snap := AuditSnapshot{
		Schema:        AuditSnapshotSchema,
		GeneratedAt:   now.UTC(),
		EnvctlVersion: version,
		Report:        report,
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return "", fmt.Errorf("audit snapshot: marshal: %w", err)
	}
	data = append(data, '\n')

	stamp := now.UTC().Format("20060102-150405")
	path := filepath.Join(dir, "audit-"+stamp+".json")
	for i := 1; ; i++ {
		if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
			break
		}
		path = filepath.Join(dir, fmt.Sprintf("audit-%s-%d.json", stamp, i))
	}
	if err := writeFileAtomic(path, data); err != nil {
		return "", fmt.Errorf("audit snapshot: write %s: %w", path, err)
	}
	latest := filepath.Join(dir, "latest.json")
	if err := writeFileAtomic(latest, data); err != nil {
		return "", fmt.Errorf("audit snapshot: write %s: %w", latest, err)
	}
	return path, nil
}

// LoadLatestAuditSnapshot reads <stateDir>/audits/latest.json.
func LoadLatestAuditSnapshot(stateDir string) (*AuditSnapshot, error) {
	if stateDir == "" {
		return nil, errors.New("audit snapshot: empty state dir")
	}
	latest := filepath.Join(auditsDir(stateDir), "latest.json")
	data, err := os.ReadFile(latest)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("audit snapshot: no saved audit at %s (run 'envctl doctor' first)", latest)
		}
		return nil, fmt.Errorf("audit snapshot: read %s: %w", latest, err)
	}
	var snap AuditSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, fmt.Errorf("audit snapshot: decode %s: %w", latest, err)
	}
	if snap.Schema != AuditSnapshotSchema {
		return nil, fmt.Errorf("audit snapshot: unsupported schema %d in %s", snap.Schema, latest)
	}
	if snap.Report == nil {
		return nil, fmt.Errorf("audit snapshot: %s has no report", latest)
	}
	return &snap, nil
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".envctl-audit-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		//nolint:errcheck // best-effort cleanup; the write error is returned.
		_ = tmp.Close()
		//nolint:errcheck // best-effort cleanup; the write error is returned.
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		//nolint:errcheck // best-effort cleanup; the chmod error is returned.
		_ = tmp.Close()
		//nolint:errcheck // best-effort cleanup; the chmod error is returned.
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		//nolint:errcheck // best-effort cleanup; the close error is returned.
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		//nolint:errcheck // best-effort cleanup; the rename error is returned.
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
