package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"runtime"
	"time"

	"github.com/D-xuanmo/Clipory/internal/clipboard"
	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/iconcache"
	"github.com/D-xuanmo/Clipory/internal/panel"
	"github.com/D-xuanmo/Clipory/internal/store"
	feedback "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
)

func history(dir, query string) error {
	db, err := store.Open(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := db.Search(context.Background(), 1, query, 20)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(rows)
}
func trayPNG() ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	ink := color.NRGBA{60, 112, 210, 255}
	if runtime.GOOS == "darwin" {
		ink = color.NRGBA{A: 255}
	}
	for y := 5; y < 29; y++ {
		for x := 5; x < 27; x++ {
			if x < 8 || x >= 24 || y < 8 || y >= 26 || (x >= 11 && x < 21 && (y == 14 || y == 19)) {
				img.Set(x, y, ink)
			}
		}
	}
	for y := 2; y < 6; y++ {
		for x := 11; x < 21; x++ {
			img.Set(x, y, ink)
		}
	}
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}
func collect(dir string) error {
	if runtime.GOOS == "linux" {
		return fmt.Errorf("Linux provides the clipboard probe only")
	}
	mygo.App.SetName("Clipory")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	if !mygo.App.RequestSingleInstanceLock() {
		return fmt.Errorf("could not acquire Clipory single-instance lock")
	}
	db, err := store.Open(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	icon, err := trayPNG()
	if err != nil {
		return err
	}
	mygo.App.OnWindowAllClosed(func() {})
	var startupErr error
	mygo.App.WhenReady(func() {
		tray, err := mygo.NewTray(mygo.TrayOptions{ID: "clipory", Icon: icon, IconIsTemplate: runtime.GOOS == "darwin", ToolTip: "Clipory"})
		if err != nil {
			startupErr = err
			mygo.App.Quit()
			return
		}
		m := &clipboard.Monitor{}
		picker, err := panel.New(db, dir, m, frontPID)
		if err != nil {
			startupErr = err
			tray.Destroy()
			mygo.App.Quit()
			return
		}
		var items []*mygo.MenuItem
		items = append(items, &mygo.MenuItem{Label: "打开剪忆", Click: func(*mygo.MenuItem, *mygo.Window) { picker.Show() }})
		if err := picker.Register(); err != nil {
			log.Printf("register panel shortcut: %v", err)
			items = append(items, &mygo.MenuItem{Label: "快捷键不可用", Disabled: true})
		}

		if runtime.GOOS == "darwin" {
			items = append(items, &mygo.MenuItem{Label: "辅助功能设置…", Click: func(*mygo.MenuItem, *mygo.Window) {
				if err := feedback.OpenAccessibilitySettings(); err != nil {
					log.Printf("open Accessibility settings: %v", err)
				}
			}})
		}
		items = append(items, &mygo.MenuItem{Label: "退出 Clipory", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }})
		menu := mygo.NewMenu(items)
		tray.SetMenu(menu)
		type entry struct {
			sample core.Sample
			icon   string
			at     time.Time
		}
		pending := make(chan entry, 4)
		done := make(chan struct{})
		go func() {
			defer close(done)
			for e := range pending {
				if id, err := db.Capture(context.Background(), e.sample, e.icon, e.at); err != nil {
					log.Printf("capture failed: %v", err)
				} else if id != 0 {
					picker.Captured()
				}
			}
		}()
		stop, err := m.Watch(func(sample core.Sample) {
			key, err := iconcache.ForApp(dir, sample.Source.Path)
			if err != nil {
				log.Printf("source icon unavailable: %v", err)
			}
			pending <- entry{sample: sample, icon: key, at: time.Now()}
		}, func(err error) { log.Printf("clipboard read failed: %v", err) })
		if err != nil {
			startupErr = err
			close(pending)
			<-done
			tray.Destroy()
			mygo.App.Quit()
			return
		}
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) { picker.Shutdown(); stop(); close(pending); <-done; tray.Destroy() })
		log.Print("Clipory clipboard monitor ready")
	})
	if err = mygo.App.Run(); err != nil {
		return err
	}
	return startupErr
}
