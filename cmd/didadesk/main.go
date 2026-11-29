package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/backend/didacli"
	"github.com/DeliciousBuding/didadesk/internal/backend/mock"
	"github.com/DeliciousBuding/didadesk/internal/core"
	"github.com/DeliciousBuding/didadesk/internal/domain"
	"github.com/DeliciousBuding/didadesk/internal/ui"
	"github.com/DeliciousBuding/didadesk/internal/version"
)

func main() {
	runtime.GOMAXPROCS(min(runtime.NumCPU(), 4))

	var (
		useMock        bool
		useDidaCLI     bool
		didaBin        string
		didaConfigDir  string
		noCache        bool
		dataDir        string
		appearanceFlag string
		autoClose      time.Duration
		screenshotPath string
		showVersion    bool
	)

	flags := flag.NewFlagSet("didadesk", flag.ExitOnError)
	flags.BoolVar(&useMock, "mock", false, "使用内置确定性 Synthetic Mock 后端（不触碰真实滴答账号）")
	flags.BoolVar(&useDidaCLI, "didacli", false, "强制使用本机 DidaCLI JSON 协议后端")
	flags.StringVar(&didaBin, "dida-bin", "", "指定 dida 可执行文件路径（也可设置 DIDA_BIN）")
	flags.StringVar(&didaConfigDir, "dida-config-dir", "", "指定 DidaCLI 独立凭据目录")
	flags.BoolVar(&noCache, "no-cache", false, "本次运行仅在内存中保存任务，不读取或写入离线缓存")
	flags.StringVar(&dataDir, "data", "", "独立私有数据目录（存放任务缓存与设置）")
	flags.StringVar(&appearanceFlag, "appearance", "", "启动外观覆盖：system | light | dark")
	flags.DurationVar(&autoClose, "auto-close", 0, "调试与真机验收：启动稳定后自动退出窗口的延迟（如 3s）")
	flags.StringVar(&screenshotPath, "screenshot", "", "调试与真机验收：配合 --auto-close 在退出前截取原生窗口 PNG")
	flags.BoolVar(&showVersion, "version", false, "打印版本号并退出")
	_ = flags.Parse(os.Args[1:])

	if showVersion {
		fmt.Printf("DidaDesk %s\n", version.Version)
		return
	}
	if useMock && useDidaCLI {
		log.Fatal("--mock 与 --didacli 不能同时指定")
	}
	if screenshotPath != "" && !useMock {
		log.Fatal("--screenshot 需要显式指定 --mock，以保护真实账号的日程隐私")
	}

	store, err := core.NewStore(dataDir)
	if err != nil {
		log.Fatalf("初始化数据目录失败: %v", err)
	}

	if !ui.ClaimInstance(store.DataDir()) {
		return
	}
	lockFile, err := core.AcquireInstance(store.DataDir())
	if err != nil {
		log.Fatalf("同一数据目录已有 DidaDesk 实例运行: %v", err)
	}
	defer lockFile.Close()

	settings, err := store.LoadSettings()
	if err != nil {
		log.Printf("读取设置失败，使用默认设置: %v", err)
		settings = domain.DefaultSettings()
	}

	backend := selectBackend(useMock, useDidaCLI, didaBin, didaConfigDir, settings)
	svc, err := core.NewServiceWithOptions(backend, store, core.ServiceOptions{DisableCache: noCache})
	if err != nil {
		log.Fatalf("初始化应用服务失败: %v", err)
	}

	// Best-effort quick bootstrap before opening window:
	// - Mock backend syncs instantaneously so first paint already has complete data.
	// - DidaCLI runs a bounded doctor check asynchronously after window opens,
	//   while cached snapshot (if any) renders immediately.
	if backend.Mode() == "mock" {
		bootCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = svc.CheckHealth(bootCtx)
		_, _ = svc.Refresh(bootCtx)
		cancel()
	}

	var initialDark *bool
	switch strings.ToLower(strings.TrimSpace(appearanceFlag)) {
	case "dark":
		v := true
		initialDark = &v
	case "light":
		v := false
		initialDark = &v
	case "", "system":
	default:
		log.Fatalf("不支持的 --appearance 参数 %q（可选 system / light / dark）", appearanceFlag)
	}

	opts := ui.OpenOptions{
		Title:          "DidaDesk",
		WindowWidth:    1160,
		WindowHeight:   740,
		AutoCloseAfter: autoClose,
		ScreenshotPath: screenshotPath,
		InitialDark:    initialDark,
	}
	if backend.Mode() == "mock" {
		opts.Title = "DidaDesk · 演示模式"
	}

	if err := ui.Open(svc, opts); err != nil {
		log.Fatalf("启动原生窗口失败: %v", err)
	}
}

func selectBackend(useMock, useDidaCLI bool, didaBin, didaConfigDir string, settings domain.Settings) domain.Backend {
	if useMock {
		return mock.New(time.Now())
	}
	bin := strings.TrimSpace(didaBin)
	if bin == "" {
		bin = strings.TrimSpace(settings.DidaBin)
	}
	if !useDidaCLI && settings.BackendMode == "mock" {
		return mock.New(time.Now())
	}
	if didaConfigDir == "" {
		didaConfigDir = settings.DidaConfigDir
	}
	return didacli.NewWithOptions(bin, didaConfigDir)
}
