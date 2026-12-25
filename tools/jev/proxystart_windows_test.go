//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestAProxyThatExitedIsNotAlive pins what awaitProxy needs: a proxy that dies
// at once must be reported gone, so the launch stops waiting for it.
func TestAProxyThatExitedIsNotAlive(t *testing.T) {
	log := filepath.Join(t.TempDir(), "state", "headroom-proxy.log")
	running, err := (proxyHost{}).Start(
		[]string{os.Args[0], "-test.run=TestNoSuchTestExists"}, nil, log)
	if err != nil {
		t.Fatalf("starting the short-lived proxy: %v", err)
	}
	t.Cleanup(running.Release)
	waitFor(t, "the finished proxy to be reported gone", func() bool {
		return !running.Alive()
	})
}

// TestAProxyWithoutAJobIsWatchedAndStopped covers the launch that could not
// open a second handle on its own child, or could not make a job for it. The
// proxy is running either way, so the launch must still see it live and still
// be able to end it; it used to call it dead at once, wait for nothing, and
// leave it running.
func TestAProxyWithoutAJobIsWatchedAndStopped(t *testing.T) {
	child := exec.Command(os.Args[0], "-test.run=TestLaunchLockHelper", "-test.v")
	child.Env = append(os.Environ(),
		helperEnv+"="+filepath.Join(t.TempDir(), "state", "headroom.lock"))
	if err := child.Start(); err != nil {
		t.Fatalf("starting the proxy stand-in: %v", err)
	}
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		_ = child.Wait()
	}()
	t.Cleanup(func() { _ = child.Process.Kill() })

	running := started{process: child.Process, gone: gone}
	if !running.Alive() {
		t.Fatal("a running proxy with no job handle was reported dead")
	}
	running.Stop()
	waitFor(t, "the proxy to be gone after Stop", func() bool {
		return !running.Alive()
	})
}
