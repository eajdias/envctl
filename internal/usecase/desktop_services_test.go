package usecase

import (
	"strings"
	"testing"

	"github.com/eajdias/envctl/internal/domain/entity"
)

func testServiceSpec(id string) entity.ServiceSpec {
	return entity.ServiceSpec{
		ID: id, Name: id, Unit: id + ".service", MemoryMax: "150M",
		User: "noteserver", Port: 8080, DataDir: "/var/lib/" + id, Install: "pacman",
	}
}

func TestServiceUnitRendersStandardShape(t *testing.T) {
	u := serviceUnit(testServiceSpec("ntfy"), "/usr/local/bin/ntfy serve", nil)
	for _, want := range []string{"[Unit]", "[Service]", "[Install]", "User=noteserver", "MemoryMax=150M", "ExecStart=/usr/local/bin/ntfy serve", "NoNewPrivileges=true", "WantedBy=multi-user.target"} {
		if !strings.Contains(u, want) {
			t.Fatalf("unit must contain %q:\n%s", want, u)
		}
	}
	if strings.Contains(u, "Restart=") {
		t.Fatal("units must not auto-restart: failed services stay failed and visible in doctor")
	}
}

func TestServiceUnitRequiresMountsOnlyForDados(t *testing.T) {
	for _, id := range []string{"aria2", "qbittorrent-nox", "filebrowser"} {
		u := serviceUnit(testServiceSpec(id), "/bin/true", nil)
		if !strings.Contains(u, "RequiresMountsFor=/dados") {
			t.Fatalf("%s must wait for /dados (downloads live there)", id)
		}
	}
	u := serviceUnit(testServiceSpec("ntfy"), "/bin/true", nil)
	if strings.Contains(u, "RequiresMountsFor") {
		t.Fatal("ntfy must not wait for /dados (internal disk)")
	}
}

func TestNtfyURLsArePinnedAndVerifiable(t *testing.T) {
	tarball, checksums := ntfyDownloadURLs("2.38.1")
	if !strings.HasSuffix(tarball, "ntfy_2.38.1_linux_amd64.tar.gz") {
		t.Fatalf("ntfy tarball URL wrong: %s", tarball)
	}
	if !strings.HasSuffix(checksums, "checksums.txt") {
		t.Fatalf("ntfy checksums URL wrong: %s", checksums)
	}
	if strings.Split(tarball, "releases/download")[0] != strings.Split(checksums, "releases/download")[0] {
		t.Fatal("tarball and checksums must come from the same release")
	}
}

func TestProvisionServicesRefusesNonNotebook(t *testing.T) {
	uc := &ProvisionDesktopServicesUseCase{logger: &mockLogger{}}
	res, err := uc.Provision(t.Context(), DesktopServicesOptions{Profile: entity.DesktopProfileAtual})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Applied) != 0 {
		t.Fatalf("desktop profile must apply nothing, got %+v", res.Applied)
	}
}

func TestProvisionServicesDryRunListsAll(t *testing.T) {
	uc := &ProvisionDesktopServicesUseCase{logger: &mockLogger{}, repo: stubServiceRepo{}}
	res, err := uc.Provision(t.Context(), DesktopServicesOptions{Profile: entity.DesktopProfileNotebookBaixa, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Applied) == 0 {
		t.Fatal("dry run must list intents")
	}
}

type stubServiceRepo struct{}

func (stubServiceRepo) LoadServiceSpecs() ([]entity.ServiceSpec, error) {
	return []entity.ServiceSpec{testServiceSpec("ntfy")}, nil
}

func TestAuditDesktopServicesWarnsOnlyWhenAdopted(t *testing.T) {
	add, got := collectDesktopDiags()
	cachyosDoctor().auditDesktopServices(entity.PerformanceSnapshot{}, add)
	for _, d := range *got {
		if d.Category == entity.DiagWarning || d.Category == entity.DiagError {
			t.Fatalf("stock machine must never warn: got %+v", d)
		}
	}
}

func TestAuditDesktopServicesAdoptedEnforcesActive(t *testing.T) {
	add, got := collectDesktopDiags()
	cachyosDoctor().auditDesktopServices(entity.PerformanceSnapshot{
		Services: []entity.ServiceState{
			{Name: "ntfy.service", Active: "active", Enabled: "enabled"},
			{Name: "aria2.service", Active: "failed", Enabled: "enabled"},
		},
	}, add)
	seen := map[string]entity.Diagnostic{}
	for _, d := range *got {
		seen[d.Target] = d
	}
	if d := seen["service ntfy.service"]; d.Category != entity.DiagOK {
		t.Fatalf("active ntfy must be OK: got %+v", d)
	}
	if d := seen["service aria2.service"]; d.Category != entity.DiagWarning {
		t.Fatalf("failed adopted service must WARN with restart hint: got %+v", d)
	}
}
