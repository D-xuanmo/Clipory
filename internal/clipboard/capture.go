package clipboard

import (
	"errors"
	"fmt"
	"slices"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

// Monitor tracks the native change sequence. All methods run on the UI thread.
type Monitor struct {
	own     uint64
	hasOwn  bool
	writing bool
}

// WriteText marks only this write's sequence. An external copy of the same
// text has a different sequence and remains eligible for capture.
func (m *Monitor) WriteText(text string) error {
	m.writing = true
	defer func() { m.writing = false }()
	if err := mygo.Clipboard.Write(transfer.TextData(text)); err != nil {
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
func (m *Monitor) Read() (core.Sample, bool, error) {
	var s core.Sample
	if m.writing {
		return s, false, nil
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
	var text []byte
	switch {
	case slices.Contains(formats, transfer.FileList):
		s.Files, err = mygo.Clipboard.ReadFiles()
	case slices.Contains(formats, transfer.URIList):
		// Remote URIs are links, not local file lists.
		s.Files, err = mygo.Clipboard.ReadFiles()
	}
	if err != nil {
		return s, false, err
	}
	if len(s.Files) == 0 {
		switch {
		case slices.Contains(formats, transfer.PNG):
			s.PNG, err = mygo.Clipboard.ReadFormat(transfer.PNG)
		case slices.Contains(mygo.Clipboard.AvailableFormats(), "public.tiff"):
			s.PNG = mygo.Clipboard.ReadImage()
			if len(s.PNG) == 0 {
				err = errors.New("TIFF conversion to PNG failed")
			}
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
	s.Source = source()
	after, err := sequence()
	if err != nil {
		return s, false, err
	}
	if before != after {
		return s, false, mygo.ErrClipboardChanged
	}
	return s, true, nil
}
func (m *Monitor) Watch(accept func(core.Sample), report func(error)) (func(), error) {
	if _, err := sequence(); err != nil {
		return nil, fmt.Errorf("open clipboard monitor: %w", err)
	}
	return watchChanges(func() {
		s, ok, err := m.Read()
		if err != nil {
			if !errors.Is(err, mygo.ErrClipboardChanged) {
				report(err)
			}
			return
		}
		if ok {
			accept(s)
		}
	})
}
