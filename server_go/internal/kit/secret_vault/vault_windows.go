//go:build windows

package secretvault

import (
	"encoding/base64"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func protectPlatform(plain, domain string) (string, error) {
	inBlob := bytesToDataBlob([]byte(plain))
	entropy := bytesToDataBlob([]byte(domain))
	var outBlob windows.DataBlob
	if err := windows.CryptProtectData(
		inBlob,
		nil,
		entropy,
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&outBlob,
	); err != nil {
		return "", fmt.Errorf("secret_vault: dpapi protect failed: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(outBlob.Data)))

	cipherBytes := unsafe.Slice(outBlob.Data, outBlob.Size)
	return PrefixDPAPI + base64.StdEncoding.EncodeToString(cipherBytes), nil
}

func unprotectPlatform(stored, domain string) (string, error) {
	if !strings.HasPrefix(stored, PrefixDPAPI) {
		return "", ErrUnknownFormat
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, PrefixDPAPI))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidCipher, err)
	}
	if len(raw) == 0 {
		return "", nil
	}
	inBlob := bytesToDataBlob(raw)
	entropy := bytesToDataBlob([]byte(domain))
	var outBlob windows.DataBlob
	if err := windows.CryptUnprotectData(
		inBlob,
		nil,
		entropy,
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&outBlob,
	); err != nil {
		return "", fmt.Errorf("secret_vault: dpapi unprotect failed: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(outBlob.Data)))

	plainBytes := unsafe.Slice(outBlob.Data, outBlob.Size)
	return string(plainBytes), nil
}

func bytesToDataBlob(data []byte) *windows.DataBlob {
	if len(data) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{
		Size: uint32(len(data)),
		Data: &data[0],
	}
}
