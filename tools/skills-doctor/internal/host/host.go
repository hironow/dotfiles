// Package host holds the ports through which skills-doctor reads a machine,
// and their adapters. No port can write to what it reads.
package host

import "context"

// File is one file that was read. Path is a slash path.
type File struct {
	Path string
	Data []byte
}

// Unread is a file or a folder that could not be read. InSkill says that it is
// part of a skill or a record of where skills are, and not a folder that only
// might hold one.
type Unread struct {
	Path    string
	Reason  string
	InSkill bool
}

// SkillFiles reads the files of the skills on one machine.
type SkillFiles interface {
	// Each calls visit once for every file of every skill, and for every lock
	// file of the skills CLI. visit may be called from several goroutines at
	// once. After an error the visits are
	// incomplete.
	Each(ctx context.Context, visit func(File)) (unread []Unread, err error)
}

// Published lists what a repository ever published.
type Published interface {
	// Objects returns the git object ids in the whole history of owner/name.
	Objects(ctx context.Context, repo string) (map[string]bool, error)
}

// Machine is one Podman virtual machine.
type Machine struct {
	Name    string
	Running bool
}

// Machines are the Podman virtual machines of this computer. It cannot start,
// stop or change one.
type Machines interface {
	List(ctx context.Context) ([]Machine, error)
	Skills(name string) SkillFiles
}

// maxFile is the largest file that is read; a larger one is reported unread.
const (
	maxFile  = 64 << 20
	tooLarge = "larger than 64 MiB"
	maxKept  = 256 << 20 // how much of a tar stream is kept for the links in it
)
