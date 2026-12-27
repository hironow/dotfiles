// Package fake holds a small working in-memory version of every port, so a
// test and a local run never touch this machine. A real adapter needs
// explicit configuration; nothing reaches a real tool by accident.
package fake

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/hironow/dotfiles/tools/doctor/port"
)

// Reply is what an installed tool says when it is run.
type Reply struct {
	Stdout   string
	Stderr   string
	ExitCode int
	// StartErr makes the tool fail to start, as a missing permission or a
	// broken binary would.
	StartErr error
	// Hangs makes the tool never answer: only the end of its time stops it.
	Hangs bool
}

// Call is one run that happened.
type Call struct {
	Name string
	Args []string
}

// Commands is an in-memory machine: only the tools put in are there.
type Commands struct {
	mu        sync.Mutex
	installed map[string]Reply
	// answers are the replies to one set of arguments.
	answers map[string]Reply
	calls   []Call
}

func NewCommands() *Commands {
	return &Commands{installed: map[string]Reply{}, answers: map[string]Reply{}}
}

// Install puts a tool on this machine's PATH with the answer it gives.
func (c *Commands) Install(name string, reply Reply) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.installed[name] = reply
}

// Answer gives an installed tool another answer to these arguments.
func (c *Commands) Answer(name string, args []string, reply Reply) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.answers[strings.Join(append([]string{name}, args...), " ")] = reply
}

func (c *Commands) Look(name string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.installed[name]; !ok {
		return "", fmt.Errorf("%s: not found on PATH", name)
	}
	return "/fake/bin/" + name, nil
}

func (c *Commands) Run(ctx context.Context, name string, args ...string) (port.Output, error) {
	reply, ok := c.reply(name, args)
	if !ok {
		return port.Output{}, fmt.Errorf("%s: not found on PATH", name)
	}
	if reply.Hangs {
		<-ctx.Done()
		return port.Output{}, fmt.Errorf("%s: %w", name, ctx.Err())
	}
	if reply.StartErr != nil {
		return port.Output{}, fmt.Errorf("%s: %w", name, reply.StartErr)
	}
	return port.Output{Stdout: reply.Stdout, Stderr: reply.Stderr, ExitCode: reply.ExitCode}, nil
}

// reply notes a run and finds what the tool says to it.
func (c *Commands) reply(name string, args []string) (Reply, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, Call{Name: name, Args: slices.Clone(args)})
	reply, ok := c.installed[name]
	if special, given := c.answers[strings.Join(append([]string{name}, args...), " ")]; ok && given {
		reply = special
	}
	return reply, ok
}

// Calls returns every run that happened, in order.
func (c *Commands) Calls() []Call {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.calls)
}

// Files is an in-memory tree. A directory exists when a file or a link under
// it does.
type Files struct {
	contents map[string]string
	links    map[string]string
	inUse    []string
}

// Put writes one file.
func (f *Files) Put(name, body string) { f.contents[clean(name)] = body }

func NewFiles(contents map[string]string) *Files {
	tree := make(map[string]string, len(contents))
	for name, body := range contents {
		tree[clean(name)] = body
	}
	return &Files{contents: tree, links: map[string]string{}}
}

// Link puts a link at a path. It is there as long as its target is.
func (f *Files) Link(name, target string) { f.links[clean(name)] = clean(target) }

// Use keeps a file open, as a running program does on Windows: it cannot be
// removed.
func (f *Files) Use(name string) { f.inUse = append(f.inUse, clean(name)) }

// follow is where a path leads after every link on the way. It gives up after
// as many links as filepath.EvalSymlinks does.
func (f *Files) follow(name string, walked int) (string, error) {
	if walked > 255 {
		return "", fmt.Errorf("%s: too many links", name)
	}
	tidy := clean(name)
	for link, target := range f.links {
		if below, through := strings.CutPrefix(tidy+"/", link+"/"); through {
			return f.follow(target+"/"+below, walked+1)
		}
	}
	return tidy, nil
}

