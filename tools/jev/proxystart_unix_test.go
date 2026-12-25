//go:build !windows

package main

import (
	"path/filepath"
	"testing"
)

// TestAProxyThatExitedIsNotAlive pins what awaitProxy needs: a proxy that dies
// at once must be reported gone, so the launch stops waiting for it. The
// launch reaps the child, so a finished proxy is never a zombie that still
// answers signal 0.
func TestAProxyThatExitedIsNotAlive(t *testing.T) {
	log := filepath.Join(t.TempDir(), "state", "headroom-proxy.log")
	running, err := (proxyHost{}).Start([]string{"/bin/sh", "-c", "exit 0"}, nil, log)
	if err != nil {
		t.Fatalf("starting the short-lived proxy: %v", err)
	}
	t.Cleanup(running.Release)
	waitFor(t, "the finished proxy to be reported gone", func() bool {
		return !running.Alive()
	})
}
