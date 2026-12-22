package host

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/hironow/dotfiles/tools/skills-doctor/internal/skills"
)

// Disk reads the skills under Roots on this machine. A root may also be a lock
// file. A root that does not exist holds nothing. Neither a root nor a link in
// one is followed to Home or to another folder that is too wide to walk.
type Disk struct {
	Roots []string
	Home  string
}

// Each walks every root in parallel, and the folders that links in them lead
// to. Each real folder is read once.
func (d Disk) Each(ctx context.Context, visit func(File)) ([]Unread, error) {
	w := &walk{ctx: ctx, visit: visit, home: d.Home, seen: map[string]bool{}, free: make(chan struct{}, 4*runtime.GOMAXPROCS(0))}
	for _, root := range d.Roots {
		real, isDir, err := w.resolve(root)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			w.skip(root, err, false)
		case isDir:
			w.do(func() { w.dir(real, false) })
		case skills.IsLock(filepath.ToSlash(root)):
			w.do(func() { w.file(root) })
		}
	}
	w.wait.Wait()
	slices.SortFunc(w.unread, func(a, b Unread) int { return strings.Compare(a.Path, b.Path) })
	return w.unread, ctx.Err()
}

type walk struct {
	ctx   context.Context //nolint:containedctx // one walk, one call of Each.
	visit func(File)
	home  string
	wait  sync.WaitGroup
	free  chan struct{}

	mu     sync.Mutex
	seen   map[string]bool
	unread []Unread
}

// do runs f on a goroutine of its own while there is room, else right here, so
// a deep tree can neither start too many goroutines nor block on them.
func (w *walk) do(f func()) {
	select {
	case w.free <- struct{}{}:
		w.wait.Go(func() {
			defer func() { <-w.free }()
			f()
		})
	default:
		f()
	}
}

func (w *walk) skip(name string, reason error, inSkill bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.unread = append(w.unread, Unread{filepath.ToSlash(name), cause(reason), inSkill})
}

// cause is the reason in err without the path, which the finding names itself.
func cause(err error) string {
	if pathError, ok := errors.AsType[*fs.PathError](err); ok {
		err = pathError.Err
	}
	return err.Error()
}

// first says whether this is the first visit of a real path.
func (w *walk) first(name string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.seen[name] {
		return false
	}
	w.seen[name] = true
	return true
}

func (w *walk) dir(name string, insideSkill bool) {
	if w.ctx.Err() != nil {
		return
	}
	entries, err := os.ReadDir(name)
	if err != nil {
		if insideSkill || !errors.Is(err, fs.ErrNotExist) {
			w.skip(name, err, insideSkill)
		}
		return
	}
	insideSkill = insideSkill || slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return !e.IsDir() && skills.IsSkillFile(e.Name()) })
	// A project's folder can be walked for itself and, from a link, as a skill:
	// the second walk reads more, so the two count as different visits.
	if !w.first(fmt.Sprintf("%s\x00%t", name, insideSkill)) {
		return
	}
	for _, e := range entries {
		child := filepath.Join(name, e.Name())
		switch {
		case e.IsDir():
			if skills.Enters(e.Name(), insideSkill) {
				w.do(func() { w.dir(child, insideSkill) })
			}
		case e.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0:
			w.link(child, insideSkill)
		case e.Type().IsRegular() && (insideSkill || skills.IsLock(e.Name())):
			w.do(func() { w.file(child) })
		}
	}
}

// link reads what a link leads to. A folder outside a skill can be a skill, a
// folder of skills or an agent's whole folder, so it is walked as a root is. A
// link to a folder in a skill is also a file of that skill, one that holds its
// target, as in git.
func (w *walk) link(name string, insideSkill bool) {
	if !skills.Enters(filepath.Base(name), insideSkill) {
		return
	}
	real, isDir, err := w.resolve(name)
	switch {
	case errors.Is(err, fs.ErrNotExist): // a link to nothing holds nothing
	case err != nil:
		w.skip(name, err, insideSkill)
	case !isDir:
		if insideSkill || skills.IsLock(filepath.Base(name)) {
			w.do(func() { w.file(name) })
		}
	case insideSkill && !isSkill(real):
		w.skip(name, errors.New("a link to a folder outside the skill"), true)
	default:
		if target, err := os.Readlink(name); err == nil && insideSkill && w.first(name) {
			w.visit(File{Path: filepath.ToSlash(name), Data: []byte(filepath.ToSlash(target))})
		}
		w.do(func() { w.dir(real, insideSkill) })
	}
}

