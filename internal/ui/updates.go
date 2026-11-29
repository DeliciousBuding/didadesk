package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/DeliciousBuding/didadesk/internal/version"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	nativeupdater "github.com/egoist/mygo/plugins/updater/native"
	mygoui "github.com/egoist/mygo/ui"
)

// MyGo owns signed update downloads, Ed25519 signature verification, installation,
// and the native update dialog. DidaDesk only keeps the channel preference and
// refuses silent unsigned self-updates (fail-closed -> manual Releases page).
var updateSettings struct {
	ready   bool
	enabled bool
	renamed bool
	channel string
	file    string
	err     error
}

type updateChannelPreference struct {
	Channel string `json:"channel"`
}

func configureUpdates() {
	mygo.Use(nativeupdater.New(updater.Options{
		Icon:                   trayIcon,
		DisableAutomaticChecks: true,
	}))
	mygo.App.WhenReady(func() {
		updateSettings.ready = true
		updateSettings.channel = defaultUpdateChannel()
		directory, err := mygo.App.Path(mygo.PathUserData)
		if err == nil && directory != "" {
			updateSettings.file = filepath.Join(directory, "update-channel.json")
			updateSettings.channel, err = loadUpdateChannel(updateSettings.file)
		}
		updateSettings.err = err
		mygo.Updater.SetPrereleases(updateSettings.channel == "preview")

		executable, execErr := os.Executable()
		updateSettings.renamed = !mygo.IsDev() && execErr == nil &&
			!selfUpdateExecutableSupported(executable, runtime.GOOS)
		updateSettings.enabled = mygo.Updater.Enabled() && !updateSettings.renamed
		if updateSettings.renamed {
			// A renamed standalone Windows executable cannot safely self-replace
			// into DidaDesk.exe without stranding relaunch; require manual update.
			updater.SetAutomaticChecks(false)
			updater.SetAutomaticDownloads(false)
		}
		updater.OnChange(func() {
			for _, win := range mygo.Windows() {
				win.Invalidate()
			}
		})
	})
}

func updatesMenuItem() *mygo.MenuItem {
	item := updater.MenuItem()
	click := item.Click
	item.Click = func(item *mygo.MenuItem, window *mygo.Window) {
		if updateSettings.ready && !updateSettings.enabled {
			_ = mygo.Shell.OpenExternal(version.ProjectURL + "/releases")
			return
		}
		click(item, window)
	}
	return item
}

func selfUpdateExecutableSupported(path, operatingSystem string) bool {
	return operatingSystem != "windows" || strings.EqualFold(filepath.Base(path), "DidaDesk.exe")
}

func defaultUpdateChannel() string {
	return updateChannelForVersion(version.Version)
}

func updateChannelForVersion(value string) string {
	if strings.Contains(strings.SplitN(value, "+", 2)[0], "-") {
		return "preview"
	}
	return "stable"
}

func loadUpdateChannel(path string) (string, error) {
	fallback := defaultUpdateChannel()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return fallback, nil
	}
	if err != nil {
		return fallback, err
	}
	var pref updateChannelPreference
	if err := json.Unmarshal(data, &pref); err != nil {
		return fallback, err
	}
	if pref.Channel != "stable" && pref.Channel != "preview" {
		return fallback, errors.New("无效的更新通道设置")
	}
	return pref.Channel, nil
}

func saveUpdateChannel(path, channel string) error {
	if (channel != "stable" && channel != "preview") || path == "" {
		return errors.New("无效的更新通道设置")
	}
	data, err := json.Marshal(updateChannelPreference{Channel: channel})
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".update-channel-*")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)
	writeErr := file.Chmod(0o600)
	if writeErr == nil {
		_, writeErr = file.Write(append(data, '\n'))
	}
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}

