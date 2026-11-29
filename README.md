# DidaDesk

**极简、原生、`<15MB` 级桌面任务伴侣** — 基于 [MyGo 0.10](https://github.com/egoist/mygo) 原生桌面框架与 [DidaCLI](https://github.com/DeliciousBuding/dida-cli) 稳定 JSON 协议内核构建，专为 Dida365 / TickTick 的今日聚焦、极速速记与 CLI/Agent 协同工作流打造。

## 为什么做 DidaDesk

- **告别臃肿 Electron 客户端**：单二进制原生启动、低内存占用、暗/亮色与系统外观原生契合。
- **零重复造轮子，与 CLI / Agent 共享同一底座**：直接复用 `dida` CLI 的稳定 `--json` 协议信封与本机认证状态，不复制凭据、不重写协议。
- **原生一等支持重复任务「仅此周期改期」**：清晰区分「仅此周期」与「整组重复」，内置 Dry-Run 计划预览与三层 Fail-Closed 护栏，绝不误改整个重复系列。
- **键盘优先**：`Ctrl/Cmd+K` Command Palette 集速记（`+ 任务`）、视图/清单切换、任务模糊跳转与改期于一体。

## 核心功能（MVP）

- **三栏自适应工作区**：智能视图（今日 / 收件箱 / 近期 7 天 / 全部）+ 清单筛选 + Keyed 虚拟化任务列表 + 轻量右侧详情编辑面板（窄屏自动切为单栏聚焦）。
- **顶部速记栏**：回车即建，在「今日」视图创建自动带今日日期。
- **重复任务安全改期**：支持标准 RRULE 单周期改期与预览；对 `ERULE`、`repeatFrom=2` 等不支持规则显式提示禁用原因。
- **离线容错缓存**：同步失败时保留上次非敏感任务快照并清晰指示离线态，不打断查看。
- **内置 Synthetic Mock 模式**：无需登录真实滴答账号即可完整体验交互、运行自动化测试与真机 UI 验收，绝不触碰真实任务数据。

## 快速运行

前置依赖：Go 1.27+；如需连接真实滴答账号，安装并登录 [DidaCLI](https://github.com/DeliciousBuding/dida-cli)（`dida doctor --verify --json`）。

```bash
# 1. 使用内置 Mock 数据安全启动（不访问真实账号）
go run ./cmd/didadesk --mock

# 2. 使用本机 DidaCLI 连接真实滴答清单
go run ./cmd/didadesk --didacli

# 3. 自动探测（可用时连接 DidaCLI，否则可查看诊断或改用 --mock）
go run ./cmd/didadesk
```

### 常用启动参数

- `--mock`：启用合成演示数据后端（不触碰真实账号与网络）。
- `--didacli`：强制使用本机 `dida` CLI 后端。
- `--dida-bin <path>`：显式指定 `dida` 可执行文件路径（也可通过 `DIDA_BIN` 环境变量指定）。
- `--data <dir>`：指定独立私有数据目录（存放非敏感缓存 `cache.json` 与外观设置 `settings.json`）。
- `--appearance <system|light|dark>`：启动时覆盖外观主题。

## 测试与质量验证

```bash
go test -race -count=1 ./...
go vet ./...
python scripts/check_public.py --tracked
```

生成暗/亮色高分 UI 渲染预览（完全使用合成数据）：

```bash
DIDADESK_RENDER_DIR=.local/previews go test -run TestVisualRenderHierarchyAndSnapshots ./internal/ui
```

## 文档

- [架构设计 (`docs/architecture.md`)](docs/architecture.md)
- [原生界面设计 (`docs/design.md`)](docs/design.md)
- [开发协作规范 (`AGENTS.md`)](AGENTS.md)

## 安全与隐私

- DidaDesk 绝不直接读取、复制或持久化 `~/.dida-cli/` 中的 Cookie / Token 原文。
- 所有错误信息展示前均经过凭据模式脱敏。
- 本地缓存仅保存在用户私有数据目录，不进入 Git 仓库。

## License

MIT
