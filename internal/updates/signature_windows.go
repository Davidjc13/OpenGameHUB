//go:build windows

package updates

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modWintrust                        = windows.NewLazySystemDLL("wintrust.dll")
	procWTHelperProvDataFromStateData  = modWintrust.NewProc("WTHelperProvDataFromStateData")
	procWTHelperGetProvSignerFromChain = modWintrust.NewProc("WTHelperGetProvSignerFromChain")
)

// cryptProviderSgnr mirrors the leading fields of CRYPT_PROVIDER_SGNR (wintrust.h).
type cryptProviderSgnr struct {
	Size           uint32
	VerifyAsOf     windows.Filetime
	CertChainCount uint32
	CertChain      *cryptProviderCert
}

// cryptProviderCert mirrors the leading fields of CRYPT_PROVIDER_CERT (wintrust.h).
type cryptProviderCert struct {
	Size uint32
	Cert *windows.CertContext
}

// uintptrToPointer converts a pointer returned by a Win32 call (memory owned by
// wintrust.dll, not by the Go heap) into an unsafe.Pointer.
func uintptrToPointer(u uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&u))
}

// VerifyInstallerSignature checks the file's embedded Authenticode signature with
// WinVerifyTrust (WINTRUST_ACTION_GENERIC_VERIFY_V2, whole-chain revocation) and
// returns the signing certificate's display name. It returns ErrInstallerUnsigned
// when the file has no signature, and another error when the signature is invalid,
// untrusted or revoked.
func VerifyInstallerSignature(path string) (signer string, err error) {
	path16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	fileInfo := &windows.WinTrustFileInfo{
		Size:     uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})),
		FilePath: path16,
	}
	data := &windows.WinTrustData{
		Size:                            uint32(unsafe.Sizeof(windows.WinTrustData{})),
		UIChoice:                        windows.WTD_UI_NONE,
		RevocationChecks:                windows.WTD_REVOKE_WHOLECHAIN,
		UnionChoice:                     windows.WTD_CHOICE_FILE,
		StateAction:                     windows.WTD_STATEACTION_VERIFY,
		ProvFlags:                       windows.WTD_REVOCATION_CHECK_CHAIN_EXCLUDE_ROOT,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(fileInfo),
	}

	verifyErr := windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, data)
	if verifyErr == nil {
		signer = signerDisplayName(data.StateData)
	}
	data.StateAction = windows.WTD_STATEACTION_CLOSE
	_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, data)

	if verifyErr != nil {
		var errno windows.Errno
		if errors.As(verifyErr, &errno) {
			switch windows.Handle(errno) {
			case windows.TRUST_E_NOSIGNATURE, windows.TRUST_E_SUBJECT_FORM_UNKNOWN, windows.TRUST_E_PROVIDER_UNKNOWN:
				return "", ErrInstallerUnsigned
			}
		}
		return "", fmt.Errorf("WinVerifyTrust: %w", verifyErr)
	}
	if signer == "" {
		return "", errors.New("could not read the installer's signing certificate")
	}
	return signer, nil
}

// signerDisplayName returns the simple display name of the primary signer's
// certificate, or "" if it cannot be read.
func signerDisplayName(state windows.Handle) string {
	if state == 0 {
		return ""
	}
	if err := procWTHelperProvDataFromStateData.Find(); err != nil {
		return ""
	}
	provData, _, _ := procWTHelperProvDataFromStateData.Call(uintptr(state))
	if provData == 0 {
		return ""
	}
	sgnrPtr, _, _ := procWTHelperGetProvSignerFromChain.Call(provData, 0, 0, 0)
	if sgnrPtr == 0 {
		return ""
	}
	sgnr := (*cryptProviderSgnr)(uintptrToPointer(sgnrPtr))
	if sgnr.CertChainCount == 0 || sgnr.CertChain == nil || sgnr.CertChain.Cert == nil {
		return ""
	}
	cert := sgnr.CertChain.Cert
	n := windows.CertGetNameString(cert, windows.CERT_NAME_SIMPLE_DISPLAY_TYPE, 0, nil, nil, 0)
	if n <= 1 {
		return ""
	}
	buf := make([]uint16, n)
	windows.CertGetNameString(cert, windows.CERT_NAME_SIMPLE_DISPLAY_TYPE, 0, nil, &buf[0], n)
	return windows.UTF16ToString(buf)
}
