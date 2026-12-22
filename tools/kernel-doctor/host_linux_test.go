package main

import (
	"os/exec"
	"strings"
	"testing"
)

// The policy tests are handed a ready-made Probe, and
// TestLocalProbeDoesNotPanicOffLinux checks only the GOOS, so a wrong path in
// Collect would pass them all.
func TestCollectReadsTheRunningKernel(t *testing.T) {
	uname, err := exec.Command("uname", "-r").Output()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSpace(string(uname))
	probe := localProbe()
	if !probe.OSReleaseOK || probe.version() != want {
		t.Errorf("Collect read %q (ok=%v), want %q as uname reports", probe.version(), probe.OSReleaseOK, want)
	}
}
