package port

import (
	"context"
	"errors"

	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
)

// ErrLocked says that another run holds the lock.
var ErrLocked = errors.New("another run holds the lock")

// Folders reads and writes whole folders below the user's home. Every write
// either happens as a whole or leaves the path as it was, except Copy and
// Remove, which can stop half way.
type Folders interface {
	// ReadFile returns nothing for a file that is not there.
	ReadFile(path string) ([]byte, error)
	// WriteFile replaces a file and keeps its mode; a new one is for this
	// user only. A reader sees the old text or the new one. A run that is
	// killed can leave a draft next to it: <name>.<digits>.new.
	WriteFile(path string, text []byte) error
	// List returns the names directly under a folder, sorted; none when the
	// folder is not there.
	List(path string) ([]string, error)
	// KindOf says what stands at a path, without following a link there.
	KindOf(path string) (skills.Kind, error)
	// LeadsTo says what stands at a path after every link there is followed;
	// nothing, when one leads nowhere.
	LeadsTo(path string) (skills.Kind, error)
	// SameFolder says whether both paths lead to one folder.
	SameFolder(a, b string) bool
	// Fingerprint is the mark of a folder's files.
	Fingerprint(path string) (string, error)
	// MakeFolder makes a folder and those above it.
	MakeFolder(path string) error
	// Copy copies a folder to a path where nothing stands, and puts a file
	// where the folder has a link.
	Copy(from, to string) error
	// Link puts a symbolic link to a folder at a path where nothing stands.
	Link(target, path string) error
	// Rename gives a path another name where nothing stands.
	Rename(from, to string) error
	// Remove removes a file, a link or a folder. It never follows a link.
	Remove(path string) error
	// Lock takes the lock kept in a file until release is called or this
	// process ends, however it ends. It returns ErrLocked while another run
	// holds it.
	Lock(path string) (release func(), err error)
}

// Terminal runs a tool on the person's own terminal.
type Terminal interface {
	// Attach runs a tool whose output goes straight to the person, and
	// returns its exit code. A tool that could not start returns an error.
	Attach(ctx context.Context, env []string, command ...string) (int, error)
}
