package preferences

import (
	"github.com/D-xuanmo/Clipory/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

// Read the access policy without fetching any formats or clipboard contents.
// The accessBehavior selector was added in macOS 15.4.
func clipboardPermission() (string, bool) {
	sel := objc.RegisterName
	pb := objc.ID(objc.GetClass("NSPasteboard")).Send(sel("generalPasteboard"))
	if pb == 0 {
		return i18n.T("系统剪贴板当前不可用。", "System clipboard is currently unavailable."), false
	}
	access := sel("accessBehavior")
	if pb.Send(sel("respondsToSelector:"), uintptr(access)) == 0 {
		return i18n.T("通过系统剪贴板读取复制内容。", "Reads copied items from the system clipboard."), false
	}
	switch pb.Send(access) {
	case 0:
		return i18n.T("首次后台读取时，系统可能询问是否允许从其他 App 粘贴。", "macOS may ask to allow pasting from other apps on first background read."), false
	case 1:
		return i18n.T("系统设为询问。读取其他 App 的内容时可能需要你确认。", "System policy is set to Ask. macOS may prompt when reading from other apps."), false
	case 2:
		return i18n.T("系统已允许读取其他 App 的剪贴板内容。", "System access to clipboard content from other apps is allowed."), false
	case 3:
		return i18n.T("系统已禁止后台读取，请在系统设置中调整 Clipory 从其他 App 粘贴的权限。", "Background clipboard reading is denied. Allow Clipory to paste from other apps in System Settings."), true
	default:
		return i18n.T("系统未报告已知的剪贴板读取状态。", "System reported an unknown clipboard access state."), false
	}
}
