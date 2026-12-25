//go:build windows

package logsink

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// The pieces needed to build a descriptor by hand, so that each of the four
// answers of GetSecurityDescriptorDacl can be put to checkDACL. Nothing here
// touches a real file.
var (
	procInitializeSecurityDescriptor = advapi32.NewProc("InitializeSecurityDescriptor")
	procSetSecurityDescriptorDacl    = advapi32.NewProc("SetSecurityDescriptorDacl")
	procAddAccessAllowedAce          = advapi32.NewProc("AddAccessAllowedAce")
)

const (
	securityDescriptorRevision = 1
	everyone                   = "S-1-1-0"
)

type testSecurityDescriptor struct {
	Revision byte
	Sbz1     byte
	Control  uint16
	Owner    uintptr
	Group    uintptr
	Sacl     uintptr
	Dacl     uintptr
}

func newDescriptor(t *testing.T) *testSecurityDescriptor {
	t.Helper()
	descriptor := &testSecurityDescriptor{}
	ok, _, err := procInitializeSecurityDescriptor.Call(
		uintptr(unsafe.Pointer(descriptor)), securityDescriptorRevision)
	if ok == 0 {
		t.Fatalf("InitializeSecurityDescriptor: %v", err)
	}
	return descriptor
}

func setDACL(t *testing.T, descriptor *testSecurityDescriptor, dacl uintptr) {
	t.Helper()
	const present = 1
	ok, _, err := procSetSecurityDescriptorDacl.Call(
		uintptr(unsafe.Pointer(descriptor)), present, dacl, 0)
	if ok == 0 {
		t.Fatalf("SetSecurityDescriptorDacl: %v", err)
	}
}

// newACL returns an access list of its own, and the storage it lives in,
// which the caller must keep alive. uint32 storage gives the alignment an
// ACL needs.
func newACL(t *testing.T, sids ...string) (unsafe.Pointer, []uint32) {
	t.Helper()
	storage := make([]uint32, 256)
	acl := unsafe.Pointer(&storage[0])
	ok, _, err := procInitializeAcl.Call(uintptr(acl), uintptr(len(storage)*4), aclRevision)
	if ok == 0 {
		t.Fatalf("InitializeAcl: %v", err)
	}
	for _, text := range sids {
		sid, err := syscall.StringToSid(text)
		if err != nil {
			t.Fatalf("StringToSid(%q): %v", text, err)
		}
		ok, _, callErr := procAddAccessAllowedAce.Call(
			uintptr(acl), aclRevision, genericAll, uintptr(unsafe.Pointer(sid)))
		if ok == 0 {
			t.Fatalf("AddAccessAllowedAce(%q): %v", text, callErr)
		}
	}
	return acl, storage
}

// TestCheckDACLTellsTheFourCasesApart is the rule of B4: a missing access
// list and a NULL one are not the same answer, and an empty one is safe.
func TestCheckDACLTellsTheFourCasesApart(t *testing.T) {
	owner, err := CurrentOwner()
	if err != nil {
		t.Fatal(err)
	}
	t.Run("absent", func(t *testing.T) {
		descriptor := newDescriptor(t)
		err := checkDACL(unsafe.Pointer(descriptor), owner)
		if err == nil || !strings.Contains(err.Error(), "no access list") {
			t.Fatalf("checkDACL = %v, want a refusal", err)
		}
	})
	t.Run("null", func(t *testing.T) {
		descriptor := newDescriptor(t)
		setDACL(t, descriptor, 0)
		err := checkDACL(unsafe.Pointer(descriptor), owner)
		if err == nil || !strings.Contains(err.Error(), "NULL") {
			t.Fatalf("checkDACL = %v, want a refusal", err)
		}
	})
	t.Run("empty", func(t *testing.T) {
		descriptor := newDescriptor(t)
		acl, storage := newACL(t)
		setDACL(t, descriptor, uintptr(acl))
		if err := checkDACL(unsafe.Pointer(descriptor), owner); err != nil {
			t.Fatalf("checkDACL = %v, want it accepted", err)
		}
		runtime.KeepAlive(storage)
	})
	t.Run("this user and the allowed accounts", func(t *testing.T) {
		descriptor := newDescriptor(t)
		acl, storage := newACL(t, owner, "S-1-5-18", "S-1-5-32-544")
		setDACL(t, descriptor, uintptr(acl))
		if err := checkDACL(unsafe.Pointer(descriptor), owner); err != nil {
			t.Fatalf("checkDACL = %v, want it accepted", err)
		}
		runtime.KeepAlive(storage)
	})
	t.Run("someone else", func(t *testing.T) {
		descriptor := newDescriptor(t)
		acl, storage := newACL(t, owner, everyone)
		setDACL(t, descriptor, uintptr(acl))
		err := checkDACL(unsafe.Pointer(descriptor), owner)
		if err == nil || !strings.Contains(err.Error(), everyone) {
			t.Fatalf("checkDACL = %v, want a refusal naming %s", err, everyone)
		}
		runtime.KeepAlive(storage)
	})
}

