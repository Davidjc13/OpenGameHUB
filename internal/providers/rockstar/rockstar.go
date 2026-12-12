package rockstar

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

type CatalogEntry struct {
	TitleID     string
	Title       string
	InstallPath string
}

type knownTitle struct {
	TitleID string
	Title   string
	Aliases []string
}

var knownTitles = []knownTitle{
	{"gta5", "Grand Theft Auto V", []string{"Grand Theft Auto V", "Grand Theft Auto V Legacy"}},
	{"gta5_gen9", "Grand Theft Auto V Enhanced", []string{"Grand Theft Auto V Enhanced"}},
	{"rdr2", "Red Dead Redemption 2", []string{"Red Dead Redemption 2"}},
	{"rdr", "Red Dead Redemption", []string{"Red Dead Redemption"}},
	{"gta4", "Grand Theft Auto IV", []string{"Grand Theft Auto IV"}},
	{"gta3", "Grand Theft Auto III", []string{"Grand Theft Auto III"}},
	{"gtavc", "Grand Theft Auto: Vice City", []string{"Grand Theft Auto: Vice City"}},
	{"gtasa", "Grand Theft Auto: San Andreas", []string{"Grand Theft Auto: San Andreas"}},
	{"bully", "Bully: Scholarship Edition", []string{"Bully: Scholarship Edition"}},
	{"lanoire", "L.A. Noire", []string{"L.A. Noire: Complete Edition", "L.A. Noire"}},
	{"mp3", "Max Payne 3", []string{"Max Payne 3"}},
	{"lanoirevr", "L.A. Noire: The VR Case Files", []string{"L.A. Noire: The VR Case Files"}},
	{"gta3unreal", "Grand Theft Auto III - The Definitive Edition", []string{"GTA III - Definitive Edition"}},
	{"gtavcunreal", "Grand Theft Auto: Vice City - The Definitive Edition", []string{"GTA Vice City - Definitive Edition"}},
	{"gtasaunreal", "Grand Theft Auto: San Andreas - The Definitive Edition", []string{"GTA San Andreas - Definitive Edition"}},
}

var excludedTitleIDs = map[string]bool{
	"launcher":      true,
	"rdr2_sp_steam": true,
	"rdr2_sp_rgl":   true,
	"rdr2_sp":       true,
	"rdr2_rdo":      true,
	"rdr2_sp_epic":  true,
	"gtatrilogy":    true,
	"rhf43f":        true,
}

const fobBaseURL = "https://media-rockstargames-com.akamaized.net/rockstargames-newsite/img/global/games/fob/1280/"

var fobSlugByTitleID = map[string]string{
	"rdr2":        "reddeadredemption2",
	"rdr":         "reddeadredemption",
	"gta5":        "gta",
	"gta5_gen9":   "gta",
	"gta3":        "grandtheftauto3",
	"gtavc":       "vicecity",
	"gtasa":       "sanandreas",
	"bully":       "bully",
	"lanoire":     "lanoire",
	"lanoirevr":   "lanoire",
	"mp3":         "maxpayne3",
	"gta3unreal":  "gtatrilogy",
	"gtavcunreal": "gtatrilogy",
	"gtasaunreal": "gtatrilogy",
}

var igdbByTitleID = map[string]string{
	"gta5":        "co2l7z",
	"gta5_gen9":   "co2l7z",
	"rdr2":        "co1wyy",
	"rdr":         "co8hl7",
	"gta4":        "co2l7y",
	"gta3":        "co2l7x",
	"gtavc":       "co2l7w",
	"gtasa":       "co2l7v",
	"bully":       "co1rf3",
	"lanoire":     "co1rf2",
	"lanoirevr":   "co1rf2",
	"mp3":         "co1rf1",
	"gta3unreal":  "co5s5v",
	"gtavcunreal": "co5s5u",
	"gtasaunreal": "co5s5t",
}

