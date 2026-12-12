package ui

import (
	"image/color"

	"gioui.org/unit"
	"golang.org/x/sys/windows/registry"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// Avalonia layout corner radius tokens (Styles/Tokens.axaml).
const (
	RadiusBadge   = 6
	RadiusButton  = 8
	RadiusInput   = 10
	RadiusPanel   = 12
	RadiusCover   = 12
	RadiusCard    = 14
	RadiusPanelLg = 16
)

// ThemePalette mirrors Styles/Tokens.axaml Dark and Light ThemeDictionaries 1:1.
type ThemePalette struct {
	IsLight bool

	// Surfaces (exact Avalonia names + legacy aliases kept for compatibility)
	Bg         color.NRGBA // ColorBgApp
	Sidebar    color.NRGBA // ColorBgApp (transparent rail over app bg)
	BgPanel    color.NRGBA // ColorBgPanel
	Surface    color.NRGBA // ColorBgCard
	SurfaceAlt color.NRGBA // ColorBgInput
	BgCover    color.NRGBA // ColorBgCover
	BgBanner   color.NRGBA // ColorBgBanner
	BgDevPanel color.NRGBA // ColorBgDevPanel
	CardHover  color.NRGBA // ColorBgHover
	BgSelected color.NRGBA // ColorBgSelected
	DrawerBg   color.NRGBA // ColorBgPanel
	OverlayBg  color.NRGBA // Modal backdrop scrim
	OverlayDim color.NRGBA // ColorOverlayDim (non-installed cover dim)

	// Borders & Accents
	Border       color.NRGBA // ColorBorder
	BorderBanner color.NRGBA // ColorBorderBanner
	BorderDev    color.NRGBA // ColorBorderDev
	Accent       color.NRGBA // ColorAccent
	AccentHover  color.NRGBA // ColorAccentHover
	Favorite     color.NRGBA // BrushFavorite (#F5C451)
	Success      color.NRGBA
	Warning      color.NRGBA
	Danger       color.NRGBA

	// Typography hierarchy
	Text          color.NRGBA // ColorTextPrimary
	Muted         color.NRGBA // ColorTextSecondary
	TextTertiary  color.NRGBA // ColorTextTertiary
	TextMuted     color.NRGBA // ColorTextMuted
	TextLabel     color.NRGBA // ColorTextLabel
	TextSidebar   color.NRGBA // ColorTextSidebar
	TextStatus    color.NRGBA // ColorTextStatus
	TextBanner    color.NRGBA // ColorTextBanner
	TextDev       color.NRGBA // ColorTextDev
	TextOnCover   color.NRGBA // ColorTextOnCover (#FFFFFF)
}

var DarkPalette = ThemePalette{
	IsLight:      false,
	Bg:           rgb(0x0B, 0x0D, 0x12),
	Sidebar:      rgb(0x0B, 0x0D, 0x12),
	BgPanel:      rgb(0x14, 0x18, 0x22),
	Surface:      rgb(0x1B, 0x21, 0x30),
	SurfaceAlt:   rgb(0x1A, 0x20, 0x30),
	BgCover:      rgb(0x10, 0x14, 0x1C),
	BgBanner:     rgb(0x15, 0x20, 0x33),
	BgDevPanel:   rgb(0x1A, 0x12, 0x18),
	CardHover:    rgb(0x26, 0x2D, 0x3E),
	BgSelected:   rgb(0x2A, 0x36, 0x54),
	DrawerBg:     rgb(0x14, 0x18, 0x22),
	OverlayBg:    rgba(0x0B, 0x0D, 0x12, 0xB3),
	OverlayDim:   rgba(0x0B, 0x0D, 0x12, 0x99),
	Border:       rgb(0x2C, 0x34, 0x48),
	BorderBanner: rgb(0x3D, 0x6F, 0xB8),
	BorderDev:    rgb(0x5C, 0x30, 0x40),
	Accent:       rgb(0x3D, 0x6A, 0xF2),
	AccentHover:  rgb(0x4F, 0x7B, 0xFF),
	Favorite:     rgb(0xF5, 0xC4, 0x51),
	Success:      rgb(0x3E, 0xB0, 0x48),
	Warning:      rgb(0xF5, 0xC4, 0x51),
	Danger:       rgb(0xE2, 0x4B, 0x4A),
	Text:         rgb(0xF4, 0xF7, 0xFF),
	Muted:        rgb(0x9A, 0xA6, 0xBF),
	TextTertiary: rgb(0x7E, 0x8A, 0xA3),
	TextMuted:    rgb(0x6B, 0x7A, 0x96),
	TextLabel:    rgb(0xD7, 0xDF, 0xF1),
	TextSidebar:  rgb(0xC5, 0xCE, 0xE0),
	TextStatus:   rgb(0x8B, 0x97, 0xB0),
	TextBanner:   rgb(0xE8, 0xF0, 0xFF),
	TextDev:      rgb(0xF2, 0xB8, 0xC6),
	TextOnCover:  rgb(0xFF, 0xFF, 0xFF),
}

var LightPalette = ThemePalette{
	IsLight:      true,
	Bg:           rgb(0xEE, 0xF1, 0xF6),
	Sidebar:      rgb(0xEE, 0xF1, 0xF6),
	BgPanel:      rgb(0xFF, 0xFF, 0xFF),
	Surface:      rgb(0xFF, 0xFF, 0xFF),
	SurfaceAlt:   rgb(0xF7, 0xF8, 0xFB),
	BgCover:      rgb(0xE4, 0xE9, 0xF2),
	BgBanner:     rgb(0xE8, 0xEE, 0xF8),
	BgDevPanel:   rgb(0xF8, 0xEB, 0xEF),
	CardHover:    rgb(0xE8, 0xED, 0xF5),
	BgSelected:   rgb(0xE3, 0xE9, 0xF8),
	DrawerBg:     rgb(0xFF, 0xFF, 0xFF),
	OverlayBg:    rgba(0x0F, 0x17, 0x2A, 0x88),
	OverlayDim:   rgba(0x00, 0x00, 0x00, 0x66),
	Border:       rgb(0xD5, 0xDC, 0xE8),
	BorderBanner: rgb(0x3D, 0x6F, 0xB8),
	BorderDev:    rgb(0xC8, 0x78, 0x88),
	Accent:       rgb(0x3D, 0x6A, 0xF2),
	AccentHover:  rgb(0x2F, 0x5A, 0xE0),
	Favorite:     rgb(0xF5, 0xC4, 0x51),
	Success:      rgb(0x16, 0xA3, 0x4A),
	Warning:      rgb(0xD9, 0x77, 0x06),
	Danger:       rgb(0xDC, 0x26, 0x26),
	Text:         rgb(0x16, 0x1C, 0x28),
	Muted:        rgb(0x5A, 0x66, 0x7C),
	TextTertiary: rgb(0x6B, 0x77, 0x8C),
	TextMuted:    rgb(0x8A, 0x95, 0xA8),
	TextLabel:    rgb(0x2A, 0x34, 0x48),
	TextSidebar:  rgb(0x3A, 0x45, 0x58),
	TextStatus:   rgb(0x5A, 0x66, 0x7C),
	TextBanner:   rgb(0x1A, 0x2A, 0x44),
	TextDev:      rgb(0x8B, 0x30, 0x40),
	TextOnCover:  rgb(0xFF, 0xFF, 0xFF),
}

func rgb(r, g, b uint8) color.NRGBA         { return color.NRGBA{R: r, G: g, B: b, A: 255} }
func rgba(r, g, b, a uint8) color.NRGBA     { return color.NRGBA{R: r, G: g, B: b, A: a} }

func ResolvePalette(mode domain.ThemeMode) ThemePalette {
	switch mode {
	case domain.ThemeLight:
		return LightPalette
	case domain.ThemeDark:
		return DarkPalette
	default:
		if IsWindowsLightTheme() {
			return LightPalette
		}
		return DarkPalette
	}
}

func IsWindowsLightTheme() bool {
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return false
	}
	defer k.Close()
	val, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && val == 1
}

