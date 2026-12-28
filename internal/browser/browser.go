package browser

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

type Browser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"-"`
}

// Process represents a launched browser instance regardless of whether it was
// started directly or via macOS LaunchServices.
type Process struct {
	waitFn      func() error
	terminateFn func() bool
	killFn      func() error
}

func (p *Process) Wait() error {
	if p == nil || p.waitFn == nil {
		return nil
	}
	return p.waitFn()
}

func (p *Process) Terminate() bool {
	if p == nil || p.terminateFn == nil {
		return false
	}
	return p.terminateFn()
}

func (p *Process) Kill() error {
	if p == nil || p.killFn == nil {
		return nil
	}
	return p.killFn()
}

func newCmdProcess(cmd *exec.Cmd) *Process {
	return &Process{
		waitFn: cmd.Wait,
		terminateFn: func() bool {
			if runtime.GOOS == "windows" || cmd.Process == nil {
				return false
			}
			return cmd.Process.Signal(syscall.SIGTERM) == nil
		},
		killFn: func() error {
			if cmd.Process == nil {
				return nil
			}
			return cmd.Process.Kill()
		},
	}
}

func startDirectProcess(b Browser, args []string, tz string) (*Process, error) {
	cmd := exec.Command(b.Path, args...)
	if runtime.GOOS != "windows" && tz != "" {
		cmd.Env = replaceEnv(os.Environ(), "TZ", tz)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", b.Name, err)
	}
	return newCmdProcess(cmd), nil
}

func DataDir() string {
	if base, err := os.UserConfigDir(); err == nil && base != "" {
		return filepath.Join(base, "vpn-tz-sync")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".vpn-tz-sync")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("vpn-tz-sync-%d", os.Getuid()))
}

func LaunchVPN(b Browser, cdpPort int, allowedOrigin, tz, locale string) (*Process, error) {
	profileDir := filepath.Join(DataDir(), "profiles", b.ID)
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return nil, fmt.Errorf("create profile dir: %w", err)
	}
	markFirstRunDone(profileDir)

	args := []string{
		fmt.Sprintf("--remote-debugging-port=%d", cdpPort),
		fmt.Sprintf("--user-data-dir=%s", profileDir),
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-fre",
	}
	if allowedOrigin != "" {
		args = append(args, fmt.Sprintf("--remote-allow-origins=%s", allowedOrigin))
	}
	if runtime.GOOS == "darwin" {
		args = append(args, "--use-mock-keychain")
	}
	if locale != "" {
		args = append(args, fmt.Sprintf("--lang=%s", locale))
	}

	return startBrowserProcess(b, args, tz)
}

func LaunchUIWindow(browsers []Browser, url string) (*exec.Cmd, error) {
	if len(browsers) > 0 {
		uiProfile := filepath.Join(DataDir(), "ui-profile")
		_ = os.MkdirAll(uiProfile, 0o700)
		markFirstRunDone(uiProfile)
		args := []string{
			fmt.Sprintf("--app=%s", url),
			"--window-size=380,460",
			fmt.Sprintf("--user-data-dir=%s", uiProfile),
			"--no-first-run",
			"--no-default-browser-check",
			"--disable-fre",
			"--disable-features=Translate",
		}
		if runtime.GOOS == "darwin" {
			args = append(args, "--use-mock-keychain")
		}
		cmd := exec.Command(browsers[0].Path, args...)
		if err := cmd.Start(); err == nil {
			return cmd, nil
		}
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

func replaceEnv(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}
	return append(out, prefix+value)
}

func markFirstRunDone(profileDir string) {
	p := filepath.Join(profileDir, "First Run")
	if !fileExists(p) {
		_ = os.WriteFile(p, nil, 0o600)
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
