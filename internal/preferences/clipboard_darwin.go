package preferences

import "github.com/ebitengine/purego/objc"

// Read the access policy without fetching any formats or clipboard contents.
// The accessBehavior selector was added in macOS 15.4.
func clipboardPermission() (string, bool) {
	sel := objc.RegisterName
	pb := objc.ID(objc.GetClass("NSPasteboard")).Send(sel("generalPasteboard"))
	if pb == 0 {
		return "系统剪贴板当前不可用。", false
	}
	access := sel("accessBehavior")
	if pb.Send(sel("respondsToSelector:"), uintptr(access)) == 0 {
		return "通过系统剪贴板读取复制内容。", false
	}
	switch pb.Send(access) {
	case 0:
		return "首次后台读取时，系统可能询问是否允许从其他 App 粘贴。", false
	case 1:
		return "系统设为询问。读取其他 App 的内容时可能需要你确认。", false
	case 2:
		return "系统已允许读取其他 App 的剪贴板内容。", false
	case 3:
		return "系统已禁止后台读取，请在系统设置中调整 Clipory 从其他 App 粘贴的权限。", true
	default:
		return "系统未报告已知的剪贴板读取状态。", false
	}
}
