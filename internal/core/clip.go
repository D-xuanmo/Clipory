// Package core classifies and fingerprints clipboard representations.
package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const MaxBytes = 10 << 20
const DedupWindow = 5 * time.Second

// CapturePolicy applies both before opening clipboard payloads and at persistence,
// where an event queued before a privacy preference change is checked again.
type CapturePolicy struct {
	Paused          bool
	IgnoredApps     []string
	SaveAttachments bool
	MaxBytes        int
}

func DefaultCapturePolicy() CapturePolicy {
	return CapturePolicy{MaxBytes: MaxBytes, SaveAttachments: true}
}

func (p CapturePolicy) AllowsSource(s Source) bool {
	if p.Paused {
		return false
	}
	if len(p.IgnoredApps) == 0 {
		return true
	}
	if s.Inferred || (s.App == "" && s.BundleID == "" && s.Path == "") {
		return false
	}
	return !s.MatchesIgnoredApps(p.IgnoredApps)
}

type Source struct {
	App, BundleID, Path string
	// A foreground app can label a card, but cannot rule out an ignored background writer.
	Inferred bool
}

func (s Source) MatchesIgnoredApps(entries []string) bool {
	for _, entry := range entries {
		if strings.EqualFold(entry, s.App) || strings.EqualFold(entry, s.BundleID) || strings.EqualFold(entry, s.Path) || (s.Path != "" && strings.EqualFold(entry, filepath.Base(s.Path))) {
			return true
		}
	}
	return false
}

type Sample struct {
	Files  []string
	SVG    []byte
	PNG    []byte
	Text   string
	Secret bool
	Source Source
}
type Clip struct {
	ID         int64  `json:"id"`
	Content    string `json:"content"`
	Kind       string `json:"kind"`
	Hash       string `json:"content_hash"`
	Bytes      int    `json:"byte_size"`
	SourceApp  string `json:"source_app,omitempty"`
	BundleID   string `json:"source_bundle_id,omitempty"`
	IconKey    string `json:"icon_key,omitempty"`
	Meta       string `json:"meta_json,omitempty"`
	Secret     bool   `json:"is_secret"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt int64  `json:"last_used_at"`
	UseCount   int64  `json:"use_count"`
}

var colorValue = regexp.MustCompile(`(?i)^(?:#(?:[0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})|(?:rgba?|hsla?)\(\s*[-+.%\d, /]+\s*\))$`)
var codeLine = regexp.MustCompile(`(?m)^(?:[ \t]*(?:func|package|def|class|import|from|const|let|var|function|SELECT|INSERT|public|return)\s+\S|[ \t]*(?:if|for|while)\s*\(|(?:\t| {4,})\S)|[{};]\s*(?:\n|$)`)

func IsColor(value string) bool { return colorValue.MatchString(strings.TrimSpace(value)) }

func IsSVGFilename(path string) bool { return strings.EqualFold(filepath.Ext(path), ".svg") }

func IsImageFilename(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp", ".tif", ".tiff", ".heic", ".heif", ".avif", ".svg":
		return true
	}
	return false
}

func textKind(raw string) string {
	s := strings.TrimSpace(raw)
	if IsColor(s) {
		return "color"
	}
	if u, err := url.ParseRequestURI(s); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && !strings.ContainsAny(s, " \t\r\n") {
		return "link"
	}
	if codeLine.MatchString(raw) {
		return "code"
	}
	return "text"
}

// Prepare keeps the original payload; textual identity ignores surrounding
// whitespace and line-ending differences. File order remains significant.
func Prepare(s Sample) (Clip, bool) {
	return DefaultCapturePolicy().Prepare(s)
}

func (p CapturePolicy) Prepare(s Sample) (Clip, bool) {
	if s.Secret || !p.AllowsSource(s.Source) || (!p.SaveAttachments && (len(s.Files) != 0 || len(s.PNG) != 0 || len(s.SVG) != 0)) {
		return Clip{}, false
	}
	c := Clip{SourceApp: s.Source.App, BundleID: s.Source.BundleID}
	var normalized []byte
	switch {
	case len(s.Files) > 0:
		b, _ := json.Marshal(s.Files)
		c.Kind, c.Content, c.Bytes, normalized = "files", string(b), len(b), b
	case len(s.SVG) > 0:
		c.Kind, c.Bytes, normalized = "image", len(s.SVG), s.SVG
	case len(s.PNG) > 0:
		c.Kind, c.Bytes, normalized = "image", len(s.PNG), s.PNG
	default:
		if len(s.Text) > p.MaxBytes {
			return Clip{}, false
		}
		t := strings.TrimSpace(strings.ReplaceAll(s.Text, "\r\n", "\n"))
		if t == "" {
			return Clip{}, false
		}
		c.Kind, c.Content, c.Bytes, normalized = textKind(s.Text), s.Text, len(s.Text), []byte(t)
	}
	if c.Bytes > p.MaxBytes {
		return Clip{}, false
	}
	h := sha256.New()
	h.Write([]byte(c.Kind + "\n"))
	h.Write(normalized)
	c.Hash = hex.EncodeToString(h.Sum(nil))
	return c, true
}
