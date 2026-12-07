//go:build darwin && quicklook_test

package panel

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/D-xuanmo/Clipory/internal/clipboard"
	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/store"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// This opt-in test needs a macOS WindowServer session. All records live in
// the test directory; it does not register a hotkey or use the clipboard.
func TestMain(m *testing.M) {
	mygo.App.SetName("Clipory Quick Look Test")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	result := 1
	mygo.App.WhenReady(func() {
		go func() {
			result = m.Run()
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(result)
}

func TestQuickLookPopup(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 90, 180))); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "图片 test.png")
	if err := os.WriteFile(file, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	var picker *Panel
	mygo.RunOnMain(func() {
		picker, err = New(db, dir, &clipboard.Monitor{}, func() int { return 0 })
		if err == nil {
			picker.Show()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer mygo.RunOnMain(picker.Window.Destroy)
	// Compare live window geometry after the picker finishes sliding into place.
	settled := false
	for until := time.Now().Add(3 * time.Second); !settled && time.Now().Before(until); {
		mygo.RunOnMain(func() { settled = picker.Window.Bounds() == picker.bounds() })
		if !settled {
			time.Sleep(15 * time.Millisecond)
		}
	}
	if !settled {
		t.Fatal("picker did not reach its normal bounds")
	}
	missing := filepath.Join(dir, "unavailable.png")
	svgPath := filepath.Join(dir, "artifact.svg")
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><circle cx="8" cy="8" r="7"/></svg>`)
	if err := os.WriteFile(svgPath, svg, 0600); err != nil {
		t.Fatal(err)
	}
	for i, sample := range []core.Sample{{PNG: buf.Bytes()}, {Files: []string{file}}, {Text: file}, {Files: []string{missing}, PNG: buf.Bytes()}, {Files: []string{svgPath}, PNG: buf.Bytes()}, {SVG: svg, PNG: buf.Bytes()}} {
		id, err := db.Capture(ctx, sample, "", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		record, err := db.Clip(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		wantPath := file
		if record.Kind == "image" {
			wantPath = filepath.Join(dir, record.Content)
		} else if len(sample.Files) == 1 && core.IsSVGFilename(sample.Files[0]) {
			wantPath = svgPath
		} else if cached := store.FilePreview(record.Meta); cached != "" {
			wantPath = filepath.Join(dir, cached)
		}
		var normal mygo.Rectangle
		mygo.RunOnMain(func() {
			normal = picker.Window.Bounds()
			picker.refresh()
			picker.openPreview(picker.cards()[0])
			picker.Window.Invalidate()
		})
		sel := objc.RegisterName
		mounted := false
		var actualPath, notice string
		for until := time.Now().Add(5 * time.Second); !mounted && time.Now().Before(until); {
			mygo.RunOnMain(func() {
				view := objc.ID(picker.quickLook.NativeView())
				notice = picker.notice
				if path := view.Send(sel("previewItem")).Send(sel("path")); path != 0 {
					actualPath = objc.Send[string](path, sel("UTF8String"))
				}
				mounted = view != 0 && picker.previewWindow != nil && picker.previewWindow.IsVisible() &&
					picker.Window.IsVisible() && picker.previewWindow.NativeHandle() != picker.Window.NativeHandle() &&
					view.Send(sel("window")) == objc.ID(picker.previewWindow.NativeHandle()) &&
					view.Send(sel("isHiddenOrHasHiddenAncestor")) == 0 && actualPath == wantPath
			})
			if !mounted {
				time.Sleep(20 * time.Millisecond)
			}
		}
		if !mounted {
			t.Fatalf("Quick Look did not show %s in its popup: path=%q notice=%q", record.Kind, actualPath, notice)
		}
		var whileOpen, restored mygo.Rectangle
		var cleared bool
		mygo.RunOnMain(func() {
			whileOpen = picker.Window.Bounds()
			if i == 2 {
				picker.Window.Focus()
				return
			}
			win := objc.ID(picker.previewWindow.NativeHandle())
			win.Send(sel("makeFirstResponder:"), picker.quickLook.view)
			key, character := uint16(49), " "
			if i == 1 {
				key, character = 53, "\x1b"
			}
			postPreviewKey(win, key, character)
		})
		for until := time.Now().Add(3 * time.Second); !cleared && time.Now().Before(until); {
			mygo.RunOnMain(func() {
				restored = picker.Window.Bounds()
				cleared = !picker.previewOpen && picker.visible && picker.Window.IsFocused() && picker.Window.IsVisible() && !picker.previewWindow.IsVisible() && picker.quickLook.view.Send(sel("previewItem")) == 0 && picker.quickLook.monitor == 0
			})
			if !cleared {
				time.Sleep(20 * time.Millisecond)
			}
		}
		if whileOpen != normal || restored != normal || !cleared {
			t.Fatalf("preview lifecycle at sample %d (%s): normal=%+v whileOpen=%+v restored=%+v cleared=%v", i, record.Kind, normal, whileOpen, restored, cleared)
		}
	}

	if _, err := db.Capture(ctx, core.Sample{Text: missing}, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	var inline bool
	mygo.RunOnMain(func() {
		picker.refresh()
		picker.openPreview(picker.cards()[0])
		win := objc.ID(picker.previewWindow.NativeHandle())
		inline = picker.previewOpen && picker.quickLook.NativeView() == 0 && win.Send(objc.RegisterName("attachedSheet")) == 0
	})
	if !inline {
		t.Fatal("unavailable image did not stay in the preview body")
	}
}

// Deliver the key to this test application's event queue only.
func postPreviewKey(win objc.ID, code uint16, characters string) {
	sel := objc.RegisterName
	type point struct{ x, y float64 }
	var keyEvent func(objc.ID, objc.SEL, uintptr, point, uintptr, float64, int, objc.ID, objc.ID, objc.ID, bool, uint16) objc.ID
	purego.RegisterLibFunc(&keyEvent, purego.RTLD_DEFAULT, "objc_msgSend")
	str := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), characters)
	event := keyEvent(objc.ID(objc.GetClass("NSEvent")), sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"), 10, point{}, 0, 0, int(win.Send(sel("windowNumber"))), 0, str, str, false, code)
	app := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	app.Send(sel("postEvent:atStart:"), event, false)
}