func (m *Model) updatesSection(c *mygoui.Context, p surfacePalette) {
	t := c.Theme()
	mygoui.Column(c).Gap(10).Children(func() {
		mygoui.Row(c).AlignItems(mygoui.Center).Gap(8).Children(func() {
			mygoui.Icon(c, iconRefresh).FontSize(14).TextColor(t.Accent)
			mygoui.Text(c, "版本与签名更新").FontSize(13.5).FontWeight(600).Grow(1).MinWidth(0)
			numericText(c, "v"+version.Version).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
		})

		mygoui.Column(c).Padding(12, 14).Gap(10).Radius(radiusMD).
			Background(p.cardSurface).Border(1, p.borderSubtle).Children(func() {
			mygoui.Row(c).Gap(10).AlignItems(mygoui.Center).Children(func() {
				mygoui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					if updateSettings.enabled {
						mygoui.Text(c, "已启用 Ed25519 签名自动更新").FontSize(12.5).FontWeight(600)
						mygoui.Text(c, "所有更新包均由内嵌公钥验签通过后才允许安装，不会静默跳过验签。").
							FontSize(11).TextColor(t.TextMuted).MaxLines(2)
					} else {
						mygoui.Text(c, "当前构建采用手动更新（Fail-Closed 安全保护）").FontSize(12.5).FontWeight(600)
						reason := "开发构建或未启用签名更新的构建仅引导至 GitHub Releases 手动下载并核对 SHA256SUMS。"
						if updateSettings.renamed {
							reason = "独立下载并带版本号命名的便携 exe 需通过 Releases 手动更新；解压版或安装版 DidaDesk.exe 支持签名更新。"
						}
						mygoui.Text(c, reason).FontSize(11).TextColor(t.TextMuted).MaxLines(3)
					}
				})
				actionButton(c.Key("check-client-updates"), iconRefresh, "检查更新…", false).
					Disabled(!updateSettings.ready).
					OnClick(func() {
						if !updateSettings.enabled {
							if err := mygo.Shell.OpenExternal(version.ProjectURL + "/releases"); err != nil {
								m.setError(err)
							}
							return
						}
						updater.CheckForUpdates()
					})
			})

			if updateSettings.ready {
				channelIdx := 0
				if updateSettings.channel == "preview" {
					channelIdx = 1
				}
				mygoui.Row(c).Gap(10).AlignItems(mygoui.Center).Children(func() {
					mygoui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						mygoui.Text(c, "更新通道").FontSize(12).FontWeight(500)
						mygoui.Text(c, "切回稳定版仅等待新稳定版本，不会降级当前应用。").
							FontSize(10.5).TextColor(t.TextMuted)
					})
					if mygoui.Segmented(c.Key("settings-update-channel"), &channelIdx, "稳定版", "预览版").
						Width(144).Label("更新通道").Changed() {
						next := "stable"
						if channelIdx == 1 {
							next = "preview"
						}
						prev := updateSettings.channel
						file := updateSettings.file
						updateSettings.channel = next
						go func() {
							err := saveUpdateChannel(file, next)
							m.dispatch(func() {
								if err != nil {
									updateSettings.channel = prev
									m.setError(err)
									return
								}
								mygo.Updater.SetPrereleases(next == "preview")
							})
						}()
					}
				})

				autoCheck := updater.AutomaticChecks()
				mygoui.Row(c).Gap(10).AlignItems(mygoui.Center).Children(func() {
					mygoui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						mygoui.Text(c, "后台自动检查更新").FontSize(12).FontWeight(500)
						mygoui.Text(c, "默认关闭（零主动联网）；开启后仅向 GitHub Releases 检查签名清单。").
							FontSize(10.5).TextColor(t.TextMuted)
					})
					if mygoui.Switch(c.Key("settings-auto-update"), &autoCheck).
						Label("后台自动检查更新").Disabled(!updateSettings.enabled).Changed() {
						desired := autoCheck
						go func() {
							updater.SetAutomaticChecks(desired)
							m.dispatch(func() { m.invalidate() })
						}()
					}
				})
			}
			if updateSettings.err != nil {
				mygoui.Text(c, "无法读取更新通道配置，已回退默认通道。").FontSize(11).TextColor(t.Warning)
			}
		})
	})
}
