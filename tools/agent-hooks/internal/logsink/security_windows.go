//go:build windows

package logsink

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"syscall"
	"unsafe"
)

// Owner is who a log file and its directories must belong to: a SID in its
// string form, which is what a security descriptor carries. POSIX compares
// user IDs; Windows has no file mode to narrow, so the check is the owner
// plus the whole DACL.
type Owner = string

// The accounts a log directory may name besides its owner. Both already
// have every file on the machine, so an entry for them takes nothing away:
// SYSTEM, and the local Administrators group.
var allowedAccounts = map[string]bool{"S-1-5-18": true, "S-1-5-32-544": true}

const (
	seFileObject             = 1
	ownerSecurityInformation = 0x00000001
	daclSecurityInformation  = 0x00000004
	aclSizeInformation       = 2
	accessAllowedAceType     = 0
	accessDeniedAceType      = 1
	// The SID of an ACCESS_ALLOWED_ACE or ACCESS_DENIED_ACE begins right
	// after the 4-byte header and the 4-byte access mask.
	aceSIDOffset            = 8
	lockfileFailImmediately = 0x00000001
	lockfileExclusiveLock   = 0x00000002

	// What restrictSecurity needs to write a list of its own.
	aclRevision                      = 2
	genericAll                       = 0x10000000
	objectInheritAce                 = 0x01
	containerInheritAce              = 0x02
	protectedDaclSecurityInformation = 0x80000000
)

var (
	advapi32                      = syscall.NewLazyDLL("advapi32.dll")
	procGetSecurityInfo           = advapi32.NewProc("GetSecurityInfo")
	procGetSecurityDescriptorDacl = advapi32.NewProc("GetSecurityDescriptorDacl")
	procGetAclInformation         = advapi32.NewProc("GetAclInformation")
	procGetAce                    = advapi32.NewProc("GetAce")
	procSetNamedSecurityInfo      = advapi32.NewProc("SetNamedSecurityInfoW")
	procInitializeAcl             = advapi32.NewProc("InitializeAcl")
	procAddAccessAllowedAceEx     = advapi32.NewProc("AddAccessAllowedAceEx")

	logKernel32    = syscall.NewLazyDLL("kernel32.dll")
	procLocalFree  = logKernel32.NewProc("LocalFree")
	procLockFileEx = logKernel32.NewProc("LockFileEx")
)

type aclSizeInformationData struct {
	AceCount      uint32
	AclBytesInUse uint32
	AclBytesFree  uint32
}

type aceHeader struct {
	AceType  uint8
	AceFlags uint8
	AceSize  uint16
}

// CurrentOwner is the user this process runs as.
func CurrentOwner() (Owner, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", fmt.Errorf("open this process's token: %w", err)
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("read this process's user: %w", err)
	}
	sid, err := user.User.Sid.String()
	if err != nil {
		return "", fmt.Errorf("read this process's user: %w", err)
	}
	return sid, nil
}

// openFlags adds nothing: Windows has no O_NONBLOCK.
func openFlags(flags int) int { return flags }

// checkDirectoryOwner requires a directory this user owns, and takes the
// access list back to this user when it reaches further, as the POSIX side
// takes a mode back to 0700. The owner itself is not something to fix: a
// directory somebody else owns is not this user's log.
//
// Taking it back is not a nicety here. Another program may grant a group of
// its own access to a directory above, as Codex's sandbox does, and every
// directory made under it inherits that. Refusing would leave the file log
// off on such a machine for good.
func checkDirectoryOwner(dir *os.File, info os.FileInfo, path, name string, owner Owner) error {
	if !info.IsDir() {
		return fmt.Errorf("%s: directory owner or type is unsafe", name)
	}
	return takeBack(dir, path, name, owner)
}

