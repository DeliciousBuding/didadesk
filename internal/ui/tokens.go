package ui

import (
	"strings"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/domain"
	mygoui "github.com/egoist/mygo/ui"
)

// Visual design tokens shared across all DidaDesk views and dialogs.
const (
	lightWindowChrome = "#f3f4f6"
	darkWindowChrome  = "#161618"

	sidebarWidth          = float32(216)
	detailWidth           = float32(340)
	defaultSplitListWidth = float32(580)
	narrowBreak           = float32(980)

	radiusSM = float32(6)
	radiusMD = float32(8)
	radiusLG = float32(12)
	radiusXL = float32(14)

	dialogEnterDuration = 140 * time.Millisecond
	dialogExitDuration  = 80 * time.Millisecond
)

type surfacePalette struct {
	elevated     mygoui.Color
	backdrop     mygoui.Color
	borderSubtle mygoui.Color
	insetTop     mygoui.Color
	navSelected  mygoui.Color
	rowSelected  mygoui.Color
	cardSurface  mygoui.Color
	shadowOuter  mygoui.Color
	shadowInner  mygoui.Color
	prioHigh     mygoui.Color
	prioMedium   mygoui.Color
	prioLow      mygoui.Color
	prioNone     mygoui.Color
	repeatTint   mygoui.Color
	overdueBg    mygoui.Color
}

func paletteFor(t *mygoui.Theme) surfacePalette {
	if t.Dark {
		return surfacePalette{
			elevated:     mygoui.Hex("#26262b"),
			backdrop:     mygoui.RGBA(0, 0, 0, 0.56),
			borderSubtle: mygoui.RGBA(255, 255, 255, 0.09),
			insetTop:     mygoui.RGBA(255, 255, 255, 0.07),
			navSelected:  mygoui.RGBA(255, 255, 255, 0.095),
			rowSelected:  mygoui.Hex("#2577f0").Alpha(0.18),
			cardSurface:  mygoui.Hex("#232327"),
			shadowOuter:  mygoui.RGBA(0, 0, 0, 0.54),
			shadowInner:  mygoui.RGBA(0, 0, 0, 0.30),
			prioHigh:     mygoui.Hex("#f87171"),
			prioMedium:   mygoui.Hex("#fbbf24"),
			prioLow:      mygoui.Hex("#60a5fa"),
			prioNone:     mygoui.Hex("#6b7280"),
			repeatTint:   mygoui.Hex("#38bdf8"),
			overdueBg:    mygoui.Hex("#f87171").Alpha(0.14),
		}
	}
	return surfacePalette{
		elevated:     mygoui.Hex("#ffffff"),
		backdrop:     mygoui.RGBA(15, 23, 42, 0.24),
		borderSubtle: mygoui.RGBA(15, 23, 42, 0.085),
		insetTop:     mygoui.RGBA(255, 255, 255, 0.75),
		navSelected:  mygoui.RGBA(15, 23, 42, 0.075),
		rowSelected:  mygoui.Hex("#0b69d6").Alpha(0.10),
		cardSurface:  mygoui.Hex("#f8f9fb"),
		shadowOuter:  mygoui.RGBA(15, 23, 42, 0.14),
		shadowInner:  mygoui.RGBA(15, 23, 42, 0.06),
		prioHigh:     mygoui.Hex("#dc2626"),
		prioMedium:   mygoui.Hex("#d97706"),
		prioLow:      mygoui.Hex("#2563eb"),
		prioNone:     mygoui.Hex("#9ca3af"),
		repeatTint:   mygoui.Hex("#0284c7"),
		overdueBg:    mygoui.Hex("#dc2626").Alpha(0.09),
	}
}

func windowChrome(dark bool) mygoui.Color {
	if dark {
		return mygoui.Hex(darkWindowChrome)
	}
	return mygoui.Hex(lightWindowChrome)
}

