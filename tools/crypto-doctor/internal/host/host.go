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
	SSHQueryKex    Cmd = iota + 1 // ssh -Q kex
	GitSigningKey                 // git config --get user.signingkey
	GitGPGSign                    // git config --get commit.gpgsign
	GitGPGFormat                  // git config --get gpg.format
	OpenSSLListKEM                // openssl list -kem-algorithms
	OpenSSLVersion                // openssl version
	GPGVersion                    // gpg --version (in an empty temporary GNUPGHOME)
	SSHDefaultKex                 // ssh -F none -G localhost: built-in defaults; reads no config file, connects nowhere
	SSHAgentList                  // ssh-add -L: the public keys an ssh agent holds (the only command given SSH_AUTH_SOCK)
)

// ErrNoAgent is ssh-add -L reaching no agent (exit 2); ErrAgentEmpty is an
// agent that listed no key or refused to list (exit 1, a locked agent too).
var (
	ErrNoAgent    = errors.New("no ssh agent answered")
	ErrAgentEmpty = errors.New("the ssh agent listed no keys")
)

// ErrNotFound is returned for a path or a tool that is not there.
var ErrNotFound = errors.New("not found")

// ErrNotGoCommand is returned when the go on PATH is a shim or a wrapper, not
// the Go command itself.
var ErrNotGoCommand = errors.New("not the Go command")

// Inspector reads one machine.
type Inspector interface {
	GOOS() string
	// Home is the home directory that is scanned.
	Home() string
	// SystemSSHConfig is where this OS keeps the system-wide ssh_config
	// (/etc/ssh/ssh_config, or %ProgramData%\\ssh\\ssh_config on Windows), as a
	// slash path; "" when it cannot be known.
	SystemSSHConfig() string
	// ReadDir lists the names in a directory, sorted; a directory's name ends
	// with "/".
	ReadDir(path string) ([]string, error)
	// ReadHead returns at most limit bytes (limit <= MaxHead) from the start of a file.
	ReadHead(path string, limit int) ([]byte, error)
	// Run runs one allowed command and returns its standard output. A command
	// that finds nothing (git config with no value) returns "" and no error.
	Run(ctx context.Context, c Cmd) (string, error)
	// GoToolchain is the version of the Go command on PATH ("go1.27.4"),
	// read from the build record inside the binary. go is never run: even
	// `go version` writes Go's telemetry counters. ErrNotFound when there is
	// no go on PATH; ErrNotGoCommand when it is a shim or a wrapper.
	GoToolchain() (string, error)
	// WSLDistro is WSL_DISTRO_NAME: "" outside WSL, and also in a WSL session
	// that did not start from wsl.exe (ssh, systemd, root).
	WSLDistro() string
	// PersonalCertificates lists the DER of every certificate in the Windows
	// store CurrentUser\My, opened read-only and only if it exists. Private
	// keys are never opened. ErrNotFound when the store does not exist;
	// errors.ErrUnsupported on other OSes.
	PersonalCertificates() ([][]byte, error)
	// PublicKeyring lists the public keys of GnuPG as `--with-colons` records.
	// Private key material is never read. ErrNotFound when there is no keyring.
	PublicKeyring(ctx context.Context) (string, error)
}

// TLSResult is what one TLS handshake showed: the protocol version, the key
// exchange group the server chose, the type of the server's certificate key,
// and the CAs of the chain this machine verified, from the issuer of the leaf
// up to the root.
type TLSResult struct {
	Version string
	Group   string
	LeafKey string
	CAs     []ChainCA
}

// ChainCA is one CA of a verified chain: its name and its key type, written
// as LeafKey is ("ECDSA P-256", "RSA 4096").
type ChainCA struct {
	Name string
	Key  string
}

// Prober makes TLS handshakes. It is the only port that uses the network, and
// the doctor uses it only when --probe or --probe-host is given. A target is a
// host name, or "name:port" (443 when no port is named).
type Prober interface {
	Probe(ctx context.Context, target string) (TLSResult, error)
}
