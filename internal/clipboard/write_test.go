package clipboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/D-xuanmo/Clipory/internal/core"
	"github.com/D-xuanmo/Clipory/internal/store"
	"github.com/egoist/mygo/transfer"
)

func TestImageWriteback(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	src := image.NewNRGBA(image.Rect(0, 0, 13, 7))
	src.SetNRGBA(2, 4, color.NRGBA{R: 190, A: 120})
	var pixels, photo bytes.Buffer
	if err := png.Encode(&pixels, src); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&photo, src, nil); err != nil {
		t.Fatal(err)
	}
	pngPath, jpegPath := filepath.Join(dir, "image.png"), filepath.Join(dir, "photo.jpg")
	for path, raw := range map[string][]byte{pngPath: pixels.Bytes(), jpegPath: photo.Bytes()} {
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	gone := filepath.Join(dir, "temporary.png")
	missingFile, err := json.Marshal([]string{gone})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writebackData(dir, core.Clip{Kind: "files", Content: string(missingFile)}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("copying a missing image with no saved pixels: %v", err)
	}
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="13" height="7"><rect width="13" height="7" fill="red"/></svg>`)
	for _, tc := range []struct {
		name              string
		sample            core.Sample
		wantFiles         []string
		wantPNG, exactPNG bool
	}{
		{"captured PNG", core.Sample{PNG: pixels.Bytes()}, nil, true, true},
		{"SVG only", core.Sample{SVG: svg}, nil, true, false},
		{"SVG with source pixels", core.Sample{SVG: svg, PNG: pixels.Bytes()}, nil, true, true},
		{"single PNG file", core.Sample{Files: []string{pngPath}}, []string{pngPath}, true, true},
		{"single JPEG file", core.Sample{Files: []string{jpegPath}}, []string{jpegPath}, true, false},
		{"file plus source pixels", core.Sample{Files: []string{jpegPath}, PNG: pixels.Bytes()}, []string{jpegPath}, true, true},
		{"missing temporary file with saved pixels", core.Sample{Files: []string{gone}, PNG: pixels.Bytes()}, nil, true, true},
		{"multiple files", core.Sample{Files: []string{jpegPath, pngPath}}, []string{jpegPath, pngPath}, false, false},
		{"text path", core.Sample{Text: pngPath}, nil, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, err := db.Capture(context.Background(), tc.sample, "", time.Now())
			if err != nil {
				t.Fatal(err)
			}
			c, err := db.Clip(context.Background(), id)
			if err != nil {
				t.Fatal(err)
			}
			data, err := writebackData(dir, c)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := data.Read(writebackFormat); err != nil {
				t.Fatal("missing self-write marker")
			}
			if len(data.Items()) != max(1, len(tc.wantFiles)) {
				t.Fatalf("unexpected item count %d", len(data.Items()))
			}
			if tc.wantFiles != nil {
				got, err := data.Files()
				if err != nil || !slices.Equal(got, tc.wantFiles) {
					t.Fatalf("files = %v, err = %v", got, err)
				}
			} else if _, ok := data.Preferred(transfer.FileList, transfer.URIList); ok {
				t.Fatal("unexpected file reference")
			}
			if tc.sample.Text != "" {
				raw, err := data.Read(transfer.Text)
				if err != nil || string(raw) != tc.sample.Text {
					t.Fatalf("text = %q, err = %v", raw, err)
				}
			}
			if len(tc.sample.SVG) > 0 {
				raw, err := data.Read(svgFormat)
				if err != nil || !bytes.Equal(raw, svg) {
					t.Fatal("missing original SVG")
				}
			}
			raw, err := data.Read(transfer.PNG)
			if (err == nil) != tc.wantPNG {
				t.Fatalf("PNG read error = %v", err)
			}
			if !tc.wantPNG {
				return
			}
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil || img.Bounds() != src.Bounds() {
				t.Fatalf("wrong PNG dimensions or invalid data: %v", err)
			}
			if tc.exactPNG && !bytes.Equal(raw, pixels.Bytes()) {
				t.Fatal("changed source pixels")
			}
			if tc.sample.SVG != nil && !tc.exactPNG && color.NRGBAModel.Convert(img.At(5, 3)) != (color.NRGBA{R: 255, A: 255}) {
				t.Fatal("SVG fallback did not render the red rectangle")
			}
		})
	}
}
