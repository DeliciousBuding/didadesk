# DidaDesk Feature Map

> 用于人类、自动化测试与 AI Agent 的零临时脚本桌面功能导航与验证地图。凡新增视图、快捷键、弹窗入口或 CLI 验收标志时同步更新本表。

## 1. CLI 确定性入口与验收标志

```bash
# 离线演示与真机 UI 验收（绝不触碰真实滴答账号）
didadesk --mock --no-cache --data <temp-dir> --appearance dark --auto-close 2500ms --screenshot <out.png>

# E2E 自动化 socket 构建（默认发布构建完全剥离，零侵入）
go build -tags e2e -o .local/verify/didadesk-e2e.exe ./cmd/didadesk
MYGO_AUTOMATION=.local/verify/didadesk.sock .local/verify/didadesk-e2e.exe --mock --no-cache --data <temp-dir>
```

| 参数 | 作用 | 隐私 / 安全边界 |
| --- | --- | --- |
| `--mock` | 启用确定性 Synthetic Mock（4 项目、12 条中文任务、含标准 RRULE 与 fail-closed 重复样本） | 不联网、不读取 `~/.dida-cli/` |
| `--didacli` | 强制使用本机 `dida` CLI JSON 协议适配器 | 仅以最小环境变量白名单拉起子进程 |
| `--dida-bin <path>` | 显式覆盖 `dida` 可执行路径（优先级高于 `settings.DidaBin` 与 `DIDA_BIN`） | 无凭据传参 |
| `--dida-config-dir <dir>` | 隔离透传 `DIDA_CONFIG_DIR` 给 `dida` 子进程 | 多账号凭据物理隔离 |
| `--data <dir>` | 隔离 DidaDesk 自身 `settings.json`、`cache.json`、`instance.lock` | 独立目录可并行运行 |
| `--no-cache` | 本次运行纯内存无痕模式（不读不写 `cache.json`，不覆盖用户设置） | 零明文任务落盘 |
| `--appearance <mode>` | 启动覆盖主题：`system` / `light` / `dark` | 同步 Windows DWM 标题栏色 |
| `--auto-close <dur>` | 启动稳定后自动关闭并退出（用于自动化验收） | 配合 `--mock` 使用 |
| `--screenshot <path>` | 退出前截取原生窗口 PNG | **强门禁**：未显式传 `--mock` 直接拒绝启动 |
| `--version` | 打印 `DidaDesk <version>` 并退出 | 与 `mygo.json` 保持一致 |

## 2. 界面区域、Key 锚点与入口路径

| 功能域 | 视图 / 弹窗 | 触发入口 / 快捷键 | 关键 UI Key / Label | 所在文件 |
| --- | --- | --- | --- | --- |
| 左侧边栏导航 | 智能视图（今日 / 收件箱 / 近期 7 天 / 全部）+ 项目清单 | 点击侧边栏项或 Command Palette | `smart-views`, `project-views` | `internal/ui/shell.go` |
| 顶部速记栏 | 单行标题输入 + 优先级循环 + 「仅今日」开关 + 回车新建 | `Ctrl/Cmd + N` 或点击速记框 | `quick-title`, `quick-priority-btn`, `quick-today-btn`, `quick-add-submit` | `internal/ui/task_list.go` |
| Keyed 虚拟任务列表 | 任务勾选完成、日期/逾期红标、重复标识、子任务进度 | `↑` / `↓` / `Enter`、`Shift + R` | `tasks-virtual-list` | `internal/ui/task_list.go` |
| 右侧任务详情面板 | 标题、4 档优先级、原生 `DateInput`+`TimeInput` 日程、清单移动、`TokenField` 标签、备注编辑/Markdown 预览 | 宽屏默认右侧可拖拽分栏（`ui.Split`）；窄屏 `<980 DIP` 替换列表并带「返回列表」 | `workspace-split`, `detail-title`, `detail-priority`, `detail-tags`, `detail-content`, `detail-save`, `detail-complete`, `detail-delete` | `internal/ui/task_detail.go` |
| 重复任务改期弹窗 | 二选一范围（「仅此周期」推荐 vs「整组重复」）、Fail-Closed 禁用提示、快捷日期 + 原生 `DateInput`/`TimeInput`、Dry-Run 预览卡片 | 详情页「改期…」按钮、列表 `Shift + R`、Command Palette | `reschedule-dialog`, `scope-single-occurrence`, `scope-whole-series`, `reschedule-dry-run`, `reschedule-confirm` | `internal/ui/reschedule_dialog.go` |
| Command Palette | `+ <标题>` 极速新建、切视图、切清单、切主题、模糊搜任务跳转、唤起速记浮窗 | `Ctrl/Cmd + K` 或顶部「搜索 / 命令」按钮 | `command-palette`, `command-search` | `internal/ui/command_palette.go` |
| 设置与后端诊断 | 外观主题、后端布尔健康态（Cookie/OpenAPI/MCP/账号一致性）、隐私与离线缓存开关/清缓存、全局快捷键状态、快捷键速查 | `Ctrl/Cmd + ,` 或左下角设置/状态药丸 | `settings-dialog`, `settings-appearance`, `recheck-health` | `internal/ui/settings_dialog.go` |
| 全局速记浮窗 + 托盘 | 独立 640×210 Liquid Glass 速记浮窗，回车入库自动隐藏、Esc 秒隐（未提交草稿保留在内存） | 默认全局快捷键 `Alt+Shift+Space`、系统托盘菜单、Command Palette | `QuickCaptureView` | `internal/ui/launcher.go`, `internal/ui/window.go` |

## 3. 已知坑与验证约束

1. **Windows `-race` TSan 高熵 ASLR 限制**：本机 Windows 11 直接执行 `go test -race ./...` 会在进程启动前报 `ThreadSanitizer failed to allocate ... (error code: 87)`。验证 `-race` 时为测试进程设置：
   ```powershell
   $env:GOFLAGS='"-ldflags=-linkmode=external -extldflags=-Wl,--image-base,0x400000,--disable-dynamicbase,--disable-high-entropy-va"'
   go test -race -count=1 ./...
   ```
   切勿在运行 `go vet ./...` 时保留上述 `GOFLAGS`。
2. **Windows `.cmd` 包装器参数限制**：若本机 `dida` 指向 npm 生成的 `dida.cmd`，含 `"`、`%`、`!` 或换行符的任务文本会被 fail-closed 拒绝并提示使用 `dida.exe`；优先使用原生 `dida.exe`。
3. **无 GUI 会话与真机窗口验收区分**：`go test ./internal/ui/...` 使用 `ui.NewTester` + `plugins/render`（可无窗口运行）；真机窗口验收通过 `python scripts/check_native_package.py --platform windows/amd64 --binary <exe> --gui-smoke` 拉起真实窗口截图校验。
4. **隐私门禁自查**：`check_public.py` 会拦截源码中出现的假 token 字面量（如完整 `dp_...`、`eyJ...`、本机盘符路径）；测试中构造脱敏样例请通过字符串拼接生成，避免命中扫描规则。
