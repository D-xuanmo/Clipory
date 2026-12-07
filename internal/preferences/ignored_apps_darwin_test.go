package preferences

import (
	"testing"

	"github.com/ebitengine/purego/objc"
)

func TestMacAppPicker(t *testing.T) {
	const path = "/System/Applications/TextEdit.app"
	if got := ignoredAppID(path); got != "com.apple.TextEdit" {
		t.Fatalf("bundle identifier for %s = %q", path, got)
	}
	sel := objc.RegisterName
	allowed := applicationBundleType()
	if allowed == 0 || allowed.Send(sel("identifier")).Send(sel("isEqualToString:"), appString("com.apple.application-bundle")) == 0 {
		t.Fatal("picker must allow macOS application bundles")
	}
	ws := objc.ID(objc.GetClass("NSWorkspace")).Send(sel("sharedWorkspace"))
	t.Run("installed file type", func(t *testing.T) {
		typeID := ws.Send(sel("typeOfFile:error:"), appString(path), uintptr(0))
		if typeID == 0 {
			t.Skip("Launch Services could not determine the installed app's file type in this session")
		}
		actual := objc.ID(objc.GetClass("UTType")).Send(sel("typeWithIdentifier:"), typeID)
		if actual.Send(sel("conformsToType:"), allowed) == 0 {
			t.Fatalf("picker rejects installed app %s (type %s)", path, objc.Send[string](typeID, sel("UTF8String")))
		}
	})
}