// takeBack narrows the access list of an open object to this user when it
// reaches further. An object of somebody else is refused as it is.
func takeBack(object *os.File, path, name string, owner Owner) error {
	err := checkSecurity(object, owner)
	if err == nil {
		return nil
	}
	var wrong wrongOwner
	if errors.As(err, &wrong) {
		return fmt.Errorf("%s: %w", name, err)
	}
	if restrictErr := restrictSecurity(path, owner); restrictErr != nil {
		return fmt.Errorf("%s: %w", name, errors.Join(err, restrictErr))
	}
	if err := checkSecurity(object, owner); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// ownerAllowed is who may own the log. An elevated run can leave
// Administrators as the owner of what it made, and then an ordinary session
// would find the log unusable for ever. SYSTEM and Administrators already
// reach every file on this machine, and the access list allows them, so the
// owner may be one of them as well as this user.
func ownerAllowed(found, owner Owner) bool {
	return found == owner || allowedAccounts[found]
}

// wrongOwner is the one answer of checkSecurity that no rewrite can mend.
type wrongOwner struct{ found string }

func (w wrongOwner) Error() string { return "owner is " + w.found + ", not this user" }

// checkFileOwner requires a regular file this user owns. What its access
// list says waits for checkFileLinks, which may rewrite the list.
func checkFileOwner(file *os.File, info os.FileInfo, name string, owner Owner) error {
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s: file owner or type is unsafe", name)
	}
	var wrong wrongOwner
	if err := checkSecurity(file, owner); errors.As(err, &wrong) {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// checkFileLinks refuses a second name for the file, as a hard link to it
// would let its holder read the log after the sink's own checks. Then it
// takes the access list back to this user, as POSIX does with the mode.
func checkFileLinks(file *os.File, _ os.FileInfo, name string, owner Owner) error {
	var data syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &data); err != nil {
		return fmt.Errorf("%s: read the file's links: %w", name, err)
	}
	if data.NumberOfLinks != 1 {
		return extraLinks
	}
	return takeBack(file, file.Name(), name, owner)
}

// checkSecurity reads the open object's owner and DACL and requires that
// only the owner and the allowed accounts appear.
//
// A missing DACL and a NULL DACL are two different answers and are told
// apart here: a NULL DACL grants everyone full access while holding no
// entry at all, so "no foreign entry" alone would pass it.
func checkSecurity(file *os.File, owner Owner) error {
	// The descriptor and the pointers into it are kept as unsafe.Pointer,
	// never as uintptr: a uintptr turned back into a pointer is not a
	// reference, and go vet refuses it.
	var ownerSID, descriptor unsafe.Pointer
	status, _, _ := procGetSecurityInfo.Call(
		file.Fd(),
		seFileObject,
		ownerSecurityInformation|daclSecurityInformation,
		uintptr(unsafe.Pointer(&ownerSID)),
		0,
		0,
		0,
		uintptr(unsafe.Pointer(&descriptor)),
	)
	if status != 0 {
		return fmt.Errorf("read the security descriptor: %w", syscall.Errno(status))
	}
	defer func() { _, _, _ = procLocalFree.Call(uintptr(descriptor)) }()
	found, err := sidString(ownerSID)
	if err != nil {
		return err
	}
	if !ownerAllowed(found, owner) {
		return wrongOwner{found: found}
	}
	return checkDACL(descriptor, owner)
}

func checkDACL(descriptor unsafe.Pointer, owner Owner) error {
	var present, defaulted int32
	var dacl unsafe.Pointer
	ok, _, callErr := procGetSecurityDescriptorDacl.Call(
		uintptr(descriptor),
		uintptr(unsafe.Pointer(&present)),
		uintptr(unsafe.Pointer(&dacl)),
		uintptr(unsafe.Pointer(&defaulted)),
	)
	if ok == 0 {
		return fmt.Errorf("read the access list: %w", callErr)
	}
	if present == 0 {
		return errors.New("the security descriptor carries no access list")
	}
	if dacl == nil {
		return errors.New("the access list is NULL, which grants everyone full access")
	}
	count, err := aceCount(dacl)
	if err != nil {
		return err
	}
	for index := range count {
		sid, err := aceSID(dacl, index)
		if err != nil {
			return err
		}
		if sid != owner && !allowedAccounts[sid] {
			return fmt.Errorf("the access list names %s besides this user", sid)
		}
	}
	return nil
}

func aceCount(dacl unsafe.Pointer) (uint32, error) {
	var size aclSizeInformationData
	ok, _, callErr := procGetAclInformation.Call(
		uintptr(dacl),
		uintptr(unsafe.Pointer(&size)),
		unsafe.Sizeof(size),
		aclSizeInformation,
	)
	runtime.KeepAlive(&size)
	if ok == 0 {
		return 0, fmt.Errorf("read the access list's size: %w", callErr)
	}
	return size.AceCount, nil
}

func aceSID(dacl unsafe.Pointer, index uint32) (string, error) {
	var ace unsafe.Pointer
	ok, _, callErr := procGetAce.Call(uintptr(dacl), uintptr(index), uintptr(unsafe.Pointer(&ace)))
	if ok == 0 {
		return "", fmt.Errorf("read access list entry %d: %w", index, callErr)
	}
	header := (*aceHeader)(ace)
	if header.AceType != accessAllowedAceType && header.AceType != accessDeniedAceType {
		// Other kinds of entry hold their SID elsewhere, so this code
		// cannot tell whom they name. Refusing is the safe answer.
		return "", fmt.Errorf("access list entry %d is of kind %d, which this check cannot read", index, header.AceType)
	}
	return sidString(unsafe.Add(ace, aceSIDOffset))
}

func sidString(sid unsafe.Pointer) (string, error) {
	if sid == nil {
		return "", errors.New("the security descriptor names nobody")
	}
	text, err := (*syscall.SID)(sid).String()
	if err != nil {
		return "", fmt.Errorf("read a SID: %w", err)
	}
	return text, nil
}

// restrictSecurity gives the directory or file an access list of its own,
// holding this user and the allowed accounts and nothing else, and stops it
// from inheriting more. Everything made inside a directory afterwards
// inherits that list.
//
// The handle the sink holds was opened without the right to change the list,
// and ReOpenFile refuses a directory handle, so the list has to be written
// by name. The check that follows reads it back through the handle the sink
// keeps, so an object swapped under the name in between is caught there.
func restrictSecurity(path string, owner Owner) error {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return fmt.Errorf("read the path: %w", err)
	}
	acl, storage, err := ownerOnlyACL(owner)
	if err != nil {
		return err
	}
	// A null list here would mean "everyone, in full", not "nobody".
	if acl == nil {
		return errors.New("the new access list is empty")
	}
	status, _, _ := procSetNamedSecurityInfo.Call(
		uintptr(unsafe.Pointer(name)),
		seFileObject,
		daclSecurityInformation|protectedDaclSecurityInformation,
		0, 0, uintptr(acl), 0,
	)
	runtime.KeepAlive(storage)
	runtime.KeepAlive(name)
	if status != 0 {
		return fmt.Errorf("write the access list: %w", syscall.Errno(status))
	}
	return nil
}