func isSkill(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, "SKILL.md")) // the walk of dir follows it when it is a link
	return err == nil
}

// resolve returns the real path of name, and an error when it is not to be
// walked or read.
func (w *walk) resolve(name string) (real string, isDir bool, err error) {
	real, err = Real(name)
	if err != nil {
		return "", false, err
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", false, fmt.Errorf("follow a link: %w", err)
	}
	if info.IsDir() && skills.TooWide(real, w.home) {
		return "", true, ErrTooWide
	}
	if !info.IsDir() && info.Mode().Type()&^fs.ModeIrregular != 0 {
		return "", false, fs.ErrNotExist // a socket or a device has no content to read
	}
	return real, info.IsDir(), nil
}

func (w *walk) file(name string) {
	if w.ctx.Err() != nil || !w.first(name) {
		return
	}
	info, err := os.Stat(name)
	if err != nil {
		w.skip(name, err, true)
		return
	}
	if info.Size() > maxFile {
		w.skip(name, errors.New(tooLarge), true)
		return
	}
	data, err := os.ReadFile(name) //nolint:gosec // G304: reading the files of installed skills is the job.
	if err != nil {
		w.skip(name, err, true)
		return
	}
	w.visit(File{Path: filepath.ToSlash(name), Data: data})
}

// AgentHomes returns the folders of home that belong to an agent or an editor:
// ~/.x, ~/.config/x and ~/.local/share/x with a skills, plugins or extensions
// folder in them or one level below. home must be a real path.
func AgentHomes(home string) (found []string, unread []Unread) {
	missed := func(name string, err error) {
		if !errors.Is(err, fs.ErrNotExist) {
			unread = append(unread, Unread{filepath.ToSlash(name), cause(err), false})
		}
	}
	// open returns the real path of a folder and what is in it.
	open := func(dir string) (string, []fs.DirEntry) {
		real, err := Real(dir)
		if err == nil && dir != home && skills.TooWide(real, home) {
			err = ErrTooWide
		}
		if err != nil {
			missed(dir, err)
			return "", nil
		}
		if info, err := os.Stat(real); err == nil && !info.IsDir() {
			return "", nil
		}
		entries, err := os.ReadDir(real)
		if err != nil {
			missed(dir, err)
		}
		return real, entries
	}
	consider := func(dir string) {
		if real, entries := open(dir); holdsSkills(real, entries, home, missed) {
			found = append(found, real)
		}
	}

	_, entries := open(home)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") && e.Name() != ".config" && e.Name() != ".local" {
			consider(filepath.Join(home, e.Name()))
		}
	}
	for _, base := range []string{filepath.Join(home, ".config"), filepath.Join(home, ".local", "share")} {
		real, entries := open(base)
		for _, e := range entries {
			consider(filepath.Join(real, e.Name()))
		}
	}
	return found, unread
}

// holdsSkills says whether dir has a folder for skills in it or one level
// below. When it finds none, it passes on what it could not look into.
func holdsSkills(dir string, entries []fs.DirEntry, home string, missed func(string, error)) bool {
	kinds := []string{"skills", "plugins", "extensions"}
	if slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return slices.Contains(kinds, e.Name()) }) {
		return true
	}
	closed := map[string]error{}
	for _, e := range entries {
		if e.Type().IsRegular() {
			continue
		}
		child := filepath.Join(dir, e.Name())
		if !e.IsDir() {
			real, err := Real(child)
			if err == nil && skills.TooWide(real, home) {
				err = ErrTooWide
			}
			if err != nil {
				closed[child] = err
				continue
			}
			child = real
		}
		for _, kind := range kinds {
			_, err := os.Lstat(filepath.Join(child, kind))
			if err == nil {
				return true
			}
			if errors.Is(err, fs.ErrPermission) {
				closed[child] = err
			}
		}
	}
	for _, child := range slices.Sorted(maps.Keys(closed)) {
		missed(child, closed[child])
	}
	return false
}
