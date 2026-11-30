package usecase

import (
	"strings"
	"testing"
)

func TestMergeNSSwitchInsertsMdnsAfterMymachines(t *testing.T) {
	in := "hosts: mymachines resolve [!UNAVAIL=return] files myhostname dns\n"
	merged, changed := mergeNSSwitch(in)
	if !changed {
		t.Fatal("hosts line without mdns: changed = false, want true")
	}
	if !strings.Contains(merged, "mymachines mdns_minimal [NOTFOUND=return] resolve") {
		t.Fatalf("mdns tokens misplaced: %q", merged)
	}
	if out, again := mergeNSSwitch(merged); again || out != merged {
		t.Fatal("merge must be idempotent (second run changes output)")
	}
}

func TestMergeNSSwitchLeavesFilesWithoutHostsLine(t *testing.T) {
	in := "# no hosts here\npasswd: files\n"
	if out, changed := mergeNSSwitch(in); changed || out != in {
		t.Fatal("file without hosts line must be untouched")
	}
}

func TestDesktopChronyConfHasBothServers(t *testing.T) {
	conf := desktopChronyConf()
	if !strings.Contains(conf, "time.cloudflare.com") || !strings.Contains(conf, "a.st1.ntp.br") {
		t.Fatalf("chrony conf must pin both kit servers:\n%s", conf)
	}
}

func TestDesktopSSHKeyOnlyDeniesPassword(t *testing.T) {
	conf := desktopSSHDKeyOnly("noteserver")
	for _, want := range []string{"PasswordAuthentication no", "PermitRootLogin no", "AllowUsers noteserver"} {
		if !strings.Contains(conf, want) {
			t.Fatalf("desktop sshd must contain %q:\n%s", want, conf)
		}
	}
	if strings.Contains(conf, "PasswordAuthentication yes") {
		t.Fatal("desktop sshd must never enable passwords")
	}
}

func TestNotebookSSHKeepsPasswordButNoRoot(t *testing.T) {
	conf := notebookSSHPassword()
	if !strings.Contains(conf, "PasswordAuthentication yes") || !strings.Contains(conf, "PermitRootLogin no") {
		t.Fatalf("notebook sshd must keep password auth without root:\n%s", conf)
	}
}

func TestHdparmIdleScriptComparesDiskstats(t *testing.T) {
	script := hdparmIdleScript("/dev/sdb")
	for _, want := range []string{"/proc/diskstats", "hdparm -y", "/run/hdparm-idle.state", "3600"} {
		if !strings.Contains(script, want) {
			t.Fatalf("hdparm-idle script must contain %q", want)
		}
	}
	if strings.Contains(script, "hdparm -S") {
		t.Fatal("script must use -y (bridge ASM1051E ignores -S)")
	}
}
