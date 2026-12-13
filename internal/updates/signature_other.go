//go:build !windows

package updates

// VerifyInstallerSignature is only implemented on Windows; elsewhere every file
// is reported as unsigned.
func VerifyInstallerSignature(path string) (signer string, err error) {
	return "", ErrInstallerUnsigned
}
