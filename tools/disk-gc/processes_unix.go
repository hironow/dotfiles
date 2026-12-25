//go:build !windows

package main

import "github.com/hironow/dotfiles/tools/disk-gc/internal/runner"

// systemProcesses asks ps, which lists every process of this system with its
// parent.
func systemProcesses(p programs) runner.Snapshot { return askProcesses(p) }
