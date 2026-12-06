# Clipory · 剪忆

Clipory 是面向 macOS 和 Windows 的本地剪贴板管理器，采用 MyGo 原生 UI 和纯 Go SQLite。当前分支提供常驻采集和 M2 底部面板。各平台的验收结果见 [spike 报告](docs/spike-report.md)。

Clipory is a local clipboard manager for macOS and Windows, built with MyGo and pure-Go SQLite. This branch contains the native probes, clipboard collector and bottom panel. See the [spike report](docs/spike-report.md) for measured results and remaining gates.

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

## 使用 / Usage

```sh
go run ./cmd/clipory                 # 启动托盘采集 / Start the tray collector
go run ./cmd/clipory -dump           # 最近 20 条 / Latest 20 records as JSON
go run ./cmd/clipory -search 剪贴板    # 在完整历史中搜索 / Search the complete history
```

用托盘的「打开剪忆」或快捷键（macOS ⌥⌘V，Windows Ctrl+Alt+V）唤出底部面板。搜索结果按剪切板、收藏及自定义分区显示。左右键切分区，上下键选卡，回车或双击粘贴，Esc 关闭。点 ＋ 创建分区，右键卡片分配或预览，拖动顶部横条调高。

从托盘菜单退出。默认数据目录为 macOS 的 `~/Library/Application Support/Clipory` 或 Windows 的 `%LOCALAPPDATA%\Clipory`。使用 `-data-dir` 选择其他目录，采集、导出和搜索时传相同的目录。

Quit from the tray menu. The data directory holds the SQLite database, content-addressed PNGs, thumbnails and source icons. Use the same `-data-dir` for capture and queries. See the [implementation notes](docs/implementation.md).

## 探针 / Probes

- `-spike clipboard` 检查普通文本与平台敏感标记。macOS 使用独立命名粘贴板。Windows/Linux 请使用空剪贴板的测试桌面。Checks ordinary text and platform confidentiality marks on a named macOS pasteboard or a disposable Windows/Linux desktop.
- `-spike access` 在 macOS 查询当前进程的辅助功能和事件发送权限。Checks macOS event-posting permission without opening a system prompt.
- `docs/probes` 的测试窗口验证前台应用激活状态和实际粘贴文本。The receiver fixtures check foreground focus and the text delivered by keyboard injection.
- `go test -v ./internal/store` 在内存 SQLite 数据库中验证中文子串和索引同步。Exercises Chinese substring matching and index maintenance in SQLite.

## 里程碑 / Milestones

M0 已验证原生 API。M1 提供持续采集、SQLite 持久化、五秒去重、搜索和最近 20 条查询。M2 实现底部面板。收藏及自定义 Tab 引用同一条记录，删除 Tab 仅解除关联，删除记录则影响所有 Tab。

M0 verifies the native APIs. M1 adds continuous capture, storage, deduplication, search and a recent-history dump. M2 adds the bottom panel. Favorites and custom tabs reference shared clips. Removing a tab removes its memberships, while deleting a clip removes it from all tabs.

[MIT License](LICENSE)
