package ui

import (
	"time"

	mygoui "github.com/egoist/mygo/ui"
)

// MyGo scrollbars overlay the viewport. Reserve a 16px strip on the right edge.
func contentScroll(c *mygoui.Context) mygoui.Element {
	return mygoui.Scroll(c).MinWidth(0).MinHeight(0).Padding(0, 16, 0, 0)
}

func lineIcon(body string) *mygoui.SVG {
	return mygoui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	iconAppMark  = lineIcon(`<rect x="3" y="3" width="18" height="18" rx="5"/><path d="m8 12.2 2.7 2.8L16.5 9"/>`)
	iconToday    = lineIcon(`<circle cx="12" cy="12" r="4"/><path d="M12 3v2M12 19v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M3 12h2M19 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41"/>`)
	iconInbox    = lineIcon(`<path d="M4 13V6a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2v7"/><path d="M3 13h5l2 3h4l2-3h5v5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/>`)
	iconUpcoming = lineIcon(`<rect x="3" y="4" width="18" height="17" rx="2"/><path d="M8 2v4M16 2v4M3 9h18M8 14h3m3 0h2"/>`)
	iconAllTasks = lineIcon(`<path d="M9 6h11M9 12h11M9 18h11"/><path d="M4 6h.01M4 12h.01M4 18h.01"/>`)
	iconList     = lineIcon(`<path d="M4 7h16M4 12h16M4 17h10"/>`)
	iconSearch   = lineIcon(`<circle cx="10.5" cy="10.5" r="6.5"/><path d="m16 16 5 5"/>`)
	iconRefresh  = lineIcon(`<path d="M20 8a8 8 0 1 0 .6 6M20 3v5h-5"/>`)
	iconPlus     = lineIcon(`<path d="M12 5v14M5 12h14"/>`)
	iconCheck    = lineIcon(`<path d="m5 12 4 4L19 6"/>`)
	iconClose    = lineIcon(`<path d="m6 6 12 12M18 6 6 18"/>`)
	iconBack     = lineIcon(`<path d="m14 6-6 6 6 6"/>`)
	iconRepeat   = lineIcon(`<path d="M17 2l4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14"/><path d="M7 22l-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/>`)
	iconCalendar = lineIcon(`<rect x="3" y="4" width="18" height="17" rx="2"/><path d="M8 2v4M16 2v4M3 10h18"/>`)
	iconFlag     = lineIcon(`<path d="M5 4v16"/><path d="M5 5h12l-2 4.5 2 4.5H5"/>`)
	iconTag      = lineIcon(`<path d="M12 3H5a2 2 0 0 0-2 2v7l9 9 9-9-9-9Z"/><circle cx="7.5" cy="7.5" r="1.2" fill="currentColor" stroke="none"/>`)
	iconTrash    = lineIcon(`<path d="M3 6h18m-13 0V3h8v3m-11 0 1 15h12l1-15m-9 4v7m4-7v7"/>`)
	iconSettings = lineIcon(`<path d="M4 6h3M11 6h9M4 12h9M17 12h3M4 18h3M11 18h9"/><circle cx="9" cy="6" r="2"/><circle cx="15" cy="12" r="2"/><circle cx="9" cy="18" r="2"/>`)
	iconWarning  = lineIcon(`<path d="m12 3 10 18H2Z"/><path d="M12 9v5m0 3h.01"/>`)
	iconShield   = lineIcon(`<path d="M12 3 4 6v6c0 5 3.4 8.2 8 9 4.6-.8 8-4 8-9V6l-8-3Z"/><path d="m9 12 2 2 4-4"/>`)
	iconPalette  = lineIcon(`<circle cx="12" cy="12" r="9"/><circle cx="8.5" cy="10" r="1" fill="currentColor" stroke="none"/><circle cx="12" cy="7.5" r="1" fill="currentColor" stroke="none"/><circle cx="15.5" cy="10" r="1" fill="currentColor" stroke="none"/>`)
	iconKeyboard = lineIcon(`<rect x="2" y="5" width="20" height="14" rx="2"/><path d="M6 9h.01M10 9h.01M14 9h.01M18 9h.01M6 13h.01M10 13h.01M14 13h.01M18 13h.01M8 16h8"/>`)
	iconFolder   = lineIcon(`<path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/>`)
	iconSparkle  = lineIcon(`<path d="M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8L12 3Z"/>`)
	iconLock     = lineIcon(`<rect x="4" y="11" width="16" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>`)
	iconBolt     = lineIcon(`<path d="M13 2 4 14h7l-1 8 9-12h-7l1-8Z"/>`)
)

func actionButton(c *mygoui.Context, icon *mygoui.SVG, label string, primary bool) mygoui.Element {
	var b mygoui.Element
	if primary {
		b = mygoui.PrimaryButton(c, "")
	} else {
		b = mygoui.Button(c, "")
	}
	b.Height(30).Padding(0, 10).Gap(6).Shrink(0).Label(label).Children(func() {
		if icon != nil {
			mygoui.Icon(c, icon).FontSize(14)
		}
		mygoui.Text(c, label).FontSize(12).SingleLine()
	})
	return b
}

func iconButton(c *mygoui.Context, icon *mygoui.SVG, label string) mygoui.Element {
	t := c.Theme()
	b := mygoui.ButtonBase(c).Size(30, 30).Radius(radiusMD).
		Role(mygoui.RoleButton).Label(label).Tooltip(label)
	b.Transition(mygoui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		mygoui.Icon(c, icon).FontSize(16).TextColor(t.TextMuted)
	})
	return b
}

func statusPill(c *mygoui.Context, label string, color mygoui.Color) {
	mygoui.Row(c).Padding(2, 7).Gap(5).Radius(99).
		Background(color.Alpha(0.12)).AlignItems(mygoui.Center).Shrink(0).Children(func() {
		mygoui.Box(c).Size(5, 5).Radius(3).Background(color)
		mygoui.Text(c, label).FontSize(11).TextColor(color).SingleLine()
	})
}

func emptyState(c *mygoui.Context, icon *mygoui.SVG, title, detail string, actions ...func()) {
	t := c.Theme()
	mygoui.Column(c).FillWidth().Padding(42, 20).Gap(8).AlignItems(mygoui.Center).Children(func() {
		mygoui.Icon(c, icon).FontSize(30).TextColor(t.TextMuted.Alpha(0.6))
		mygoui.Text(c, title).FontSize(14).FontWeight(600)
		mygoui.Text(c, detail).FontSize(12).TextColor(t.TextMuted).MaxLines(2)
		if len(actions) > 0 && actions[0] != nil {
			mygoui.Row(c).Padding(6, 0, 0, 0).Gap(8).Children(actions[0])
		}
	})
}

func sectionLabel(c *mygoui.Context, label string) {
	mygoui.Text(c, label).FontSize(11).FontWeight(600).TextColor(c.Theme().TextMuted).SingleLine()
}
