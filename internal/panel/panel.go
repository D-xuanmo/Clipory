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
	"strconv"
	"time"

	"github.com/D-xuanmo/Clipory/internal/clipboard"
	"github.com/D-xuanmo/Clipory/internal/pastekey"
	"github.com/D-xuanmo/Clipory/internal/store"
	design "github.com/D-xuanmo/Clipory/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type Panel struct {
	Window                      *mygo.Window
	db                          *store.Store
	dir                         string
	monitor                     *clipboard.Monitor
	foreground                  func() int
	target                      int
	targetWindow                uintptr
	dragOriginY, dragHeight     int
	shortcut                    string
	colors                      design.Palette
	hideOnBlur                  bool
	height                      int
	screen                      mygo.Rectangle
	visible, quitting, dragging bool
	generation                  uint64
	query                       string
	history                     store.PanelHistory
	tab, selected               int64
	scroll                      map[int64]*ui.ScrollState
	search                      ui.Handle
	editID                      int64 // -1 creates, positive renames
	editName                    string
	focusEditor                 bool
	previewOpen, confirmOpen    bool
	preview                     store.Card
	previewText                 string
	deleteTab, deleteClip       int64
	notice                      string
	noticeUntil                 time.Time
	images                      map[string]*ui.Bitmap
}

var ctx = context.Background()
var ease = ui.CubicBezier(.2, .7, .3, 1)

func New(db *store.Store, dir string, m *clipboard.Monitor, foreground func() int) (*Panel, error) {
	p := &Panel{db: db, dir: dir, monitor: m, foreground: foreground, tab: store.HistoryTab, scroll: map[int64]*ui.ScrollState{}, images: map[string]*ui.Bitmap{}, colors: design.Dark}
	theme, err := db.Setting(ctx, "appearance.theme")
	if err != nil {
		return nil, err
	}
	if theme == "light" {
		p.colors = design.Light
		mygo.Theme.SetSource(mygo.ThemeLight)
	} else {
		mygo.Theme.SetSource(mygo.ThemeDark)
	}
	value, err := db.Setting(ctx, "appearance.panel_height")
	if err != nil {
		return nil, err
	}
	p.height, err = strconv.Atoi(value)
	if err != nil {
		return nil, fmt.Errorf("panel height: %w", err)
	}
	value, err = db.Setting(ctx, "general.hide_on_blur")
	if err != nil {
		return nil, err
	}
	p.hideOnBlur, err = strconv.ParseBool(value)
	if err != nil {
		return nil, err
	}
	p.shortcut, err = db.Setting(ctx, "hotkey.toggle")
	if err != nil {
		return nil, err
	}
	material := mygo.VibrancyHUD
	// Windows uses the translucent surface alone when native acrylic is unavailable.
	if runtime.GOOS == "windows" {
		material = mygo.VibrancyAcrylic
	}
	p.Window = mygo.NewWindow(mygo.WindowOptions{Title: "Clipory · 剪忆", Panel: true, Hidden: true, Frameless: true, Transparent: true, DisableResize: true, Width: design.CardWidth, Height: design.PanelHeight, Vibrancy: material, Content: ui.View(p.view)})
	p.Window.OnBlur(func() {
		if p.hideOnBlur {
			p.hide(nil)
		}
	})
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
func (p *Panel) Register() error { return mygo.GlobalShortcut.Register(p.shortcut, p.Toggle) }
func (p *Panel) Shutdown() {
	p.quitting = true
	p.generation++
	mygo.GlobalShortcut.Unregister(p.shortcut)
}
func (p *Panel) Toggle() {
	if p.visible {
		p.hide(nil)
	} else {
		p.Show()
	}
}
func (p *Panel) Show() {
	if p.visible || p.quitting {
		return
	}
	p.target = p.foreground()
	p.targetWindow = foregroundWindow()
	p.screen = mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).Bounds
	p.height = p.clampHeight(p.height)
	p.visible = true
	p.refresh()
	p.animate(true, nil)
}
func (p *Panel) clampHeight(h int) int {
	cap := max(1, int(float64(p.screen.Height)*design.PanelMaxScreenFraction))
	return min(cap, max(design.PanelMinHeight, h))
}
func (p *Panel) bounds() mygo.Rectangle {
	return mygo.Rectangle{X: p.screen.X, Y: p.screen.Y + p.screen.Height - p.height, Width: p.screen.Width, Height: p.height}
}
func (p *Panel) hide(after func()) {
	if !p.visible {
		return
	}
	p.visible = false
	p.editID = 0
	p.previewOpen = false
	p.confirmOpen = false
	p.dragging = false
	p.animate(false, after)
}
func (p *Panel) animate(open bool, after func()) {
	p.generation++
	generation := p.generation
	end := p.bounds()
	duration := design.MotionFast
	if open {
		duration = design.MotionNormal
		p.Window.SetOpacity(0)
		p.Window.SetBounds(mygo.Rectangle{X: end.X, Y: end.Y + end.Height, Width: end.Width, Height: end.Height})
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
		fraction := ease(min(1, elapsed))
		if !open {
			fraction = 1 - fraction
		}
		r := end
		r.Y += int(math.Round(float64(float32(r.Height) * (1 - fraction))))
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
	if cards := p.cards(); len(cards) > 0 {
		p.selected = cards[0].ID
	}
	p.editID = 0
}
func (p *Panel) moveTab(step int) {
	tabs := p.history.Tabs
	for i, t := range tabs {
		if t.ID == p.tab {
			p.switchTab(tabs[(i+step+len(tabs))%len(tabs)].ID)
			return
		}
	}
}
func (p *Panel) choose(i int) {
	cards := p.cards()
	if len(cards) == 0 {
		return
	}
	i = max(0, min(len(cards)-1, i))
	p.selected = cards[i].ID
	pos := p.position()
	left := float32(i * (design.CardWidth + design.CardGap))
	pos.X = min(pos.X, left)
	pos.X = max(pos.X, left+design.CardWidth-float32(p.screen.Width-2*design.SpaceL))
}
func (p *Panel) write(id int64, paste bool) {
	if id == 0 || !p.visible {
		return
	}
	c, err := p.db.Clip(ctx, id)
	if err == nil {
		err = p.monitor.WriteClip(p.dir, c)
	}
	if err != nil {
		p.report(err)
		return
	}
	if !paste {
		p.previewOpen = false
		p.notice = "已复制"
		p.noticeUntil = time.Now().Add(2 * time.Second)
		return
	}
	target := p.target
	p.hide(func() {
		var err error
		if target <= 0 || p.foreground() != target {
			err = errors.New("前台应用已切换")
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