func modernTheme(dark bool, prefs mygoui.Preferences) *mygoui.Theme {
	t := mygoui.LightTheme()
	if dark {
		t = mygoui.DarkTheme()
	}
	t.Background = mygoui.Hex("#ffffff")
	t.Surface = mygoui.Hex("#f7f8fa")
	t.SurfaceHover = mygoui.RGBA(15, 23, 42, 0.045)
	t.SurfacePressed = mygoui.RGBA(15, 23, 42, 0.085)
	t.Border = mygoui.RGBA(15, 23, 42, 0.13)
	t.Text = mygoui.Hex("#141518")
	t.TextMuted = mygoui.Hex("#646d7e")
	t.Accent = mygoui.Hex("#0b69d6")
	t.AccentHover = mygoui.Hex("#095cc0")
	t.AccentPressed = mygoui.Hex("#084fa6")
	t.AccentText = mygoui.Hex("#ffffff")
	t.InactiveAccent = mygoui.Hex("#8e95a3")
	t.Danger = mygoui.Hex("#c82829")
	t.Warning = mygoui.Hex("#b45309")
	t.Success = mygoui.Hex("#16794b")
	t.Selection = t.Accent.Alpha(0.14)
	t.Focus = t.Accent.Alpha(0.45)
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	t.Radius = 7
	t.Spacing = 4
	t.FontSize = 13
	t.Font = ""
	t.ScrollbarStyle = mygoui.ScrollbarStyle{
		TrackWidth: 11,
		ThumbWidth: 5,
		Radius:     3,
		MinLength:  28,
		Thumb:      mygoui.RGBA(15, 23, 42, 0.20),
		Hover:      mygoui.RGBA(15, 23, 42, 0.36),
		Active:     mygoui.RGBA(15, 23, 42, 0.50),
	}
	if dark {
		t.Background = mygoui.Hex("#1c1c1f")
		t.Surface = mygoui.Hex("#242428")
		t.SurfaceHover = mygoui.RGBA(255, 255, 255, 0.06)
		t.SurfacePressed = mygoui.RGBA(255, 255, 255, 0.10)
		t.Text = mygoui.Hex("#f3f4f6")
		t.TextMuted = mygoui.Hex("#949aa8")
		t.Border = mygoui.RGBA(255, 255, 255, 0.13)
		t.Accent = mygoui.Hex("#2577f0")
		t.AccentHover = mygoui.Hex("#1d6ae0")
		t.AccentPressed = mygoui.Hex("#175cc7")
		t.AccentText = mygoui.Hex("#ffffff")
		t.InactiveAccent = mygoui.Hex("#5c6270")
		t.Selection = t.Accent.Alpha(0.22)
		t.Focus = t.Accent.Alpha(0.60)
		t.Danger = mygoui.Hex("#f87171")
		t.Warning = mygoui.Hex("#fbbf24")
		t.Success = mygoui.Hex("#4ade80")
		t.ScrollbarStyle = mygoui.ScrollbarStyle{
			TrackWidth: 11,
			ThumbWidth: 5,
			Radius:     3,
			MinLength:  28,
			Thumb:      mygoui.RGBA(255, 255, 255, 0.18),
			Hover:      mygoui.RGBA(255, 255, 255, 0.34),
			Active:     mygoui.RGBA(255, 255, 255, 0.48),
		}
	}
	if prefs.HighContrast {
		t.TextMuted = t.TextMuted.Mix(t.Text, 0.4)
		t.Border = t.Border.Mix(t.Text, 0.4)
		t.Focus.A = 255
	}
	if prefs.TextScale > 0 {
		t.FontSize *= prefs.TextScale
	}
	return t
}

func styleDialogSurface(c *mygoui.Context, backdrop, panel mygoui.Element, width float32) {
	t := c.Theme()
	p := paletteFor(t)
	backdrop.Background(p.backdrop)
	panel.Width(width).MaxWidthPercent(92).MaxHeightPercent(88).
		Radius(radiusXL).Background(p.elevated).
		Border(1, t.Border).
		Shadow(0, 16, 40, 0, p.shadowOuter).
		Shadow(0, 2, 6, 0, p.shadowInner).
		InsetShadow(0, 1, 0, 0, p.insetTop).
		Transition(mygoui.ElementTransition{
			Duration:     dialogEnterDuration,
			ExitDuration: dialogExitDuration,
			Enter:        &mygoui.Motion{Y: 4, Opacity: 0},
		})
}

func dangerButtonTheme(t *mygoui.Theme) mygoui.Theme {
	danger := *t
	if t.Dark {
		danger.Accent = mygoui.Hex("#b91c1c")
		danger.AccentHover = mygoui.Hex("#991b1b")
		danger.AccentPressed = mygoui.Hex("#7f1d1d")
	} else {
		danger.Accent = mygoui.Hex("#c82829")
		danger.AccentHover = mygoui.Hex("#b02223")
		danger.AccentPressed = mygoui.Hex("#961c1d")
	}
	danger.AccentText = mygoui.Hex("#ffffff")
	return danger
}

func priorityColor(priority int, p surfacePalette) mygoui.Color {
	switch priority {
	case domain.PriorityHigh:
		return p.prioHigh
	case domain.PriorityMedium:
		return p.prioMedium
	case domain.PriorityLow:
		return p.prioLow
	default:
		return p.prioNone
	}
}

func priorityLabel(priority int) string {
	switch priority {
	case domain.PriorityHigh:
		return "高"
	case domain.PriorityMedium:
		return "中"
	case domain.PriorityLow:
		return "低"
	default:
		return "无"
	}
}

func priorityToIndex(priority int) int {
	switch priority {
	case domain.PriorityLow:
		return 1
	case domain.PriorityMedium:
		return 2
	case domain.PriorityHigh:
		return 3
	default:
		return 0
	}
}

func indexToPriority(idx int) int {
	switch idx {
	case 1:
		return domain.PriorityLow
	case 2:
		return domain.PriorityMedium
	case 3:
		return domain.PriorityHigh
	default:
		return domain.PriorityNone
	}
}

func projectDotColor(raw string, fallback mygoui.Color) mygoui.Color {
	raw = strings.TrimSpace(raw)
	if len(raw) == 7 && raw[0] == '#' {
		return mygoui.Hex(raw)
	}
	if len(raw) == 4 && raw[0] == '#' {
		return mygoui.Hex(raw)
	}
	return fallback
}

func numericText(c *mygoui.Context, value string) mygoui.Element {
	return mygoui.Text(c, value).FontFeatures("tnum")
}
