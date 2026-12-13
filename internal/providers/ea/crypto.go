package ea

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1"
	"crypto/sha3"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

const (
	eaAllUsersGenericID = "allUsersGenericId"
	eaInstallInfoTag    = "IS"
	// InstallInfoHeaderSkipBytes is the fixed header prefix before AES-CBC ciphertext in EA's IS file.
	InstallInfoHeaderSkipBytes = 64
	eaHeaderSkipBytes          = InstallInfoHeaderSkipBytes
)

// HardwareInfo holds the 9 Windows hardware identifiers used by EA Desktop to derive
// the AES-256-CBC key for %ProgramData%\EA Desktop\...\IS.
type HardwareInfo struct {
	BaseBoardManufacturer   string
	BaseBoardSerialNumber   string
	BIOSManufacturer        string
	BIOSSerialNumber        string
	VolumeSerialNumber      string
	VideoControllerDeviceID string
	ProcessorManufacturer   string
	ProcessorID             string
	ProcessorName           string
}

var eaPrecomputedIV = [16]byte{
	0x84, 0xef, 0xc4, 0xb8, 0x36, 0x11, 0x9c, 0x20,
	0x41, 0x93, 0x98, 0xc3, 0xf3, 0xf2, 0xbc, 0xef,
}

// InstallInfoIV returns the 16-byte AES-CBC IV used for EA Desktop's encrypted IS file.
func InstallInfoIV() [16]byte {
	return eaPrecomputedIV
}

func (h HardwareInfo) FormatHardwareString() string {
	var b strings.Builder
	b.WriteString(h.BaseBoardManufacturer)
	b.WriteByte(';')
	b.WriteString(h.BaseBoardSerialNumber)
	b.WriteByte(';')
	b.WriteString(h.BIOSManufacturer)
	b.WriteByte(';')
	b.WriteString(h.BIOSSerialNumber)
	b.WriteByte(';')
	b.WriteString(h.VolumeSerialNumber)
	b.WriteByte(';')
	b.WriteString(h.VideoControllerDeviceID)
	b.WriteByte(';')
	b.WriteString(h.ProcessorManufacturer)
	b.WriteByte(';')
	b.WriteString(h.ProcessorID)
	b.WriteByte(';')
	b.WriteString(h.ProcessorName)
	b.WriteByte(';')
	return b.String()
}

// toASCIIBytes mirrors .NET Encoding.ASCII.GetBytes (non-ASCII runes become '?').
func toASCIIBytes(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r <= 0x7f {
			out = append(out, byte(r))
		} else {
			out = append(out, '?')
		}
	}
	return out
}

// DeriveInstallInfoKey computes EA Desktop's 32-byte AES key from hardware identifiers:
// key = SHA3-256("allUsersGenericIdIS" + lowercase(hex(SHA1(hardwareString)))).
func DeriveInstallInfoKey(hw HardwareInfo) [32]byte {
	hwSHA1 := sha1.Sum(toASCIIBytes(hw.FormatHardwareString()))
	hashInput := eaAllUsersGenericID + eaInstallInfoTag + hex.EncodeToString(hwSHA1[:])
	return sha3.Sum256(toASCIIBytes(hashInput))
}

// DecryptInstallInfoBytes decrypts EA Desktop's encrypted IS file bytes using key and IV.
func DecryptInstallInfoBytes(raw []byte, key [32]byte, iv [16]byte) (string, error) {
	if len(raw) <= eaHeaderSkipBytes {
		return "", errors.New("install info file too short")
	}
	ciphertext := raw[eaHeaderSkipBytes:]
	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return "", fmt.Errorf("invalid ciphertext length %d", len(ciphertext))
	}

	blk, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	plain := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(blk, iv[:]).CryptBlocks(plain, ciphertext)

	unpadded, err := pkcs7Unpad(plain, aes.BlockSize)
	if err != nil {
		return "", err
	}
	return string(unpadded), nil
}

// DecryptInstallInfoFileNative decrypts EA Desktop's IS file in pure Go by probing
// the local machine's hardware fingerprint across all detected GPU PNPDeviceIDs.
func DecryptInstallInfoFileNative(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	candidates := CollectHardwareCandidates()
	for _, hw := range candidates {
		key := DeriveInstallInfoKey(hw)
		plain, err := DecryptInstallInfoBytes(raw, key, eaPrecomputedIV)
		if err == nil && strings.Contains(plain, "installInfos") {
			return plain, nil
		}
	}
	return "", errors.New("unable to decrypt EA InstallInfo with local hardware fingerprint")
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, errors.New("invalid padded length")
	}
	pad := int(data[len(data)-1])
	if pad == 0 || pad > blockSize || pad > len(data) {
		return nil, errors.New("invalid pkcs7 padding")
	}
	for i := len(data) - pad; i < len(data); i++ {
		if int(data[i]) != pad {
			return nil, errors.New("corrupt pkcs7 padding")
		}
	}
	return data[:len(data)-pad], nil
}
