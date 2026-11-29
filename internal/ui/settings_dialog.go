package ui

import (
	"runtime"
	"strings"

	"github.com/DeliciousBuding/didadesk/internal/domain"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
)

func (m *Model) settingsDialog(c *mygoui.Context) {
	mygoui.DialogBase(c.Key("settings-dialog"), &m.settingsOpen, func(backdrop, panel mygoui.Element) {
		t := c.Theme()
		p := paletteFor(t)
		styleDialogSurface(c, backdrop, panel, 560)
		panel.Padding(20).Gap(14)

		// Header.
		mygoui.Row(c).Shrink(0).Gap(10).AlignItems(mygoui.Center).Children(func() {
			mygoui.Icon(c, iconSettings).FontSize(18).TextColor(t.Accent)
			mygoui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				mygoui.Text(c, "设置与后端诊断").FontSize(16).FontWeight(600)
				mygoui.Text(c, "外观偏好、隐私离线缓存、DidaCLI 健康态检查与快捷键速查").FontSize(11.5).TextColor(t.TextMuted)
			})
			iconButton(c.Key("settings-close"), iconClose, "关闭设置").OnClick(func() {
				m.settingsOpen = false
			})
		})

		contentScroll(c.Key("settings-body")).Grow(1).MaxHeight(500).Gap(16).Children(func() {
			// Appearance section.
			mygoui.Column(c).Gap(8).Children(func() {
				mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
					mygoui.Icon(c, iconPalette).FontSize(14).TextColor(t.Accent)
					mygoui.Text(c, "外观主题").FontSize(13.5).FontWeight(600)
				})
				appearanceIdx := 0
				switch m.appearance {
				case "light":
					appearanceIdx = 1
				case "dark":
					appearanceIdx = 2
				}
				if mygoui.Segmented(c.Key("settings-appearance"), &appearanceIdx, "跟随系统", "浅色", "深色").
					FillEqually().Label("外观主题").Changed() {
					modes := []string{"system", "light", "dark"}
					m.setAppearance(modes[appearanceIdx])
				}
				mygoui.Text(c, "立即同步原生窗口边框与主题配色，并自动持久化到 settings.json。").
					FontSize(11).TextColor(t.TextMuted)
			})

			mygoui.Divider(c)

			// Privacy & Offline Cache card.
			mygoui.Column(c).Gap(10).Children(func() {
				mygoui.Row(c).AlignItems(mygoui.Center).Gap(8).Children(func() {
					mygoui.Icon(c, iconLock).FontSize(14).TextColor(t.Accent)
					mygoui.Text(c, "隐私与离线缓存").FontSize(13.5).FontWeight(600).Grow(1).MinWidth(0)
					if m.snapshot.SessionNoCache {
						statusPill(c, "纯内存无痕态", t.Warning)
					} else if !m.settings.OfflineCache {
						statusPill(c, "缓存已关闭", t.TextMuted)
					} else {
						statusPill(c, "缓存已启用", t.Success)
					}
				})

				mygoui.Column(c).Padding(12, 14).Gap(10).Radius(radiusMD).
					Background(p.cardSurface).Border(1, p.borderSubtle).Children(func() {
					if m.snapshot.SessionNoCache {
						mygoui.Row(c).Padding(8, 10).Gap(8).Radius(radiusSM).
							Background(t.Warning.Alpha(0.10)).Border(1, t.Warning.Alpha(0.28)).
							AlignItems(mygoui.Center).Children(func() {
							mygoui.Icon(c, iconWarning).FontSize(14).TextColor(t.Warning)
							mygoui.Text(c, "本次以 --no-cache 纯内存无痕启动").FontSize(12).FontWeight(600).TextColor(t.Warning)
						})
					} else {
						offlineEnabled := m.settings.OfflineCache
						mygoui.Row(c).Gap(10).AlignItems(mygoui.Center).Children(func() {
							mygoui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								mygoui.Text(c, "启用本地离线缓存").FontSize(12.5).FontWeight(600)
								if offlineEnabled {
									mygoui.Text(c, "关闭时将自动删除磁盘 cache.json，并切换为纯内存无痕态。").
										FontSize(11).TextColor(t.TextMuted).MaxLines(2)
								} else {
									mygoui.Text(c, "当前为纯内存无痕态，任务数据不会写入本地磁盘 cache.json。").
										FontSize(11).TextColor(t.Warning).MaxLines(2)
								}
							})
							if mygoui.Switch(c.Key("settings-offline-cache"), &offlineEnabled).
								Label("切换本地离线缓存").Disabled(m.busy).Changed() {
								m.setOfflineCache(offlineEnabled)
							}
						})
					}

					mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
						mygoui.Text(c, "清理磁盘快照文件 cache.json，不影响云端与 DidaCLI 数据。").
							FontSize(11).TextColor(t.TextMuted).Grow(1).MinWidth(0).MaxLines(2)
						mygoui.Button(c.Key("settings-clear-cache"), "立即清除本地缓存").Height(28).Padding(0, 10).
							FontSize(11.5).Disabled(m.busy).
							OnClick(func() { m.clearCacheNow() })
					})

					mygoui.Divider(c)

					// Global quick-capture shortcut status.
					hotkeyText := strings.TrimSpace(m.hotkeyStatus)
					if hotkeyText == "" {
						keys := strings.TrimSpace(m.settings.QuickCaptureKeys)
						if keys == "" {
							keys = domain.DefaultSettings().QuickCaptureKeys
						}
						hotkeyText = formatHotkeyDisplay(keys) + " · 未注册"
					}
					hotkeyCol := t.TextMuted
					if m.hotkeyRegistered {
						hotkeyCol = t.Success
					}
					mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
						mygoui.Text(c, "全局速记快捷键").Width(96).FontSize(12).TextColor(t.TextMuted).Shrink(0)
						mygoui.Text(c, hotkeyText).FontSize(12).FontWeight(500).TextColor(hotkeyCol).
							FontFeatures("tnum").Grow(1).MinWidth(0).SingleLine()
						mygoui.Button(c.Key("settings-open-launcher"), "呼出浮窗").Height(26).Padding(0, 10).
							FontSize(11).OnClick(func() {
							m.settingsOpen = false
							m.openQuickLauncher()
						})
					})

					// Login startup switch (shown when tray is available).
					if m.trayAvailable {
						loginEnabled := m.openAtLogin
						mygoui.Row(c).Gap(10).AlignItems(mygoui.Center).Children(func() {
							mygoui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
								mygoui.Text(c, "登录时静默启动到托盘").FontSize(12).FontWeight(500)
								mygoui.Text(c, "开机后自动驻留系统托盘，随时响应全局速记快捷键。").
									FontSize(10.5).TextColor(t.TextMuted)
							})
							if mygoui.Switch(c.Key("settings-open-at-login"), &loginEnabled).
								Label("登录时自动启动").Changed() {
								if err := mygo.App.SetOpenAtLogin(loginEnabled); err != nil {
									m.openAtLogin = mygo.App.OpenAtLogin()
									m.setError(err)
								} else {
									m.openAtLogin = loginEnabled
									if loginEnabled {
										m.showToast("已开启登录自启")
									} else {
										m.showToast("已关闭登录自启")
									}
								}
							}
						})
					}
				})
			})

			mygoui.Divider(c)

			// Backend status & diagnostics card (NEVER prints raw credentials).
			mygoui.Column(c).Gap(10).Children(func() {
				mygoui.Row(c).AlignItems(mygoui.Center).Gap(8).Children(func() {
					mygoui.Icon(c, iconShield).FontSize(14).TextColor(t.Accent)
					mygoui.Text(c, "后端状态与诊断").FontSize(13.5).FontWeight(600).Grow(1).MinWidth(0)
					actionButton(c.Key("recheck-health"), iconRefresh, "重新检查", false).
						Disabled(m.healthBusy || m.busy).
						OnClick(func() { m.checkHealthNow() })
				})

				h := m.snapshot.Health
				pillText, pillColor := backendPillInfo(m.snapshot, t)
				mygoui.Column(c).Padding(12, 14).Gap(10).Radius(radiusMD).
					Background(p.cardSurface).Border(1, p.borderSubtle).Children(func() {
					mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
						mygoui.Text(c, "运行模式").Width(84).FontSize(12).TextColor(t.TextMuted).Shrink(0)
						modeLabel := m.snapshot.BackendLabel
						if modeLabel == "" {
							modeLabel = m.snapshot.BackendMode
						}
						if modeLabel == "" {
							modeLabel = "未初始化"
						}
						mygoui.Text(c, modeLabel).FontSize(12.5).FontWeight(600).Grow(1).MinWidth(0).SingleLine()
						statusPill(c, pillText, pillColor)
					})
					if h.Version != "" {
						mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
							mygoui.Text(c, "DidaCLI 版本").Width(84).FontSize(12).TextColor(t.TextMuted).Shrink(0)
							numericText(c, h.Version).FontSize(12).TextColor(t.Text).SingleLine()
						})
					}
					mygoui.Row(c).Gap(10).Wrap().Children(func() {
						boolIndicator(c, "Cookie 会话", h.CookiePresent)
						boolIndicator(c, "OpenAPI 凭据", h.OpenAPIPresent)
						boolIndicator(c, "MCP 通道", h.MCPPresent)
						boolIndicator(c, "账号一致性", h.IdentityMatch)
					})
					if h.Message != "" {
						safeMsg := domain.RedactSecrets(h.Message)
						mygoui.Text(c, safeMsg).FontSize(11.5).TextColor(t.TextMuted).MaxLines(2)
					}
					if h.Hint != "" {
						safeHint := domain.RedactSecrets(h.Hint)
						mygoui.Text(c, "建议："+safeHint).FontSize(11.5).TextColor(t.Warning).MaxLines(2)
					}
					mygoui.Text(c, "安全声明：此处仅展示布尔就绪状态，绝不读取或显示任何凭据原文。").
						FontSize(10.5).TextColor(t.TextMuted.Alpha(0.8))
				})
			})

			mygoui.Divider(c)

			// Signed updates & version section.
			m.updatesSection(c, p)

			mygoui.Divider(c)

			// Keyboard shortcuts cheat sheet.
			mygoui.Column(c).Gap(8).Children(func() {
				mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
					mygoui.Icon(c, iconKeyboard).FontSize(14).TextColor(t.Accent)
					mygoui.Text(c, "快捷键速查").FontSize(13.5).FontWeight(600)
				})
				mod := "Ctrl"
				if runtime.GOOS == "darwin" {
					mod = "⌘"
				}
				shortcuts := []struct {
					keys string
					desc string
				}{
					{formatHotkeyDisplay(m.settings.QuickCaptureKeys), "全局呼出 / 隐藏速记浮窗"},
					{mod + " + K", "打开命令面板（支持 + 标题速记、模糊搜任务）"},
					{mod + " + N", "聚焦顶部速记输入框"},
					{"↑ / ↓ / Enter", "在任务列表中移动并打开任务详情"},
					{"Shift + R", "对当前选中任务打开改期弹窗（仅此周期 / 整组）"},
					{mod + " + R", "立即同步刷新任务与清单"},
					{mod + " + ,", "打开设置与后端诊断"},
					{"Esc", "关闭当前弹窗或命令面板"},
				}
				mygoui.Column(c).Gap(5).Children(func() {
					for _, sc := range shortcuts {
						mygoui.Row(c).Gap(10).AlignItems(mygoui.Center).Children(func() {
							mygoui.Text(c, sc.keys).Width(124).FontSize(11.5).FontWeight(600).
								FontFeatures("tnum").TextColor(t.Text).
								Padding(2, 6).Radius(radiusSM).Background(t.Surface).Shrink(0)
							mygoui.Text(c, sc.desc).Grow(1).MinWidth(0).FontSize(12).
								TextColor(t.TextMuted).SingleLine().Tooltip(sc.desc)
						})
					}
				})
			})
		})

		mygoui.Divider(c)
		mygoui.Row(c).Shrink(0).Children(func() {
			mygoui.Spacer(c)
			mygoui.PrimaryButton(c.Key("settings-done"), "完成").Height(30).Padding(0, 14).
				OnClick(func() { m.settingsOpen = false })
		})
	})
}

func boolIndicator(c *mygoui.Context, label string, ok bool) {
	t := c.Theme()
	col := t.TextMuted
	state := "未就绪"
	if ok {
		col = t.Success
		state = "已就绪"
	}
	mygoui.Row(c).Padding(4, 8).Gap(6).Radius(radiusSM).
		Background(col.Alpha(0.10)).AlignItems(mygoui.Center).Shrink(0).Children(func() {
		mygoui.Box(c).Size(6, 6).Radius(3).Background(col)
		mygoui.Text(c, label).FontSize(11.5).TextColor(t.Text).SingleLine()
		mygoui.Text(c, state).FontSize(11).FontWeight(500).TextColor(col).SingleLine()
	})
}
