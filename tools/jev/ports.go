package main

import (
	"io"

	"github.com/hironow/dotfiles/tools/jev/internal/port"
)

// The doors this command has to the world outside it. Every one of them lives
// in package port, so that package fake can answer them without importing the
// command.
type (
	Oracle       = port.Oracle
	FileAccess   = port.FileAccess
	Result       = port.Result
	Host         = port.Host
	StartedProxy = port.StartedProxy
	ProxyHost    = port.ProxyHost
	Browser      = port.Browser
	Clock        = port.Clock
)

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
