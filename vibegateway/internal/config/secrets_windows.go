//go:build windows

package config

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modadvapi32        = windows.NewLazySystemDLL("advapi32.dll")
	procCredReadW      = modadvapi32.NewProc("CredReadW")
	procCredWriteW     = modadvapi32.NewProc("CredWriteW")
	procCredDeleteW    = modadvapi32.NewProc("CredDeleteW")
	procCredFree       = modadvapi32.NewProc("CredFree")
)

const (
	credTypeGeneric = 1
	credPersistLocalMachine = 2
)

// CREDENTIAL mirrors the Windows CREDENTIALW structure fields we need.
type wincredential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     uintptr
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

// WindowsCredentialStore implements SecretStore using Windows Credential Manager.
type WindowsCredentialStore struct{}

func NewSecretStore() SecretStore {
	return &WindowsCredentialStore{}
}

func (w *WindowsCredentialStore) GetSecret(key string) (string, error) {
	targetName, err := windows.UTF16PtrFromString(key)
	if err != nil {
		return "", err
	}
	var cred *wincredential
	ret, _, err := procCredReadW.Call(
		uintptr(unsafe.Pointer(targetName)),
		credTypeGeneric,
		0,
		uintptr(unsafe.Pointer(&cred)),
	)
	if ret == 0 {
		if errno, ok := err.(syscall.Errno); ok && errno == 1168 { // ERROR_NOT_FOUND
			return "", ErrSecretNotFound
		}
		return "", fmt.Errorf("CredReadW: %w", err)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred)))

	if cred.CredentialBlobSize == 0 {
		return "", nil
	}
	blob := (*[1 << 20]byte)(unsafe.Pointer(cred.CredentialBlob))[:cred.CredentialBlobSize:cred.CredentialBlobSize]
	return string(blob), nil
}

func (w *WindowsCredentialStore) SetSecret(key, value string) error {
	targetName, err := windows.UTF16PtrFromString(key)
	if err != nil {
		return err
	}
	blob := []byte(value)
	cred := wincredential{
		Type:               credTypeGeneric,
		TargetName:         targetName,
		CredentialBlobSize: uint32(len(blob)),
		CredentialBlob:     uintptr(unsafe.Pointer(&blob[0])),
		Persist:            credPersistLocalMachine,
	}
	ret, _, err := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if ret == 0 {
		return fmt.Errorf("CredWriteW: %w", err)
	}
	return nil
}

func (w *WindowsCredentialStore) DeleteSecret(key string) error {
	targetName, err := windows.UTF16PtrFromString(key)
	if err != nil {
		return err
	}
	ret, _, err := procCredDeleteW.Call(
		uintptr(unsafe.Pointer(targetName)),
		credTypeGeneric,
		0,
	)
	if ret == 0 {
		return fmt.Errorf("CredDeleteW: %w", err)
	}
	return nil
}
