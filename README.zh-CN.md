<p align="center">
  <img src="assets/icon.svg" alt="DidaDesk" width="88">
</p>

<h1 align="center">DidaDesk</h1>

<p align="center">
  <b>极简、GPU 原生渲染的 <a href="https://dida365.com">滴答清单 (Dida365)</a> / <a href="https://ticktick.com">TickTick</a> 桌面任务伴侣</b><br>
  基于 <a href="https://github.com/egoist/mygo">MyGo 0.11.1</a> 原生界面与 <a href="https://github.com/DeliciousBuding/dida-cli">DidaCLI</a> 稳定 JSON 协议内核构建。
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <b>简体中文</b> ·
  <a href="docs/release.md">安装与验真</a> ·
  <a href="docs/architecture.md">架构设计</a> ·
  <a href="docs/design.md">界面设计</a> ·
  <a href="docs/privacy-security.md">隐私与安全</a> ·
  <a href="FEATURE_MAP.md">功能地图</a>
</p>

<p align="center">
  <img src="docs/images/didadesk-showcase.jpg" alt="DidaDesk 原生暗色工作区（合成演示数据渲染）" width="860">
</p>

---

## 为什么做 DidaDesk

- **告别臃肿 Electron 客户端**：纯 Go + MyGo 0.11.1 原生 GPU 渲染（Windows D3D11 / macOS Metal / Linux OpenGL），秒开低内存，同步原生标题栏暗亮色与系统材质。
- **零重复造轮子，与 CLI / Agent 共享同一协议边界**：通过 `dida ... --json` 稳定信封复用 [DidaCLI](https://github.com/DeliciousBuding/dida-cli) 的认证、同步与写入能力，不复制凭据、不重写协议。
- **原生一等支持重复任务「仅此周期改期」**：清晰区分「仅此周期（推荐）」与「整组重复」，内置 **Dry-Run 计划预览** 与三层 **Fail-Closed 护栏**（对 `ERULE` 遗忘曲线、`repeatFrom=2` 按完成时间重复等不支持规则自动禁用并说明原因，绝不误改整组）。
- **全局速记浮窗 + 键盘优先**：系统托盘 + 全局快捷键（`Alt+Shift+Space`）呼出 640×210 Liquid Glass 速记浮窗、`Ctrl/Cmd+K` 命令面板（`+ 标题` 速记 / 切视图 / 模糊跳任务）、Keyed 虚拟化任务列表、原生月历 `DateInput`/`TimeInput`、`TokenField` 标签芯片、可拖拽 `Split` 分栏与 Markdown 备注预览。
- **严格的本机隐私隔离与签名更新**：不接触 `~/.dida-cli/` 原始凭据文件、子进程最小环境变量白名单、按 `--dida-config-dir` 分区离线缓存、支持 `--no-cache` 纯内存无痕模式与一键清缓存、Ed25519 签名更新（默认不自动联网）。

## 快速体验

```bash
# 1. 使用内置合成 Mock 数据立即体验（不联网、不触碰真实滴答账号）
go run ./cmd/didadesk --mock

# 2. 连接本机已登录的 DidaCLI
go run ./cmd/didadesk --didacli

# 3. 纯内存无痕模式（不读不写 cache.json）
go run ./cmd/didadesk --didacli --no-cache
```

预编译安装包（Windows NSIS / 便携 ZIP、macOS DMG / ZIP、Linux `.deb` / `.rpm` / `.tar.gz`）请前往 [GitHub Releases](https://github.com/DeliciousBuding/didadesk/releases) 下载，校验方式见 [docs/release.md](docs/release.md)。

## 本地开发与验证

```bash
go vet ./...
go test -race -count=1 ./...
python3 scripts/check_public.py --tracked
python3 scripts/generate_brand.py --check
python3 scripts/check_repository.py
```

## License

[MIT](LICENSE)
