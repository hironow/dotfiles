// Package host is the port through which crypto-doctor reads a machine. It has
// no write, delete, rename or network method on purpose: a collector cannot
// change the machine because the interface gives it no way to.
package host

import (
	"context"
	"errors"
)

// MaxHead is the most bytes ReadHead returns. A private key is read for its
// header only (a few dozen bytes), never for its body.
const MaxHead = 16 << 10

// Cmd names one of the few external commands the doctor may run. It is an
// enum, not a string: a collector cannot ask for another command, and the
// real adapter maps each Cmd to a fixed argument list.
type Cmd int

const (
	SSHQueryKex   Cmd = iota + 1 // ssh -Q kex
	GitSigningKey                // git config --get user.signingkey
	GitGPGSign                   // git config --get commit.gpgsign
	GitGPGFormat                 // git config --get gpg.format
)

// ErrNotFound is returned for a path or a tool that is not there.
var ErrNotFound = errors.New("not found")

// Inspector reads one machine.
type Inspector interface {
	GOOS() string
	// Home is the home directory that is scanned.
	Home() string
	// ReadDir lists the names in a directory.
	ReadDir(path string) ([]string, error)
	// ReadHead returns at most limit bytes (limit <= MaxHead) from the start of a file.
	ReadHead(path string, limit int) ([]byte, error)
	// Run runs one allowed command and returns its standard output. A command
	// that finds nothing (git config with no value) returns "" and no error.
	Run(ctx context.Context, c Cmd) (string, error)
	// PublicKeyring lists the public keys of GnuPG as `--with-colons` records.
	// Private key material is never read. ErrNotFound when there is no keyring.
	PublicKeyring(ctx context.Context) (string, error)
}
