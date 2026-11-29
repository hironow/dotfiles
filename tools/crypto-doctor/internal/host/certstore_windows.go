//go:build windows

package host

import (
	"bytes"
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

// The few wincrypt.h values syscall does not define. CertOpenStore:
// https://learn.microsoft.com/en-us/windows/win32/api/wincrypt/nf-wincrypt-certopenstore
const (
	certStoreProvSystemW       = 10      // CERT_STORE_PROV_SYSTEM_W
	certSystemStoreCurrentUser = 1 << 16 // CERT_SYSTEM_STORE_CURRENT_USER
	certStoreOpenExistingFlag  = 0x00004000
	certStoreReadonlyFlag      = 0x00008000
	cryptENotFound             = syscall.Errno(0x80092004) // CRYPT_E_NOT_FOUND: the end of the store
)

// PersonalCertificates reads CurrentUser\My.
func (o OS) PersonalCertificates() ([][]byte, error) { return storeCertificates("MY") }

// storeCertificates copies the DER of each certificate in a CurrentUser
// system store. The store is opened read-only (its registry keys with read
// access) and only if it exists: CertOpenSystemStore, and CertOpenStore
// without CERT_STORE_OPEN_EXISTING_FLAG, create a missing store. Nothing is
// written, no process starts, and no private key is opened.
func storeCertificates(name string) ([][]byte, error) {
	n, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	flags := uint32(certSystemStoreCurrentUser | certStoreOpenExistingFlag | certStoreReadonlyFlag)
	store, err := syscall.CertOpenStore(certStoreProvSystemW, 0, 0, flags, uintptr(unsafe.Pointer(n))) //nolint:gosec // G103: CertOpenStore takes the store name as a pointer; n stays alive below.
	runtime.KeepAlive(n)
	if err != nil {
		if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) || errors.Is(err, syscall.ERROR_PATH_NOT_FOUND) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	defer syscall.CertCloseStore(store, 0) //nolint:errcheck // closing a read-only store
	var ders [][]byte
	var ctx *syscall.CertContext
	for {
		// Each call frees the context it is given, so the bytes are copied
		// before the next one.
		ctx, err = syscall.CertEnumCertificatesInStore(store, ctx)
		if ctx == nil {
			break
		}
		ders = append(ders, bytes.Clone(unsafe.Slice(ctx.EncodedCert, ctx.Length))) //nolint:gosec // G103: the certificate's bytes as the API returns them.
	}
	if err != nil && !errors.Is(err, cryptENotFound) {
		return nil, err
	}
	return ders, nil
}
