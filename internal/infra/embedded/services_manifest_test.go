package embedded

import (
	"testing"

	"github.com/eajdias/envctl"
)

// TestLoadServicesManifest pins the notebook services manifest: the exact
// validated fase-1 set, unique ids/units/ports, and install kinds the
// provisioner implements. A service without a unit or port is undeployable;
// a duplicate port is a silent conflict at runtime.
func TestLoadServicesManifest(t *testing.T) {
	repo := NewManifestRepository(envctl.EmbeddedFS, ".")
	services, err := repo.LoadServiceSpecs()
	if err != nil {
		t.Fatalf("failed to load services manifest: %v", err)
	}
	if len(services) != 8 {
		t.Fatalf("expected exactly 8 notebook services (fase 1), got %d", len(services))
	}

	knownInstall := map[string]bool{
		"github": true, "github-api": true, "pacman": true, "aur": true,
		"git-node": true, "npm-global": true, "venv": true,
	}
	seenID, seenUnit, seenPort := map[string]bool{}, map[string]bool{}, map[int]bool{}
	for _, svc := range services {
		if svc.ID == "" || svc.Unit == "" || svc.Port <= 0 || svc.User == "" || svc.DataDir == "" || svc.MemoryMax == "" {
			t.Errorf("service %+v misses a required field (id/unit/port/user/data_dir/memory_max)", svc)
		}
		for _, dup := range []struct {
			key  string
			seen map[string]bool
		}{
			{svc.ID, seenID}, {svc.Unit, seenUnit},
		} {
			if dup.seen[dup.key] {
				t.Errorf("duplicate services entry %q", dup.key)
			}
			dup.seen[dup.key] = true
		}
		if seenPort[svc.Port] {
			t.Errorf("duplicate services port %d (%s)", svc.Port, svc.ID)
		}
		seenPort[svc.Port] = true
		if !knownInstall[svc.Install] {
			t.Errorf("service %q: unknown install kind %q (provisioner cannot install it)", svc.ID, svc.Install)
		}
		if svc.Category != "services" {
			t.Errorf("service %q: category %q, want services", svc.ID, svc.Category)
		}
	}
}
