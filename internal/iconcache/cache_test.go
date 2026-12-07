package iconcache

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/D-xuanmo/Clipory/assets"
	"github.com/D-xuanmo/Clipory/internal/core"
)

func TestReuseRunningAppIcon(t *testing.T) {
	dir := t.TempDir()
	src := core.Source{BundleID: "org.example.app", Path: "/Applications/Example.app"}
	legacy := fmt.Sprintf("%x.png", sha256.Sum256([]byte("bundle:"+src.BundleID)))
	if err := os.Mkdir(filepath.Join(dir, "icons"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "icons", legacy), assets.AppIcon, 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := ForApp(dir, core.Source{BundleID: src.BundleID}, nil); err != nil || got != legacy {
		t.Fatalf("legacy icon for unavailable application: key=%q err=%v", got, err)
	}
	for _, pixels := range []int{40, 80} {
		previous := fmt.Sprintf("%x-%d.png", sha256.Sum256([]byte("bundle:"+src.BundleID)), pixels)
		if err := os.WriteFile(filepath.Join(dir, "icons", previous), assets.AppIcon, 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := ForApp(dir, core.Source{BundleID: src.BundleID}, nil); err != nil || got != previous {
			t.Fatalf("%d-pixel icon for unavailable application: key=%q err=%v", pixels, got, err)
		}
	}
	calls := 0
	load := func() ([]byte, error) {
		calls++
		return assets.AppIcon, nil
	}
	key, err := ForApp(dir, src, load)
	if err != nil || key == "" || key == legacy {
		t.Fatalf("caching native icon: key=%q err=%v", key, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "icons", key))
	if err != nil || !bytes.Equal(data, assets.AppIcon) {
		t.Fatalf("cached icon differs from the application's icon: %v", err)
	}
	if again, err := ForApp(dir, src, load); err != nil || again != key || calls != 1 {
		t.Fatalf("cache hit: key=%q loads=%d err=%v", again, calls, err)
	}
	if again, err := ForApp(dir, core.Source{BundleID: src.BundleID}, nil); err != nil || again != key {
		t.Fatalf("retrieving icon by bundle ID alone: key=%q err=%v", again, err)
	}
}
