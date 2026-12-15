package main

import (
	"encoding/json"
	"errors"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// These are the canonical Quick4 plugin source directories, not product image
// guesses. An entry is shown only when the locally rebuilt renderer left a
// clean-source provenance report and a valid four-scene manifest.
var quick4ProductSources = map[string]string{
	"skelly-master":   "skell-master-vst",
	"skellytune-mini": "skelltune-mini",
	"skell-flang":     "skell-flang-vst",
	"skell-silence":   "skell-silence-vst",
	"skelly-deesser":  "skell-deesser-vst",
	"skell-preset":    "skell-preset-vst",
	"skell-fan":       "skell-fan-vst",
}

var quick4SHA = regexp.MustCompile(`^[a-fA-F0-9]{40}$`)

// quick4Scene matches the real SkellCore Quick4 manifest format.
type quick4Scene struct {
	File   string `json:"file"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}
type quick4Manifest struct {
	Count  int           `json:"count"`
	Scenes []quick4Scene `json:"scenes"`
}
type quick4BuildReport struct {
	Passed       bool   `json:"passed"`
	Plugin       string `json:"plugin"`
	Quick4       bool   `json:"quick4"`
	SourceCommit string `json:"source_commit"`
	SourceDirty  bool   `json:"source_dirty"`
	Screenshots  int    `json:"screenshots"`
	Verification string `json:"verification"`
}
type quick4Image struct {
	Scene    string `json:"scene"`
	Commit   string `json:"source_commit"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	filePath string
}

func quick4Root() string {
	if p := os.Getenv("SKELL_QUICK4_HOME"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Skelly", "Quick4")
}

func readQuick4JSON(path string, out any) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > 1024*1024 {
		return errors.New("invalid Quick4 metadata")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(content, out)
}

func validCaptureFile(path, root string, declared quick4Scene) bool {
	if declared.File == "" || filepath.Base(declared.File) != declared.File || strings.ContainsAny(declared.File, `/\\`) || !strings.EqualFold(filepath.Ext(declared.File), ".png") {
		return false
	}
	if declared.Width < 64 || declared.Height < 64 || declared.Width > 8192 || declared.Height > 8192 {
		return false
	}
	rootResolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootResolved, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return false
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1024 || info.Size() > 16*1024*1024 {
		return false
	}
	f, err := os.Open(resolved)
	if err != nil {
		return false
	}
	defer f.Close()
	config, err := png.DecodeConfig(f)
	return err == nil && config.Width == declared.Width && config.Height == declared.Height
}

// No external fetches, screenshot generation, executable launch or polling.
// This only discovers captures that Quick4 already built on this computer.
func findQuick4Artwork() map[string]quick4Image {
	found := make(map[string]quick4Image)
	base := quick4Root()
	if base == "" {
		return found
	}
	for slug, repo := range quick4ProductSources {
		dir := filepath.Join(base, "captures", repo)
		var report quick4BuildReport
		if err := readQuick4JSON(filepath.Join(dir, "local-build-report.json"), &report); err != nil {
			continue
		}
		if !report.Passed || !report.Quick4 || report.SourceDirty || report.Plugin != repo || report.Screenshots != 4 || report.Verification != "locally-rebuilt-real-JUCE" || !quick4SHA.MatchString(report.SourceCommit) {
			continue
		}
		var manifest quick4Manifest
		if err := readQuick4JSON(filepath.Join(dir, "manifest.json"), &manifest); err != nil {
			continue
		}
		if manifest.Count != 4 || len(manifest.Scenes) != 4 {
			continue
		}
		unique := make(map[string]bool)
		valid := true
		for _, scene := range manifest.Scenes {
			if unique[scene.File] || !validCaptureFile(filepath.Join(dir, scene.File), dir, scene) {
				valid = false
				break
			}
			unique[scene.File] = true
		}
		if !valid {
			continue
		}
		scene := manifest.Scenes[0] // Quick4 first scene is the real default editor view.
		found[slug] = quick4Image{Scene: scene.File, Commit: strings.ToLower(report.SourceCommit), Width: scene.Width, Height: scene.Height, filePath: filepath.Join(dir, scene.File)}
	}
	return found
}

func (a *Hub) handleQuick4Index(w http.ResponseWriter, r *http.Request) {
	found := findQuick4Artwork()
	products := make(map[string]map[string]interface{}, len(found))
	for slug, artwork := range found {
		products[slug] = map[string]interface{}{"scene": artwork.Scene, "source_commit": artwork.Commit, "width": artwork.Width, "height": artwork.Height}
	}
	w.Header().Set("Cache-Control", "no-store")
	jsonResponse(w, http.StatusOK, map[string]interface{}{"artwork": products, "count": len(products)})
}

func (a *Hub) handleQuick4Image(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimPrefix(r.URL.Path, "/api/quick4/art/")
	if _, ok := quick4ProductSources[slug]; !ok {
		http.NotFound(w, r)
		return
	}
	artwork, ok := findQuick4Artwork()[slug]
	if !ok {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(artwork.filePath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, artwork.Scene, stat.ModTime(), f)
}
