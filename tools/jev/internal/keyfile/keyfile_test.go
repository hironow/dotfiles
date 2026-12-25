package keyfile_test

import (
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/keyfile"
)

const (
	me    = "S-1-5-21-1-2-3-1001"
	other = "S-1-5-21-1-2-3-1002"
)

func TestKeyIn(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want string
	}{
		"an exported, quoted key":  {"# comment\nOTHER=skip\nexport TYPESAFE_API_KEY='sample'", "sample"},
		"a plain key":              {"TYPESAFE_API_KEY=sample", "sample"},
		"a double-quoted key":      {`TYPESAFE_API_KEY="sample"`, "sample"},
		"a key with spaces around": {"TYPESAFE_API_KEY =  sample  ", "sample"},
		"an empty value":           {"TYPESAFE_API_KEY=", ""},
		"another name":             {"TYPESAFE_AI_API_KEY=sample", ""},
		"no assignment":            {"TYPESAFE_API_KEY", ""},
		"nothing at all":           {"", ""},
		"the first one wins":       {"TYPESAFE_API_KEY=one\nTYPESAFE_API_KEY=two", "one"},
		"a CRLF file":              {"OTHER=skip\r\nTYPESAFE_API_KEY=sample\r\n", "sample"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := keyfile.KeyIn(c.text); got != c.want {
				t.Errorf("KeyIn = %q, want %q", got, c.want)
			}
		})
	}
}

func TestPOSIXPrivate(t *testing.T) {
	for name, c := range map[string]struct {
		owner, user int
		mode        uint32
		want        bool
	}{
		"mine and 0600":         {1, 1, 0o600, true},
		"mine and 0400":         {1, 1, 0o400, true},
		"owned by someone else": {2, 1, 0o600, false},
		"readable by the group": {1, 1, 0o640, false},
		"readable by everyone":  {1, 1, 0o604, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := keyfile.POSIXPrivate(c.owner, c.user, c.mode); got != c.want {
				t.Errorf("POSIXPrivate = %v, want %v", got, c.want)
			}
		})
	}
}

func TestWindowsPrivate(t *testing.T) {
	for name, c := range map[string]struct {
		owner   string
		allowed []string
		want    bool
	}{
		"only me": {me, []string{me}, true},
		// A file of a default profile: the user plus SYSTEM and Administrators.
		"a default profile file":          {me, []string{"S-1-5-18", "S-1-5-32-544", me}, true},
		"OWNER RIGHTS names the owner":    {me, []string{me, "S-1-3-4"}, true},
		"owned by SYSTEM":                 {"S-1-5-18", []string{"S-1-5-18", me, "S-1-3-4"}, true},
		"owned by Administrators":         {"S-1-5-32-544", []string{"S-1-5-18", "S-1-5-32-544", me, "S-1-3-4"}, true},
		"owned by someone else":           {other, []string{me, "S-1-3-4"}, false},
		"OWNER RIGHTS is not an owner":    {"S-1-3-4", []string{me, "S-1-3-4"}, false},
		"Everyone may read it":            {me, []string{me, "S-1-1-0"}, false},
		"Authenticated Users may read it": {me, []string{me, "S-1-5-11"}, false},
		"Users may read it":               {me, []string{me, "S-1-5-32-545"}, false},
		"someone else may read it":        {me, []string{me, other}, false},
		"no other placeholder resolves":   {me, []string{"S-1-3-4", "S-1-3-0"}, false},
		"a foreign owner, and only me":    {other, []string{me}, false},
	} {
		t.Run(name, func(t *testing.T) {
			dacl := keyfile.DACL{Present: true, Allowed: c.allowed}
			if got := keyfile.WindowsPrivate(me, c.owner, dacl); got != c.want {
				t.Errorf("WindowsPrivate = %v, want %v", got, c.want)
			}
		})
	}
}

// Windows grants everyone full control over a file with no DACL or a NULL one.
// Reading the ACE list alone cannot tell that apart from "nobody else is listed",
// so the absent DACL is its own answer and it is never private.
func TestAFileWithoutADACLIsNotPrivate(t *testing.T) {
	for name, dacl := range map[string]keyfile.DACL{
		"no DACL at all":        {Present: false},
		"a NULL DACL":           {Present: false, Allowed: nil},
		"an empty but real ACL": {Present: true, Allowed: []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			got := keyfile.WindowsPrivate(me, me, dacl)
			want := dacl.Present
			if got != want {
				t.Errorf("WindowsPrivate = %v, want %v", got, want)
			}
		})
	}
}

// A DACL entry that is not the plain "allowed" shape may still let another
// account read the file: a callback or object entry carries its SID somewhere
// this does not look. Passing those over would answer "private" for a file
// other people can read, and the launch would hand over the key. Only a deny
// entry is safe to pass over, because it can never grant anything.
func TestOnlyADenyEntryMayBePassedOver(t *testing.T) {
	for name, c := range map[string]struct {
		aceType uint8
		want    keyfile.AceVerdict
	}{
		"allowed":                       {0x00, keyfile.AceGrantsToSID},
		"denied":                        {0x01, keyfile.AceTakesAway},
		"denied, object":                {0x06, keyfile.AceTakesAway},
		"denied, callback":              {0x0A, keyfile.AceTakesAway},
		"denied, callback object":       {0x0C, keyfile.AceTakesAway},
		"allowed, object":               {0x05, keyfile.AceUnreadable},
		"allowed, callback":             {0x09, keyfile.AceUnreadable},
		"allowed, callback object":      {0x0B, keyfile.AceUnreadable},
		"allowed, compound":             {0x04, keyfile.AceUnreadable},
		"a type nobody has defined yet": {0xFE, keyfile.AceUnreadable},
	} {
		t.Run(name, func(t *testing.T) {
			if got := keyfile.ReadAce(c.aceType); got != c.want {
				t.Errorf("ReadAce(%#02x) = %v, want %v", c.aceType, got, c.want)
			}
		})
	}
}

// The key is the launch's own business. Neither the headroom proxy nor a Codex
// worker ever reads it, so neither is given it: a user who exports the key into
// their shell would otherwise hand it to every one of those children, and the
// proxy writes a dashboard that outlives the launch.
func TestTheKeyIsTakenOutOfAChildEnvironment(t *testing.T) {
	environ := map[string]string{
		"TYPESAFE_API_KEY":    "key-for-the-test",
		"TYPESAFE_AI_API_KEY": "other-key-for-the-test",
		"PATH":                "/usr/bin",
		"JEV_HEADROOM":        "on",
	}
	child := keyfile.Without(environ)
	for _, name := range keyfile.Names() {
		if _, held := child[name]; held {
			t.Errorf("the child is still given %s", name)
		}
	}
	if child["PATH"] != "/usr/bin" || child["JEV_HEADROOM"] != "on" {
		t.Errorf("the child lost something it needs: %v", child)
	}
	if environ["TYPESAFE_API_KEY"] == "" {
		t.Error("the launch's own environment was changed")
	}
}
