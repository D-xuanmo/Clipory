// Clipory collects local clipboard history, queries it, or runs native probes.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/D-xuanmo/Clipory/internal/clipboard"
	"github.com/D-xuanmo/Clipory/internal/pastekey"
	"github.com/D-xuanmo/Clipory/internal/platform"
	feedback "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	mode := flag.String("spike", "", "clipboard | panel | paste | access")
	target := flag.Int("target-pid", 0, "foreground receiver PID for the panel/paste fixture")
	marker := flag.String("marker", "", "unique text expected by the paste fixture")
	dump := flag.Bool("dump", false, "print the most recent 20 records as JSON")
	query := flag.String("search", "", "search local history (up to 20 records)")
	dir := flag.String("data-dir", "", "override the local data directory")
	flag.Parse()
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
	case "panel", "paste":
		if pid <= 0 || (mode == "paste" && marker == "") {
			return errors.New("run with the dedicated desktop receiver in docs/probes")
		}
	default:
		return errors.New("choose -spike clipboard, panel, paste or access")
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
	panel := mygo.NewWindow(mygo.WindowOptions{Title: "Clipory M0", Width: 280, Height: 88, Panel: true, Hidden: true,
		Content: ui.View(func(c *ui.Context) { ui.Text(c, "Clipory M0") })})
	defer panel.Destroy()
	checkFocus := func() error {
		var actual int
		mygo.RunOnMain(func() { actual = frontPID() })
		if actual != pid {
			return fmt.Errorf("foreground pid=%d; expected receiver pid=%d", actual, pid)
		}
		return nil
	}
	if err := checkFocus(); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		panel.ShowInactive()
	} else {
		panel.Show()
	}
	if mode == "panel" {
		// AppKit activation and Space transitions finish asynchronously.
		for i := 0; i < 10; i++ {
			time.Sleep(50 * time.Millisecond)
			if err := checkFocus(); err != nil {
				return err
			}
		}
		var visible bool
		mygo.RunOnMain(func() { visible = visibleOnDesktop(panel) })
		if !visible {
			return errors.New("panel missing from active desktop")
		}
		fmt.Printf("panel visible on active desktop; foreground receiver pid=%d stayed active\n", pid)
		return nil
	}
	m := &clipboard.Monitor{}
	var writeErr error
	mygo.RunOnMain(func() { writeErr = m.WriteText(marker) })
	if writeErr != nil {
		return writeErr
	}
	panel.Hide()
	time.Sleep(60 * time.Millisecond)
	err := checkFocus()
	if err == nil {
		err = pastekey.Post()
	}
	if err != nil {
		feedback.ShowPasteFallback(errors.Is(err, pastekey.ErrAccessibility))
		return fmt.Errorf("%s: %w", feedback.CopiedFallback, err)
	}
	fmt.Println("key events posted; receiver must confirm text")
	return nil
}
