package keyfile

import "fmt"

// Environment is where a key came from that no file holds.
const Environment = "environment"

// Source is where the key came from, for the doctor's report. It never holds
// the key itself.
type Source struct {
	// From is Environment, the key file as a path under the home directory, or
	// empty for none.
	From string
	// Private says whether the key file's permissions are tight enough.
	Private bool
	// Readable says whether the permissions could be read at all.
	Readable bool
	// HasLine says whether the file sets the variable.
	HasLine bool
}

// InEnvironment reads the key from the environment, by the first of its names
// that is set.
func InEnvironment(environ map[string]string) (string, bool) {
	for _, name := range Names() {
		if value := environ[name]; value != "" {
			return value, true
		}
	}
	return "", false
}

// Files are the key files, in the order they are tried, as paths under the
// home directory. Without a home directory there are none: the same names under
// the current directory are somebody else's files.
//
// .config/jev/env comes first: the Codex sandbox on Windows grants itself read
// access to every entry directly under the profile except a fixed list that
// includes .config. .env is read only while the first does not exist.
func Files(home string) []string {
	if home == "" {
		return nil
	}
	return []string{".config/jev/env", ".env"}
}

// Refusal says why a key file is not used, or that it may be.
func Refusal(name string, private bool, platform string) (string, bool) {
	if private {
		return "", false
	}
	rule := "mode 0600"
	if platform == "windows" {
		rule = fmt.Sprintf("no ACL entry for other accounts (list them: icacls ~/%s)", name)
	}
	return fmt.Sprintf("Jev: ~/%s must be owned by you and %s; see docs/runbook/jev-launchers.md", name, rule), true
}

// InFile is the source of a key that was read from a private file.
func InFile(name, key string) Source {
	return Source{From: name, Private: true, Readable: true, HasLine: key != ""}
}
