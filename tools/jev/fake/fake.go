// Package fake is a small working version of every port the jev command uses,
// kept in memory. Tests and local runs use it, so nothing reaches a real
// service, a real file or a real network by accident.
package fake

import (
	"errors"
	"fmt"
	gopath "path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hironow/dotfiles/tools/jev/internal/effort"
	"github.com/hironow/dotfiles/tools/jev/internal/keyfile"
	"github.com/hironow/dotfiles/tools/jev/internal/piagent"
	"github.com/hironow/dotfiles/tools/jev/internal/port"
	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

// Every fake answers a real port.
var (
	_ port.Oracle       = (*Oracle)(nil)
	_ port.FileAccess   = (*Files)(nil)
	_ port.Host         = (*Host)(nil)
	_ port.ProxyHost    = (*Proxy)(nil)
	_ port.StartedProxy = (*Started)(nil)
	_ port.Browser      = (*Browser)(nil)
	_ port.Clock        = (*Clock)(nil)
)

// ErrMissing is what every port answers for a path that is not there.
var ErrMissing = errors.New("fake: no such file")

// Oracle answers with what it was given, or with its error.
type Oracle struct {
	// Answers is what Jev says about every task.
	Answers effort.Answers
	// Err, when set, is the failure instead of an answer.
	Err error
	// Asked is every request made, in order.
	Asked []effort.Request
	// Keys is the key each request carried, so a test can prove the key is
	// sent to Jev and to nobody else.
	Keys []string
}

func (o *Oracle) Ask(request effort.Request, key string) (effort.Answers, error) {
	o.Asked = append(o.Asked, request)
	o.Keys = append(o.Keys, key)
	if o.Err != nil {
		return effort.Answers{}, o.Err
	}
	return o.Answers, nil
}

// Files is a file system in memory. A path is stored as it is given, with
// separators made uniform, so a test may write either kind.
type Files struct {
	// Text is the contents of every regular file.
	Text map[string]string
	// Links maps a link's path to the target stored in it.
	Links map[string]string
	// Dirs are the directories that exist on their own.
	Dirs map[string]bool
	// Secret says which files only the owner may read.
	Secret map[string]bool
	// Owner and Access answer the Windows permission question.
	Owner  map[string]string
	Access map[string]keyfile.DACL
	// User is who this machine's tests run as.
	User string
	// Deny makes every call about a path fail, so a test can prove that a
	// failure is survived.
	Deny map[string]bool
	// Temp counts the scratch directories handed out.
	Temp int
	// Removed is every scratch directory that was cleaned up.
	Removed []string
}

// NewFiles is an empty file system.
func NewFiles() *Files {
	return &Files{
		Text: map[string]string{}, Links: map[string]string{}, Dirs: map[string]bool{},
		Secret: map[string]bool{}, Owner: map[string]string{},
		Access: map[string]keyfile.DACL{}, Deny: map[string]bool{}, User: "owner",
	}
}

func key(path string) string { return filepath.ToSlash(filepath.Clean(path)) }

// Put writes a file and every directory above it.
func (f *Files) Put(path, contents string) {
	f.Text[key(path)] = contents
	f.dirsOf(key(path))
}

// dirsOf remembers every directory above a path. The paths are stored with
// forward slashes, so they are walked with the slash-only Dir.
func (f *Files) dirsOf(stored string) {
	for dir := gopath.Dir(stored); dir != "." && dir != "/" && dir != ""; dir = gopath.Dir(dir) {
		f.Dirs[dir] = true
	}
}

// Link stores a link to a target.
func (f *Files) Link(source, destination string) error {
	if f.Deny[key(destination)] {
		return ErrMissing
	}
	f.Links[key(destination)] = key(source)
	f.dirsOf(key(destination))
	return nil
}

func (f *Files) Copy(source, destination string) error {
	text, err := f.Read(source)
	if err != nil {
		return err
	}
	return f.Write(destination, text)
}

// Refuse makes every call about a path fail, so a test can prove that the
// failure is survived.
func (f *Files) Refuse(path string) { f.Deny[key(path)] = true }

func (f *Files) IsFile(path string) bool {
	_, found := f.Text[key(path)]
	return found
}

func (f *Files) IsDir(path string) bool { return f.Dirs[key(path)] }

func (f *Files) MkdirAll(path string) error {
	f.Dirs[key(path)] = true
	f.dirsOf(key(path))
	return nil
}

func (f *Files) Read(path string) (string, error) {
	if f.Deny[key(path)] {
		return "", ErrMissing
	}
	text, found := f.Text[key(path)]
	if !found {
		return "", fmt.Errorf("%w: %s", ErrMissing, path)
	}
	return text, nil
}

func (f *Files) Private(path string) (bool, error) {
	if f.Deny[key(path)] {
		return false, ErrMissing
	}
	if !f.IsFile(path) {
		return false, fmt.Errorf("%w: %s", ErrMissing, path)
	}
	return f.Secret[key(path)], nil
}

func (f *Files) ACL(path string) (string, string, keyfile.DACL, error) {
	if f.Deny[key(path)] {
		return "", "", keyfile.DACL{}, ErrMissing
	}
	return f.User, f.Owner[key(path)], f.Access[key(path)], nil
}

func (f *Files) Placed(destination, source string) (piagent.Placed, error) {
	if f.Deny[key(destination)] {
		return piagent.Placed{}, ErrMissing
	}
	if target, found := f.Links[key(destination)]; found {
		return piagent.Placed{Link: true, LinkToSource: target == key(source), LinkTarget: target}, nil
	}
	text, found := f.Text[key(destination)]
	if !found {
		return piagent.Placed{}, nil
	}
	return piagent.Placed{File: true, Text: text}, nil
}

func (f *Files) Write(path, contents string) error {
	if f.Deny[key(path)] {
		return ErrMissing
	}
	f.Put(path, contents)
	return nil
}

func (f *Files) Append(path, text string) error {
	if f.Deny[key(path)] {
		return ErrMissing
	}
	f.Put(path, f.Text[key(path)]+text)
	return nil
}

func (f *Files) Remove(path string) error {
	if f.Deny[key(path)] {
		return ErrMissing
	}
	delete(f.Text, key(path))
	delete(f.Links, key(path))
	return nil
}

// List names everything directly inside a directory, sorted.
func (f *Files) List(dir string) ([]string, error) {
	if f.Deny[key(dir)] {
		return nil, ErrMissing
	}
	prefix := key(dir) + "/"
	seen := map[string]bool{}
	for _, set := range []map[string]string{f.Text, f.Links} {
		for path := range set {
			if rest, ok := strings.CutPrefix(path, prefix); ok && !strings.Contains(rest, "/") {
				seen[rest] = true
			}
		}
	}
	for path := range f.Dirs {
		if rest, ok := strings.CutPrefix(path, prefix); ok && !strings.Contains(rest, "/") {
			seen[rest] = true
		}
	}
	if len(seen) == 0 && !f.Dirs[key(dir)] {
		return nil, fmt.Errorf("%w: %s", ErrMissing, dir)
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func (f *Files) TempDir(prefix string) (string, func(), error) {
	f.Temp++
	dir := fmt.Sprintf("/tmp/%s-%d", prefix, f.Temp)
	f.Dirs[dir] = true
	return dir, func() { f.Removed = append(f.Removed, dir) }, nil
}

// Call is one program a test let run.
type Call struct {
	Command []string
	Env     map[string]string
	Stdin   string
	Dir     string
	Timeout time.Duration
}

// Host runs nothing: it answers from a script and records what was asked.
type Host struct {
	// Found are the programs on this machine's PATH, name to path.
	Found map[string]string
	// Results answers by the program's name; Default answers the rest.
	Results map[string]Result
	Default Result
	// Calls is every program that was run, in order.
	Calls []Call
	// Replaced is the program the launch handed over to, if any.
	Replaced *Call
	// ReplaceCode is what the host says that program ended with.
	ReplaceCode int
	// ReplaceErr, when set, is the failure to start it.
	ReplaceErr error
}

// Result is a finished program, as the fake tells it.
type Result struct {
	Code   int
	Stdout string
	Stderr string
	Err    error
}

// NewHost is a machine with nothing installed.
func NewHost() *Host {
	return &Host{Found: map[string]string{}, Results: map[string]Result{}}
}

// Install puts a program on PATH.
func (h *Host) Install(name, path string) *Host {
	h.Found[name] = path
	return h
}

// Says scripts what one program leaves behind.
func (h *Host) Says(name string, result Result) *Host {
	h.Results[name] = result
	return h
}

func (h *Host) Look(name string) (string, bool) {
	path, found := h.Found[name]
	return path, found
}

func (h *Host) Run(command []string, env map[string]string, stdin string, timeout time.Duration) (port.Result, error) {
	return h.RunIn("", command, env, stdin, timeout)
}

func (h *Host) RunIn(dir string, command []string, env map[string]string, stdin string, timeout time.Duration) (port.Result, error) {
	h.Calls = append(h.Calls, Call{Command: command, Env: env, Stdin: stdin, Dir: dir, Timeout: timeout})
	result := h.Default
	if scripted, found := h.Results[name(command[0])]; found {
		result = scripted
	}
	return port.Result{Code: result.Code, Stdout: result.Stdout, Stderr: result.Stderr}, result.Err
}

func (h *Host) Replace(command []string, env map[string]string) (int, error) {
	h.Replaced = &Call{Command: command, Env: env}
	return h.ReplaceCode, h.ReplaceErr
}

// name is the program itself, without its directory or its .exe.
func name(path string) string {
	base := filepath.Base(filepath.ToSlash(path))
	return strings.TrimSuffix(base, ".exe")
}

// Proxy is a headroom proxy that never runs.
type Proxy struct {
	// Busy says another launch holds the lock. OnLock, when set, is what that
	// launch did before it let the lock go.
	Busy   bool
	OnLock func()
	// Records is the record at each path.
	Records map[string][]byte
	// Port is the free port handed out, and PortErr the failure instead.
	Port    int
	PortErr error
	// WriteErr, when set, is the failure to write a record.
	WriteErr error
	// Healthy is the port a proxy answers on.
	Healthy int
	// HealthyAfter is how many probes must pass before Healthy answers, so a
	// test can let a proxy come up while a launch waits for it.
	HealthyAfter int
	// Probes counts every /health call, and Asked holds the port of each.
	Probes int
	Asked  []int
	// Started is the proxy this launch started, if any, and RecordAtStart what
	// each record held at that moment.
	Started       *Call
	RecordAtStart map[string]string
	// StartErr, when set, is the failure to start it.
	StartErr error
	// Running is what the started proxy does.
	Running *Started
	// Released says the lock was released.
	Released bool
}

// NewProxy is a machine with no proxy and no record.
func NewProxy() *Proxy {
	return &Proxy{Records: map[string][]byte{}, Port: 4000, Running: &Started{Live: true}}
}

func (p *Proxy) Lock(string) (func(), bool) {
	if p.Busy {
		return func() {}, false
	}
	if p.OnLock != nil {
		p.OnLock()
	}
	return func() { p.Released = true }, true
}

func (p *Proxy) ReadRecord(path string) []byte { return p.Records[key(path)] }

func (p *Proxy) WriteRecord(path string, data []byte) error {
	if p.WriteErr != nil {
		return p.WriteErr
	}
	p.Records[key(path)] = data
	return nil
}

func (p *Proxy) FreePort() (int, error) { return p.Port, p.PortErr }

// Start records the proxy a launch started, and never starts one.
func (p *Proxy) Start(command []string, env map[string]string, logPath string) (port.StartedProxy, error) {
	p.Started = &Call{Command: command, Env: env, Dir: logPath}
	p.RecordAtStart = map[string]string{}
	for path, record := range p.Records {
		p.RecordAtStart[path] = string(record)
	}
	if p.StartErr != nil {
		return nil, p.StartErr
	}
	return p.Running, nil
}

func (p *Proxy) Health(port int) proxy.Health {
	p.Probes++
	p.Asked = append(p.Asked, port)
	if port != 0 && port == p.Healthy && p.Probes > p.HealthyAfter {
		return proxy.Health{Service: proxy.Service, Ready: true}
	}
	return proxy.Health{}
}

// Started is a proxy this launch started.
type Started struct {
	// Live says the process is still there.
	Live bool
	// Stopped and Let say what the launch did with it.
	Stopped bool
	Let     bool
}

func (s *Started) Alive() bool { return s.Live }
func (s *Started) Stop()       { s.Stopped = true; s.Live = false }
func (s *Started) Release()    { s.Let = true }

// Browser remembers what it was asked to show.
type Browser struct{ Opened []string }

func (b *Browser) Open(url string) { b.Opened = append(b.Opened, url) }

// Clock is time that only moves when a test moves it.
type Clock struct {
	At time.Time
	// Slept is every wait, in order.
	Slept []time.Duration
}

func (c *Clock) Now() time.Time {
	if c.At.IsZero() {
		c.At = time.Unix(0, 0).UTC()
	}
	return c.At
}

func (c *Clock) Sleep(d time.Duration) {
	c.Slept = append(c.Slept, d)
	c.At = c.Now().Add(d)
}
