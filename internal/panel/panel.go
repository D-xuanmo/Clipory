// Package panel owns the native clipboard picker. View and input state live
// on MyGo's UI thread. The collector only posts a refresh after SQLite commits.
package panel

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/D-xuanmo/Clipory/internal/clipboard"
	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/i18n"
	"github.com/D-xuanmo/Clipory/internal/pastekey"
	"github.com/D-xuanmo/Clipory/internal/store"
	design "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type Panel struct {
	Window                        *mygo.Window
	OpenSettings                  func()
	SettingsVisible               func() bool
	BeforeToggle                  func()
	AvailableVersion              func() string
	TriggerUpdate                 func()
	db                            *store.Store
	dir                           string
	writeClip                     func(string, core.Clip) error
	foreground                    func() int
	target                        int
	targetWindow                  uintptr
	shortcut                      string
	shortcutAttempted, registered bool
	colors                        design.Palette
	showSource, glass             bool
	copyOnEnter                   bool
	placement, layout             string
	cursor                        mygo.Point
	screen                        mygo.Rectangle
	visible, quitting             bool
	generation                    uint64
	query                         string
	history                       store.PanelHistory
	tab, selected                 int64
	scroll                        map[int64]*ui.ScrollState
	search                        ui.Handle
	editID                        int64 // -1 creates, positive renames
	editName                      string
	focusEditor                   bool
	titleEdit                     *cardTitleEdit
	detailID                      int64
	detailText                    string
	detailMeta                    string
	detailCreated                 time.Time
	detailBytes                   int
	previewWindow                 *mygo.Window
	previewOpen, confirmOpen      bool
	preview                       store.Card
	previewText                   string
	quickLook                     quickLook
	deleteTab, deleteClip         int64
	notice                        string
	noticeUntil                   time.Time
	images                        map[string]*ui.Bitmap
}

var ctx = context.Background()

