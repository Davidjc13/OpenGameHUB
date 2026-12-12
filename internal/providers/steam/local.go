package steam

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type LocalAccount struct {
	SteamID64   string
	AccountName string
	PersonaName string
	MostRecent  bool
	Timestamp   int64
}

type LocalAppEntry struct {
	AppID           int
	PlaytimeMinutes int
	LastPlayed      *time.Time
}

var (
	steamID64BlockRe = regexp.MustCompile(`"(\d{17})"\s*\{`)
	appsSectionRe    = regexp.MustCompile(`(?i)"apps"\s*\{`)
	appIDLineRe      = regexp.MustCompile(`^\s*"(\d{1,7})"(?:\s*\{)?\s*$`)
	ignoredLocalApps = map[int]bool{0: true, 7: true, 469: true, 753: true, 760: true, 767: true}
)

func ToAccountID(steamID64 string) (int64, error) {
	v, err := strconv.ParseInt(strings.TrimSpace(steamID64), 10, 64)
	if err != nil {
		return 0, err
	}
	return v & 0xFFFFFFFF, nil
}

// DetectActiveLocalAccount parses config/loginusers.vdf for the active Steam user.
func DetectActiveLocalAccount(steamDir string) *LocalAccount {
	if steamDir == "" {
		steamDir = FindSteamDir()
	}
	if steamDir == "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(steamDir, "config", "loginusers.vdf"))
	if err != nil {
		return nil
	}
	return ParseLoginUsersVDF(string(raw))
}

func ParseLoginUsersVDF(text string) *LocalAccount {
	matches := steamID64BlockRe.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return nil
	}

	var accounts []LocalAccount
	for _, idx := range matches {
		steamID := text[idx[2]:idx[3]]
		openBrace := idx[1] - 1
		block := extractBalancedBlock(text, openBrace)
		if block == "" {
			continue
		}
		acc := LocalAccount{SteamID64: steamID}
		for _, kv := range vdfPairRe.FindAllStringSubmatch(block, -1) {
			switch strings.ToLower(kv[1]) {
			case "accountname":
				acc.AccountName = kv[2]
			case "personaname":
				acc.PersonaName = kv[2]
			case "mostrecent":
				acc.MostRecent = kv[2] == "1"
			case "timestamp":
				acc.Timestamp, _ = strconv.ParseInt(kv[2], 10, 64)
			}
		}
		accounts = append(accounts, acc)
	}
	if len(accounts) == 0 {
		return nil
	}
	sort.SliceStable(accounts, func(i, j int) bool {
		if accounts[i].MostRecent != accounts[j].MostRecent {
			return accounts[i].MostRecent
		}
		return accounts[i].Timestamp > accounts[j].Timestamp
	})
	return &accounts[0]
}

// ReadLocalOwnedApps reads owned Steam apps from localconfig.vdf and librarycache/*.json
// for users without a Steam Web API key.
func ReadLocalOwnedApps(steamDir string) []LocalAppEntry {
	if steamDir == "" {
		steamDir = FindSteamDir()
	}
	acc := DetectActiveLocalAccount(steamDir)
	if acc == nil || steamDir == "" {
		return nil
	}
	accountID, err := ToAccountID(acc.SteamID64)
	if err != nil {
		return nil
	}

	userDataDir := filepath.Join(steamDir, "userdata", strconv.FormatInt(accountID, 10))
	byID := make(map[int]LocalAppEntry)

	if raw, err := os.ReadFile(filepath.Join(userDataDir, "config", "localconfig.vdf")); err == nil {
		for _, e := range ParseLocalConfigApps(string(raw)) {
			byID[e.AppID] = e
		}
	}

	cacheDir := filepath.Join(userDataDir, "config", "librarycache")
	if entries, err := os.ReadDir(cacheDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
				continue
			}
			base := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
			appID, err := strconv.Atoi(base)
			if err != nil || ignoredLocalApps[appID] {
				continue
			}
			if _, exists := byID[appID]; !exists {
				byID[appID] = LocalAppEntry{AppID: appID}
			}
		}
	}

	out := make([]LocalAppEntry, 0, len(byID))
	for _, v := range byID {
		if !ignoredLocalApps[v.AppID] {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AppID < out[j].AppID })
	return out
}

func ParseLocalConfigApps(text string) []LocalAppEntry {
	loc := appsSectionRe.FindStringIndex(text)
	if loc == nil {
		return nil
	}
	section := extractBalancedBlock(text, loc[1]-1)
	if section == "" {
		return nil
	}

	var results []LocalAppEntry
	currentID := 0
	playtime := 0
	var lastPlayedUnix int64

	flush := func() {
		if currentID > 0 && !ignoredLocalApps[currentID] {
			var lp *time.Time
			if lastPlayedUnix > 0 {
				t := time.Unix(lastPlayedUnix, 0).UTC()
				lp = &t
			}
			results = append(results, LocalAppEntry{
				AppID:           currentID,
				PlaytimeMinutes: playtime,
				LastPlayed:      lp,
			})
		}
		currentID = 0
		playtime = 0
		lastPlayedUnix = 0
	}

	for _, rawLine := range strings.Split(section, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if m := appIDLineRe.FindStringSubmatch(line); len(m) == 2 {
			flush()
			currentID, _ = strconv.Atoi(m[1])
			continue
		}
		if currentID == 0 {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, `"playtime"`) {
			if kv := vdfPairRe.FindStringSubmatch(line); len(kv) == 3 {
				playtime, _ = strconv.Atoi(kv[2])
			}
		} else if strings.HasPrefix(lower, `"lastplayed"`) {
			if kv := vdfPairRe.FindStringSubmatch(line); len(kv) == 3 {
				lastPlayedUnix, _ = strconv.ParseInt(kv[2], 10, 64)
			}
		} else if line == "}" {
			flush()
		}
	}
	flush()
	return results
}

func extractBalancedBlock(text string, openBrace int) string {
	if openBrace < 0 || openBrace >= len(text) || text[openBrace] != '{' {
		return ""
	}
	depth := 0
	for i := openBrace; i < len(text); i++ {
		if text[i] == '{' {
			depth++
		} else if text[i] == '}' {
			depth--
			if depth == 0 {
				return text[openBrace+1 : i]
			}
		}
	}
	return ""
}
