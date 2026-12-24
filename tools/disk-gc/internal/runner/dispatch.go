package runner

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
)

const (
	defaultRetention = "2h"
	defaultKeepTag   = "keep/"
)

// MaySweep says whether a user may sweep the install of an owner. Root sweeps
// all of them.
func MaySweep(user, owner int) bool { return user == 0 || user == owner }

// OtherOwners picks the users whose Podman root has to sweep as them, each
// once. Any other user has only their own.
func OtherOwners(user int, owners []int) []int {
	if user != 0 {
		return nil
	}
	others := slices.DeleteFunc(slices.Clone(owners), func(owner int) bool { return owner == user })
	slices.Sort(others)
	return slices.Compact(others)
}

// SystemCommands free what only root can free. A disk of WSL that is sparse
// gives the freed blocks back to Windows with fstrim; any other ignores it.
func (s Settings) SystemCommands(user int) [][]string {
	if user != 0 {
		return nil
	}
	return [][]string{{"apt-get", "clean"}, {"journalctl", "--vacuum-size=" + s.JournalMax}, {"fstrim", "/"}}
}

// Skips says whether the sweep does nothing at all after this answer. A forced
// one goes on, and each stage but that of Podman asks again.
func (s Settings) Skips(check cleanup.JobCheck) bool { return check.Stops() && !s.Force }

// PodmanIgnoresJobs says whether the Podman stage goes on under a job.
func (s Settings) PodmanIgnoresJobs() bool { return s.Force || s.DryRun }

// PodmanArgsFor are the arguments of runuser that run this program as another
// user, for their Podman alone: each user has an engine of their own.
func PodmanArgsFor(user string, id int, home, program string) []string {
	return []string{
		"-u", user, "--", "env", "-u", "CONTAINER_HOST", "-u", "CONTAINER_CONNECTION",
		"HOME=" + home, "XDG_RUNTIME_DIR=/run/user/" + strconv.Itoa(id), varPodmanOnly + "=1", program, "runner",
	}
}

// LinuxArgs are the arguments of wsl.exe that run the Linux build of this
// program in the distro as root, with what was set for both sides.
func LinuxArgs(distro, binary string, env map[string]string) []string {
	args := []string{"-d", distro, "-u", "root", "-e", "env"}
	for _, name := range []string{
		varRetention, varKeepTag, varLogDays, varKeepSeries, varJournal, varPodmanOnly, varDockerOnly, varDryRun, varForce,
	} {
		if env[name] != "" {
			args = append(args, name+"="+env[name])
		}
	}
	return append(args, "sh", "-c", `exec "$(wslpath -u "$0")" runner`, strings.ReplaceAll(binary, `\`, "/"))
}

// WindowsArgs are the arguments of powershell.exe that run the script for the
// runner of Windows itself.
func WindowsArgs(script string, env map[string]string) []string {
	args := []string{
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script,
		"-Retention", cmp.Or(env[varRetention], defaultRetention), "-KeepTagPrefix", cmp.Or(env[varKeepTag], defaultKeepTag),
	}
	if env[varForce] == "1" {
		args = append(args, "-Force")
	}
	if podmanOnly(env) {
		args = append(args, "-PodmanOnly")
	}
	if env[varDryRun] == "1" {
		args = append(args, "-DryRun")
	}
	return args
}

// podmanOnly also reads the name that the variable had before.
func podmanOnly(env map[string]string) bool {
	return env[varPodmanOnly] == "1" || env[varDockerOnly] == "1"
}
