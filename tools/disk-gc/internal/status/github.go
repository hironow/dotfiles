package status

import "strings"

// Seen is one runner as the server lists it.
type Seen struct {
	Name   string
	Status string
	Busy   bool
}

// Local is one runner of this machine, as the leg above it found it.
type Local struct {
	// Name and URL are what the .runner file of the install says.
	Name, URL string
	// Up says that the leg saw the runner running on this machine.
	Up bool
	// Restart is what a reader does when the server disagrees.
	Restart string
}

// Scope is the part of the URL of a runner that owns it.
func Scope(url string) string {
	path := strings.TrimPrefix(strings.TrimPrefix(url, "https://github.com/"), "http://github.com/")
	return strings.TrimSuffix(path, "/")
}

// Endpoint is the listing to ask for a scope. An organization and a repository
// have one each, and the path carries no leading slash: Git Bash would read
// that as a folder of its own install.
func Endpoint(url string) string {
	scope := Scope(url)
	if strings.Contains(scope, "/") {
		return "repos/" + scope + "/actions/runners"
	}
	return "orgs/" + scope + "/actions/runners"
}

// Service is the name of the service that a runner of Windows registers. It
// keeps the name as it is, spaces and all.
func Service(name, url string) string {
	return "actions.runner." + strings.ReplaceAll(Scope(url), "/", "-") + "." + name
}

// Unit is the name of the service that a runner of a Linux machine registers.
// A slash of the scope becomes a dash, and a space of the name an underscore,
// the way the runner writes it itself.
func Unit(name, url string) string {
	return "actions.runner." + strings.ReplaceAll(Scope(url), "/", "-") + "." +
		strings.ReplaceAll(name, " ", "_") + ".service"
}

// Verdict judges one local runner against the listing of its scope. Only the
// whole name counts: an agent name carries spaces, and a part of one would
// read the state of another machine.
func (l Local) Verdict(listing []Seen) Line {
	for _, seen := range listing {
		if seen.Name != l.Name {
			continue
		}
		if seen.Status != "online" {
			return l.offline()
		}
		if seen.Busy {
			return good("%s: online (busy)", l.Name)
		}
		return good("%s: online", l.Name)
	}
	return broken("%s: not in the runner list of GitHub — the registration was deleted on the server (it deletes one that stays offline); register it again: config.cmd remove and a fresh token", l.Name)
}

// offline: when the machine says that the runner runs, the server lost the
// session while the processes live on. The runner usually ends that itself
// when it gives up on the job.
func (l Local) offline() Line {
	if !l.Up {
		return note("%s: offline on GitHub (the leg above already carries the alarm and its fix)", l.Name)
	}
	return broken("%s: offline on GitHub while the runner of this machine is up — a lost session. Wait about 5 minutes; if it stays offline: %s", l.Name, l.Restart)
}

// Unchecked says that the server could not be asked. The report only reads, so
// this is never an error.
func Unchecked(scope string) Line {
	return doubt("the view of GitHub is unchecked for '%s' (the API answered with an error; if it was 403: gh auth refresh -h github.com -s admin:org)", scope)
}

// NoGh says that the program that asks the server is not installed.
func NoGh() Line { return doubt("the view of GitHub is unchecked (gh is not installed)") }

// NoLocal says that this machine holds no runner to ask about.
func NoLocal() Line { return note("no runner of this machine has an identity") }
