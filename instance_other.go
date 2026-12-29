//go:build !windows

package main

import "os/exec"

func claimUI() (func(), error) {
	if preflightUI() {
		return nil, nil
	}
	return func() {}, nil
}

func restoreUI(_ *exec.Cmd, _ int, _ bool) bool { return false }
