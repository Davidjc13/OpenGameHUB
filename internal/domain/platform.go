package domain

import "strings"

// Platform mirrors OpenGameHUB.Domain.Enums.Platform integer values 1:1
// so existing SQLite library.db rows stay completely compatible.
type Platform int

const (
	PlatformUnknown   Platform = 0
	PlatformSteam     Platform = 1
	PlatformEpic      Platform = 2
	PlatformGog       Platform = 3
	PlatformUbisoft   Platform = 4
	PlatformEa        Platform = 5
	PlatformBattleNet Platform = 6
	PlatformRockstar  Platform = 7
	PlatformRiot      Platform = 8
	PlatformGamePass  Platform = 9
	PlatformCustom    Platform = 10
)

func (p Platform) Label() string {
	switch p {
	case PlatformSteam:
		return "Steam"
	case PlatformEpic:
		return "Epic"
	case PlatformGog:
		return "Gog"
	case PlatformUbisoft:
		return "Ubisoft"
	case PlatformEa:
		return "EA"
	case PlatformBattleNet:
		return "Battle.net"
	case PlatformRockstar:
		return "Rockstar"
	case PlatformRiot:
		return "Riot"
	case PlatformGamePass:
		return "Game Pass"
	case PlatformCustom:
		return "Custom"
	default:
		return "Unknown"
	}
}

func (p Platform) Slug() string {
	switch p {
	case PlatformSteam:
		return "steam"
	case PlatformEpic:
		return "epic"
	case PlatformGog:
		return "gog"
	case PlatformUbisoft:
		return "ubisoft"
	case PlatformEa:
		return "ea"
	case PlatformBattleNet:
		return "battlenet"
	case PlatformRockstar:
		return "rockstar"
	case PlatformRiot:
		return "riot"
	case PlatformGamePass:
		return "gamepass"
	case PlatformCustom:
		return "custom"
	default:
		return "unknown"
	}
}

// Priority mirrors GameLibraryMerger.GetPlatformPriority.
func (p Platform) Priority() int {
	switch p {
	case PlatformRiot:
		return 100
	case PlatformSteam:
		return 95
	case PlatformUbisoft:
		return 90
	case PlatformEa:
		return 88
	case PlatformGog:
		return 80
	case PlatformBattleNet:
		return 75
	case PlatformRockstar:
		return 70
	case PlatformGamePass:
		return 68
	case PlatformEpic:
		return 60
	case PlatformCustom:
		return 10
	default:
		return 0
	}
}

func ParsePlatformLauncherName(name string) Platform {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "steam":
		return PlatformSteam
	case "epic games", "epic":
		return PlatformEpic
	case "gog galaxy 2.0", "gog galaxy", "gog":
		return PlatformGog
	case "ubisoft connect", "ubisoft":
		return PlatformUbisoft
	case "origin", "ea app", "ea":
		return PlatformEa
	case "battle.net", "battlenet":
		return PlatformBattleNet
	case "rockstar":
		return PlatformRockstar
	case "riot games", "riot":
		return PlatformRiot
	case "game pass", "gamepass", "xbox":
		return PlatformGamePass
	case "custom":
		return PlatformCustom
	default:
		return PlatformUnknown
	}
}
