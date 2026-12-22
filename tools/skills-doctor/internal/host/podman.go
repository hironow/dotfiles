package host

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"slices"
	"strings"

	"github.com/goccy/go-json"
	"github.com/hironow/dotfiles/tools/skills-doctor/internal/skills"
)

// Podman reads the virtual machines of the podman command.
type Podman struct{}

// List returns every machine, running or not.
func (Podman) List(ctx context.Context) ([]Machine, error) {
	out, err := output(exec.CommandContext(ctx, "podman", "machine", "list", "--format", "json"))
	if err != nil {
		return nil, err
	}
	return parseMachines([]byte(out))
}

func parseMachines(data []byte) ([]Machine, error) {
	var out []Machine
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("podman machine list: %w", err)
	}
	return out, nil
}

// Skills reads the skills on the disk of a running machine: its own, and those
// in the layers and volumes of its containers and images.
func (p Podman) Skills(name string) SkillFiles { return machineSkills{p, name} }

// sendSkills runs on the machine. It writes a tar of every skill folder and
// every lock file to its standard output, and nothing to the disk. tar ends
// with 1 when a file changed while it was read. That file, what find and tar
// could not read, and how find ended are on the standard error, for
// unreadBySender.
//
// The assignment in front is a guard. When the machine no longer exists,
// `podman machine ssh <name> <command>` runs "<name> <command>" on the default
// machine: the assignment is then an argument of <name>, and the test fails.
const sendSkills = `guard=on && [ "$guard" = on ] && sudo -n sh -c '` +
	`export LC_ALL=C; { find /etc /home /opt /root /srv /usr /var -xdev \( -iname SKILL.md -printf "%h\0" -o \( -name ` + skills.GlobalLock + ` -o -name ` + skills.ProjectLock + ` \) -print0 \); echo "find: exit $?" >&2; }` +
	` | tar --create --file=- --exclude=.git --hard-dereference --ignore-failed-read --null --files-from=-; test $? -le 1'`

type machineSkills struct {
	podman Podman
	name   string
}

func (m machineSkills) Each(ctx context.Context, visit func(File)) ([]Unread, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()                                                                  // ends the command when the stream cannot be read to its end
	cmd := exec.CommandContext(ctx, "podman", "machine", "ssh", m.name, sendSkills) //nolint:gosec // G204: a fixed script; the name comes from podman machine list.
	var problem bytes.Buffer
	cmd.Stderr = &problem
	stream, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("podman: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("podman: %w", err)
	}
	unread, readErr := TarStream(stream).Each(ctx, visit)
	if readErr != nil {
		cancel()
	}
	if err := cmd.Wait(); err != nil && readErr == nil {
		return unread, errors.New("podman: " + reason(problem.String(), err))
	}
	if readErr != nil {
		return unread, readErr
	}
	unsent, err := unreadBySender(problem.String())
	if err != nil {
		return unread, err
	}
	return append(unread, unsent...), m.stillThere(ctx)
}

// unreadBySender returns what find and tar say they could not read. A line it
// does not know counts too: it may be about a file that is missing here. A
// folder that find does not find holds nothing.
func unreadBySender(stderr string) ([]Unread, error) {
	var out []Unread
	finished := false
	for line := range strings.Lines(stderr) {
		program, said, _ := strings.Cut(strings.TrimSpace(line), ": ")
		switch {
		case strings.HasSuffix(said, ": socket ignored"), strings.HasPrefix(said, "Removing leading "):
		case program == "find" && strings.HasSuffix(said, "No such file or directory"):
		case program == "find" && strings.HasPrefix(said, "exit "):
			finished = said == "exit 0" || said == "exit 1" // 1: it could not read everything, and named what
		case program == "find":
			name, reason, _ := strings.Cut(strings.TrimPrefix(said, "'"), "': ")
			out = append(out, Unread{name, reason, false})
		case program == "tar":
			name, reason, _ := strings.Cut(said, ": ")
			out = append(out, Unread{name, strings.TrimPrefix(reason, "Warning: "), true})
		}
	}
	if !finished {
		return out, errors.New("the search for skills did not run to its end")
	}
	return out, nil
}

// stillThere is the second guard: a machine that is gone after the scan may
// have been gone before it, and then the default machine answered.
func (m machineSkills) stillThere(ctx context.Context) error {
	all, err := m.podman.List(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(all, Machine{Name: m.name, Running: true}) {
		return errors.New("the machine stopped or was removed during the scan")
	}
	return nil
}

// TarStream reads skills from a tar archive of skill folders and lock files.
// It can be read once.
func TarStream(r io.Reader) SkillFiles { return tarStream{r} }

type tarStream struct{ r io.Reader }

func (t tarStream) Each(ctx context.Context, visit func(File)) ([]Unread, error) {
	var unread []Unread
	var links []string
	leadsTo := map[string]string{}
	folders := map[string]bool{}
	read := map[string][]byte{} // for the links that lead to them
	room := maxKept
	for archive := tar.NewReader(t.r); ; {
		if err := ctx.Err(); err != nil {
			return unread, err
		}
		h, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return unread, fmt.Errorf("tar stream: %w", err)
		}
		name := path.Join("/", h.Name) //nolint:gosec // G305: the name is only reported; nothing is extracted to a disk.
		_, twice := read[name]         // a nested skill comes with its parent and alone
		if twice || folders[name] || leadsTo[name] != "" || strings.Contains(name, "/.git/") {
			continue
		}
		switch h.Typeflag {
		case tar.TypeDir:
			folders[name] = true
		case tar.TypeSymlink, tar.TypeLink:
			links = append(links, name)
			leadsTo[name] = h.Linkname
			if h.Typeflag == tar.TypeLink {
				leadsTo[name] = "/" + h.Linkname // counts from the root of the archive
			}
		case tar.TypeChar, tar.TypeBlock, tar.TypeFifo: // nothing to read
		case tar.TypeReg:
			read[name] = nil
			if h.Size > maxFile {
				unread = append(unread, Unread{name, tooLarge, true})
				continue
			}
			data, err := io.ReadAll(archive)
			if err != nil {
				return unread, fmt.Errorf("tar stream: %w", err)
			}
			visit(File{Path: name, Data: data})
			if len(data) <= room {
				read[name], room = data, room-len(data)
			}
		default:
			unread = append(unread, Unread{name, fmt.Sprintf("an entry of the unknown type %q", h.Typeflag), true})
		}
	}
	for _, name := range links {
		target := linkEnd(name, leadsTo, folders)
		switch data := read[target]; {
		case folders[target]: // its files came under their own names
		case data != nil:
			visit(File{Path: name, Data: data})
		default:
			unread = append(unread, Unread{name, "a link to " + leadsTo[name] + ", which was not read with the skill", true})
		}
	}
	return unread, nil
}

// linkEnd returns where the link called name ends, or "" when the archive does
// not say: the links lead in a circle, or a path goes up again from a folder
// that is not in the archive and can be a link itself.
func linkEnd(name string, leadsTo map[string]string, folders map[string]bool) string {
	done, sure := "/", true
	rest := strings.Split(name, "/")
	for links := 0; len(rest) > 0; {
		part := rest[0]
		rest = rest[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if !sure && !folders[done] {
				return ""
			}
			done, sure = path.Dir(done), true
			continue
		}
		next := path.Join(done, part)
		target, isLink := leadsTo[next]
		if !isLink {
			done, sure = next, false
			continue
		}
		if links++; links > maxLinks {
			return ""
		}
		if path.IsAbs(target) {
			done, sure = "/", true
		}
		rest = append(strings.Split(target, "/"), rest...)
	}
	return done
}
