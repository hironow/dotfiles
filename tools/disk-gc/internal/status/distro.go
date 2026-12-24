package status

import "strings"

// Unreachable says that the distro could not be asked about its own side.
func Unreachable(distro string) Line {
	return broken("the distro '%s' did not answer (start it: wsl -d %s)", distro, distro)
}

// DistroArgs are the arguments of wsl.exe that ask the Linux build of this
// program, in the distro, about the side it runs on. It runs as root because
// only root reads the journal of the sweep and the .env of every runner.
func DistroArgs(distro, binary string, args ...string) []string {
	return append([]string{
		"-d", distro, "-u", "root", "-e", "sh", "-c", `exec "$(wslpath -u "$0")" status "$@"`,
		strings.ReplaceAll(binary, `\`, "/"),
	}, args...)
}