// Target answers a path of Windows with the slashes that it came with.
func (f *Files) Target(name string) (string, error) {
	target, err := f.follow(name, 0)
	if ofWindows(name) {
		return strings.ReplaceAll(target, "/", `\`), err
	}
	return filepath.FromSlash(target), err
}

// place is where a path leads after every link on the way to its last name.
func (f *Files) place(name string) (string, error) {
	tidy := clean(name)
	folder, err := f.follow(path.Dir(tidy), 0)
	return path.Join(folder, path.Base(tidy)), err
}

func (f *Files) Remove(name string) error {
	folder, err := f.place(name)
	if err != nil {
		return err
	}
	delete(f.links, folder)
	for other := range f.contents {
		switch {
		case other != folder && !strings.HasPrefix(other, folder+"/"):
		case slices.Contains(f.inUse, other):
			err = fmt.Errorf("%s: in use", other)
		default:
			delete(f.contents, other)
		}
	}
	return err
}

func (f *Files) RemoveBelow(folder, name string) error {
	place, err := f.below(folder, name)
	if err != nil {
		return err
	}
	return f.Remove(place)
}

func (f *Files) RemoveEmptyBelow(folder, name string) error {
	place, err := f.below(folder, name)
	if err != nil {
		return err
	}
	if names, err := f.ListDir(place); err == nil {
		return fmt.Errorf("%s: holds %d name(s)", name, len(names))
	}
	if beside, _ := f.ListDir(path.Dir(place)); !slices.Contains(beside, path.Base(place)) {
		return fmt.Errorf("%s: %w", name, fs.ErrNotExist)
	}
	return f.Remove(place)
}

// below is the path of a name below a folder. It refuses every link on the
// way, which the port allows, so a test sees a caller that relies on one.
func (f *Files) below(folder, name string) (string, error) {
	root, err := f.follow(folder, 0)
	if err != nil {
		return "", err
	}
	if info, err := f.Stat(root); err != nil || !info.IsDir {
		return "", fmt.Errorf("%s: %w", folder, fs.ErrNotExist)
	}
	direct := path.Join(root, filepath.ToSlash(name))
	if place, err := f.place(direct); err != nil || place != direct || direct == root || !filepath.IsLocal(name) {
		return "", fmt.Errorf("%s: a link on the way, or not below %s", name, folder)
	}
	return direct, nil
}

// clean makes one name of the ways to write a path: Windows takes both
// slashes.
func clean(name string) string {
	if ofWindows(name) {
		name = strings.ReplaceAll(name, `\`, "/")
	}
	return path.Clean(filepath.ToSlash(name))
}

// ofWindows says whether a path starts at a drive and has backslashes. A test
// of Windows runs on Linux too, where filepath takes a backslash for a letter.
func ofWindows(name string) bool {
	return len(name) > 1 && name[1] == ':' && strings.Contains(name, `\`)
}

func (f *Files) ReadFile(name string) ([]byte, error) {
	body, ok := f.contents[clean(name)]
	if !ok {
		return nil, fmt.Errorf("%s: no such file", name)
	}
	return []byte(body), nil
}

func (f *Files) Stat(name string) (port.FileInfo, error) {
	tidy, err := f.follow(name, 0)
	if err != nil {
		return port.FileInfo{}, err
	}
	if body, ok := f.contents[tidy]; ok {
		return port.FileInfo{Exists: true, Executable: true, Size: int64(len(body))}, nil
	}
	prefix := tidy + "/"
	for other := range f.contents {
		if strings.HasPrefix(other, prefix) {
			return port.FileInfo{Exists: true, IsDir: true}, nil
		}
	}
	return port.FileInfo{}, nil
}

func (f *Files) ListDir(name string) ([]string, error) {
	prefix := clean(name) + "/"
	var names []string
	for _, other := range slices.Concat(slices.Collect(maps.Keys(f.contents)), slices.Collect(maps.Keys(f.links))) {
		rest, found := strings.CutPrefix(other, prefix)
		if !found {
			continue
		}
		entry, _, _ := strings.Cut(rest, "/")
		if !slices.Contains(names, entry) {
			names = append(names, entry)
		}
	}
	if names == nil {
		return nil, fmt.Errorf("%s: no such directory", name)
	}
	slices.Sort(names)
	return names, nil
}

func (f *Files) Glob(folder, pattern string) ([]string, error) {
	prefix := clean(folder) + "/"
	var names []string
	for other := range f.contents {
		name, below := strings.CutPrefix(other, prefix)
		matches, err := path.Match(pattern, name)
		if err != nil {
			return nil, err
		}
		if below && matches {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// PersistedEnv is the Windows registry's environment, in memory.
type PersistedEnv struct {
	values map[port.Scope]map[string]string
	closed map[port.Scope]error
}

func NewPersistedEnv() *PersistedEnv {
	return &PersistedEnv{
		values: map[port.Scope]map[string]string{port.User: {}, port.Machine: {}},
		closed: map[port.Scope]error{},
	}
}

// Set writes a variable of one scope, as the operator or an installer would.
func (e *PersistedEnv) Set(scope port.Scope, name, value string) {
	e.values[scope][name] = value
}

// Fail makes a scope unreadable.
func (e *PersistedEnv) Fail(scope port.Scope, err error) { e.closed[scope] = err }

func (e *PersistedEnv) Get(scope port.Scope, name string) (string, bool, error) {
	value, ok := e.values[scope][name]
	return value, ok, e.closed[scope]
}

// Terminal is the person's terminal in memory: it runs nothing.
type Terminal struct {
	// Do is what a command does on this machine, and its exit code. Without
	// it every command succeeds and does nothing.
	Do func(command []string) int
	// StartErr makes every command fail to start.
	StartErr error
	Commands [][]string
	Envs     [][]string
}

func (t *Terminal) Attach(_ context.Context, env []string, command ...string) (int, error) {
	t.Commands = append(t.Commands, slices.Clone(command))
	t.Envs = append(t.Envs, slices.Clone(env))
	if t.Do == nil || t.StartErr != nil {
		return 0, t.StartErr
	}
	return t.Do(command), nil
}
