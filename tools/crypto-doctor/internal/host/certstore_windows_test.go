//go:build windows

package host

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"testing"
	"unsafe"
)

// deleteStoreForTest removes a CurrentUser store that a broken open created,
// so a failing run leaves nothing behind.
func deleteStoreForTest(name string) {
	n, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return
	}
	const certStoreDeleteFlag = 0x00000010
	_, _ = syscall.CertOpenStore(certStoreProvSystemW, 0, 0, certSystemStoreCurrentUser|certStoreDeleteFlag, uintptr(unsafe.Pointer(n)))
}

// The store is opened read-only and only when it exists: CertOpenSystemStore,
// and CertOpenStore without CERT_STORE_OPEN_EXISTING_FLAG, create a missing
// store in the registry.
func TestACertificateStoreThatDoesNotExistIsNotCreated(t *testing.T) {
	name := fmt.Sprintf("crypto-doctor-test-absent-%d", os.Getpid())
	for i := range 2 {
		ders, err := storeCertificates(name)
		if err == nil {
			deleteStoreForTest(name)
			t.Fatalf("open %d of a store that does not exist succeeded with %d certificates: the first open created it", i+1, len(ders))
		}
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("open %d of a store that does not exist: %v (%#x), want ErrNotFound", i+1, err, err)
		}
	}
}

func TestThePersonalCertificateStoreIsRead(t *testing.T) {
	ders, err := (OS{}).PersonalCertificates()
	if err != nil && !errors.Is(err, ErrNotFound) {
		t.Fatalf(`CurrentUser\My: %v`, err)
	}
	t.Logf(`CurrentUser\My: %d certificates, err %v`, len(ders), err)
	for i, der := range ders {
		if len(der) == 0 {
			t.Errorf("certificate %d is empty", i)
		}
	}
}