// TestRestrictSecurityTakesTheAccessListBack is the Windows answer to the
// POSIX restrict: a directory anyone else can reach is narrowed to this
// user, not refused. A directory above on a machine with Codex's sandbox groups
// hands down such a list to everything made under it.
func TestRestrictSecurityTakesTheAccessListBack(t *testing.T) {
	owner, err := CurrentOwner()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "logs")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	// *S-1-1-0 is Everyone, named by its SID because the account's name
	// differs with the system's language.
	grant := exec.Command("icacls.exe", path, "/grant", "*"+everyone+":(OI)(CI)(R)") //nolint:gosec // a directory this test made
	if out, err := grant.CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v: %s", err, out)
	}
	dir, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := checkSecurity(dir, owner); err == nil || !strings.Contains(err.Error(), everyone) {
		t.Fatalf("checkSecurity = %v, want it to name %s", err, everyone)
	}
	if err := restrictSecurity(path, owner); err != nil {
		t.Fatal(err)
	}
	if err := checkSecurity(dir, owner); err != nil {
		t.Fatalf("checkSecurity after the rewrite = %v", err)
	}
	// What is made inside it afterwards inherits the narrowed list.
	child := filepath.Join(path, "2026-12-24.jsonl")
	if err := os.WriteFile(child, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(child)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := checkSecurity(file, owner); err != nil {
		t.Fatalf("the day file's access list = %v", err)
	}
}

// widen lets Everyone read path, as a person or a program could by hand.
func widen(t *testing.T, path string) {
	t.Helper()
	grant := exec.Command("icacls.exe", path, "/grant", "*"+everyone+":(R)") //nolint:gosec // a file this test made
	if out, err := grant.CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v: %s", err, out)
	}
}

// accessOf is what checkSecurity says about the file at path.
func accessOf(t *testing.T, path string, owner Owner) error {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	return checkSecurity(file, owner)
}

// A log file that others can read is taken back to this user and used on,
// as POSIX takes a mode back to 0600. Refusing it would end the log of that
// day, or the salt for good, without a word.
func TestTheSinkTakesItsFilesBack(t *testing.T) {
	owner, err := CurrentOwner()
	if err != nil {
		t.Fatal(err)
	}
	sink, err := OpenFileSink(t.TempDir(), owner)
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	if err := sink.Write(now, []byte("{}\n")); err != nil {
		t.Fatal(err)
	}
	salt, ok := sink.Salt()
	if !ok {
		t.Fatal("no salt")
	}
	day := filepath.Join(sink.logs.Name(), "2026-12-25.jsonl")
	saltFile := filepath.Join(sink.hooks.Name(), "salt")
	widen(t, day)
	widen(t, saltFile)

	if err := sink.Write(now, []byte("{}\n")); err != nil {
		t.Errorf("the second line of the day: %v", err)
	}
	if again, ok := sink.Salt(); !ok || string(again) != string(salt) {
		t.Errorf("Salt = %x, %v, want the same salt", again, ok)
	}
	for _, path := range []string{day, saltFile} {
		if err := accessOf(t, path, owner); err != nil {
			t.Errorf("%s: %v", filepath.Base(path), err)
		}
	}
}

// A file with a second name is refused before its access list is touched:
// the list belongs to the file, so it would change under the other name too.
func TestAFileWithASecondNameKeepsItsAccessList(t *testing.T) {
	owner, err := CurrentOwner()
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	sink, err := OpenFileSink(base, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	other := filepath.Join(base, "other")
	if err := os.WriteFile(other, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	widen(t, other)
	if err := os.Link(other, filepath.Join(sink.logs.Name(), "2026-12-25.jsonl")); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	if err := sink.Write(now, []byte("{}\n")); !errors.Is(err, extraLinks) {
		t.Errorf("Write = %v, want %v", err, extraLinks)
	}
	if err := accessOf(t, other, owner); err == nil || !strings.Contains(err.Error(), everyone) {
		t.Errorf("the access list of the other name was rewritten: %v", err)
	}
}

// TestTheSinkLeavesTheReleasesAlone: Windows hands an access list down to
// everything below a directory. The releases live below .local/share and the
// log below .local/state, so narrowing the log never reaches a release.
func TestTheSinkLeavesTheReleasesAlone(t *testing.T) {
	owner, err := CurrentOwner()
	if err != nil {
		t.Fatal(err)
	}
	local := t.TempDir()
	base := filepath.Join(local, "state")
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}
	releases := filepath.Join(local, "share", "dotfiles", "agent-hooks", "releases", "0123456789abcdef")
	if err := os.MkdirAll(releases, 0o700); err != nil {
		t.Fatal(err)
	}
	// Stands in for an entry the user's own directory hands down.
	grant := exec.Command("icacls.exe", local, "/grant", "*"+everyone+":(OI)(CI)(R)") //nolint:gosec // a directory this test made
	if out, err := grant.CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v: %s", err, out)
	}
	sink, err := OpenFileSink(base, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	release, err := os.Open(releases)
	if err != nil {
		t.Fatal(err)
	}
	defer release.Close()
	if err := checkSecurity(release, owner); err == nil || !strings.Contains(err.Error(), everyone) {
		t.Fatalf("the release's access list was rewritten: %v", err)
	}
	logs, err := os.Open(LogsDir(base))
	if err != nil {
		t.Fatal(err)
	}
	defer logs.Close()
	if err := checkSecurity(logs, owner); err != nil {
		t.Fatalf("the log directory is not narrowed: %v", err)
	}
}

func TestAnAdministratorMayOwnTheLog(t *testing.T) {
	// An elevated run can leave Administrators as the owner of what it
	// made. Those accounts already reach every file on the machine, and
	// the access list allows them, so the owner check allows them too.
	for found, want := range map[string]bool{
		"S-1-5-21-1-2-3-1001": true,
		"S-1-5-18":            true,
		"S-1-5-32-544":        true,
		"S-1-1-0":             false,
		"S-1-5-21-1-2-3-1002": false,
	} {
		if got := ownerAllowed(found, "S-1-5-21-1-2-3-1001"); got != want {
			t.Errorf("ownerAllowed(%s) = %v, want %v", found, got, want)
		}
	}
}
