<img src="assets/Clipory-Logo.png" alt="Clipory" width="80" height="80">

# Clipory

[中文](README.md) | English

A local-first clipboard manager for macOS and Windows. All data stays strictly on your device—nothing is uploaded to the cloud. Clipory runs quietly in the system tray, automatically records your copy history, and opens a floating panel via a global shortcut so you can quickly search and paste back into your active app.

## Features

- **Multi-type clipboard history**: Automatically captures text, code, links, colors, images, and local files. The title in the top-left corner defaults to the content type. Right-click a card and choose **Edit title** to give it a name. Clear the field and save to restore the default. The source app icon can appear in the top-right corner. Single images render at their original aspect ratio inside the card. When copying files, Clipory saves a local preview if image data is also present on the clipboard; if only file paths are provided, it reads the image from the original location. Double-clicking a single image file copies available image data along with the file. If a temporary file has disappeared, you can still paste its saved image data.
- **Global hotkey & direct paste**: Summon the floating panel with a global shortcut (`⌥Space` on macOS, `Ctrl+Alt+V` on Windows by default), then press `Enter` to paste directly into the previous active app.
- **Instant search & organization**: Search in real time by content or source app (including Chinese text), and organize frequent items using Favorites and custom collections.
- **Local encryption & privacy**: All data is stored offline on your device. Newly created databases are encrypted by default, with keys managed by macOS Keychain / Windows Credential Manager. Clipory filters system-marked sensitive content and lets you configure retention periods. Choose **Settings → Privacy → App Filter → Add App…** to ignore an app. The picker opens in Applications on macOS and accepts `.exe` files on Windows. On macOS, Clipory uses the clipboard's source marker when available and the foreground app for unmarked local copies. With app filtering enabled, Clipory skips copies whose source it cannot identify.
- **Lightweight & customizable**: Supports Light / Dark / System themes, frosted-glass background, and customizable panel position and shortcuts.

## Installation

Download the build for your platform (macOS Apple Silicon / Intel, Windows x64) from [GitHub Releases](https://github.com/D-xuanmo/Clipory/releases). After installation, you can open the source repository via **Settings → About → Git Repository**.

By default, Clipory checks for stable releases once per day. When an update is available, you can choose to update now, be reminded later, or skip the version, or check manually from the tray menu or **Settings → About → Check for Updates**. Update packages are verified by signature before installation.

- **macOS note**: The app bundle is ad-hoc signed. If macOS blocks it on first launch, allow it in **System Settings → Privacy & Security**. To use automatic pasting, grant Accessibility permission when prompted.

## Keyboard Shortcuts

| Action | Shortcut / Mouse |
| --- | --- |
| Toggle panel | `⌥Space` (Windows: `Ctrl+Alt+V`) |
| Search content or source app | `/` or click the search box |
| Select card | Click or `←` / `→` |
| Paste directly into active app | `Enter` |
| Copy only and hide panel | Double-click card or `⌘Enter` (Windows: `Ctrl+Enter`) |
| Preview full content | `Space` or right-click **Preview**; opens in a separate popup—press `Space` or `Esc` to return to the card list |
| Favorite / Delete | `⌘P` / `⌘⌫` (use `Ctrl` on Windows). With the search field focused, the delete shortcut edits the query. |
| Close preview or panel | `Esc` or click outside the panel |

## Data Storage

Clipboard history (SQLite), image cache, and app settings are stored locally. You can override the directory with `-data-dir`:

- **macOS**: `~/Library/Application Support/Clipory`
- **Windows**: `%LOCALAPPDATA%\Clipory`

## Build from Source

Requires Go 1.27.3 or later:

```sh
export CGO_ENABLED=0
go build -o build/clipory ./cmd/clipory
go test ./...
```

Package the macOS app:

```sh
sh scripts/package-macos.sh
```

## License

[MIT](LICENSE)
