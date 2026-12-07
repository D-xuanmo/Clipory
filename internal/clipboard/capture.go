package clipboard

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/iconcache"
	"github.com/D-xuanmo/Clipory/internal/store"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

// Private format carried alongside the portable text representation.
const writebackFormat transfer.Format = "application/vnd.clipory.writeback"
const svgFormat transfer.Format = "image/svg+xml"

// Monitor tracks the native change sequence. All methods run on the UI thread.
type Monitor struct {
	Policy  func() (core.CapturePolicy, error)
	own     uint64
	hasOwn  bool
	writing bool
}

// WriteText marks only this write's sequence. An external copy of the same
// text has a different sequence and remains eligible for capture.
func (m *Monitor) WriteText(text string) error {
	return m.write(transfer.TextData(text))
}

func (m *Monitor) WriteClip(dir string, c core.Clip) error {
	var data transfer.Data
	switch c.Kind {
	case "image":
		if !filepath.IsLocal(c.Content) {
			return errors.New("invalid image path")
		}
		raw, err := os.ReadFile(filepath.Join(dir, c.Content))
		if err != nil {
			return err
		}
		format := transfer.PNG
		if core.IsSVGFilename(c.Content) {
			format = svgFormat
		}
		reps := []transfer.Representation{transfer.Bytes(format, raw)}
		if format == svgFormat {
			if cached := store.FilePreview(c.Meta); cached != "" {
				pixels, err := os.ReadFile(filepath.Join(dir, cached))
				if err == nil {
					reps = append(reps, transfer.Bytes(transfer.PNG, pixels))
				} else {
					log.Printf("read clipboard PNG fallback for clip %d: %v", c.ID, err)
				}
			}
		}
		data = transfer.New(transfer.NewItem(reps...))
	case "files":
		var files []string
		if err := json.Unmarshal([]byte(c.Content), &files); err != nil {
			return err
		}
		var err error
		data, err = transfer.FileData(files...)
		if err != nil {
			return err
		}
	default:
		return m.WriteText(c.Content)
	}
	return m.write(data)
}

func (m *Monitor) write(data transfer.Data) error {
	m.writing = true
	defer func() { m.writing = false }()
	items := data.Items()
	if len(items) == 0 {
		return errors.New("empty clipboard item")
	}
	first := items[0]
	reps := []transfer.Representation{transfer.Bytes(writebackFormat, []byte{1})}
	for _, format := range first.Formats() {
		b, err := first.Read(format)
		if err != nil {
			return err
		}
		reps = append(reps, transfer.Bytes(format, b))
	}
	items[0] = transfer.NewItem(reps...)
	if err := mygo.Clipboard.Write(transfer.New(items...)); err != nil {
		return err
	}
	if err := mygo.Clipboard.Flush(); err != nil {
		return err
	}
	seq, err := sequence()
	if err != nil {
		return err
	}
	m.own, m.hasOwn = seq, true
	return nil
}

// An iconLoader borrows the native application until the monitor callback returns.
type iconLoader func() ([]byte, error)

type capture struct {
	core.Sample
	runningIcon iconLoader
}

func (m *Monitor) read() (capture, bool, error) {
	var s capture
	if m.writing {
		return s, false, nil
	}
	policy := core.DefaultCapturePolicy()
	if m.Policy != nil {
		var err error
		policy, err = m.Policy()
		if err != nil || policy.Paused {
			return s, false, err
		}
	}
	before, err := sequence()
	if err != nil {
		return s, false, err
	}
	if m.hasOwn && before == m.own {
		return s, false, nil
	}
	m.hasOwn = false
	hidden, err := excluded()
	if err != nil || hidden {
		return s, false, err
	}
	formats := mygo.Clipboard.Formats()
	if slices.Contains(formats, writebackFormat) {
		return s, false, nil
	}
	s.Source, s.runningIcon = source()
	if !policy.AllowsSource(s.Source) {
		return s, false, nil
	}
	if !policy.SaveAttachments && (slices.Contains(formats, transfer.FileList) || slices.Contains(formats, transfer.PNG) || slices.Contains(formats, svgFormat)) {
		return s, false, nil
	}
	var text []byte
	switch {
	case slices.Contains(formats, transfer.FileList), slices.Contains(formats, transfer.URIList):
		// Remote URIs are links, not local file lists.
		s.Files, err = mygo.Clipboard.ReadFiles()
	}
	if err != nil {
		return s, false, err
	}
	if len(s.Files) == 0 && slices.Contains(formats, svgFormat) {
		s.SVG, err = mygo.Clipboard.ReadFormat(svgFormat)
		if err != nil {
			return s, false, err
		}
	}
	if policy.SaveAttachments && (len(s.SVG) > 0 || (len(s.Files) == 1 && core.IsImageFilename(s.Files[0]))) && slices.Contains(formats, transfer.PNG) {
		// Some applications offer both an image and a temporary file URL.
		// Keep the file paste even if the optional pixel representation fails.
		pixels, pixelErr := mygo.Clipboard.ReadFormat(transfer.PNG)
		if errors.Is(pixelErr, mygo.ErrClipboardChanged) {
			return s, false, pixelErr
		}
		if pixelErr != nil {
			log.Printf("read clipboard image preview: %v", pixelErr)
		} else if len(pixels) <= policy.MaxBytes {
			s.PNG = pixels
		}
	} else if len(s.Files) == 0 && len(s.SVG) == 0 {
		switch {
		case slices.Contains(formats, transfer.PNG):
			s.PNG, err = mygo.Clipboard.ReadFormat(transfer.PNG)
		case slices.Contains(formats, transfer.Text):
			text, err = mygo.Clipboard.ReadFormat(transfer.Text)
			s.Text = string(text)
		case slices.Contains(formats, transfer.URIList):
			text, err = mygo.Clipboard.ReadFormat(transfer.URIList)
			s.Text = string(text)
		default:
			return s, false, nil
		}
	}
	if err != nil {
		return s, false, err
	}
	if !policy.SaveAttachments && len(s.Files) > 0 {
		return s, false, nil
	}
	after, err := sequence()
	if err != nil {
		return s, false, err
	}
	if before != after {
		return s, false, mygo.ErrClipboardChanged
	}
	return s, true, nil
}
func (m *Monitor) Watch(dir string, accept func(core.Sample, string), report func(error)) (func(), error) {
	if _, err := sequence(); err != nil {
		return nil, fmt.Errorf("open clipboard monitor: %w", err)
	}
	return watchChanges(func() error {
		s, ok, err := m.read()
		if errors.Is(err, mygo.ErrClipboardChanged) {
			return nil
		}
		if err != nil {
			return err
		}
		if ok {
			key, err := iconcache.ForApp(dir, s.Source, s.runningIcon)
			if err != nil {
				report(fmt.Errorf("source icon unavailable: %w", err))
			}
			accept(s.Sample, key)
		}
		return nil
	}, report)
}
