// Package keyfile decides whether a key file may be used and what key it holds.
// It takes the facts an adapter read from the OS and returns a verdict.
package keyfile

import "strings"

// Name is the variable a key file sets.
const Name = "TYPESAFE_API_KEY"

// Names are the variables a key can arrive in, in the order they are read.
var Names = []string{Name, "TYPESAFE_AI_API_KEY"}

// Without is the environment to hand a child that has no business with the
// key: the headroom proxy and a Codex worker both route through the proxy and
// never read it themselves. The launch's own environment is left alone.
func Without(environ map[string]string) map[string]string {
	child := make(map[string]string, len(environ))
	for name, value := range environ {
		child[name] = value
	}
	for _, name := range Names {
		delete(child, name)
	}
	return child
}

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

// AceVerdict is what one entry of a Windows DACL means for the question "could
// another account reach this file".
type AceVerdict int

const (
	// AceGrantsToSID: a plain access-allowed entry. The account it names may
	// reach the file, and the name is where this reads it.
	AceGrantsToSID AceVerdict = iota
	// AceTakesAway: a deny entry. It only ever removes access, so a file is no
	// more reachable for it and it needs no reading.
	AceTakesAway
	// AceUnreadable: an entry of a kind this does not read. A callback or
	// object entry can grant access to another account while keeping its SID
	// somewhere else, so the file counts as unreadable and the launch hands
	// over no key.
	AceUnreadable
)

// The entry types of a discretionary ACL, as Windows numbers them.
const (
	aceAllowed              = 0x00
	aceDenied               = 0x01
	aceDeniedObject         = 0x06
	aceDeniedCallback       = 0x0A
	aceDeniedCallbackObject = 0x0C
)

// ReadAce says how one DACL entry is to be treated, by its type.
func ReadAce(aceType uint8) AceVerdict {
	switch aceType {
	case aceAllowed:
		return AceGrantsToSID
	case aceDenied, aceDeniedObject, aceDeniedCallback, aceDeniedCallbackObject:
		return AceTakesAway
	default:
		return AceUnreadable
	}
}