func FindLauncherExecutable() string {
	for _, access := range []uint32{registry.QUERY_VALUE | registry.WOW64_64KEY, registry.QUERY_VALUE | registry.WOW64_32KEY} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Rockstar Games\Launcher`, access)
		if err == nil {
			dir, _, err := k.GetStringValue("InstallFolder")
			_ = k.Close()
			if err == nil && strings.TrimSpace(dir) != "" {
				cand := filepath.Join(strings.TrimSpace(dir), "Launcher.exe")
				if st, err := os.Stat(cand); err == nil && !st.IsDir() {
					return cand
				}
			}
		}
	}
	for _, c := range []string{
		`C:\Program Files\Rockstar Games\Launcher\Launcher.exe`,
		`C:\Program Files (x86)\Rockstar Games\Launcher\Launcher.exe`,
	} {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

func ScanCloudGames(installed []domain.UnifiedGame) []domain.UnifiedGame {
	launcherExe := FindLauncherExecutable()
	if launcherExe == "" {
		return nil
	}

	entries := ReadLibraryEntries()
	var out []domain.UnifiedGame
	for _, entry := range entries {
		if entry.InstallPath != "" {
			if st, err := os.Stat(entry.InstallPath); err == nil && st.IsDir() {
				continue
			}
		}
		if matchesAnyInstalled(installed, entry) {
			continue
		}
		coverURL := GetCoverURL(entry.TitleID, entry.Title)
		g := domain.UnifiedGame{
			Id:              "rockstar:catalog:" + strings.ToLower(entry.TitleID),
			Platform:        domain.PlatformRockstar,
			PlatformGameId:  entry.TitleID,
			Title:           entry.Title,
			IsInstalled:     false,
			CatalogCoverUrl: coverURL,
			LaunchSpec:      domain.LauncherArgsLaunch(launcherExe, "-enableFullMode -install="+entry.TitleID),
		}
		if !domain.IsExcluded(g) {
			out = append(out, g)
		}
	}
	return out
}

func ReadLibraryEntries() []CatalogEntry {
	pd := os.Getenv("PROGRAMDATA")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	base := filepath.Join(pd, "Rockstar Games", "Launcher")
	byID := make(map[string]CatalogEntry)

	for _, name := range []string{"titles.dat", "recognised_titles.dat"} {
		raw, err := os.ReadFile(filepath.Join(base, name))
		if err != nil {
			continue
		}
		jsonStr, err := DecryptTitlesDat(raw)
		if err != nil {
			continue
		}
		for _, e := range ParseTitlesJSON(jsonStr) {
			key := strings.ToLower(e.TitleID)
			if excludedTitleIDs[key] {
				continue
			}
			byID[key] = e
		}
	}

	out := make([]CatalogEntry, 0, len(byID))
	for _, v := range byID {
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out
}

// DecryptTitlesDat decrypts Rockstar's AES-256-CBC (zero key + zero IV) titles.dat payload.
func DecryptTitlesDat(ciphertext []byte) (string, error) {
	if len(ciphertext) == 0 {
		return "", fmt.Errorf("empty rockstar dat")
	}
	// If already plain JSON (e.g. unit test fixture), accept directly.
	trimmed := strings.TrimSpace(string(ciphertext))
	if strings.HasPrefix(trimmed, "{") {
		return trimmed, nil
	}
	if len(ciphertext)%aes.BlockSize != 0 {
		return "", fmt.Errorf("invalid rockstar dat block size")
	}
	var zeroKey [32]byte
	var zeroIV [16]byte
	blk, err := aes.NewCipher(zeroKey[:])
	if err != nil {
		return "", err
	}
	plain := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(blk, zeroIV[:]).CryptBlocks(plain, ciphertext)

	// Strip PKCS7 padding or trailing null bytes
	if pad := int(plain[len(plain)-1]); pad > 0 && pad <= aes.BlockSize && pad <= len(plain) {
		validPad := true
		for i := len(plain) - pad; i < len(plain); i++ {
			if int(plain[i]) != pad {
				validPad = false
				break
			}
		}
		if validPad {
			plain = plain[:len(plain)-pad]
		}
	}
	s := strings.TrimRight(string(plain), "\x00 \t\r\n")
	if idx := strings.IndexByte(s, '{'); idx >= 0 {
		if last := strings.LastIndexByte(s, '}'); last > idx {
			return s[idx : last+1], nil
		}
	}
	return s, nil
}

func ParseTitlesJSON(jsonStr string) []CatalogEntry {
	var root map[string]json.RawMessage
	if err := json.Unmarshal([]byte(jsonStr), &root); err != nil {
		return nil
	}
	var out []CatalogEntry
	if tlRaw, ok := root["tl"]; ok {
		var arr []map[string]any
		if json.Unmarshal(tlRaw, &arr) == nil {
			for _, obj := range arr {
				if e, ok := parseTitleObj(obj, ""); ok {
					out = append(out, e)
				}
			}
		}
	}
	if recRaw, ok := root["titles"]; ok {
		var arr []map[string]any
		if json.Unmarshal(recRaw, &arr) == nil {
			for _, obj := range arr {
				if e, ok := parseTitleObj(obj, ""); ok {
					out = append(out, e)
				}
			}
		} else {
			var dict map[string]map[string]any
			if json.Unmarshal(recRaw, &dict) == nil {
				for k, obj := range dict {
					if e, ok := parseTitleObj(obj, k); ok {
						out = append(out, e)
					}
				}
			}
		}
	}
	return out
}

func parseTitleObj(obj map[string]any, fallbackID string) (CatalogEntry, bool) {
	titleID := firstString(obj, "tn", "titleName", "titleId", "id")
	if titleID == "" {
		titleID = fallbackID
	}
	titleID = strings.TrimSpace(titleID)
	if titleID == "" || excludedTitleIDs[strings.ToLower(titleID)] {
		return CatalogEntry{}, false
	}

	// Ownership check: Rockstar uses "eo"/"owned"/"entitled" or explicit install path
	installPath := firstString(obj, "ip", "installPath", "installFolder")
	owned := firstBool(obj, "eo", "owned", "entitled", "isOwned") || installPath != ""
	if !owned {
		return CatalogEntry{}, false
	}

	displayName := firstString(obj, "fn", "friendlyName", "displayName", "name")
	title := resolveTitle(titleID, displayName)
	return CatalogEntry{TitleID: titleID, Title: title, InstallPath: installPath}, true
}

func TryResolveTitleID(platformGameID, title string) string {
	for _, k := range knownTitles {
		if strings.EqualFold(k.TitleID, platformGameID) {
			return k.TitleID
		}
		for _, a := range k.Aliases {
			if strings.EqualFold(a, platformGameID) {
				return k.TitleID
			}
		}
	}
	norm := domain.NormalizeTitle(title)
	for _, k := range knownTitles {
		if strings.EqualFold(k.Title, norm) {
			return k.TitleID
		}
		for _, a := range k.Aliases {
			if strings.EqualFold(a, norm) {
				return k.TitleID
			}
		}
	}
	return ""
}

func GetCoverURL(platformGameID, title string) string {
	id := TryResolveTitleID(platformGameID, title)
	if id == "" {
		return ""
	}
	if slug, ok := fobSlugByTitleID[strings.ToLower(id)]; ok {
		return fobBaseURL + slug + ".jpg"
	}
	if igdb, ok := igdbByTitleID[strings.ToLower(id)]; ok {
		return "https://images.igdb.com/igdb/image/upload/t_cover_big/" + igdb + ".jpg"
	}
	return ""
}

func GetCoverURLs(platformGameID, title string) []string {
	id := strings.ToLower(TryResolveTitleID(platformGameID, title))
	if id == "" {
		return nil
	}
	var urls []string
	if slug, ok := fobSlugByTitleID[id]; ok {
		urls = append(urls, fobBaseURL+slug+".jpg")
	}
	if igdb, ok := igdbByTitleID[id]; ok {
		urls = append(urls, "https://images.igdb.com/igdb/image/upload/t_cover_big/"+igdb+".jpg")
	}
	return urls
}

func EnrichCatalogCoverURLs(games []domain.UnifiedGame) {
	for i := range games {
		if games[i].Platform != domain.PlatformRockstar || games[i].CatalogCoverUrl != "" {
			continue
		}
		if u := GetCoverURL(games[i].PlatformGameId, games[i].Title); u != "" {
			games[i].CatalogCoverUrl = u
		}
	}
}

func resolveTitle(titleID, displayName string) string {
	if strings.TrimSpace(displayName) != "" && !strings.EqualFold(displayName, titleID) {
		return strings.TrimSpace(displayName)
	}
	for _, k := range knownTitles {
		if strings.EqualFold(k.TitleID, titleID) {
			return k.Title
		}
	}
	parts := strings.Split(titleID, "_")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

func matchesAnyInstalled(installed []domain.UnifiedGame, entry CatalogEntry) bool {
	normEntry := strings.ToLower(domain.NormalizeTitle(entry.Title))
	for _, g := range installed {
		if g.Platform != domain.PlatformRockstar {
			continue
		}
		if strings.EqualFold(g.PlatformGameId, entry.TitleID) {
			return true
		}
		if strings.ToLower(domain.NormalizeTitle(g.Title)) == normEntry {
			return true
		}
	}
	return false
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func firstBool(m map[string]any, keys ...string) bool {
	for _, k := range keys {
		switch v := m[k].(type) {
		case bool:
			if v {
				return true
			}
		case float64:
			if v != 0 {
				return true
			}
		}
	}
	return false
}
