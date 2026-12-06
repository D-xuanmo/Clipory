//go:build !darwin

package preferences

import "runtime"

func clipboardPermission() (string, bool) {
	if runtime.GOOS == "windows" {
		return "通过 Windows 剪贴板监听读取复制内容。", false
	}
	return "此版本提供 Linux 剪贴板探针。", false
}
