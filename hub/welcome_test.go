package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestWelcomeFirstLaunchAndPersistence(t *testing.T) {
	t.Setenv("SKELLY_HUB_HOME", filepath.Join(t.TempDir(), "prefs"))
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "shared"))
	h, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	if h.cfg.WelcomeSeen || h.cfg.ShowWelcome {
		t.Fatal("new profile must show welcome once, not every launch")
	}
	host := "127.0.0.1:9127"
	post := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "http://"+host+"/api/preferences", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Skelly-Hub-Token", h.sessionKey)
		w := httptest.NewRecorder()
		h.requestGuard(host)(w, r)
		return w
	}
	get := func() map[string]interface{} {
		w := httptest.NewRecorder()
		h.requestGuard(host)(w, httptest.NewRequest(http.MethodGet, "http://"+host+"/api/state", nil))
		if w.Code != 200 {
			t.Fatalf("state failed %s", w.Body)
		}
		var data map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	state := get()
	if state["welcome_seen"] != false || state["show_welcome"] != false {
		t.Fatalf("bad new profile state: %v", state)
	}
	if r := post(`{"welcome_seen":true}`); r.Code != 200 {
		t.Fatalf("mark seen: %s", r.Body)
	}
	if r := post(`{"show_welcome":true}`); r.Code != 200 {
		t.Fatalf("show each launch: %s", r.Body)
	}
	state = get()
	if state["welcome_seen"] != true || state["show_welcome"] != true {
		t.Fatalf("preferences not applied: %v", state)
	}
	if r := post(`{"ui_scale":50,"show_welcome":false}`); r.Code != 400 {
		t.Fatalf("invalid update accepted: %s", r.Body)
	}
	if !h.cfg.ShowWelcome {
		t.Fatal("failed update corrupted welcome preference")
	}
	reopened, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	if !reopened.cfg.WelcomeSeen || !reopened.cfg.ShowWelcome {
		t.Fatalf("welcome preferences not persisted: %+v", reopened.cfg)
	}
	if r := post(`{"show_welcome":false}`); r.Code != 200 {
		t.Fatalf("disable welcome: %s", r.Body)
	}
	if !h.cfg.WelcomeSeen || h.cfg.ShowWelcome {
		t.Fatal("disabling per-launch welcome reset first-run marker")
	}
}
