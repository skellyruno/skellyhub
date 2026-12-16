package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFavoritesPersistAndDiagnosticsAreSanitized(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SKELLY_HUB_HOME", filepath.Join(dir, "config"))
	t.Setenv("APPDATA", filepath.Join(dir, "appdata"))
	hub, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	host := "127.0.0.1:7542"
	handler := hub.requestGuard(host)
	send := func(method, endpoint, body, token string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://"+host+endpoint, strings.NewReader(body))
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Skelly-Hub-Token", token)
		}
		w := httptest.NewRecorder()
		handler(w, req)
		return w
	}
	if w := send("POST", "/api/favorites", `{"slug":"skelly-eq"}`, "wrong-token"); w.Code != 403 {
		t.Fatalf("CSRF guard status %d", w.Code)
	}
	if w := send("POST", "/api/favorites", `{"slug":"../etc"}`, hub.sessionKey); w.Code != 400 {
		t.Fatalf("invalid slug status %d", w.Code)
	}
	if w := send("POST", "/api/favorites", `{"slug":"skelly-eq"}`, hub.sessionKey); w.Code != 200 {
		t.Fatalf("save status %d: %s", w.Code, w.Body)
	}
	state := send("GET", "/api/state", "", "")
	if state.Code != 200 {
		t.Fatalf("state status %d", state.Code)
	}
	var snapshot struct {
		Favorites []string `json:"favorites"`
	}
	if err := json.Unmarshal(state.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Favorites) != 1 || snapshot.Favorites[0] != "skelly-eq" {
		t.Fatalf("bad favorites: %#v", snapshot.Favorites)
	}
	hub2, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	if len(hub2.cfg.Favorites) != 1 || hub2.cfg.Favorites[0] != "skelly-eq" {
		t.Fatal("favorites not persisted")
	}
	if w := send("POST", "/api/favorites", `{"slug":"skelly-eq"}`, hub.sessionKey); w.Code != 200 {
		t.Fatal("remove favorite failed")
	}
	if len(hub.cfg.Favorites) != 0 {
		t.Fatal("favorite not removed")
	}
	hub.cfg.Email = "personal@example.com"
	hub.cfg.ProtectedToken = "secret-credential"
	hub.cfg.Installed["skelly-eq"] = Receipt{Slug: "skelly-eq", Version: "1.2", Path: `C:\Users\Personal\VST3\SkellyEQ.vst3`}
	diag := send("GET", "/api/diagnostics", "", "")
	if diag.Code != 200 {
		t.Fatalf("diag status %d", diag.Code)
	}
	bytes, err := io.ReadAll(diag.Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"personal@example.com", "secret-credential", "Personal\\VST3", hub.cfg.DeviceID} {
		if strings.Contains(string(bytes), secret) {
			t.Fatalf("diagnostics leaked %q", secret)
		}
	}
	// Ensure no accidental secret file is written by diagnostics.
	if _, err := os.Stat(filepath.Join(dir, "diag.txt")); err == nil {
		t.Fatal("unexpected diagnostics file")
	}
}

func TestQuitBlockedDuringInstallation(t *testing.T) {
	t.Setenv("SKELLY_HUB_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "appdata"))
	h, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	h.jobs["installing"] = &Job{ID: "installing", State: "running"}
	host := "127.0.0.1:9442"
	request := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "http://"+host+"/api/quit", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Skelly-Hub-Token", h.sessionKey)
		w := httptest.NewRecorder()
		h.requestGuard(host)(w, req)
		return w
	}
	if w := request(); w.Code != 409 {
		t.Fatalf("quit must be rejected during install, status %d: %s", w.Code, w.Body)
	}
	select {
	case <-h.quit:
		t.Fatal("hub shutdown despite active install")
	default:
	}
	h.jobs["installing"].State = "completed"
	if w := request(); w.Code != 200 {
		t.Fatalf("quit after install should succeed: %d", w.Code)
	}
	select {
	case <-h.quit:
	default:
		t.Fatal("hub did not shut down")
	}
}

func TestCorruptSettingsAreBackedUpBeforeRecovery(t *testing.T) {
	root := filepath.Join(t.TempDir(), "config")
	t.Setenv("SKELLY_HUB_HOME", root)
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "appdata"))
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	bad := []byte(`{"api_url":"https://example.org","protected_token":`)
	if err := os.WriteFile(filepath.Join(root, "settings.json"), bad, 0600); err != nil {
		t.Fatal(err)
	}
	h, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	if h.startupWarning == "" {
		t.Fatal("no user-facing recovery warning")
	}
	files, err := filepath.Glob(filepath.Join(root, "settings.corrupt-*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("settings backup missing: %v / %v", files, err)
	}
	got, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(bad) {
		t.Fatalf("recovery modified original: %q", got)
	}
	if h.cfg.UIScale != 85 {
		t.Fatal("default settings not restored")
	}
}

