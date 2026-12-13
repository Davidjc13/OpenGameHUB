package providers_test

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha3"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/providers/ea"
)

func encryptTestIS(plaintext string, key [32]byte, iv [16]byte) []byte {
	raw := []byte(plaintext)
	pad := aes.BlockSize - (len(raw) % aes.BlockSize)
	padded := append(raw, bytes.Repeat([]byte{byte(pad)}, pad)...)

	blk, _ := aes.NewCipher(key[:])
	ct := make([]byte, len(padded))
	cipher.NewCBCEncrypter(blk, iv[:]).CryptBlocks(ct, padded)

	header := make([]byte, ea.InstallInfoHeaderSkipBytes)
	return append(header, ct...)
}

func TestEADesktopPrecomputedIVMatchesSHA3(t *testing.T) {
	iv := ea.InstallInfoIV()
	sum := sha3.Sum256([]byte("allUsersGenericIdIS"))
	if !bytes.Equal(sum[:16], iv[:]) {
		t.Fatalf("IV mismatch: computed %x vs precomputed %x", sum[:16], iv)
	}
}

func TestEADesktopKeyDerivationAndDecryptRoundTrip(t *testing.T) {
	hw := ea.HardwareInfo{
		BaseBoardManufacturer:   "ASUSTeK COMPUTER INC.",
		BaseBoardSerialNumber:   "MB-12345",
		BIOSManufacturer:        "American Megatrends Inc.",
		BIOSSerialNumber:        "System Serial Number",
		VolumeSerialNumber:      "A1B2C3D4",
		VideoControllerDeviceID: `PCI\VEN_10DE&DEV_2684\4&1234`,
		ProcessorManufacturer:   "GenuineIntel",
		ProcessorID:             "BFEBFBFF000B0671",
		ProcessorName:           "Intel(R) Core(TM) i7",
	}
	key := ea.DeriveInstallInfoKey(hw)
	if len(hex.EncodeToString(key[:])) != 64 {
		t.Fatal("expected 32-byte SHA3-256 key")
	}

	iv := ea.InstallInfoIV()
	sampleJSON := `{"installInfos":[{"softwareId":"Origin.OFR.50.0001","baseSlug":"mass-effect","installedStatus":"NotInstalled"}]}`
	encrypted := encryptTestIS(sampleJSON, key, iv)

	plain, err := ea.DecryptInstallInfoBytes(encrypted, key, iv)
	if err != nil {
		t.Fatalf("DecryptInstallInfoBytes failed: %v", err)
	}
	if plain != sampleJSON {
		t.Fatalf("plaintext mismatch:\ngot:  %s\nwant: %s", plain, sampleJSON)
	}
}

func TestParseSMBIOSTable(t *testing.T) {
	var tbl bytes.Buffer
	// Type 0 (BIOS): length 6, vendor string #1 at offset 4
	tbl.Write([]byte{0, 6, 0, 0, 1, 0})
	tbl.WriteString("AMI BIOS\x00\x00")
	// Type 1 (System): length 8, serial string #1 at offset 7
	tbl.Write([]byte{1, 8, 1, 0, 0, 0, 0, 1})
	tbl.WriteString("SYS-SER-99\x00\x00")
	// Type 2 (BaseBoard): length 8, vendor #1 at offset 4, serial #2 at offset 7
	tbl.Write([]byte{2, 8, 2, 0, 1, 0, 0, 2})
	tbl.WriteString("MSI\x00BOARD-SER-42\x00\x00")
	// Type 127 (End)
	tbl.Write([]byte{127, 4, 3, 0, 0, 0})

	info := ea.ParseSMBIOSTable(tbl.Bytes())
	if info.BIOSVendor != "AMI BIOS" || info.SystemSerial != "SYS-SER-99" ||
		info.BoardVendor != "MSI" || info.BoardSerial != "BOARD-SER-42" {
		t.Fatalf("unexpected SMBIOS parse result: %+v", info)
	}
}

func TestCollectHardwareCandidatesNonEmpty(t *testing.T) {
	cands := ea.CollectHardwareCandidates()
	if len(cands) == 0 {
		t.Fatal("expected at least 1 hardware candidate")
	}
	c := cands[0]
	if c.VolumeSerialNumber == "" || len(c.ProcessorID) != 16 || c.ProcessorName == "" {
		t.Fatalf("incomplete local hardware info: %+v", c)
	}
	if !strings.Contains(c.FormatHardwareString(), ";") {
		t.Fatal("expected semicolon-delimited hardware string")
	}
}
