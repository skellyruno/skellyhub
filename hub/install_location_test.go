package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallDestinationPreferencePersistsAndDoesNotMoveExistingPlugin(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SKELLY_HUB_HOME", filepath.Join(root, "cfg"))
	t.Setenv("APPDATA", filepath.Join(root, "licenses"))
	t.Setenv("SKELLY_HUB_TEST_VST_DIR", filepath.Join(root, "test-vst3"))
	a, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	originalRoot := userVST3Dir()
	legacyPath := filepath.Join(originalRoot, "Legacy.vst3")
	if err := os.MkdirAll(legacyPath, 0700); err != nil {
		t.Fatal(err)
	}
	a.cfg.Installed["legacy"] = Receipt{Slug: "legacy", Path: legacyPath, Version: "0.1"}
	if err := a.saveLocked(); err != nil {
		t.Fatal(err)
	}

	host := "127.0.0.1:9101"
	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "http://"+host+"/api/preferences", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Skelly-Hub-Token", a.sessionKey)
		reply := httptest.NewRecorder()
		a.requestGuard(host)(reply, req)
		return reply
	}
	if reply := post(`{"install_location":"elsewhere"}`); reply.Code != 400 {
		t.Fatalf("accepted unsupported directory: %s", reply.Body)
	}
	if reply := post(`{"install_location":"system"}`); reply.Code != 200 {
		t.Fatalf("preference failed: %s", reply.Body)
	}
	b, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	if b.cfg.InstallLocation != "system" {
		t.Fatal("destination did not persist")
	}
	if b.cfg.Installed["legacy"].Path != legacyPath {
		t.Fatal("changing destination moved existing install receipt")
	}
	if managedRootForPath(legacyPath) == "" {
		t.Fatal("legacy plugin is no longer managed")
	}
	req := httptest.NewRequest(http.MethodGet, "http://"+host+"/api/state", nil)
	got := httptest.NewRecorder()
	b.requestGuard(host)(got, req)
	var state struct {
		InstallLocation string `json:"install_location"`
		VST3Path        string `json:"vst3_path"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.InstallLocation != "system" || state.VST3Path != systemVST3Dir() {
		t.Fatalf("bad state: %+v", state)
	}
}

func TestInstallDestinationChangeBlockedDuringOperation(t *testing.T) {
	t.Setenv("SKELLY_HUB_HOME", filepath.Join(t.TempDir(), "cfg"))
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "licenses"))
	a, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.jobs["active"] = &Job{ID: "active", State: "running"}
	a.mu.Unlock()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9102/api/preferences", strings.NewReader(`{"install_location":"user"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Skelly-Hub-Token", a.sessionKey)
	got := httptest.NewRecorder()
	a.requestGuard("127.0.0.1:9102")(got, req)
	if got.Code != 409 {
		t.Fatalf("concurrent location change not blocked: %d %s", got.Code, got.Body)
	}
}
