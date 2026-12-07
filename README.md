<img src="assets/Clipory-Logo.png" alt="Clipory" width="80" height="80">

# Clipory

中文 | [English](README_EN.md)

面向 macOS 和 Windows 的本地剪贴板管理工具，所有数据仅保存在本地，不上传云端。常驻系统托盘，自动记录复制历史，通过快捷键呼出浮动面板，快速检索并一键粘贴回当前应用。

## 核心功能

- **多类型剪贴板历史**：自动记录文本、代码、链接、颜色、图片和本地文件。卡片左上角的标题默认显示内容类型。右键选择「修改标题」可为这张卡片命名，清空后保存即可恢复默认标题。右上角可显示来源应用图标。卡片从原图生成高清预览。复制 SVG 文件或 SVG 图像时，卡片按显示尺寸绘制矢量图。复制文件时，如果剪贴板同时提供图片数据，Clipory 会在本地保存预览。只有文件路径时，Clipory 从原位置读取图片。双击单张图片文件时，会把可用的图片数据和文件一起复制。如果临时文件已移走，仍可粘贴之前保存的图片数据。
- **快捷键呼出与直接粘贴**：全局快捷键唤出浮动面板（macOS 默认 `⌥Space`，Windows 默认 `Ctrl+Alt+V`），按回车即可直接粘贴到原应用。
- **实时搜索与分区整理**：支持按正文或来源应用搜索（支持中文），可通过「收藏」和自定义分区归类常用内容。
- **纯本地加密与隐私保护**：数据离线保存在本机，新建数据库默认加密，密钥由系统钥匙串或 Windows 凭据管理器保管。Clipory 自动过滤系统标记的敏感内容，并支持设置保留期限。在「设置 → 隐私 → 应用过滤 → 添加应用…」选择要忽略的应用，macOS 默认打开「应用程序」文件夹，Windows 可选择 `.exe` 文件。
- **轻量可定制**：支持浅色 / 深色 / 跟随系统主题、毛玻璃背景，以及自定义面板位置与快捷键。

## 安装

前往 [GitHub Releases](https://github.com/D-xuanmo/Clipory/releases) 下载对应平台版本（macOS Apple Silicon / Intel、Windows x64）。安装后可从「设置 → 关于 → Git 仓库」打开项目源码。

安装后，Clipory 默认每天检查一次正式版更新。发现新版时可选择立即更新、稍后提醒或跳过该版本，也可通过托盘菜单或「设置 → 关于 → 检查更新」手动检查。更新包通过签名校验后才会安装。

- **macOS 提示**：安装包使用 ad-hoc 签名，首次打开如被拦截，请在「系统设置 → 隐私与安全性」中允许；使用自动粘贴功能需按引导授予辅助功能权限。

## 常用快捷键

| 操作 | 快捷键 / 鼠标 |
| --- | --- |
| 呼出 / 收起面板 | `⌥Space`（Windows：`Ctrl+Alt+V`） |
| 搜索内容或来源应用 | `/` 或点击搜索框 |
| 选择卡片 | 单击 或 `←` / `→` |
| 直接粘贴到原应用 | `Enter` |
| 仅复制并收起面板 | 双击卡片 或 `⌘Enter`（Windows：`Ctrl+Enter`） |
| 预览完整内容 | `Space` 或右键「预览」。在独立弹窗中查看，再按 `Space` 或 `Esc` 返回卡片列表 |
| 收藏 / 删除 | `⌘P` / `⌘⌫`（Windows 使用 `Ctrl`）。搜索框聚焦时，删除快捷键只编辑搜索文字 |
| 关闭预览或面板 | `Esc` 或点击面板外 |

## 数据存储

剪贴板记录（SQLite）、图片缓存与应用设置均存放在本机目录，可通过 `-data-dir` 指定路径：

- **macOS**：`~/Library/Application Support/Clipory`
- **Windows**：`%LOCALAPPDATA%\Clipory`

## 从源码构建

需要 Go 1.27.3 及以上版本：

```sh
export CGO_ENABLED=0
go build -o build/clipory ./cmd/clipory
go test ./...
```

macOS 打包应用：

```sh
sh scripts/package-macos.sh
```

## License

[MIT](LICENSE)
