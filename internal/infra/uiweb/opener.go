package uiweb

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"golang.org/x/term"
)

// runOpenCmd is a package seam so tests can assert that headless mode never
// spawns a browser process.
var runOpenCmd = func(cmd *exec.Cmd) error { return cmd.Start() }

// Headless reports whether there is no interactive graphical session in which
// a browser window could be opened.
func Headless() bool {
	return detectHeadless(os.Getenv, runtime.GOOS, term.IsTerminal(int(os.Stdout.Fd())))
}

func detectHeadless(getenv func(string) string, goos string, tty bool) bool {
	if !tty {
		return true
	}
	if getenv("CI") != "" || getenv("GITHUB_ACTIONS") != "" {
		return true
	}
	if getenv("SSH_CONNECTION") != "" || getenv("SSH_TTY") != "" {
		return true
	}
	switch goos {
	case "windows":
		session := strings.ToLower(getenv("SESSIONNAME"))
		return session == "services" || session == "service"
	case "linux":
		return getenv("DISPLAY") == "" && getenv("WAYLAND_DISPLAY") == ""
	default:
		return false
	}
}

func openCommand(goos, target string) (string, []string, error) {
	switch goos {
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", target}, nil
	case "linux":
		return "xdg-open", []string{target}, nil
	case "darwin":
		return "open", []string{target}, nil
	default:
		return "", nil, fmt.Errorf("uiweb: unsupported OS for opening browser: %s", goos)
	}
}

// OpenBrowser opens target in the system browser. In headless sessions it is a
// no-op so callers can print ForwardHint instead of failing.
func OpenBrowser(target string) error {
	if Headless() {
		return nil
	}
	name, args, err := openCommand(runtime.GOOS, target)
	if err != nil {
		return err
	}
	return runOpenCmd(exec.Command(name, args...))
}

// ForwardHint returns the SSH port-forward instructions and one-time URL to
// open the console from a graphical machine when the host is headless.
func ForwardHint(target string) string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "<host>"
	}
	return forwardHintFor(target, host)
}

func forwardHintFor(target, host string) string {
	port := ""
	if u, err := url.Parse(target); err == nil {
		port = u.Port()
	}
	forward := fmt.Sprintf("ssh -L %s:127.0.0.1:%s %s", port, port, host)
	return fmt.Sprintf("Sem ambiente gráfico: abra a UI no seu PC encaminhando a porta:\n  %s\n  %s\nO link é de uso único e expira em 5 minutos.", forward, target)
}
