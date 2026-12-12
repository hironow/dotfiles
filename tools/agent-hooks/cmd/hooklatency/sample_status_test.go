package main

import (
	"runtime"
	"strings"
	"testing"
)

func TestRanHookAndMissingHookWithSameStatus(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires /bin/sh")
	}
	s := shellRunner{project: t.TempDir()}
	for _, cmd := range []string{"printf 'hook ran' >&2; exit 127", "./missing-test-hook"} {
		_, _, err := s.Run(cmd, nil)
		if err == nil || !strings.Contains(err.Error(), "not a measurement sample: exit 127") {
			t.Fatalf("%q: %v", cmd, err)
		}
		if strings.Contains(cmd, "printf") && !strings.Contains(err.Error(), "hook ran") {
			t.Fatal("lost stderr from hook")
		}
	}
}
