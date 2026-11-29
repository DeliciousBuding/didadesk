# AGENTS.md — DidaDesk

## 项目定位

DidaDesk 是基于 **MyGo 0.10** 原生 UI 与 **DidaCLI** 稳定 JSON 协议边界构建的 `<15MB` 级原生桌面任务伴侣，聚焦于「今日聚焦、极速速记、重复任务单周期安全改期」与 CLI / Agent 共享工作流。

## 架构铁律

- **绝不重写滴答清单 HTTP/Cookie/OAuth 协议客户端**：真实账号同步与写入通过 `internal/backend/didacli` 调用本机 `dida` CLI 的稳定 `--json` 信封执行；离线演示、自动化测试与无账号真机 UI 验收使用 `internal/backend/mock`。
- **严格分层**：
  - `internal/domain/`：共享领域模型、视图投影与 `SingleOccurrenceCapability` fail-closed 护栏、凭据脱敏。
  - `internal/backend/`：`domain.Backend` 适配器（`didacli`、`mock`），不得引入 UI 依赖。
  - `internal/core/`：应用状态机、`AppService` 门面、离线原子缓存（`cache.json` / `settings.json`）与单实例锁。
  - `internal/ui/`：MyGo 0.10 原生视图、Design Tokens、keyed 虚拟列表与键盘交互；只依赖 `core.AppService` 和 `domain`，**严禁在 `view()` 构造中做磁盘/网络/子进程 I/O**。
  - `cmd/didadesk/`：命令行入口、后端模式路由（`auto` / `didacli` / `mock`）与单实例启动。
- **重复任务「仅此周期改期」Fail-Closed 契约**：
  - 凡请求 `ScopeSingleOccurrence`，UI 层、Core 层与 Backend 层三层共同校验 `EvaluateSingleOccurrenceCapability`；
  - 对不支持的规则（如 `ERULE` 遗忘曲线、`repeatFrom=2` 按完成时间重复、缺 `startDate`、扩展子句等）必须显式禁用/拒绝，**绝不静默回退为整组改期**。
  - 支持 `DryRun` 预览计划后再确认执行。

## 安全与隐私纪律

- **绝不修改开发者真实滴答清单数据**：测试、CI、截图与真机窗口验收一律使用 `--mock` 与独立临时 `--data` 目录。
- **绝不读取或复制 `~/.dida-cli/` 中的原始凭据文件**：健康诊断仅调用 `dida doctor --json` 获取布尔就绪态；所有向外展示的错误必须经过 `domain.RedactSecrets` 脱敏。
- **公开仓库卫生**：源码、文档与脚本不得包含本机绝对路径、Cookie、Token（`t=`、`dp_`、`Bearer `、JWT）或私密运行时状态文件。提交前执行 `python scripts/check_public.py --tracked`。

## 验证门禁

- `go test -race -count=1 ./...`
- `go vet ./...`
- `python scripts/check_public.py --tracked`
- 涉及原生 UI 改动时，必须同时运行 MyGo headless 渲染测试与 `--mock` 真机原生窗口验收。
