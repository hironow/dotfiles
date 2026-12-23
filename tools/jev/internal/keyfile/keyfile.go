// Package keyfile decides whether a key file may be used and what key it holds.
// It takes the facts an adapter read from the OS and returns a verdict.
package keyfile

import "strings"

// Name is the variable a key file sets.
const Name = "TYPESAFE_API_KEY"

// ownerRights (OWNER RIGHTS) names the file's actual owner, not another account.
const ownerRights = "S-1-3-4"

// trusted are the accounts besides the user that may hold the key file on
// Windows: SYSTEM and the local Administrators group, which every file in a
// default profile grants.
var trusted = []string{"S-1-5-18", "S-1-5-32-544"}

// KeyIn reads the key a file sets, as data. The file is never sourced, so a
// command in it never runs. An empty result means the file sets no usable key.
func KeyIn(text string) string {
	for line := range strings.SplitSeq(text, "\n") {
		name, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		if strings.TrimSpace(strings.TrimPrefix(name, "export ")) != Name {
			continue
		}
		return strings.Trim(strings.TrimSpace(value), "\"'")
	}
	return ""
}

// POSIXPrivate is the 0600 rule: the user owns the file, and neither the group
// nor anyone else may touch it.
func POSIXPrivate(owner, user int, mode uint32) bool {
	return owner == user && mode&0o077 == 0
}

// DACL is what the OS reports about a file's discretionary ACL.
type DACL struct {
	// Present is false when the file has no DACL, or a NULL one. Windows then
	// lets everyone read and write the file, and the list of allowed accounts
	// looks the same as "nobody else is listed".
	Present bool
	// Allowed holds the SID of every account an access-allowed entry names.
	Allowed []string
}

// WindowsPrivate is the Windows analogue of 0600: only the user, and the OS,
// own or may read the file. A foreign owner could rewrite the ACL, so ownership
// counts as access.
func WindowsPrivate(userSID, ownerSID string, dacl DACL) bool {
	if !dacl.Present {
		return false
	}
	if !isTrusted(userSID, ownerSID) {
		return false
	}
	for _, sid := range dacl.Allowed {
		if sid == ownerRights {
			sid = ownerSID
		}
		if !isTrusted(userSID, sid) {
			return false
		}
	}
	return true
}

func isTrusted(userSID, sid string) bool {
	if sid == userSID {
		return true
	}
	for _, known := range trusted {
		if sid == known {
			return true
		}
	}
	return false
}
