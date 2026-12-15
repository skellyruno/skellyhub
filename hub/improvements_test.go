package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPowerPreferencePersistsAndFolderIsNotInDiagnostics(t *testing.T) {
	t.Setenv("SKELLY_HUB_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "data"))
	h, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	host := "127.0.0.1:9123"
	post := func(path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://"+host+path, strings.NewReader(body))
		r.Header.Set("X-Skelly-Hub-Token", h.sessionKey)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.requestGuard(host)(w, r)
		return w
	}
	if w := post("/api/preferences", `{"low_power":true}`); w.Code != 200 {
		t.Fatalf("preferences: %d %s", w.Code, w.Body)
	}
	r := httptest.NewRequest("GET", "http://"+host+"/api/state", nil)
	w := httptest.NewRecorder()
	h.requestGuard(host)(w, r)
	var v struct {
		LowPower bool   `json:"low_power"`
		VST3Path string `json:"vst3_path"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if !v.LowPower || v.VST3Path == "" {
		t.Fatalf("missing state: %#v", v)
	}
	h2, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	if !h2.cfg.LowPower {
		t.Fatal("power preference not saved")
	}
	diag := httptest.NewRecorder()
	h.requestGuard(host)(diag, httptest.NewRequest("GET", "http://"+host+"/api/diagnostics", nil))
	if strings.Contains(diag.Body.String(), v.VST3Path) {
		t.Fatal("diagnostics leaked filesystem path")
	}
}
func TestCatalogCacheHonorsManualRefresh(t *testing.T) {
	t.Setenv("SKELLY_HUB_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "data"))
	var hits atomic.Int32
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"products":[{"slug":"skelly-eq","name":"Skelly EQ","kind":"plugin","tier":"free"}]}`))
	}))
	defer external.Close()
	h, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	h.cfg.APIURL = external.URL
	host := "127.0.0.1:9124"
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.requestGuard(host)(w, httptest.NewRequest("GET", "http://"+host+path, nil))
		return w
	}
	for _, path := range []string{"/api/catalog", "/api/catalog", "/api/catalog?fresh=1"} {
		w := get(path)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"source":"live"`) {
			t.Fatalf("catalog: %d %s", w.Code, w.Body)
		}
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("expected 2 network requests, got %d", got)
	}
}
func TestPruneOldJobsAndRejectParallelInstalls(t *testing.T) {
	t.Setenv("SKELLY_HUB_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "data"))
	h, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	h.jobs["old"] = &Job{ID: "old", Slug: "skell-deesser", State: "failed", DoneAt: time.Now().Add(-time.Hour)}
	h.jobs["active"] = &Job{ID: "active", Slug: "skell-master", State: "running"}
	host := "127.0.0.1:9125"
	req := httptest.NewRequest("POST", "http://"+host+"/api/install", strings.NewReader(`{"slug":"skelly-eq"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Skelly-Hub-Token", h.sessionKey)
	w := httptest.NewRecorder()
	h.requestGuard(host)(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected conflict got %d: %s", w.Code, w.Body)
	}
	if _, found := h.jobs["old"]; found {
		t.Fatal("old jobs not pruned")
	}
	activity := httptest.NewRecorder()
	h.requestGuard(host)(activity, httptest.NewRequest("GET", "http://"+host+"/api/activity", nil))
	if activity.Code != 200 || !strings.Contains(activity.Body.String(), `"active"`) {
		t.Fatalf("activity: %d %s", activity.Code, activity.Body)
	}
	if _, err := os.Stat(filepath.Join(h.root, "settings.json")); err != nil {
		t.Fatal(err)
	}
}
