// Package port holds the interfaces through which doctor reaches this
// machine. The core packages take values and return lines; the shell
// (main.go and cmd/*/main.go) reads through these ports and writes what the
// core decided.
//
// Each port is named for its purpose, not for the technology behind it, and
// each has a working in-memory version in the fake package, which the tests
// and a local run use by default.
package port

import "context"

// Commands finds the tools of this machine and runs them.
type Commands interface {
	// Look reports the full path of a tool on PATH. The error says why it
	// was not found, so a checker never has to guess between "missing" and
	// "could not look".
	Look(name string) (string, error)
	// Run runs a tool and returns what it printed on stdout and stderr
	// together with its exit code. A tool that could not start returns an
	// error; a tool that ran and failed does not.
	Run(ctx context.Context, name string, args ...string) (Output, error)
}

// Output is one finished run of a tool.
type Output struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// Combined is what doctor reads from a child: a child writes its findings to
// stdout, but a crash often lands on stderr.
func (o Output) Combined() string {
	if o.Stderr == "" {
		return o.Stdout
	}
	if o.Stdout == "" {
		return o.Stderr
	}
	return o.Stdout + "\n" + o.Stderr
}

// Files reads this machine's files. doctor never writes through it.
type Files interface {
	ReadFile(path string) ([]byte, error)
	// ListDir returns the names directly under a directory, sorted.
	ListDir(path string) ([]string, error)
	// Stat says what is at a path: whether it exists, and whether it is a
	// directory. A path that cannot be read returns an error.
	Stat(path string) (FileInfo, error)
	// Target is where a path leads after every link on the way.
	Target(path string) (string, error)
}

// Removal takes away what a prune was asked to. No check holds it.
type Removal interface {
	// Remove removes a file, a link or a whole folder. It never follows a
	// link, and a path where nothing stands is no error.
	Remove(path string) error
	// RemoveEmpty removes a folder only when nothing is in it.
	RemoveEmpty(path string) error
}

// FileInfo is the little doctor needs to know about a path.
type FileInfo struct {
	Exists bool
	IsDir  bool
	// Executable says whether this is a file doctor may start. On Windows
	// the mode bits say nothing, so an existing file counts.
	Executable bool
	Size       int64
}

// PersistedEnv reads the environment variables Windows keeps in the registry.
// They outlive this process, so a PATH that looks right in this shell can
// still be wrong for the next program the operator starts.
type PersistedEnv interface {
	// Get reads one variable of one scope. The second result is false when
	// the variable is not set there.
	Get(scope Scope, name string) (string, bool, error)
}

// Scope is where Windows keeps a persisted variable.
type Scope int

const (
	// User is HKCU\Environment.
	User Scope = iota
	// Machine is the system-wide environment of HKLM.
	Machine
)

func (s Scope) String() string {
	if s == Machine {
		return "Machine"
	}
	return "User"
}
