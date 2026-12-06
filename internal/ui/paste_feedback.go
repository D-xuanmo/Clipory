package ui

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"
	native "github.com/egoist/mygo/ui"
)

const CopiedFallback = "已复制，请手动粘贴"

func OpenAccessibilitySettings() error {
	return permissionflow.OpenSettings(permissionflow.Accessibility)
}

// ShowPasteFallback shows a nonactivating transient window above the target
// app. The caller waits on a worker goroutine; the native UI stays responsive.
func ShowPasteFallback(accessMissing bool) {
	width, height := 280, 56
	if accessMissing {
		width, height = 390, 112
	}
	message := CopiedFallback
	w := mygo.NewWindow(mygo.WindowOptions{Title: "Clipory", Width: width, Height: height, Hidden: true,
		Panel: true, Frameless: true, DisableResize: true, CornerRadius: RadiusM,
		Content: native.View(func(c *native.Context) {
			native.Column(c).Padding(SpaceM).Gap(SpaceXS).Children(func() {
				native.Text(c, message)
				if accessMissing {
					native.Text(c, "允许 Clipory 使用辅助功能后，即可自动粘贴。")
					if native.Button(c, "打开辅助功能设置").Clicked() {
						if err := OpenAccessibilitySettings(); err != nil {
							message = err.Error()
						}
					}
				}
			})
		}),
	})
	defer w.Destroy()
	area := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
	w.SetPosition(area.X+(area.Width-width)/2, area.Y+area.Height-height-SpaceXL)
	w.ShowInactive()
	duration := 2500 * time.Millisecond
	if accessMissing {
		duration = 6 * time.Second
	}
	time.Sleep(duration)
}
