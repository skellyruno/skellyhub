package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// v0.3 settings are intentionally missing ui_scale: upgrading must enable 85%.
func TestCompactUIUpgradeAndIndependentPreferences(t *testing.T) {
	t.Setenv("SKELLY_HUB_HOME", filepath.Join(t.TempDir(), "settings"))
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "data"))
	h, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	if h.cfg.UIScale != 85 {
		t.Fatalf("default scale should be 85%%, got %d", h.cfg.UIScale)
	}
	host := "127.0.0.1:9111"
	post := func(payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "http://"+host+"/api/preferences", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Skelly-Hub-Token", h.sessionKey)
		rec := httptest.NewRecorder()
		h.requestGuard(host)(rec, req)
		return rec
	}
	if r := post(`{"low_power":true}`); r.Code != 200 {
		t.Fatalf("low-power: %s", r.Body)
	}
	if r := post(`{"ui_scale":100}`); r.Code != 200 {
		t.Fatalf("scale: %s", r.Body)
	}
	if !h.cfg.LowPower || h.cfg.UIScale != 100 {
		t.Fatalf("partial preference update reset other setting: %#v", h.cfg)
	}
	for _, payload := range []string{`{"ui_scale":50}`, `{}`, `{"ui_scale":101}`} {
		if r := post(payload); r.Code != http.StatusBadRequest {
			t.Fatalf("bad payload %s accepted: %s", payload, r.Body)
		}
	}
	r := httptest.NewRecorder()
	h.requestGuard(host)(r, httptest.NewRequest("GET", "http://"+host+"/api/state", nil))
	var state struct {
		UIScale  int  `json:"ui_scale"`
		LowPower bool `json:"low_power"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.UIScale != 100 || !state.LowPower {
		t.Fatalf("bad state: %+v", state)
	}
	reopened, err := newHub()
	if err != nil {
		t.Fatal(err)
	}
	if reopened.cfg.UIScale != 100 || !reopened.cfg.LowPower {
		t.Fatalf("not persisted: %#v", reopened.cfg)
	}
	if r := post(`{"ui_scale":85}`); r.Code != 200 {
		t.Fatalf("restore compact: %s", r.Body)
	}
}

func TestDefaultEdgeAppWindowIsFifteenPercentSmaller(t *testing.T) {
	if defaultWindowWidth != 1088 || defaultWindowHeight != 723 {
		t.Fatal("default window dimensions changed")
	}
	flags := strings.Join(edgeAppArgs("http://127.0.0.1:9876/"), " ")
	if !strings.Contains(flags, "--window-size=1088,723") || !strings.Contains(flags, "--app=http://127.0.0.1:9876/") {
		t.Fatalf("wrong Edge flags: %s", flags)
	}
}
