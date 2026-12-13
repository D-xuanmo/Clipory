//go:build !darwin

package preferences

import (
	"runtime"

	"github.com/D-xuanmo/Clipory/internal/i18n"
)

func clipboardPermission() (string, bool) {
	if runtime.GOOS == "windows" {
		return i18n.T("通过 Windows 剪贴板监听读取复制内容。", "Reads copied items through the Windows clipboard listener."), false
	}
	return i18n.T("此版本提供 Linux 剪贴板探针。", "This build provides the Linux clipboard probe."), false
}
