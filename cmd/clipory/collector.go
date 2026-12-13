package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"time"

	"github.com/D-xuanmo/Clipory/assets"
	"github.com/D-xuanmo/Clipory/internal/clipboard"
	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/i18n"
	"github.com/D-xuanmo/Clipory/internal/panel"
	"github.com/D-xuanmo/Clipory/internal/preferences"
	"github.com/D-xuanmo/Clipory/internal/store"
	feedback "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
)

func history(dir, query string) error {
	db, err := store.OpenUser(dir)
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
func collect(dir string) error {
	if runtime.GOOS == "linux" {
		return fmt.Errorf("Linux provides the clipboard probe only")
	}
	mygo.App.SetName("Clipory")
	mygo.App.SetVersion(appVersion)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	if !mygo.App.RequestSingleInstanceLock() {
		return nil // The existing collector receives OnSecondInstance.
	}
	db, err := store.OpenUser(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	if lang, err := db.Setting(context.Background(), "appearance.language"); err == nil {
		i18n.Set(lang)
	}
	updaterLang := "zh-CN"
	if i18n.IsEnglish() {
		updaterLang = "en"
	}
	mygo.Use(native.New(updater.Options{
		Icon: assets.AppIcon, Language: updaterLang,
		Strings: map[string]updater.Strings{"zh-Hans": {MenuItem: preferences.CheckForUpdatesLabel}},
	}))
	mygo.App.OnWindowAllClosed(func() {})
	var startupErr error
	mygo.App.WhenReady(func() {
		tray, err := mygo.NewTray(mygo.TrayOptions{ID: "clipory", Icon: assets.MenuTemplate, IconIsTemplate: true, ToolTip: "clipory"})
		if err != nil {
			startupErr = err
			mygo.App.Quit()
			return
		}
		ctx := context.Background()
		m := &clipboard.Monitor{Policy: func() (core.CapturePolicy, error) { return db.CapturePolicy(ctx) }}
		picker, err := panel.New(db, dir, m, frontPID)
		if err != nil {
			startupErr = err
			tray.Destroy()
			mygo.App.Quit()
			return
		}
		shortcutErr := picker.Register()
		var prefs *preferences.Window
		refreshTray := func() error {
			flag, err := db.Setting(ctx, "privacy.paused")
			if err != nil {
				return err
			}
			tip := "Clipory"
			if flag == "true" {
				tip += i18n.T("（已暂停记录）", " (Paused)")
			}
			tray.SetToolTip(tip)
			updateItem := updater.MenuItem()
			if avail := updater.AvailableVersion(); avail != "" {
				updateItem.Label = i18n.Tf("更新到 v%s…", "Update to v%s…", avail)
			} else {
				updateItem.Label = i18n.T(preferences.CheckForUpdatesLabel, "Check for Updates…")
			}
			items := []*mygo.MenuItem{
				{Label: i18n.T("打开 Clipory", "Open Clipory"), Click: func(*mygo.MenuItem, *mygo.Window) { prefs.Dismiss(); picker.Show() }},
				{Label: i18n.T("设置…", "Settings…"), Click: func(*mygo.MenuItem, *mygo.Window) { prefs.Show() }},
				updateItem,
			}
			if flag == "true" {
				items = append(items, &mygo.MenuItem{Label: i18n.T("已暂停记录", "Recording Paused"), Disabled: true})
			}
			if shortcutErr != nil {
				items = append(items, &mygo.MenuItem{Label: i18n.T("快捷键不可用，请在设置中更换", "Shortcut unavailable — change in Settings"), Disabled: true})
			}
			items = append(items, &mygo.MenuItem{Label: i18n.T("首次使用指引", "Onboarding Guide"), Click: func(*mygo.MenuItem, *mygo.Window) { prefs.ShowOnboarding() }})
			if runtime.GOOS == "darwin" {
				items = append(items, &mygo.MenuItem{Label: i18n.T("辅助功能设置…", "Accessibility Settings…"), Click: func(*mygo.MenuItem, *mygo.Window) {
					if err := feedback.OpenAccessibilitySettings(); err != nil {
						log.Printf("open Accessibility settings: %v", err)
					}
				}})
			}
			items = append(items, &mygo.MenuItem{Label: i18n.T("退出 Clipory", "Quit Clipory"), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }})
			tray.SetMenu(mygo.NewMenu(items))
			return nil
		}
		prefs = preferences.New(db, func() error {
			shortcutErr = picker.ApplyPreferences()
			trayErr := refreshTray()
			return errors.Join(shortcutErr, trayErr)
		})
		prefs.Updates = preferences.UpdateHooks{
			AvailableVersion:   updater.AvailableVersion,
			LastCheck:          updater.LastCheck,
			Check:              updater.CheckForUpdates,
			AutomaticChecks:    updater.AutomaticChecks,
			SetAutomaticChecks: updater.SetAutomaticChecks,
		}
		picker.OpenSettings = prefs.Show
		picker.SettingsVisible = prefs.Visible
		picker.BeforeToggle = prefs.Dismiss
		picker.AvailableVersion = updater.AvailableVersion
		picker.TriggerUpdate = updater.CheckForUpdates
		stopUpdateWatch := updater.OnChange(func() {
			picker.Invalidate()
			prefs.Invalidate()
			if err := refreshTray(); err != nil {
				log.Printf("refresh tray after update status change: %v", err)
			}
		})
		if shortcutErr != nil {
			log.Printf("register %s: %v", picker.Shortcut(), shortcutErr)
		}
		if err := refreshTray(); err != nil {
			startupErr = err
			tray.Destroy()
			mygo.App.Quit()
			return
		}
		seen, err := db.Setting(ctx, "onboarding.seen")
		if err != nil {
			startupErr = err
			tray.Destroy()
			mygo.App.Quit()
			return
		}
		openApp := func() {
			if prefs.Visible() {
				return
			}
			picker.Show()
		}
		mygo.App.OnActivate(func(bool) { openApp() })
		mygo.App.OnSecondInstance(func([]string, string) { openApp() })
		type entry struct {
			sample core.Sample
			icon   string
			at     time.Time
		}
		pending := make(chan entry, 4)
		done := make(chan struct{})
		go func() {
			defer close(done)
			enforce := func() {
				if err := db.EnforceRetention(ctx, time.Now()); err != nil {
					log.Printf("history retention: %v", err)
				}
			}
			enforce()
			ticker := time.NewTicker(time.Hour)
			defer ticker.Stop()
			for {
				var e entry
				select {
				case <-ticker.C:
					enforce()
					picker.Captured()
					continue
				case sample, ok := <-pending:
					if !ok {
						return
					}
					e = sample
				}

				if id, err := db.Capture(context.Background(), e.sample, e.icon, e.at); err != nil {
					log.Printf("capture failed: %v", err)
				} else if id != 0 {
					picker.Captured()
				}
			}
		}()
		stop, err := m.Watch(dir, func(sample core.Sample, key string) {
			pending <- entry{sample: sample, icon: key, at: time.Now()}
		}, func(err error) { log.Printf("clipboard monitor: %v", err) })
		if err != nil {
			startupErr = err
			close(pending)
			<-done
			tray.Destroy()
			mygo.App.Quit()
			return
		}
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			stopUpdateWatch()
			picker.Shutdown()
			stop()
			close(pending)
			<-done
			tray.Destroy()
		})
		if !mygo.App.WasOpenedAtLogin() {
			if seen != "true" {
				prefs.ShowOnboarding()
			} else {
				openApp()
			}
		}
		log.Print("Clipory clipboard monitor ready")
	})
	if err = mygo.App.Run(); err != nil {
		return err
	}
	return startupErr
}