// PlatformColor matches C# PlatformBrushes.For 1:1.
func PlatformColor(p domain.Platform) color.NRGBA {
	switch p {
	case domain.PlatformSteam:
		return rgb(0x1B, 0x6F, 0xAD)
	case domain.PlatformEpic:
		return rgb(0x2F, 0x2F, 0x2F)
	case domain.PlatformGog:
		return rgb(0x86, 0x32, 0x8A)
	case domain.PlatformUbisoft:
		return rgb(0x00, 0x70, 0xFF)
	case domain.PlatformEa:
		return rgb(0xFF, 0x47, 0x47)
	case domain.PlatformBattleNet:
		return rgb(0x14, 0x8E, 0xFF)
	case domain.PlatformRockstar:
		return rgb(0xFC, 0xAF, 0x17)
	case domain.PlatformRiot:
		return rgb(0xD1, 0x36, 0x39)
	case domain.PlatformGamePass:
		return rgb(0x10, 0x7C, 0x10)
	case domain.PlatformCustom:
		return rgb(0x7A, 0x5A, 0xF8)
	default:
		return rgb(0x5C, 0x5C, 0x5C)
	}
}

// PlatformPlaceholderColor mirrors C# PlatformBrushes.PlaceholderFor (28% installed / 14% cloud).
func PlatformPlaceholderColor(p domain.Platform, installed bool) color.NRGBA {
	c := PlatformColor(p)
	if installed {
		c.A = 71 // ~28%
	} else {
		c.A = 36 // ~14%
	}
	return c
}

func FontScaleMultiplier(scale domain.UiFontScale) float32 {
	switch scale {
	case domain.FontScaleExtraSmall:
		return 0.85
	case domain.FontScaleSmall:
		return 0.92
	case domain.FontScaleLarge:
		return 1.12
	case domain.FontScaleExtraLarge:
		return 1.24
	default:
		return 1.0
	}
}

func ScaledSp(base float32, scale domain.UiFontScale) unit.Sp {
	return unit.Sp(base * FontScaleMultiplier(scale))
}

func CoverThumbDimensions(mode domain.CoverQualityMode) (w, h int) {
	switch mode {
	case domain.CoverQualityNone:
		return 0, 0
	case domain.CoverQualityHigh:
		return 240, 348
	default: // CoverQualityLow
		return 165, 240
	}
}
