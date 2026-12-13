//go:build !darwin

package i18n

import (
	"os"
	"strings"
	"sync"
)

var systemIsEnglish = sync.OnceValue(func() bool {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.ToLower(os.Getenv(key)); v != "" {
			return !strings.HasPrefix(v, "zh")
		}
	}
	return false
})
