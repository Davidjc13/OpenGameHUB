package providers_test

import (
	"crypto/aes"
	"crypto/cipher"
	"strings"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/protowire"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/battlenet"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/riot"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/rockstar"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/ubisoft"
)

func TestUbisoftParseConfigurationsBytes(t *testing.T) {
	yamlGame := `
root:
  name: GAME_NAME
  thumb_image: ac_valhalla.jpg
  start_game:
    online:
      executables: []
  addons:
    - id: 999
localizations:
  default:
    GAME_NAME: Assassin's Creed Valhalla
`
	yamlDLC := `
root:
  name: Some DLC
  is_ulc: true
  start_game: {}
`
	var gameMsg []byte
	gameMsg = protowire.AppendTag(gameMsg, 1, protowire.WireVarint)
	gameMsg = protowire.AppendVarint(gameMsg, 5268)
	gameMsg = protowire.AppendBytes(gameMsg, 3, []byte(yamlGame))

	var dlcMsg []byte
	dlcMsg = protowire.AppendTag(dlcMsg, 1, protowire.WireVarint)
	dlcMsg = protowire.AppendVarint(dlcMsg, 999)
	dlcMsg = protowire.AppendBytes(dlcMsg, 3, []byte(yamlDLC))

	var collection []byte
	collection = protowire.AppendBytes(collection, 1, gameMsg)
	collection = protowire.AppendBytes(collection, 1, dlcMsg)

	entries, err := ubisoft.ParseConfigurationsBytes(collection)
	if err != nil {
		t.Fatalf("ParseConfigurationsBytes failed: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 non-DLC Ubisoft game, got %d", len(entries))
	}
	if entries[0].Title != "Assassin's Creed Valhalla" || entries[0].UplayID != 5268 {
		t.Errorf("unexpected ubisoft entry: %+v", entries[0])
	}
	if !strings.HasPrefix(entries[0].ThumbImageURL, ubisoft.AssetURLBase) {
		t.Errorf("expected Ubisoft CDN cover URL, got %q", entries[0].ThumbImageURL)
	}
}

func TestRiotCoverURLsAndCatalog(t *testing.T) {
	urls := riot.GetCoverURLs("valorant", "VALORANT", "")
	if len(urls) == 0 || !strings.Contains(urls[0], "images.igdb.com") {
		t.Fatalf("expected IGDB cover URL for VALORANT, got %v", urls)
	}
	entries := riot.ReadLibraryEntries()
	if len(entries) < 5 {
		t.Fatalf("expected at least 5 known Riot entries, got %d", len(entries))
	}
}

func TestRockstarDecryptAndParseTitles(t *testing.T) {
	plain := []byte(`{"tl":[{"tn":"rdr2","eo":true,"fn":"Red Dead Redemption 2"},{"tn":"launcher","eo":true}]}`)
	// PKCS7 pad and encrypt with zero key + zero IV
	padLen := aes.BlockSize - (len(plain) % aes.BlockSize)
	padded := append(append([]byte(nil), plain...), make([]byte, padLen)...)
	for i := len(plain); i < len(padded); i++ {
		padded[i] = byte(padLen)
	}
	var zeroKey [32]byte
	var zeroIV [16]byte
	blk, _ := aes.NewCipher(zeroKey[:])
	ct := make([]byte, len(padded))
	cipher.NewCBCEncrypter(blk, zeroIV[:]).CryptBlocks(ct, padded)

	dec, err := rockstar.DecryptTitlesDat(ct)
	if err != nil {
		t.Fatalf("DecryptTitlesDat failed: %v", err)
	}
	entries := rockstar.ParseTitlesJSON(dec)
	if len(entries) != 1 || entries[0].TitleID != "rdr2" {
		t.Fatalf("expected only rdr2 (launcher excluded), got %+v", entries)
	}
	if u := rockstar.GetCoverURL("rdr2", "Red Dead Redemption 2"); !strings.Contains(u, "reddeadredemption2.jpg") {
		t.Errorf("unexpected Rockstar cover URL: %q", u)
	}
}

func TestBattleNetParseProductDBAndCovers(t *testing.T) {
	var baseState []byte
	baseState = protowire.AppendTag(baseState, 1, protowire.WireVarint)
	baseState = protowire.AppendVarint(baseState, 0) // installed=false
	baseState = protowire.AppendTag(baseState, 2, protowire.WireVarint)
	baseState = protowire.AppendVarint(baseState, 1) // playable=true

	var cachedState []byte
	cachedState = protowire.AppendBytes(cachedState, 1, baseState)

	var installMsg []byte
	installMsg = protowire.AppendBytes(installMsg, 1, []byte("prometheus"))
	installMsg = protowire.AppendBytes(installMsg, 2, []byte("Pro"))
	installMsg = protowire.AppendBytes(installMsg, 4, cachedState)

	var agentMsg []byte
	agentMsg = protowire.AppendBytes(agentMsg, 1, []byte("agent"))

	var dbBytes []byte
	dbBytes = protowire.AppendBytes(dbBytes, 1, installMsg)
	dbBytes = protowire.AppendBytes(dbBytes, 1, agentMsg)

	entries := battlenet.ParseProductDBBytes(dbBytes)
	if len(entries) != 1 {
		t.Fatalf("expected 1 Battle.net entry (agent excluded), got %+v", entries)
	}
	if entries[0].ProductID != "Pro" || entries[0].Title != "Overwatch 2" || !entries[0].Playable {
		t.Errorf("unexpected Battle.net entry: %+v", entries[0])
	}
	urls := battlenet.GetCoverURLs("Pro", "Overwatch 2")
	if len(urls) == 0 || !strings.Contains(urls[0], "co1sgx") {
		t.Errorf("expected Overwatch 2 IGDB cover, got %v", urls)
	}
}
