package usecase

import (
	"strings"
	"testing"
)

func TestMimeDefaultsCoverKitAssociations(t *testing.T) {
	seen := map[string]bool{}
	for _, pair := range mimeDefaults() {
		seen[pair[1]] = true
	}
	for _, want := range []string{"vlc.desktop", "org.strawberrymusicplayer.strawberry.desktop", "org.kde.gwenview.desktop"} {
		if !seen[want] {
			t.Fatalf("mime defaults miss %s (kit 11-midia associations)", want)
		}
	}
}

func TestBravePoliciesKeepWidevineUpdates(t *testing.T) {
	if strings.Contains(desktopBravePoliciesJSON, `"ComponentUpdatesEnabled":false`) {
		t.Fatal("policies must not disable ComponentUpdates: Widevine CDM needs updates for Netflix/Disney+/HBO")
	}
	for _, want := range []string{`"BraveWalletDisabled":true`, `"BackgroundModeEnabled":false`, `"HardwareAccelerationModeEnabled":true`} {
		if !strings.Contains(desktopBravePoliciesJSON, want) {
			t.Fatalf("policies must contain %s", want)
		}
	}
}

func TestBravePolicyDirsCoverAllBuilds(t *testing.T) {
	dirs := bravePolicyDirs()
	if len(dirs) != 3 {
		t.Fatalf("want 3 policy dirs (brave, brave-origin, chromium), got %v", dirs)
	}
}
