//go:build windows

package main

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/hironow/dotfiles/tools/jev/internal/keyfile"
)

// Private asks Windows itself who owns the file and who may reach it. No
// PowerShell is started, so a busy machine cannot turn into "someone else may
// read it" after a timeout.
func (f files) Private(path string) (bool, error) {
	user, owner, dacl, err := f.ACL(path)
	if err != nil {
		return false, err
	}
	return keyfile.WindowsPrivate(user, owner, dacl), nil
}

// ACL reads the owner and the access-allowed entries of a file. A file with no
// DACL, and one with a NULL DACL, are both reported as having none: Windows
// lets everyone read and write those, and the list of entries alone cannot
// tell them from "nobody else is listed". An entry of a kind this does not
// read makes the whole file unreadable rather than private: keyfile.ReadAce
// says which kinds those are.
func (files) ACL(path string) (string, string, keyfile.DACL, error) {
	none := keyfile.DACL{}
	user, err := currentUserSID()
	if err != nil {
		return "", "", none, fmt.Errorf("%w: %w", errNoPermissions, err)
	}
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return user, "", none, fmt.Errorf("%w: %w", errNoPermissions, err)
	}
	ownerSID, _, err := descriptor.Owner()
	if err != nil || ownerSID == nil {
		return user, "", none, fmt.Errorf("%w: no owner", errNoPermissions)
	}
	owner := ownerSID.String()
	acl, _, err := descriptor.DACL()
	if errors.Is(err, windows.ERROR_OBJECT_NOT_FOUND) || (err == nil && acl == nil) {
		// No DACL, or a NULL one: everyone has full control.
		return user, owner, none, nil
	}
	if err != nil {
		return user, owner, none, fmt.Errorf("%w: %w", errNoPermissions, err)
	}
	allowed := make([]string, 0, acl.AceCount)
	for index := uint32(0); index < uint32(acl.AceCount); index++ {
		var entry *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, index, &entry); err != nil {
			return user, owner, none, fmt.Errorf("%w: %w", errNoPermissions, err)
		}
		switch keyfile.ReadAce(entry.Header.AceType) {
		case keyfile.AceTakesAway:
			continue
		case keyfile.AceUnreadable:
			return user, owner, none, fmt.Errorf(
				"%w: a permission entry of type %#02x this does not read",
				errNoPermissions, entry.Header.AceType)
		}
		sid := (*windows.SID)(unsafe.Pointer(&entry.SidStart))
		allowed = append(allowed, sid.String())
	}
	return user, owner, keyfile.DACL{Present: true, Allowed: allowed}, nil
}

func currentUserSID() (string, error) {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(),
		windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, &token); err != nil {
		return "", err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}
