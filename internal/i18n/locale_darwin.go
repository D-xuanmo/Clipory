//go:build darwin

package i18n

import (
	"strings"
	"sync"

	"github.com/ebitengine/purego/objc"
)

var systemIsEnglish = sync.OnceValue(func() bool {
	sel := objc.RegisterName
	langs := objc.ID(objc.GetClass("NSLocale")).Send(sel("preferredLanguages"))
	if langs == 0 || int(langs.Send(sel("count"))) == 0 {
		return false
	}
	first := langs.Send(sel("objectAtIndex:"), 0)
	if first == 0 {
		return false
	}
	code := strings.ToLower(objc.Send[string](first, sel("UTF8String")))
	return !strings.HasPrefix(code, "zh")
})