func New(db *store.Store, dir string, m *clipboard.Monitor, foreground func() int) (*Panel, error) {
	p := &Panel{db: db, dir: dir, writeClip: m.WriteClip, foreground: foreground, tab: store.HistoryTab, scroll: map[int64]*ui.ScrollState{}, images: map[string]*ui.Bitmap{}, colors: design.Dark}
	p.Window = mygo.NewWindow(mygo.WindowOptions{Title: "Clipory", Panel: true, Hidden: true, Frameless: true, Transparent: true, DisableResize: true, Width: design.CardWidth, Height: design.PanelHeight, Content: ui.View(p.view)})
	if err := p.ApplyPreferences(); err != nil {
		p.Window.Destroy()
		return nil, err
	}
	p.Window.OnBlur(p.checkWindowFocus)
	p.Window.OnClosed(p.quickLook.close)
	watchOutsideClicks(p, func() { p.hide(nil) })
	p.Window.OnClose(func(e *mygo.CloseEvent) {
		if !p.quitting {
			e.PreventDefault()
			p.hide(nil)
		}
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { p.quitting = true })
	mygo.App.OnQuitCanceled(func() { p.quitting = false })
	return p, nil
}
func (p *Panel) Shortcut() string { return p.shortcut }
func (p *Panel) Register() error {
	p.shortcutAttempted = true
	err := mygo.GlobalShortcut.Register(p.shortcut, p.Toggle)
	p.registered = err == nil
	return err
}

// ApplyPreferences runs on the UI thread after a settings change. Keep the
// previous shortcut registered until the replacement has been acquired.
func (p *Panel) ApplyPreferences() error {
	values := make(map[string]string)
	for _, key := range []string{"hotkey.toggle", "general.position", "general.enter_action", "appearance.language", "appearance.layout", "appearance.theme", "appearance.show_source", "appearance.vibrancy"} {
		value, err := p.db.Setting(ctx, key)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		values[key] = value
	}
	newShortcut := values["hotkey.toggle"]
	if p.shortcutAttempted && (!p.registered || newShortcut != p.shortcut) {
		if err := mygo.GlobalShortcut.Register(newShortcut, p.Toggle); err != nil {
			return err
		}
		if p.registered {
			mygo.GlobalShortcut.Unregister(p.shortcut)
		}
		p.registered = true
	}
	p.shortcut = newShortcut
	p.placement = values["general.position"]
	i18n.Set(values["appearance.language"])
	p.layout = values["appearance.layout"]
	if p.layout != "list" {
		p.layout = "card"
	}
	p.copyOnEnter = values["general.enter_action"] == "copy"
	p.showSource = values["appearance.show_source"] == "true"
	p.glass = values["appearance.vibrancy"] == "true"
	theme := mygo.ThemeSource(values["appearance.theme"])
	if theme == "auto" {
		theme = mygo.ThemeSystem
	}
	if theme != mygo.Theme.Source() {
		mygo.Theme.SetSource(theme)
	}
	material := mygo.VibrancyNone
	if p.glass {
		material = mygo.VibrancyHUD
		if runtime.GOOS == "windows" {
			material = mygo.VibrancyAcrylic
		}
	}
	p.Window.SetVibrancy(material)
	if p.visible {
		p.Window.SetBounds(p.bounds())
		shape(p.Window)
		p.refresh()
		p.Window.Invalidate()
	}
	return nil
}
func (p *Panel) Shutdown() {
	p.quitting = true
	p.quickLook.close()
	p.generation++
	if p.registered {
		mygo.GlobalShortcut.Unregister(p.shortcut)
	}
}
func (p *Panel) Toggle() {
	settingsWasOpen := p.SettingsVisible != nil && p.SettingsVisible()
	if p.BeforeToggle != nil {
		p.BeforeToggle()
	}
	if settingsWasOpen && p.SettingsVisible() {
		// The settings window can refuse to close during a database conversion.
		return
	}
	if settingsWasOpen && p.visible {
		p.Window.Show()
		return
	}
	if p.visible {
		p.hide(nil)
	} else {
		p.Show()
	}
}
func (p *Panel) Show() {
	if p.quitting {
		return
	}
	if p.visible {
		p.Window.Show()
		return
	}
	p.target = p.foreground()
	p.targetWindow = foregroundWindow()
	p.cursor = mygo.Screen.CursorScreenPoint()
	p.screen = mygo.Screen.DisplayNearestPoint(p.cursor).Bounds
	p.visible = true
	p.refresh()
	p.animate(true, nil)
}
func (p *Panel) isList() bool { return p.layout == "list" }

func (p *Panel) toggleLayout() {
	next := "list"
	if p.isList() {
		next = "card"
	}
	if p.db != nil {
		if err := p.db.SetSetting(ctx, "appearance.layout", next); err != nil {
			p.report(err)
			return
		}
	}
	p.layout = next
	p.detailID = 0
	if i := p.index(); i >= 0 {
		p.scrollTo(i)
	}
	if p.visible && p.Window != nil {
		p.Window.SetBounds(p.bounds())
		shape(p.Window)
		p.Window.Invalidate()
	}
}

func (p *Panel) bounds() mygo.Rectangle {
	area := p.screen
	marginX := min(design.SpaceM, max(0, (area.Width-1)/2))
	marginY := min(design.SpaceM, max(0, (area.Height-1)/2))
	area.X += marginX
	area.Y += marginY
	area.Width -= 2 * marginX
	area.Height -= 2 * marginY
	if p.isList() {
		width := min(area.Width, design.ListPanelWidth)
		height := min(area.Height, design.ListPanelHeight)
		return mygo.Rectangle{
			X:      area.X + (area.Width-width)/2,
			Y:      area.Y + (area.Height-height)/2,
			Width:  width,
			Height: height,
		}
	}
	height := min(design.PanelHeight, area.Height)
	b := mygo.Rectangle{X: area.X, Y: area.Y + area.Height - height, Width: area.Width, Height: height}
	switch p.placement {
	case "center", "cursor":
		b.Width = min(area.Width, 4*(design.CardWidth+design.CardGap)+design.SpaceL)
		b.X = area.X + (area.Width-b.Width)/2
		b.Y = area.Y + (area.Height-b.Height)/2
		if p.placement == "cursor" {
			b.X = max(area.X, min(p.cursor.X-b.Width/2, area.X+area.Width-b.Width))
			b.Y = max(area.Y, min(p.cursor.Y+design.SpaceS, area.Y+area.Height-b.Height))
		}
	}
	return b
}

// AppKit and Win32 send blur before focus has reached the other window.
func (p *Panel) checkWindowFocus() {
	p.Window.Update(func() {
		if !p.visible || p.quitting || (p.previewOpen && p.previewWindow != nil && p.previewWindow.IsFocused()) {
			return
		}
		if p.Window.IsFocused() {
			p.closePreview()
		} else {
			p.hide(nil)
		}
	})
}

func (p *Panel) hide(after func()) {
	if !p.visible {
		return
	}
	p.visible = false
	p.notice = ""
	p.editID = 0
	p.titleEdit = nil
	p.closePreview()
	p.confirmOpen = false
	if p.Window != nil {
		p.animate(false, after)
	}
}
func (p *Panel) animate(open bool, after func()) {
	p.generation++
	generation := p.generation
	end := p.bounds()
	slide := float32(end.Height)
	if p.isList() {
		slide = min(slide, float32(design.SpaceXL))
	}
	duration := design.MotionFast
	if open {
		duration = design.MotionNormal
		p.Window.SetOpacity(0)
		p.Window.SetBounds(mygo.Rectangle{X: end.X, Y: end.Y + int(math.Round(float64(slide))), Width: end.Width, Height: end.Height})
		shape(p.Window)
		p.Window.Show()
	}
	start := time.Now()
	var tick func()
	tick = func() {
		if generation != p.generation || p.quitting {
			return
		}
		elapsed := float32(time.Since(start)) / float32(duration)
		fraction := design.MotionCurve(min(1, elapsed))
		if !open {
			fraction = 1 - fraction
		}
		r := end
		r.Y += int(math.Round(float64(slide * (1 - fraction))))
		p.Window.SetBounds(r)
		p.Window.SetOpacity(float64(fraction))
		if elapsed < 1 {
			time.AfterFunc(time.Second/60, func() { p.Window.Update(tick) })
			return
		}
		if !open {
			if after != nil {
				restoreTargetWindow(p.Window, p.targetWindow)
			}
			p.Window.Hide()
			if after != nil {
				time.AfterFunc(60*time.Millisecond, func() {
					p.Window.Update(func() {
						if generation == p.generation && !p.quitting {
							after()
						}
					})
				})
			}
		}
	}
	tick()
}
func (p *Panel) Captured() {
	p.Window.Update(func() {
		if p.visible && !p.quitting {
			p.refresh()
		}
	})
}

func (p *Panel) Invalidate() {
	if p.Window == nil {
		return
	}
	p.Window.Update(func() {
		if p.visible && !p.quitting {
			p.Window.Invalidate()
		}
	})
}

func (p *Panel) updateAvailable() string {
	if p.AvailableVersion != nil {
		return strings.TrimSpace(p.AvailableVersion())
	}
	return ""
}
func (p *Panel) report(err error) {
	if err != nil {
		log.Print(err)
		p.notice = err.Error()
		p.noticeUntil = time.Now().Add(4 * time.Second)
	}
}
func (p *Panel) refresh() {
	h, err := p.db.PanelHistory(ctx, p.query)
	if err != nil {
		p.history = store.PanelHistory{}
		p.report(err)
		return
	}
	p.history = h
	p.detailID = 0
	if slices.IndexFunc(h.Tabs, func(t store.Tab) bool { return t.ID == p.tab }) < 0 {
		p.tab = store.HistoryTab
	}
	cards := p.cards()
	if p.index() < 0 {
		p.selected = 0
		if len(cards) > 0 {
			p.selected = cards[0].ID
		}
	}
}
func (p *Panel) cards() []*store.Card { return p.history.Cards[p.tab] }
func (p *Panel) index() int {
	return slices.IndexFunc(p.cards(), func(c *store.Card) bool { return c.ID == p.selected })
}
func (p *Panel) position() *ui.ScrollState {
	if p.scroll[p.tab] == nil {
		p.scroll[p.tab] = new(ui.ScrollState)
	}
	return p.scroll[p.tab]
}
func (p *Panel) switchTab(id int64) {
	if p.tab == id {
		return
	}
	p.tab = id
	p.selected = 0
	p.detailID = 0
	if cards := p.cards(); len(cards) > 0 {
		p.selected = cards[0].ID
	}
	p.editID = 0
}
func (p *Panel) choose(i int) {
	cards := p.cards()
	if len(cards) == 0 {
		return
	}
	i = (i%len(cards) + len(cards)) % len(cards)
	p.selected = cards[i].ID
	p.scrollTo(i)
}
func (p *Panel) scrollTo(i int) {
	pos := p.position()
	if p.isList() {
		p.scrollListTo(i, pos)
		return
	}
	left := float32(i * (design.CardWidth + design.CardGap))
	pos.X = min(pos.X, left)
	pos.X = max(pos.X, left+design.CardWidth-float32(p.bounds().Width-2*design.SpaceL))
}
func (p *Panel) write(id int64, paste bool) {
	if id == 0 || !p.visible {
		return
	}
	c, err := p.db.Clip(ctx, id)
	if err == nil {
		err = p.writeClip(p.dir, c)
	}
	if err != nil {
		p.report(err)
		return
	}
	if err := p.db.TouchClip(ctx, id, time.Now()); err != nil {
		log.Printf("touch clip %d: %v", id, err)
	}
	for _, pos := range p.scroll {
		pos.X, pos.Y = 0, 0
	}
	if !paste {
		p.hide(nil)
		return
	}
	target := p.target
	p.hide(func() {
		var err error
		if target <= 0 || p.foreground() != target {
			err = errors.New(i18n.T("前台应用已切换", "Frontmost app changed"))
		} else {
			err = pastekey.Post()
		}
		if err != nil {
			log.Printf("paste: %v", err)
			go design.ShowPasteFallback(errors.Is(err, pastekey.ErrAccessibility))
		}
	})
}
func (p *Panel) membership(c *store.Card, id int64) {
	var err error
	if c.Tabs[id] {
		err = p.db.RemoveFromTab(ctx, id, c.ID)
	} else {
		err = p.db.AddToTab(ctx, id, c.ID)
	}
	p.changed(err)
}
func (p *Panel) changed(err error) {
	if err != nil {
		p.report(err)
		return
	}
	p.refresh()
	if p.previewOpen && p.Window != nil {
		p.Window.Invalidate()
	}
}
func (p *Panel) saveTab() {
	var err error
	if p.editID < 0 {
		var id int64
		id, err = p.db.CreateTab(ctx, p.editName)
		if err == nil {
			p.switchTab(id)
		}
	} else {
		err = p.db.RenameTab(ctx, p.editID, p.editName)
	}
	if err == nil {
		p.editID = 0
	}
	p.changed(err)
}
