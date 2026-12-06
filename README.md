# Clipory · 剪忆

Clipory 是面向 macOS 和 Windows 的本地剪贴板管理器，采用 MyGo 原生 UI 和纯 Go SQLite。当前分支提供 M0 可行性探针。各平台的验收结果见 [spike 报告](docs/spike-report.md)。

Clipory is a local clipboard manager for macOS and Windows, built with MyGo and pure-Go SQLite. This branch contains the M0 feasibility probes. See the [spike report](docs/spike-report.md) for measured results and remaining gates.

## 构建与测试 / Build and test

使用 Go 1.27.3 或更高版本。MyGo v0.11.1 要求此工具链。Use Go 1.27.3 or later, as required by the pinned MyGo release.

```sh
export CGO_ENABLED=0
go vet ./...
go test ./...
go build -o build/clipory ./cmd/clipory
```

Windows PowerShell:

```powershell
$env:CGO_ENABLED = '0'
go build -o build/clipory.exe ./cmd/clipory
```

## 探针 / Probes

- `-spike clipboard` 检查普通文本与平台敏感标记。macOS 使用独立命名粘贴板。Windows/Linux 请使用空剪贴板的测试桌面。Checks ordinary text and platform confidentiality marks on a named macOS pasteboard or a disposable Windows/Linux desktop.
- `-spike access` 在 macOS 查询当前进程的辅助功能和事件发送权限。Checks macOS event-posting permission without opening a system prompt.
- `docs/probes` 的测试窗口验证前台应用激活状态和实际粘贴文本。The receiver fixtures check foreground focus and the text delivered by keyboard injection.
- `go test -v ./internal/store` 在内存 SQLite 数据库中验证中文子串和索引同步。Exercises Chinese substring matching and index maintenance in SQLite.

## 里程碑 / Milestones

M0 验证原生 API。全部必需探针通过后，M1 实现持续采集、SQLite 持久化、五秒去重、搜索和最近 20 条导出。M2 实现底部面板。收藏及自定义 Tab 引用同一条记录，删除 Tab 仅解除关联，删除记录则影响所有 Tab。

M0 verifies the native APIs. M1 adds continuous capture, storage, deduplication, search and a recent-history dump. M2 adds the bottom panel. Favorites and custom tabs reference shared clips. Removing a tab removes its memberships, while deleting a clip removes it from all tabs.

[MIT License](LICENSE)
