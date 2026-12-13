package updates

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInstallerUnsigned is returned by VerifyInstallerSignature when the installer
// carries no Authenticode signature at all.
var ErrInstallerUnsigned = errors.New("installer has no Authenticode signature")

// Signature policy, set at build time with -ldflags, for example:
//
//	-X github.com/Davidjc13/OpenGameHUB/internal/updates.requireSignedInstaller=true
//	-X 'github.com/Davidjc13/OpenGameHUB/internal/updates.expectedPublisher=Your Name'
//
// Releases are not code-signed yet, so by default an unsigned installer is still
// accepted. A signed installer must always carry a valid signature, and, when
// expectedPublisher is set, be signed by that publisher.
var (
	requireSignedInstaller = "false"
	expectedPublisher      = ""
)

// SignaturePolicy decides which installers the updater may run.
type SignaturePolicy struct {
	// RequireSigned rejects installers without an Authenticode signature.
	RequireSigned bool
	// ExpectedPublisher, when set, must equal the signing certificate's
	// simple display name (case-insensitive).
	ExpectedPublisher string
}

// DefaultSignaturePolicy returns the policy baked in at build time.
func DefaultSignaturePolicy() SignaturePolicy {
	return SignaturePolicy{
		RequireSigned:     strings.EqualFold(strings.TrimSpace(requireSignedInstaller), "true"),
		ExpectedPublisher: strings.TrimSpace(expectedPublisher),
	}
}

// Check applies the policy to the result of a signature verification:
// signer is the signing certificate's display name and verifyErr the error
// returned by the verifier (nil when the signature is valid).
func (p SignaturePolicy) Check(signer string, verifyErr error) error {
	switch {
	case errors.Is(verifyErr, ErrInstallerUnsigned):
		if p.RequireSigned {
			return verifyErr
		}
		return nil
	case verifyErr != nil:
		return fmt.Errorf("installer signature is not valid: %w", verifyErr)
	}
	if p.ExpectedPublisher != "" && !strings.EqualFold(strings.TrimSpace(signer), p.ExpectedPublisher) {
		return fmt.Errorf("installer is signed by %q, expected %q", signer, p.ExpectedPublisher)
	}
	return nil
}
