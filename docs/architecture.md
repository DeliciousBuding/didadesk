# DidaDesk Architecture

DidaDesk 采用严格分层架构，分离桌面呈现、应用状态机与上游协议执行：

```text
cmd/didadesk
    ├── internal/ui            MyGo 0.10 原生视图（只读 Snapshot + 异步调用 AppService）
    └── internal/core          AppService 状态机、并发控制、离线原子缓存、单实例锁
              │
         internal/domain       领域模型、确定性排序/筛选、SingleOccurrenceCapability、脱敏
              │
         internal/backend      domain.Backend 协议适配层（严格无 UI 依赖）
              ├── didacli      调用本机 dida CLI 稳定 --json 信封（零协议重写）
              └── mock         确定性 Synthetic Mock（自动化测试 / 离线演示 / 真机 UI 验收）
```

## 1. 零重复造轮子的协议边界

DidaCLI 已经完整实现了 Dida365 / TickTick 的 Web API、Official MCP、Official OpenAPI 三通道隔离、凭据管理、写操作规范化以及重复任务「仅此周期改期」原子批处理。

DidaDesk 通过 `internal/backend/didacli` 以子进程 JSON 信封方式复用 `dida`：

| 桌面能力 | 底层 DidaCLI 命令 | 契约说明 |
| --- | --- | --- |
| 连接与凭据诊断 | `dida doctor --json` | 只读取布尔就绪态、版本号与账号一致性，**绝不接触原始 Cookie/Token 文件** |
| 全量同步 | `dida sync all --json` | 规范化 `inboxId`、`projects`、`tasks` 与 `checkpoint` |
| 新建任务 | `dida task create ... --json` | 传递标题、备注、日期、时区、优先级、标签、重复规则 |
| 更新任务 / 整组改期 | `dida task update <id> --project <p> ... --json` | 显式选择整组范围或常规字段更新 |
| 重复任务「仅此周期改期」 | `dida task update <id> --project <p> --occurrence <occ> ... [--dry-run] --json` | **Fail-Closed**：失败直接报错，绝不回退为整组改期 |
| 完成 / 删除 / 移动 | `dida task complete/delete/move ... --json` | 删除显式带 `--yes`（由 UI 二次确认门禁把关） |

## 2. 重复任务单周期改期的三层 Fail-Closed 护栏

1. **UI 层**：打开改期弹窗时先评估 `domain.EvaluateSingleOccurrenceCapability(task)`；不支持时禁用「仅此周期」选项并展示原因（如 `ERULE` 遗忘曲线或 `repeatFrom=2` 按完成时间重复），并提供 `Dry-Run` 预览按钮。
2. **Core 层**：`Service.RescheduleTask` 在派发到 Backend 之前二次校验 `ScopeSingleOccurrence` 前置条件与 `EvaluateSingleOccurrenceCapability`；`DryRun=true` 时严禁修改内存快照或持久化缓存。
3. **Backend 层**：`didacli` 直接透传 `--occurrence` 并拒绝任何降级；`mock` 在内存状态机里按 DidaCLI 语义执行 `advance_series_head`（含 `COUNT` 递减）或 `append_exdate` + 生成带 `repeatTaskId` 的独立例外任务。

## 3. 状态机、并发与离线缓存不变量

- **快照读不阻塞渲染**：`Service.Snapshot()` 通过 `sync.RWMutex` 返回深拷贝切片快照，UI `view()` 永不执行任何阻塞 I/O。
- **离线容错**：`Refresh()` 失败时保留最后一次有效缓存快照并标记 `Offline=true`、记录经 `domain.RedactSecrets` 脱敏的 `LastError`，不会清空用户正在查看的任务列表。
- **原子持久化**：`cache.json`（仅非敏感任务/项目快照）与 `settings.json` 均通过同目录临时文件 + 原子重命名（`0600` 权限）写入用户私有数据目录，绝不落盘于代码仓库。
- **写操作计数守恒**：`PendingWrites` 在任何写入返回后（无论成功、报错或 Context 取消）必定归零；写入失败不污染已有内存快照。
- **单实例隔离**：同一 `--data` 目录使用文件锁 + MyGo 单实例名哈希互斥；独立 `--data` 目录可并行启动（用于测试与真机验收，绝不干扰日常实例）。

## 4. 后端模式选择

- `--mock`：强制启用确定性 Synthetic Mock Backend（内置中文演示任务、标准 RRULE 重复任务与刻意触发 fail-closed 的重复任务）。
- `--didacli`：强制使用本机 `dida` CLI（可通过 `--dida-bin` 或 `DIDA_BIN` 指定路径）。
- 默认 `auto`：探测本机 `dida` 可执行文件及健康状态；未配置本机 `dida` 时清晰提示并在设置/诊断面板给出引导，或允许用户切换 `--mock` 体验。
