package uiweb

import (
	"os/exec"
	"strings"
	"testing"
)

func TestDetectHeadless(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	cases := []struct {
		name string
		goos string
		env  map[string]string
		tty  bool
		want bool
	}{
		{"windows interactive console", "windows", map[string]string{"SESSIONNAME": "Console"}, true, false},
		{"windows rdp session", "windows", map[string]string{"SESSIONNAME": "RDP-Tcp#4"}, true, false},
		{"windows service session", "windows", map[string]string{"SESSIONNAME": "Services"}, true, true},
		{"windows CI", "windows", map[string]string{"CI": "true", "SESSIONNAME": "Console"}, true, true},
		{"windows without tty", "windows", map[string]string{"SESSIONNAME": "Console"}, false, true},
		{"linux x11 desktop", "linux", map[string]string{"DISPLAY": ":0"}, true, false},
		{"linux wayland desktop", "linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, true, false},
		{"linux server without display", "linux", map[string]string{}, true, true},
		{"linux ssh with forwarded display", "linux", map[string]string{"DISPLAY": ":10", "SSH_CONNECTION": "1 2 3 4"}, true, true},
		{"linux ssh tty", "linux", map[string]string{"DISPLAY": ":10", "SSH_TTY": "/dev/pts/0"}, true, true},
		{"linux without tty", "linux", map[string]string{"DISPLAY": ":0"}, false, true},
		{"darwin desktop", "darwin", map[string]string{}, true, false},
		{"darwin without tty", "darwin", map[string]string{}, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := detectHeadless(env(tc.env), tc.goos, tc.tty); got != tc.want {
				t.Fatalf("detectHeadless(%s, %v) = %v, want %v", tc.goos, tc.env, got, tc.want)
			}
		})
	}
}

func TestOpenBrowserSkipsExecutionWhenHeadless(t *testing.T) {
	t.Setenv("CI", "true")
	prev := runOpenCmd
	runOpenCmd = func(cmd *exec.Cmd) error {
		t.Fatalf("headless OpenBrowser tried to run %q %v", cmd.Path, cmd.Args)
		return nil
	}
	defer func() { runOpenCmd = prev }()

	if err := OpenBrowser("http://127.0.0.1:41237/login?code=abc"); err != nil {
		t.Fatalf("OpenBrowser headless returned error: %v", err)
	}
}

func TestOpenCommandPerOS(t *testing.T) {
	cases := []struct {
		goos string
		name string
		arg  string
	}{
		{"windows", "rundll32", "url.dll,FileProtocolHandler"},
		{"linux", "xdg-open", ""},
		{"darwin", "open", ""},
	}
	for _, tc := range cases {
		name, args, err := openCommand(tc.goos, "http://127.0.0.1:41237/login?code=abc")
		if err != nil {
			t.Fatalf("openCommand(%s): %v", tc.goos, err)
		}
		if name != tc.name {
			t.Fatalf("openCommand(%s) name = %q, want %q", tc.goos, name, tc.name)
		}
		if tc.arg != "" && (len(args) == 0 || args[0] != tc.arg) {
			t.Fatalf("openCommand(%s) args = %v, want first %q", tc.goos, args, tc.arg)
		}
		if args[len(args)-1] != "http://127.0.0.1:41237/login?code=abc" {
			t.Fatalf("openCommand(%s) args = %v, want URL last", tc.goos, args)
		}
	}
	if _, _, err := openCommand("plan9", "http://x"); err == nil {
		t.Fatal("openCommand(plan9) succeeded, want error")
	}
}

func TestForwardHintIncludesSSHForwardAndURL(t *testing.T) {
	url := "http://127.0.0.1:41237/login?code=abc"
	hint := forwardHintFor(url, "win11-box")
	for _, want := range []string{"ssh -L 41237:127.0.0.1:41237 win11-box", url} {
		if !strings.Contains(hint, want) {
			t.Fatalf("hint %q missing %q", hint, want)
		}
	}
	real := ForwardHint(url)
	if !strings.Contains(real, "ssh -L 41237:127.0.0.1:41237 ") || !strings.Contains(real, url) {
		t.Fatalf("ForwardHint() = %q, want ssh -L line and URL", real)
	}
}
