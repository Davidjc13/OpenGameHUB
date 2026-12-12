//go:build windows

package winapi

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	modCrypt32             = syscall.NewLazyDLL("crypt32.dll")
	procCryptProtectData   = modCrypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = modCrypt32.NewProc("CryptUnprotectData")
	modKernel32            = syscall.NewLazyDLL("kernel32.dll")
	procLocalFree          = modKernel32.NewProc("LocalFree")
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func newBlob(data []byte) *dataBlob {
	if len(data) == 0 {
		return &dataBlob{}
	}
	return &dataBlob{
		cbData: uint32(len(data)),
		pbData: &data[0],
	}
}

func (b *dataBlob) toBytes() []byte {
	if b.cbData == 0 || b.pbData == nil {
		return nil
	}
	out := make([]byte, b.cbData)
	copy(out, unsafe.Slice(b.pbData, b.cbData))
	return out
}

// ProtectData encrypts plaintext using Windows DPAPI (CurrentUser scope, null entropy),
// byte-for-byte compatible with .NET ProtectedData.Protect(data, null, DataProtectionScope.CurrentUser).
func ProtectData(plaintext []byte) ([]byte, error) {
	inBlob := newBlob(plaintext)
	var outBlob dataBlob

	r, _, err := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(inBlob)),
		0, // szDataDescr
		0, // pOptionalEntropy (null)
		0, // pvReserved
		0, // pPromptStruct
		0, // dwFlags (CurrentUser)
		uintptr(unsafe.Pointer(&outBlob)),
	)
	if r == 0 {
		return nil, fmt.Errorf("CryptProtectData failed: %w", err)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(outBlob.pbData)))

	return outBlob.toBytes(), nil
}

// UnprotectData decrypts a Windows DPAPI blob created by CurrentUser scope with null entropy.
func UnprotectData(ciphertext []byte) ([]byte, error) {
	inBlob := newBlob(ciphertext)
	var outBlob dataBlob

	r, _, err := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(inBlob)),
		0, // ppszDataDescr
		0, // pOptionalEntropy (null)
		0, // pvReserved
		0, // pPromptStruct
		0, // dwFlags (CurrentUser)
		uintptr(unsafe.Pointer(&outBlob)),
	)
	if r == 0 {
		return nil, fmt.Errorf("CryptUnprotectData failed: %w", err)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(outBlob.pbData)))

	return outBlob.toBytes(), nil
}
