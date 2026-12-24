package main

import (
	"io"
	"time"

	"github.com/hironow/dotfiles/tools/jev/internal/effort"
	"github.com/hironow/dotfiles/tools/jev/internal/keyfile"
	"github.com/hironow/dotfiles/tools/jev/internal/piagent"
	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

// Oracle asks Jev once about one task.
type Oracle interface {
	// Ask returns the answers, or an error. It never returns the key, and an
	// error never carries the body of a reply.
	Ask(request effort.Request, key string) (effort.Answers, error)
}

// FileAccess reports what the OS says about a file, and reads it.
type FileAccess interface {
	// IsFile says whether a regular file sits at this path.
	IsFile(path string) bool
	// Read returns a file's contents.
	Read(path string) (string, error)
	// Private says whether only the user may read and rewrite this file. The
	// error says the permissions could not be read, which is not the same as
	// "someone else may read it".
	Private(path string) (bool, error)
	// ACL reports the Windows owner and access-allowed entries. It is here so
	// that the live check can show what was read.
	ACL(path string) (user string, owner string, dacl keyfile.DACL, err error)
	// Placed reports what sits at a destination: nothing, a link (and whether
	// it points at this source), or a file with its contents.
	Placed(destination, source string) (piagent.Placed, error)
	// Write replaces a file in one step: it writes a temporary file in the
	// same directory and renames it, so no reader ever sees half a file.
	Write(path, contents string) error
	// Append adds text to the end of a file in one write, so that a reader
	// never sees half a line.
	Append(path, text string) error
	// Remove deletes a file.
	Remove(path string) error
	// List names the files directly inside a directory, sorted.
	List(dir string) ([]string, error)
	// TempDir makes a scratch directory of its own and returns how to remove it.
	TempDir(prefix string) (dir string, remove func(), err error)
	// Link makes destination a symbolic link to source.
	Link(source, destination string) error
	// Copy writes source's contents to destination, replacing it in one step.
	Copy(source, destination string) error
	// IsDir says whether a directory sits at this path.
	IsDir(path string) bool
	// MkdirAll makes a directory and every directory above it.
	MkdirAll(path string) error
}

// Result is what a finished program left behind.
type Result struct {
	Code   int
	Stdout string
	Stderr string
}

// Host runs the other programs: the agents, git, rtk, pi.
type Host interface {
	// Look resolves a program on PATH. The current directory is never searched.
	Look(name string) (string, bool)
	// Run runs a program to completion and collects its output.
	Run(command []string, env map[string]string, stdin string, timeout time.Duration) (Result, error)
	// RunIn is Run with a working directory of its own.
	RunIn(dir string, command []string, env map[string]string, stdin string, timeout time.Duration) (Result, error)
	// Replace hands this process over to the program: on Unix it replaces the
	// process, on Windows it waits for the child and returns its exit code.
	Replace(command []string, env map[string]string) (int, error)
}

// StartedProxy is a proxy this launch started.
type StartedProxy interface {
	// Alive says whether the process is still running.
	Alive() bool
	// Stop ends the proxy and everything it started.
	Stop()
	// Release lets the proxy live on: this launch is done watching it.
	Release()
}

// ProxyHost finds, starts and probes the headroom proxy.
type ProxyHost interface {
	// Lock takes the launch lock. The second result is false when another
	// launch holds it; the OS releases it when this process dies.
	Lock(path string) (release func(), taken bool)
	// ReadRecord reads the record of the proxy a launch wrote.
	ReadRecord(path string) []byte
	// WriteRecord replaces the record in one step.
	WriteRecord(path string, data []byte) error
	// FreePort reserves a port number nothing is listening on.
	FreePort() (int, error)
	// Health asks a port whether a headroom proxy is ready there.
	Health(port int) proxy.Health
	// Start starts a proxy that outlives this launch.
	Start(command []string, env map[string]string, logPath string) (StartedProxy, error)
}

// Browser opens a URL for the person at the keyboard.
type Browser interface {
	// Open shows the URL, best effort. It never waits and never fails a launch.
	Open(url string)
}

// Clock is the passing of time.
type Clock interface {
	Now() time.Time
	Sleep(d time.Duration)
}

// World is every port a command may use.
type World struct {
	Oracle  Oracle
	Files   FileAccess
	Host    Host
	Proxy   ProxyHost
	Browser Browser
	Clock   Clock
	// Environ is this process's environment, as values.
	Environ map[string]string
	// Home is the user's home directory.
	Home string
	// Self is the path of this program, as the hook and the agents must spell it.
	Self string
	// Checkout is the root of the dotfiles checkout this program was built from.
	Checkout string
	// Platform is runtime.GOOS, as a value the core can read.
	Platform string
	// Out and Err are where answers and notices go.
	Out, Err io.Writer
}
