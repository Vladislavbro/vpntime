//go:build darwin && !cgo

package browser

import (
	"fmt"
	"os/exec"
)

func startBrowserProcess(b Browser, args []string, tz string) (*Process, error) {
	bundle := appBundlePath(b.Path)
	if bundle == "" {
		return startDirectProcess(b, args, tz)
	}

	openArgs := []string{"-n", "-W", "-a", bundle}
	if tz != "" {
		openArgs = append(openArgs, "--env", "TZ="+tz)
	}
	openArgs = append(openArgs, "--args")
	openArgs = append(openArgs, args...)

	cmd := exec.Command("/usr/bin/open", openArgs...)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", b.Name, err)
	}
	return newCmdProcess(cmd), nil
}
