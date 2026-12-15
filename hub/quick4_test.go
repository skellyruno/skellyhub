package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeQuick4Fixture(t *testing.T, home string, slug string) string {
	t.Helper()
	repo := quick4ProductSources[slug]
	dir := filepath.Join(home, "captures", repo)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	raw := image.NewRGBA(image.Rect(0, 0, 128, 96))
	for y := 0; y < 96; y++ {
		for x := 0; x < 128; x++ {
			raw.Set(x, y, color.RGBA{byte(x * y), byte(x*7 + y), byte(x ^ y), 255})
		}
	}
	scenes := make([]quick4Scene, 0, 4)
	for i := 0; i < 4; i++ {
		name := fmt.Sprintf("scene%d.png", i)
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, raw); err != nil {
			t.Fatal(err)
		}
		f.Close()
		scenes = append(scenes, quick4Scene{File: name, Width: 128, Height: 96})
	}
	write := func(name string, value any) {
		b, _ := json.Marshal(value)
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("manifest.json", quick4Manifest{Count: 4, Scenes: scenes})
	write("local-build-report.json", quick4BuildReport{Passed: true, Plugin: repo, Quick4: true, SourceCommit: strings.Repeat("a", 40), SourceDirty: false, Screenshots: 4, Verification: "locally-rebuilt-real-JUCE"})
	return dir
}

func TestQuick4ArtworkDiscoveryAndImage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SKELL_QUICK4_HOME", home)
	dir := writeQuick4Fixture(t, home, "skelly-master")
	found := findQuick4Artwork()
	if len(found) != 1 || found["skelly-master"].Scene != "scene0.png" {
		t.Fatalf("unexpected verified captures: %#v", found)
	}
	a := &Hub{}
	r := httptest.NewRequest("GET", "/api/quick4", nil)
	w := httptest.NewRecorder()
	a.handleQuick4Index(w, r)
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("skelly-master")) {
		t.Fatalf("metadata API: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	a.handleQuick4Image(w, httptest.NewRequest("GET", "/api/quick4/art/skelly-master", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.HasPrefix(w.Body.Bytes(), []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("PNG API: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	w = httptest.NewRecorder()
	a.handleQuick4Image(w, httptest.NewRequest("GET", "/api/quick4/art/../../other", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("unsafe slug returned %d", w.Code)
	}
	// Fail closed for stale or dirty builds; never present as a fresh editor view.
	report := quick4BuildReport{Passed: true, Plugin: "skell-master-vst", Quick4: true, SourceCommit: strings.Repeat("b", 40), SourceDirty: true, Screenshots: 4, Verification: "locally-rebuilt-real-JUCE"}
	b, _ := json.Marshal(report)
	if err := os.WriteFile(filepath.Join(dir, "local-build-report.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	if len(findQuick4Artwork()) != 0 {
		t.Fatal("dirty-source capture must be rejected")
	}
	report.SourceDirty = false
	report.Verification = "unverified"
	b, _ = json.Marshal(report)
	os.WriteFile(filepath.Join(dir, "local-build-report.json"), b, 0600)
	if len(findQuick4Artwork()) != 0 {
		t.Fatal("unverified renderer must be rejected")
	}
}

func TestQuick4RejectsBadManifestsAndUnsafePaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SKELL_QUICK4_HOME", home)
	dir := writeQuick4Fixture(t, home, "skellytune-mini")
	bad := quick4Manifest{Count: 4, Scenes: []quick4Scene{{File: "../../secrets.png", Width: 128, Height: 96}, {File: "scene1.png", Width: 128, Height: 96}, {File: "scene2.png", Width: 128, Height: 96}, {File: "scene3.png", Width: 128, Height: 96}}}
	b, _ := json.Marshal(bad)
	os.WriteFile(filepath.Join(dir, "manifest.json"), b, 0600)
	if len(findQuick4Artwork()) != 0 {
		t.Fatal("path traversal must be rejected")
	}
	bad.Scenes[0].File = "scene1.png"
	b, _ = json.Marshal(bad)
	os.WriteFile(filepath.Join(dir, "manifest.json"), b, 0600)
	if len(findQuick4Artwork()) != 0 {
		t.Fatal("duplicate capture files must be rejected")
	}
	bad.Scenes[0].File = "scene0.png"
	bad.Scenes[0].Width = 999
	b, _ = json.Marshal(bad)
	os.WriteFile(filepath.Join(dir, "manifest.json"), b, 0600)
	if len(findQuick4Artwork()) != 0 {
		t.Fatal("mismatched image dimensions must be rejected")
	}
}
