package ui

import (
	"image/color"

	"gioui.org/unit"
	"golang.org/x/sys/windows/registry"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

type ThemePalette struct {
	IsLight     bool
	Bg          color.NRGBA
	Sidebar     color.NRGBA
	Surface     color.NRGBA
	SurfaceAlt  color.NRGBA
	CardHover   color.NRGBA
	Accent      color.NRGBA
	AccentHover color.NRGBA
	Success     color.NRGBA
	Warning     color.NRGBA
	Danger      color.NRGBA
	Text        color.NRGBA
	Muted       color.NRGBA
	Border      color.NRGBA
	DrawerBg    color.NRGBA
	OverlayBg   color.NRGBA
}

var DarkPalette = ThemePalette{
	IsLight:     false,
	Bg:          color.NRGBA{R: 15, G: 17, B: 23, A: 255},
	Sidebar:     color.NRGBA{R: 20, G: 24, B: 33, A: 255},
	Surface:     color.NRGBA{R: 26, G: 31, B: 44, A: 255},
	SurfaceAlt:  color.NRGBA{R: 32, G: 39, B: 55, A: 255},
	CardHover:   color.NRGBA{R: 38, G: 46, B: 65, A: 255},
	Accent:      color.NRGBA{R: 61, G: 106, B: 242, A: 255},
	AccentHover: color.NRGBA{R: 82, G: 124, B: 250, A: 255},
	Success:     color.NRGBA{R: 34, G: 197, B: 94, A: 255},
	Warning:     color.NRGBA{R: 245, G: 158, B: 11, A: 255},
	Danger:      color.NRGBA{R: 239, G: 68, B: 68, A: 255},
	Text:        color.NRGBA{R: 236, G: 241, B: 249, A: 255},
	Muted:       color.NRGBA{R: 148, G: 163, B: 184, A: 255},
	Border:      color.NRGBA{R: 43, G: 52, B: 72, A: 255},
	DrawerBg:    color.NRGBA{R: 21, G: 25, B: 36, A: 255},
	OverlayBg:   color.NRGBA{R: 8, G: 10, B: 15, A: 205},
}

var LightPalette = ThemePalette{
	IsLight:     true,
	Bg:          color.NRGBA{R: 244, G: 246, B: 250, A: 255},
	Sidebar:     color.NRGBA{R: 235, G: 239, B: 246, A: 255},
	Surface:     color.NRGBA{R: 255, G: 255, B: 255, A: 255},
	SurfaceAlt:  color.NRGBA{R: 241, G: 245, B: 249, A: 255},
	CardHover:   color.NRGBA{R: 226, G: 232, B: 240, A: 255},
	Accent:      color.NRGBA{R: 49, G: 94, B: 230, A: 255},
	AccentHover: color.NRGBA{R: 37, G: 78, B: 210, A: 255},
	Success:     color.NRGBA{R: 22, G: 163, B: 74, A: 255},
	Warning:     color.NRGBA{R: 217, G: 119, B: 6, A: 255},
	Danger:      color.NRGBA{R: 220, G: 38, B: 38, A: 255},
	Text:        color.NRGBA{R: 17, G: 24, B: 39, A: 255},
	Muted:       color.NRGBA{R: 100, G: 116, B: 139, A: 255},
	Border:      color.NRGBA{R: 203, G: 213, B: 225, A: 255},
	DrawerBg:    color.NRGBA{R: 250, G: 251, B: 253, A: 255},
	OverlayBg:   color.NRGBA{R: 15, G: 23, B: 42, A: 145},
}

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

// PlatformColor matches C# PlatformBrushes.For exactly.
func PlatformColor(p domain.Platform) color.NRGBA {
	switch p {
	case domain.PlatformSteam:
		return color.NRGBA{R: 0x1B, G: 0x6F, B: 0xAD, A: 255}
	case domain.PlatformEpic:
		return color.NRGBA{R: 0x45, G: 0x45, B: 0x4A, A: 255}
	case domain.PlatformGog:
		return color.NRGBA{R: 0x86, G: 0x32, B: 0x8A, A: 255}
	case domain.PlatformUbisoft:
		return color.NRGBA{R: 0x00, G: 0x70, B: 0xFF, A: 255}
	case domain.PlatformEa:
		return color.NRGBA{R: 0xFF, G: 0x47, B: 0x47, A: 255}
	case domain.PlatformBattleNet:
		return color.NRGBA{R: 0x14, G: 0x8E, B: 0xFF, A: 255}
	case domain.PlatformRockstar:
		return color.NRGBA{R: 0xFC, G: 0xAF, B: 0x17, A: 255}
	case domain.PlatformRiot:
		return color.NRGBA{R: 0xD1, G: 0x36, B: 0x39, A: 255}
	case domain.PlatformGamePass:
		return color.NRGBA{R: 0x10, G: 0x7C, B: 0x10, A: 255}
	case domain.PlatformCustom:
		return color.NRGBA{R: 0x7A, G: 0x5A, B: 0xF8, A: 255}
	default:
		return color.NRGBA{R: 0x5C, G: 0x5C, B: 0x5C, A: 255}
	}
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
		return 220, 330
	default: // CoverQualityLow
		return 150, 225
	}
}
