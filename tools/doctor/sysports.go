package main

import "github.com/hironow/dotfiles/tools/doctor/port"

// exists says whether a path is there at all. A path that cannot be read is
// treated as absent, exactly as the shell's `[ -e ]` does.
func exists(files port.Files, path string) bool {
	info, err := files.Stat(path)
	return err == nil && info.Exists
}

// executable says whether a built tool is there and may be started.
func executable(files port.Files, path string) bool {
	info, err := files.Stat(path)
	return err == nil && info.Executable
}
