package ui

import (
	"context"
	_ "embed"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/core"
	"github.com/DeliciousBuding/didadesk/internal/domain"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
)

//go:embed assets/tray.png
var trayIcon []byte

// OpenOptions configures the native DidaDesk window and optional headless/verification hooks.
type OpenOptions struct {
	Title          string
	WindowWidth    int
	WindowHeight   int
	AutoCloseAfter time.Duration
	ScreenshotPath string
	InitialDark    *bool
}

// Open launches the DidaDesk native window and enters MyGo's main run loop.
func Open(svc core.AppService, opts OpenOptions) error {
	model := NewModel(svc)
	if opts.InitialDark != nil {
		if *opts.InitialDark {
			model.appearance = "dark"
		} else {
			model.appearance = "light"
		}
		model.appearanceChoice = appearanceLabel(model.appearance)
	}
	if dataDir := svc.DataDir(); dataDir != "" {
		mygo.App.SetPath(mygo.PathUserData, dataDir)
	}
	configureUpdates()
	mygo.Theme.SetSource(mygo.ThemeSource(model.appearance))

	title := opts.Title
	if title == "" {
		title = "DidaDesk"
	}
	width := opts.WindowWidth
	if width <= 0 {
		width = 1160
	}
	height := opts.WindowHeight
	if height <= 0 {
		height = 740
	}

	mygo.App.WhenReady(func() {
		titleBarStyle := mygo.TitleBarDefault
		material := mygo.Vibrancy("")
		if runtime.GOOS == "darwin" {
			titleBarStyle, material = mygo.TitleBarHiddenInset, mygo.VibrancyGlass
		}
		interactive := opts.AutoCloseAfter == 0
		window := mygo.NewWindow(mygo.WindowOptions{
			Title:           title,
			Width:           width,
			Height:          height,
			MinWidth:        820,
			MinHeight:       540,
			StateKey:        "main",
			TitleBarStyle:   titleBarStyle,
			Vibrancy:        material,
			Content:         mygoui.View(model.View),
			AutoHideMenuBar: true,
			BackgroundColor: "light-dark(" + lightWindowChrome + ", " + darkWindowChrome + ")",
			UseContentSize:  true,
			Hidden:          interactive,
		})
		model.Attach(window)
		configureNativeFrame(window)

		quitting := false
		showMain := func() {
			window.Show()
			window.Focus()
		}
		quitApp := func() {
			quitting = true
			mygo.App.Quit()
		}

		// Floating Liquid Glass quick-capture launcher & system tray (normal interactive mode only).
		var launcher *QuickCaptureView
		var panel *mygo.Window
		var tray *mygo.Tray
		registeredHotkey := ""

		showLauncher := func() {
			if panel == nil || launcher == nil {
				showMain()
				model.focusQuick = true
				window.Invalidate()
				return
			}
			display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
			pw, ph := panel.Size()
			if pw <= 0 {
				pw = quickCaptureWidth
			}
			if ph <= 0 {
				ph = quickCaptureHeight
			}
			x := display.WorkArea.X + (display.WorkArea.Width-pw)/2
			y := display.WorkArea.Y + (display.WorkArea.Height-ph)/3
			panel.SetPosition(x, y)
			launcher.PrepareShow()
			panel.Show()
			panel.Focus()
		}
		toggleLauncher := func() {
			if panel != nil && panel.IsVisible() {
				panel.Hide()
				return
			}
			showLauncher()
		}

		if interactive {
			launcher = NewQuickCaptureView(svc)
			launcher.SetAppearance(model.appearance)
			launcher.onCreated = func(created domain.Task) {
				snap := svc.Snapshot()
				window.Update(func() {
					model.snapshot = snap
					if !model.draftDirty && created.ID != "" {
						if t, ok := model.findTaskByID(created.ID); ok {
							model.selectTask(t, false)
						}
					}
					model.showToast("已通过速记浮窗添加「" + truncateRunes(created.Title, 18) + "」")
				})
			}
			model.onAppearanceChanged = func(mode string) {
				launcher.SetAppearance(mode)
			}

			panel = mygo.NewWindow(mygo.WindowOptions{
				Title:         "DidaDesk 速记",
				Panel:         true,
				Hidden:        true,
				Frameless:     true,
				Transparent:   true,
				Vibrancy:      mygo.VibrancyGlass,
				CornerRadius:  14,
				Width:         quickCaptureWidth,
				Height:        quickCaptureHeight,
				DisableResize: true,
				Content:       mygoui.View(launcher.View),
			})
			launcher.AttachPanel(panel)
			panel.OnClose(func(e *mygo.CloseEvent) {
				if !quitting {
					e.PreventDefault()
					panel.Hide()
				}
			})
			panel.OnBlur(func() {
				if panel.IsVisible() {
					panel.Hide()
				}
			})

			model.openLauncherFn = showLauncher

			// Register global shortcut without crashing if already claimed by another app.
			hotkey := strings.TrimSpace(model.settings.QuickCaptureKeys)
			if hotkey == "" {
				hotkey = domain.DefaultSettings().QuickCaptureKeys
			}
			launcher.SetHotkey(hotkey)
			if err := mygo.GlobalShortcut.Register(hotkey, toggleLauncher); err == nil {
				registeredHotkey = hotkey
				model.hotkeyRegistered = true
				model.hotkeyStatus = formatHotkeyDisplay(hotkey) + " · 已注册"
			} else {
				model.hotkeyRegistered = false
				model.hotkeyStatus = formatHotkeyDisplay(hotkey) + " · 未注册（可能已被占用）"
			}

			// System tray with explicit menu actions.
			trayMenu := mygo.NewMenu([]*mygo.MenuItem{
				{Label: "打开主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { showMain() }},
				{Label: "全局速记浮窗", Accelerator: registeredHotkey, Click: func(*mygo.MenuItem, *mygo.Window) { showLauncher() }},
				{Label: "同步刷新", Click: func(*mygo.MenuItem, *mygo.Window) { model.refreshNow() }},
				mygo.Separator(),
				updatesMenuItem(),
				{Label: "退出 DidaDesk", Click: func(*mygo.MenuItem, *mygo.Window) { quitApp() }},
			})
			var trayErr error
			tray, trayErr = mygo.NewTray(mygo.TrayOptions{
				ID:             "didadesk",
				Icon:           trayIcon,
				IconIsTemplate: runtime.GOOS == "darwin",
				ToolTip:        "DidaDesk",
				Menu:           trayMenu,
			})
			model.trayAvailable = trayErr == nil && tray != nil
			if model.trayAvailable {
				model.openAtLogin = mygo.App.OpenAtLogin()
				tray.OnClick(showMain)
			}

			mygo.App.OnWindowAllClosed(func() {})
			mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
				quitting = true
			})
			mygo.App.OnQuit(func() {
				if registeredHotkey != "" {
					mygo.GlobalShortcut.Unregister(registeredHotkey)
					registeredHotkey = ""
				}
				if launcher != nil {
					launcher.Close()
				}
				if tray != nil {
					tray.Destroy()
					tray = nil
				}
			})
			window.OnClose(func(event *mygo.CloseEvent) {
				if model.trayAvailable && !quitting {
					event.PreventDefault()
					window.Hide()
					return
				}
				if !quitting {
					quitting = true
					if panel != nil {
						panel.Close()
					}
					mygo.App.Quit()
				}
			})
		}

		removeSecondInstance := mygo.App.OnSecondInstance(func([]string, string) { showMain() })
		window.OnClosed(removeSecondInstance)
		mygo.App.OnActivate(func(bool) { showMain() })

		// Application menu.
		appItems := []*mygo.MenuItem{
			{Label: "打开速记浮窗", Accelerator: registeredHotkey, Click: func(*mygo.MenuItem, *mygo.Window) { showLauncher() }},
			{Label: "同步刷新", Accelerator: "CmdOrCtrl+R", Click: func(*mygo.MenuItem, *mygo.Window) { model.refreshNow(); showMain() }},
			{Label: "命令面板", Accelerator: "CmdOrCtrl+K", Click: func(*mygo.MenuItem, *mygo.Window) {
				model.commandOpen, model.commandQuery, model.commandIndex = true, "", 0
				window.Invalidate()
				showMain()
			}},
			{Label: "设置与诊断", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) {
				model.settingsOpen = true
				window.Invalidate()
				showMain()
			}},
			updatesMenuItem(),
			mygo.Separator(),
			{Label: "退出 DidaDesk", Accelerator: "CmdOrCtrl+Q", Click: func(*mygo.MenuItem, *mygo.Window) { quitApp() }},
		}
		menuItems := []*mygo.MenuItem{{Label: "DidaDesk", Submenu: appItems}}
		if runtime.GOOS == "darwin" {
			menuItems = append(menuItems, &mygo.MenuItem{Role: mygo.RoleEditMenu}, &mygo.MenuItem{Role: mygo.RoleWindowMenu})
		}
		mygo.App.SetMenu(mygo.NewMenu(menuItems))

		ctx, cancel := context.WithCancel(context.Background())
		window.OnClosed(func() {
			if registeredHotkey != "" {
				mygo.GlobalShortcut.Unregister(registeredHotkey)
				registeredHotkey = ""
			}
			if launcher != nil {
				launcher.Close()
			}
			if tray != nil {
				tray.Destroy()
				tray = nil
			}
			model.Close()
			cancel()
		})

		if interactive && (!mygo.App.WasOpenedAtLogin() || !model.trayAvailable) {
			window.Show()
		}

		// Initial asynchronous refresh on startup (never blocks view()).
		go func() {
			refreshCtx, refreshCancel := context.WithTimeout(ctx, 15*time.Second)
			defer refreshCancel()
			if _, err := svc.Refresh(refreshCtx); err == nil {
				snap := svc.Snapshot()
				window.Update(func() {
					model.snapshot = snap
					if model.selectedTaskID == "" {
						if visible := model.filteredTasks(); len(visible) > 0 {
							model.selectTask(visible[0], false)
							model.selectedRow = 0
						}
					}
				})
			}
		}()

		if opts.AutoCloseAfter > 0 {
			go func() {
				delay := opts.AutoCloseAfter
				timer := time.NewTimer(delay)
				defer timer.Stop()
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
					if opts.ScreenshotPath != "" {
						if data, err := window.CapturePage(); err == nil && len(data) > 0 {
							_ = os.MkdirAll(filepath.Dir(opts.ScreenshotPath), 0o755)
							_ = os.WriteFile(opts.ScreenshotPath, data, 0o644)
						}
					}
					mygo.RunOnMain(func() {
						quitting = true
						window.Close()
						mygo.App.Quit()
					})
				}
			}()
		}
	})

	return mygo.App.Run()
}
