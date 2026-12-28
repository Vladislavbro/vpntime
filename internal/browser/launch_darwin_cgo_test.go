//go:build darwin && cgo

package browser

import (
	"os/exec"
	"testing"
	"time"
)

func TestWaitForPID(t *testing.T) {
	cmd := exec.Command("/bin/sleep", "0.2")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	pid := cmd.Process.Pid

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- waitForPID(pid)
	}()

	// Reap the child process in parallel so it transitions out of zombie state.
	reapDone := make(chan error, 1)
	go func() {
		reapDone <- cmd.Wait()
	}()

	select {
	case err := <-waitDone:
		if err != nil {
			t.Fatalf("waitForPID returned error: %v", err)
		}
	case <-time.After(3 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("waitForPID did not return after process exited")
	}

	<-reapDone

	// Calling waitForPID on an already-exited PID should return immediately.
	start := time.Now()
	if err := waitForPID(pid); err != nil {
		t.Fatalf("waitForPID on exited pid returned error: %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("waitForPID on exited pid took too long: %v", time.Since(start))
	}
}
