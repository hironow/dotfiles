package main

import (
	"fmt"
	"path/filepath"

	"github.com/hironow/dotfiles/tools/jev/internal/keyfile"
)

// jevKey reads the key: the environment first, then a private key file. Every
// failure on the way means "no key", never a stopped launch. The reason is
// shown once, and the key itself is never printed.
func (w World) jevKey() (string, keyfile.Source) {
	if key, found := keyfile.InEnvironment(w.Environ); found {
		return key, keyfile.InFile(keyfile.Environment, key)
	}
	for _, name := range keyfile.Files(w.Home) {
		path := filepath.Join(w.Home, filepath.FromSlash(name))
		if w.Files.IsFile(path) {
			return w.keyIn(name, path)
		}
	}
	return "", keyfile.Source{}
}

// keyIn reads the key out of one key file, once its permissions allow it.
func (w World) keyIn(name, path string) (string, keyfile.Source) {
	private, err := w.Files.Private(path)
	if err != nil {
		w.tell(fmt.Sprintf("Jev: cannot read the permissions of ~/%s (%v); launching without a key", name, err))
		return "", keyfile.Source{From: name}
	}
	if why, refused := keyfile.Refusal(name, private, w.Platform); refused {
		w.tell(why)
		return "", keyfile.Source{From: name, Readable: true}
	}
	text, err := w.Files.Read(path)
	if err != nil {
		w.tell(fmt.Sprintf("Jev: cannot read ~/%s (%v); launching without a key", name, err))
		return "", keyfile.InFile(name, "")
	}
	// The file is read as data and never sourced: a command in it must never
	// run while a launch is routing.
	key := keyfile.KeyIn(text)
	return key, keyfile.InFile(name, key)
}
