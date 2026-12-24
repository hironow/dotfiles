package runner

import (
	"path"
	"strings"
	"time"
)

// windows is the name that Go gives this system.
const windows = "windows"

// bunLitter is how the setup of bun renames a program that it cannot
// overwrite, because a process of the user still holds it.
const bunLitter = ".stale-"

// InstallsAt names the places where a runner install can be. Windows has
// three fixed ones, Unix a pattern for each home.
func InstallsAt(goos, home string) []string {
	if goos != windows {
		return []string{"/home/*/actions-runner*", "/root/actions-runner*", "/opt/actions-runner*"}
	}
	return []string{path.Join(home, "actions-runner-win"), path.Join(home, "actions-runner"), "C:/actions-runner"}
}

// HasDistro says whether a machine of this system keeps a second runner in a
// WSL distro, which the sweep of this side starts as well.
func HasDistro(goos string) bool { return goos == windows }

// InstallMark is the file that the installer of the runner leaves, and that
// says that a folder is an install.
func InstallMark(goos string) string {
	if goos == windows {
		return "config.cmd"
	}
	return "config.sh"
}

// DiskPath is the disk whose free space the sweep reports. Windows has one per
// letter, and the runner lies in the home of its user.
func DiskPath(goos, home string) string {
	if goos == windows {
		return home
	}
	return "/"
}

// Scratch is the folder of the work folder that a job writes its temporary
// files in, or "" where the runner is told to use another one. The runner
// makes it again for each job, so what is left in it is of a job that is over.
func Scratch(goos string) string {
	if goos == windows {
		return "_temp"
	}
	return ""
}

// BunLitter is the folder where bun leaves a program that it renamed aside, or
// "" on a system where it overwrites the file instead.
func BunLitter(goos, home string) string {
	if goos == windows {
		return path.Join(home, ".bun", "bin")
	}
	return ""
}

// StaleBun picks the programs that bun renamed aside more than a day ago. A
// fresher one may still be held by the very process that it was renamed from.
func StaleBun(entries []Entry, now time.Time) []string {
	var stale []string
	for _, e := range entries {
		if e.Kind == File && strings.Contains(e.Name, bunLitter) && replacedLongAgo(e.Changed, now) {
			stale = append(stale, e.Name)
		}
	}
	return stale
}

// OldFolders picks the folders that nothing wrote in during the age.
func OldFolders(entries []Entry, now time.Time, age time.Duration) []string {
	var old []string
	for _, e := range entries {
		if e.Kind == Folder && e.Changed.Before(now.Add(-age)) {
			old = append(old, e.Name)
		}
	}
	return old
}