// ownerOnlyACL builds the list restrictSecurity writes. It returns the
// storage as well, which the caller keeps alive until the list is written.
func ownerOnlyACL(owner Owner) (unsafe.Pointer, []uint32, error) {
	storage := make([]uint32, 128)
	acl := unsafe.Pointer(&storage[0])
	ok, _, callErr := procInitializeAcl.Call(uintptr(acl), uintptr(len(storage)*4), aclRevision)
	if ok == 0 {
		return nil, nil, fmt.Errorf("make an access list: %w", callErr)
	}
	accounts := []string{owner}
	for account := range allowedAccounts {
		accounts = append(accounts, account)
	}
	slices.Sort(accounts)
	for _, account := range accounts {
		sid, err := syscall.StringToSid(account)
		if err != nil {
			return nil, nil, fmt.Errorf("read the SID %s: %w", account, err)
		}
		ok, _, callErr := procAddAccessAllowedAceEx.Call(
			uintptr(acl), aclRevision, objectInheritAce|containerInheritAce, genericAll,
			uintptr(unsafe.Pointer(sid)))
		if ok == 0 {
			return nil, nil, fmt.Errorf("add %s to the access list: %w", account, callErr)
		}
	}
	return acl, storage, nil
}

// lockSalt takes the salt lock without waiting. The lock goes when the file
// is closed.
func lockSalt(lock *os.File) error {
	var overlapped syscall.Overlapped
	ok, _, callErr := procLockFileEx.Call(
		lock.Fd(),
		lockfileExclusiveLock|lockfileFailImmediately,
		0,
		1,
		0,
		uintptr(unsafe.Pointer(&overlapped)),
	)
	runtime.KeepAlive(&overlapped)
	if ok == 0 {
		return fmt.Errorf("take the salt lock: %w", callErr)
	}
	return nil
}
