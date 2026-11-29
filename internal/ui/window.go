package ui

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/core"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
)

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
			Hidden:          false,
		})
		model.Attach(window)
		configureNativeFrame(window)

		show := func() {
			window.Show()
			window.Focus()
		}
		removeSecondInstance := mygo.App.OnSecondInstance(func([]string, string) { show() })
		window.OnClosed(removeSecondInstance)
		mygo.App.OnActivate(func(bool) { show() })

		// Application menu.
		appItems := []*mygo.MenuItem{
			{Label: "同步刷新", Accelerator: "CmdOrCtrl+R", Click: func(*mygo.MenuItem, *mygo.Window) { model.refreshNow(); show() }},
			{Label: "命令面板", Accelerator: "CmdOrCtrl+K", Click: func(*mygo.MenuItem, *mygo.Window) {
				model.commandOpen, model.commandQuery, model.commandIndex = true, "", 0
				window.Invalidate()
				show()
			}},
			{Label: "设置与诊断", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) {
				model.settingsOpen = true
				window.Invalidate()
				show()
			}},
			mygo.Separator(),
			{Label: "退出 DidaDesk", Accelerator: "CmdOrCtrl+Q", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		}
		menuItems := []*mygo.MenuItem{{Label: "DidaDesk", Submenu: appItems}}
		if runtime.GOOS == "darwin" {
			menuItems = append(menuItems, &mygo.MenuItem{Role: mygo.RoleEditMenu}, &mygo.MenuItem{Role: mygo.RoleWindowMenu})
		}
		mygo.App.SetMenu(mygo.NewMenu(menuItems))

		ctx, cancel := context.WithCancel(context.Background())
		window.OnClosed(func() {
			model.Close()
			cancel()
		})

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
						window.Close()
						mygo.App.Quit()
					})
				}
			}()
		}
	})

	return mygo.App.Run()
}