func TestUninstallHandlerRollsBackReceiptWhenSettingsCannotBeSaved(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SKELLY_HUB_HOME", filepath.Join(dir, "hub"))
	t.Setenv("APPDATA", filepath.Join(dir, "appdata"))
	t.Setenv("SKELLY_HUB_TEST_VST_DIR", filepath.Join(dir, "plugins"))
	h, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	plugin := filepath.Join(dir, "plugins", "SkellyEQ.vst3")
	if err := os.MkdirAll(plugin, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugin, "engine.dll"), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	record := Receipt{Slug: "skelly-eq", Version: "1.0.0", Path: plugin}
	h.cfg.Installed[record.Slug] = record
	if err := h.saveLocked(); err != nil {
		t.Fatal(err)
	}
	host := "127.0.0.1:10031"
	post := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "http://"+host+path, strings.NewReader(`{"slug":"skelly-eq"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Skelly-Hub-Token", h.sessionKey)
		w := httptest.NewRecorder()
		h.requestGuard(host)(w, req)
		return w
	}
	// Block the actual replacement destination, not an obsolete temporary
	// filename. Preserve the original settings so the retry tests persistence.
	blocker := filepath.Join(h.root, "settings.json")
	backup := blocker + ".test-backup"
	if err := os.Rename(blocker, backup); err != nil { t.Fatal(err) }
	if err := os.Mkdir(blocker, 0700); err != nil {
		t.Fatal(err)
	}
	if w := post("/api/uninstall"); w.Code != 500 {
		t.Fatalf("expected save failure, got %d: %s", w.Code, w.Body)
	}
	if _, ok := h.cfg.Installed[record.Slug]; !ok {
		t.Fatal("receipt lost after failed uninstall")
	}
	if data, err := os.ReadFile(filepath.Join(plugin, "engine.dll")); err != nil || string(data) != "original" {
		t.Fatalf("plugin not restored: %q, %v", data, err)
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(backup, blocker); err != nil { t.Fatal(err) }
	if w := post("/api/uninstall"); w.Code != 200 {
		t.Fatalf("uninstall failed: %d: %s", w.Code, w.Body)
	}
	if _, err := os.Stat(plugin); !os.IsNotExist(err) {
		t.Fatalf("plugin still present: %v", err)
	}
	if _, ok := h.cfg.Installed[record.Slug]; ok {
		t.Fatal("receipt still present")
	}
	copy, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := copy.cfg.Installed[record.Slug]; ok {
		t.Fatal("uninstall receipt not saved")
	}
}

func TestPluginUninstallBlocksQuitAndInstall(t *testing.T) {
	t.Setenv("SKELLY_HUB_HOME", filepath.Join(t.TempDir(), "hub"))
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "appdata"))
	h, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	h.uninstalling = true
	h.mu.Unlock()
	host := "127.0.0.1:10032"
	call := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "http://"+host+path, strings.NewReader(`{"slug":"skelly-eq"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Skelly-Hub-Token", h.sessionKey)
		w := httptest.NewRecorder()
		h.requestGuard(host)(w, req)
		return w
	}
	for _, route := range []string{"/api/quit", "/api/install", "/api/uninstall"} {
		if w := call(route); w.Code != 409 {
			t.Fatalf("%s should be blocked during uninstall: %d %s", route, w.Code, w.Body)
		}
	}
	select {
	case <-h.quit:
		t.Fatal("shutdown allowed during uninstall")
	default:
	}
}

func TestDiagnosticsShowOnlySanitizedRuntimeHealth(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SKELLY_HUB_HOME", filepath.Join(dir, "hub"))
	t.Setenv("APPDATA", filepath.Join(dir, "appdata"))
	t.Setenv("SKELLY_HUB_TEST_VST_DIR", filepath.Join(dir, "plugins"))
	h, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	h.cfg.Email = "private-user@example.org"
	h.cfg.ProtectedToken = "this-is-a-secret"
	h.cfg.Installed["skelly-eq"] = Receipt{Slug: "skelly-eq", Version: "0.1", Path: filepath.Join(dir, "plugins", "Missing.vst3")}
	host := "127.0.0.1:10033"
	req := httptest.NewRequest("GET", "http://"+host+"/api/diagnostics", nil)
	w := httptest.NewRecorder()
	h.requestGuard(host)(w, req)
	if w.Code != 200 {
		t.Fatalf("diagnostics: %d %s", w.Code, w.Body)
	}
	for _, secret := range []string{"private-user@example.org", "this-is-a-secret", dir, h.cfg.DeviceID} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatalf("diagnostics included private data: %s", secret)
		}
	}
	var output struct {
		Missing    int `json:"missing_plugins"`
		Count      int `json:"installed_count"`
		Goroutines int `json:"go_goroutines"`
		Uptime     int `json:"uptime_seconds"`
		Installed  []struct {
			Status string `json:"status"`
		} `json:"installed"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &output); err != nil {
		t.Fatal(err)
	}
	if output.Missing != 1 || output.Count != 1 || output.Goroutines <= 0 || output.Uptime < 0 || output.Installed[0].Status != "not_found" {
		t.Fatalf("health missing required data: %+v", output)
	}
}

func TestAccountMutationsRejectedWhileInstallOwnsIdentity(t *testing.T) {
	t.Setenv("SKELLY_HUB_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "appdata"))
	h, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	h.authMu.Lock()
	defer h.authMu.Unlock()
	for _, path := range []string{"/api/settings", "/api/auth/login", "/api/auth/logout", "/api/activate", "/api/deactivate"} {
		req := httptest.NewRequest("POST", "http://127.0.0.1:7542"+path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Skelly-Hub-Token", h.sessionKey)
		w := httptest.NewRecorder()
		h.requestGuard("127.0.0.1:7542")(w, req)
		if w.Code != http.StatusConflict {
			t.Fatalf("%s returned %d", path, w.Code)
		}
	}
}
