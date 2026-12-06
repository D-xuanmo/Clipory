<img src="assets/Clipory-Logo.png" alt="Clipory 应用图标" width="96" height="96">

# Clipory

Clipory 是面向 macOS 和 Windows 的本地剪贴板管理器。可以搜索剪贴板历史、收藏记录、创建自定义分区，并从浮动面板直接粘贴到当前应用。

Clipory is a local clipboard manager for macOS and Windows. Search your history by content or source app, organize clips into tabs, and paste into the app you were using.

## 构建与测试 / Build and test

使用 Go 1.27.3 或更高版本。MyGo v0.11.1 要求此工具链。Use Go 1.27.3 or later, as required by the pinned MyGo release.

```sh
export CGO_ENABLED=0
go vet ./...
go test ./...
go build -o build/clipory ./cmd/clipory
```

在 macOS 上运行 `sh scripts/package-macos.sh` 打包。脚本默认使用本机 Apple Development 证书签名，在 `dist/` 中生成应用和 ZIP。本地构建的版本取自 [VERSION](cmd/clipory/VERSION)。

Windows PowerShell:

```powershell
$env:CGO_ENABLED = '0'
go build -o build/clipory.exe ./cmd/clipory
```

### 标签打包

向 GitHub 推送三段数字版本标签（如 `v0.0.1` 或 `0.0.1`）会触发 **Package Clipory**。三个平台的测试和打包全部通过后，工作流校验 ZIP 并发布到 [GitHub Releases](https://github.com/D-xuanmo/Clipory/releases)。下载时按设备选择 macOS Apple Silicon、macOS Intel 或 Windows x64。macOS 包采用 ad-hoc 签名，首次打开下载的应用时，可能需要在「系统设置 → 隐私与安全性」中允许打开。

```sh
git tag -a v0.0.1 -m 'Clipory 0.0.1'
git push origin v0.0.1
```

## 使用 / Usage

```sh
go run ./cmd/clipory                 # 启动托盘采集 / Start the tray collector
go run ./cmd/clipory -dump           # 最近 20 条 / Latest 20 records as JSON
go run ./cmd/clipory -search 剪贴板    # 在完整历史中搜索 / Search the complete history
```

首次手动打开应用会显示权限引导。以后双击应用、点托盘的「打开 Clipory」或按全局热键可打开面板。默认热键是 macOS 的 **⌥Space** 和 Windows 的 **Ctrl+Alt+V**，再按一次可收起。旧版 macOS 配置首次升级时，原默认 ⌥⌘V 会更新为 ⌥Space。

| 操作 | 键盘或鼠标 |
| --- | --- |
| 搜索正文或来源应用 | `/` 或点击搜索框 |
| 选择卡片 | 单击卡片或按 ← / → |
| 收起面板并粘贴到之前的应用 | 按回车（默认） |
| 预览 | 空格或右键选择「预览」 |
| 复制并收起面板 | 双击卡片或按 ⌘↵（Windows 使用 Ctrl） |
| 收藏 / 删除 | ⌘P / ⌘⌫（Windows 使用 Ctrl） |
| 关闭预览或面板 | Esc |
| 直接收起面板 | 点击面板外 |

点 ＋ 创建分区，通过卡片右键菜单把记录加入分区。设置可从面板齿轮或托盘打开，包含通用、历史与存储、隐私、外观、关于和 Tab 管理。首次在 macOS 自动粘贴时，如提示缺少辅助功能权限，可先手动粘贴，再从提示或托盘打开系统设置授权。

从托盘菜单退出。默认数据目录为 macOS 的 `~/Library/Application Support/Clipory` 或 Windows 的 `%LOCALAPPDATA%\Clipory`。使用 `-data-dir` 选择其他目录，采集、导出和搜索时传相同的目录。

Quit from the tray menu. The data directory holds the SQLite database, content-addressed PNGs, thumbnails and source icons. Use the same `-data-dir` for capture and queries.

## 探针 / Probes

- `-spike clipboard` 检查普通文本与平台敏感标记。macOS 使用独立命名粘贴板。Windows/Linux 请使用空剪贴板的测试桌面。Checks ordinary text and platform confidentiality marks on a named macOS pasteboard or a disposable Windows/Linux desktop.
- `-spike access` 在 macOS 查询当前进程的辅助功能和事件发送权限。Checks macOS event-posting permission without opening a system prompt.
- [tests/probes](tests/probes) 中的测试窗口验证前台应用激活状态和实际粘贴文本。The receiver fixtures check foreground focus and the text delivered by keyboard injection.
- `go test -v ./internal/store` 在内存 SQLite 数据库中验证中文子串和索引同步。Exercises Chinese substring matching and index maintenance in SQLite.

[MIT License](LICENSE)
