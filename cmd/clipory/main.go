// Clipory collects local clipboard history, queries it, or runs native probes.
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/iconcache"
	"github.com/D-xuanmo/Clipory/internal/panel"
	"github.com/D-xuanmo/Clipory/internal/store"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/D-xuanmo/Clipory/internal/clipboard"
	"github.com/D-xuanmo/Clipory/internal/pastekey"
	"github.com/D-xuanmo/Clipory/internal/platform"
	"github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
)

//go:embed VERSION
var versionFile string

var appVersion = strings.TrimSpace(versionFile)

func main() {
	showVersion := flag.Bool("version", false, "print the application version")
	mode := flag.String("spike", "", "clipboard | panel | paste | copy | access")
	target := flag.Int("target-pid", 0, "foreground receiver PID for the panel/paste fixture")
	marker := flag.String("marker", "", "unique text expected by the paste fixture")
	dump := flag.Bool("dump", false, "print the most recent 20 records as JSON")
	query := flag.String("search", "", "search local history (up to 20 records)")
	dir := flag.String("data-dir", "", "override the local data directory")
	flag.Parse()
	if *showVersion {
		fmt.Println(appVersion)
		return
	}
	var err error
	if *mode != "" {
		err = run(*mode, *target, *marker)
	} else {
		if *dir == "" {
			*dir, err = platform.DataDir()
		}
		if err == nil {
			if *dump || *query != "" {
				err = history(*dir, *query)
			} else {
				err = collect(*dir)
			}
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(mode string, pid int, marker string) error {
	switch mode {
	case "access":
		return pastekey.CheckAccess()
	case "write-clipboard":
		if marker == "" {
			return errors.New("missing fixture marker")
		}
	case "read-clipboard":
	case "clipboard":
		if runtime.GOOS == "darwin" {
			return clipboard.Probe()
		}
	case "panel", "paste", "copy":
		if pid <= 0 || (mode != "panel" && marker == "") {
			return errors.New("run with the dedicated desktop receiver in tests/probes")
		}
	default:
		return errors.New("choose -spike clipboard, panel, paste, copy or access")
	}
	mygo.App.SetName("Clipory Probe")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	var result error
	mygo.App.WhenReady(func() {
		go func() {
			if mode == "clipboard" {
				result = clipboard.Probe()
			} else if mode == "write-clipboard" {
				mygo.RunOnMain(func() { result = (&clipboard.Monitor{}).WriteText(marker) })
			} else if mode == "read-clipboard" {
				mygo.RunOnMain(func() { result = clipboard.ReadFixture() })
			} else {
				result = panelProbe(mode, pid, marker)
			}
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		return err
	}
	return result
}

func panelProbe(mode string, pid int, marker string) error {
	dir, err := os.MkdirTemp("", "clipory-receiver-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	db, err := store.Open(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	if mode == "panel" && runtime.GOOS == "darwin" {
		for _, path := range []string{"/Applications/Safari.app", "/System/Applications/TextEdit.app", "/System/Library/CoreServices/Finder.app"} {
			if _, err = os.Stat(path); err != nil {
				return err
			}
			var key string
			mygo.RunOnMain(func() { key, err = iconcache.ForApp(dir, core.Source{Path: path}, nil) })
			if err != nil {
				return err
			}
			f, err := os.Open(filepath.Join(dir, "icons", key))
			if err != nil {
				return err
			}
			cfg, err := png.DecodeConfig(f)
			f.Close()
			if err != nil {
				return err
			}
			if cfg.Width != ui.SourceIconPixels || cfg.Height != ui.SourceIconPixels {
				return fmt.Errorf("system icon size: %dx%d", cfg.Width, cfg.Height)
			}
			app := strings.TrimSuffix(filepath.Base(path), ".app")
			if _, err = db.Capture(context.Background(), core.Sample{Text: app + " 窗口验证", Source: core.Source{App: app}}, key, time.Now()); err != nil {
				return err
			}
			fmt.Printf("system icon: %s %dx%d PNG\n", app, cfg.Width, cfg.Height)
		}
	}
	if marker == "" {
		marker = "Clipory 面板验收"
	}
	_, err = db.Capture(context.Background(), core.Sample{Text: marker, Source: core.Source{App: "Clipory receiver"}}, "", time.Now())
	if err != nil {
		return err
	}
	var picker *panel.Panel
	var display mygo.Rectangle
	// The macOS receiver drives the same global hotkey a user presses in
	// another app's fullscreen Space, then sends input without clicking first.
	useHotkey := runtime.GOOS == "darwin" && mode != "panel"
	mygo.RunOnMain(func() {
		if got := frontPID(); got != pid {
			err = fmt.Errorf("foreground pid=%d, expected %d", got, pid)
			return
		}
		display = mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).Bounds
		picker, err = panel.New(db, dir, &clipboard.Monitor{}, frontPID)
		if err == nil && useHotkey {
			err = picker.Register()
		} else if err == nil {
			picker.Show()
		}
	})
	if err != nil {
		return err
	}
	defer picker.Window.Destroy()
	if useHotkey {
		defer mygo.RunOnMain(picker.Shutdown)
		fmt.Printf("M2 shortcut ready: %s\n", picker.Shortcut())
		deadline := time.Now().Add(5 * time.Second)
		for !picker.Window.IsVisible() && time.Now().Before(deadline) {
			time.Sleep(25 * time.Millisecond)
		}
		if !picker.Window.IsVisible() {
			return errors.New("global shortcut did not show the panel over the fullscreen receiver")
		}
	}
	for i := 0; i < 12; i++ {
		time.Sleep(50 * time.Millisecond)
		if runtime.GOOS == "darwin" {
			var actual int
			mygo.RunOnMain(func() { actual = frontPID() })
			if actual != pid {
				return fmt.Errorf("foreground pid=%d, expected %d", actual, pid)
			}
		}
	}
	b := picker.Window.Bounds()
	var visible bool
	mygo.RunOnMain(func() { visible = visibleOnDesktop(picker.Window) })
	if !visible || b.Width != display.Width-2*ui.SpaceM || b.X != display.X+ui.SpaceM || b.Y+b.Height != display.Y+display.Height-ui.SpaceM || b.Height != ui.PanelHeight {
		return fmt.Errorf("panel visible=%t frame=%+v display=%+v", visible, b, display)
	}
	fmt.Printf("M2 ready: frame=%+v display=%+v target=%d keyWindow=%t\n", b, display, pid, picker.Window.IsFocused())
	if mode == "panel" {
		if out := os.Getenv("CLIPORY_PROBE_SCREENSHOT"); out != "" {
			data, err := picker.Window.CapturePage()
			if err != nil {
				return err
			}
			if err = os.WriteFile(out, data, 0600); err != nil {
				return err
			}
		}
		return nil
	}
	// The independent receiver now sends Enter or a double click to this
	// window. Only the receiver can verify delivery into its own text field.
	deadline := time.Now().Add(8 * time.Second)
	for picker.Window.IsVisible() && time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
	}
	if picker.Window.IsVisible() {
		return fmt.Errorf("panel did not close after receiver input (keyWindow=%t)", picker.Window.IsFocused())
	}
	if mode == "copy" {
		return nil
	}
	time.Sleep(400 * time.Millisecond)
	return pastekey.CheckAccess()
}
