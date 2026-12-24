package main

import (
	"fmt"
	"path/filepath"

	"github.com/hironow/dotfiles/tools/jev/internal/keyfile"
)

// keyFiles are the key files, in the order they are tried, relative to the
// home directory.
//
// ~/.config/jev/env comes first: the Codex sandbox on Windows grants itself
// read access to every entry directly under the profile except a fixed list
// that includes .config. ~/.env is read only while the first does not exist.
var keyFiles = []string{
	filepath.Join(".config", "jev", "env"),
	".env",
}

// Key is where the Jev key came from, for the doctor's report. It never holds
// the key itself.
type Key struct {
	// Source is "environment", the path of the key file, or empty for none.
	Source string
	// Private says whether the key file's permissions are tight enough.
	Private bool
	// Readable says whether the permissions could be read at all.
	Readable bool
	// HasLine says whether the file sets the variable.
	HasLine bool
}

// jevKey reads the key: the environment first, then a private key file. Every
// failure on the way means "no key", never a stopped launch. The reason is
// shown once, and the key itself is never printed.
func (w World) jevKey() (string, Key) {
	for _, name := range []string{"TYPESAFE_API_KEY", "TYPESAFE_AI_API_KEY"} {
		if value := w.Environ[name]; value != "" {
			return value, Key{Source: "environment", Private: true, Readable: true, HasLine: true}
		}
	}
	if w.Home == "" {
		return "", Key{}
	}
	for _, name := range keyFiles {
		path := filepath.Join(w.Home, name)
		if !w.Files.IsFile(path) {
			continue
		}
		shown := "~/" + filepath.ToSlash(name)
		private, err := w.Files.Private(path)
		if err != nil {
			fmt.Fprintf(w.Err, "Jev: cannot read the permissions of %s (%v); "+
				"launching without a key\n", shown, err)
			return "", Key{Source: path}
		}
		if !private {
			fmt.Fprintf(w.Err, "Jev: %s must be owned by you and %s; "+
				"see docs/runbook/jev-launchers.md\n", shown, w.permissionRule(shown))
			return "", Key{Source: path, Readable: true}
		}
		text, err := w.Files.Read(path)
		if err != nil {
			fmt.Fprintf(w.Err, "Jev: cannot read %s (%v); launching without a key\n", shown, err)
			return "", Key{Source: path, Private: true, Readable: true}
		}
		// The file is read as data and never sourced: a command in it must
		// never run while a launch is routing.
		key := keyfile.KeyIn(text)
		return key, Key{Source: path, Private: true, Readable: true, HasLine: key != ""}
	}
	return "", Key{}
}

func (w World) permissionRule(shown string) string {
	if w.Platform == "windows" {
		return fmt.Sprintf("no ACL entry for other accounts (list them: icacls %s)", shown)
	}
	return "mode 0600"
}
