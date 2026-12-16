package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"skellyhub/core"
)

//go:embed ui/*
var assetFS embed.FS

// Release builds may pin the exact version using a trusted linker setting.
// The normal development artifact remains explicitly marked as development.
var HubVersion = "0.12.4-dev"

// Embedded via `go build -ldflags "-X main.defaultServerURL=https://YOUR_DOMAIN"`.
// Empty in the developer preview; only HTTPS remote URLs are accepted.
var defaultServerURL string

type Release struct {
	Version     string `json:"version"`
	SHA         string `json:"sha256"`
	Size        int64  `json:"size_bytes"`
	PublishedAt int64  `json:"published_at"`
	Manifest    string `json:"signed_manifest,omitempty"`
}
type Product struct {
	Slug         string   `json:"slug"`
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Repo         string   `json:"repo"`
	Tier         string   `json:"tier"`
	TrialDays    int      `json:"trial_days"`
	DisplayPrice string   `json:"display_price"`
	Description  string   `json:"description"`
	Release      *Release `json:"release"`
}
type Catalog struct {
	Products  []Product `json:"products"`
	UpdatedAt *int64    `json:"updated_at"`
}
type Receipt struct {
	Slug        string `json:"slug"`
	Version     string `json:"version"`
	Path        string `json:"path"`
	InstalledAt string `json:"installed_at"`
	SHA         string `json:"sha256"`
}
type Settings struct {
	APIURL          string             `json:"api_url"`
	Email           string             `json:"email"`
	ProtectedToken  string             `json:"protected_token"`
	DeviceID        string             `json:"device_id"`
	Installed       map[string]Receipt `json:"installed"`
	Favorites       []string           `json:"favorites"`
	LowPower        bool               `json:"low_power"`
	UIScale         int                `json:"ui_scale"`
	WelcomeSeen     bool               `json:"welcome_seen"`
	ShowWelcome     bool               `json:"show_welcome"`
	UpdateNotifications bool           `json:"update_notifications"`
	InstallLocation string             `json:"install_location"` // system (FL Studio) or user (developer preview)
}
type Job struct {
	ID        string    `json:"id"`
	Slug      string    `json:"slug"`
	State     string    `json:"state"`
	Percent   int       `json:"percent"`
	Message   string    `json:"message"`
	Error     string    `json:"error,omitempty"`
	Version   string    `json:"version,omitempty"`
	DoneAt    time.Time `json:"-"`
	CreatedAt string    `json:"created_at"`
}
type Hub struct {
	shared *sharedConnection
	mu              sync.Mutex
	cfg             Settings
	settingsExtra   settingsExtensions
	jobs            map[string]*Job
	root            string
	sessionKey      string
	client          *http.Client
	metadataClient  *http.Client
	catalogCache    []Product
	catalogCachedAt time.Time
	catalogServer   string
	lastPing        time.Time
	quit            chan struct{}
	closeOnce       sync.Once
	installMu       sync.Mutex
	authMu          sync.Mutex
	startupWarning  string
	startedAt       time.Time
	uninstalling    bool
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func homeDir() string {
	if home := os.Getenv("SKELLY_HUB_HOME"); home != "" {
		return home
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "Skelly Hub")
	}
	x, _ := os.UserConfigDir()
	return filepath.Join(x, "Skelly Hub")
}
func newHub() (*Hub, error) {
	root := homeDir()
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	a := &Hub{root: root, jobs: map[string]*Job{}, client: &http.Client{Timeout: 15 * time.Minute, CheckRedirect: core.RejectRedirect}, metadataClient: &http.Client{Timeout: 12 * time.Second, CheckRedirect: core.RejectRedirect}, sessionKey: randomHex(32), lastPing: time.Now(), quit: make(chan struct{}), startedAt: time.Now()}
	if sharedAccountOrigin != "" {
		var err error
		a.shared, err = newSharedConnection(sharedAccountOrigin, nil)
		if err != nil { return nil, err }
	}
	b, err := os.ReadFile(filepath.Join(root, "settings.json"))
	if err == nil {
		if err := json.Unmarshal(b, &a.cfg); err != nil {
			// Preserve the corrupt original for recovery; do not crash on launch
			// or silently overwrite the user's last recoverable preferences.
			backup := filepath.Join(root, fmt.Sprintf("settings.corrupt-%d.json", time.Now().UnixNano()))
			if moveErr := os.Rename(filepath.Join(root, "settings.json"), backup); moveErr != nil {
				return nil, fmt.Errorf("saved settings are damaged and could not be backed up: %w", moveErr)
			}
			a.cfg = Settings{}
			a.startupWarning = "Previous settings could not be read. A recovery copy was saved in the Skelly Hub data folder. Please review your connection and installed plugins."
		} else {
			a.settingsExtra=readSettingsExtensions(b,a.cfg)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if a.cfg.APIURL == "" && defaultServerURL != "" {
		if validated, err := core.ValidateAPIURL(defaultServerURL); err == nil {
			a.cfg.APIURL = validated
		}
	}
	if len(a.cfg.DeviceID) != 32 {
		a.cfg.DeviceID = ""
	}
	if a.cfg.DeviceID == "" {
		if b, err := os.ReadFile(filepath.Join(skellySettingsDir(a.root), "device_id")); err == nil {
			shared := strings.TrimSpace(string(b))
			if len(shared) == 32 {
				a.cfg.DeviceID = shared
			}
		}
		if a.cfg.DeviceID == "" {
			a.cfg.DeviceID = randomHex(16)
		}
	}
	if err := a.writeDeviceID(); err != nil {
		return nil, err
	}
	// Existing v0.3 profiles had no scale setting. Use the requested 85% default.
	if a.cfg.UIScale != 85 && a.cfg.UIScale != 100 {
		a.cfg.UIScale = 85
	}
	if a.cfg.InstallLocation != "system" && a.cfg.InstallLocation != "user" {
		if runtime.GOOS == "windows" {
			a.cfg.InstallLocation = "system"
		} else {
			a.cfg.InstallLocation = "user"
		}
	}
	if a.cfg.Installed == nil {
		a.cfg.Installed = map[string]Receipt{}
	}
	if _, err := core.ValidateAPIURL(a.cfg.APIURL); err != nil {
		a.cfg.APIURL = ""
		a.cfg.ProtectedToken = ""
	}
	a.recoverInterrupted()
	a.mu.Lock()
	err = a.saveLocked()
	a.mu.Unlock()
	return a, err
}
func (a *Hub) saveLocked() error {
	b, err := encodeSettings(a.cfg,a.settingsExtra)
	if err != nil {
		return err
	}
	f,err:=os.CreateTemp(a.root,"settings-*.tmp");if err!=nil{return err}
	tmp:=f.Name();defer os.Remove(tmp)
	if _,err=f.Write(b);err==nil{err=f.Sync()}
	closeErr:=f.Close();if err!=nil{return err};if closeErr!=nil{return closeErr}
	if err=os.Rename(tmp,filepath.Join(a.root,"settings.json"));err!=nil{return err}
	a.settingsExtra=readSettingsExtensions(b,a.cfg)
	return nil
}
func (a *Hub) token() string {
	a.mu.Lock()
	encoded := a.cfg.ProtectedToken
	a.mu.Unlock()
	return decodeProtectedToken(encoded)
}
func decodeProtectedToken(encoded string) string {
	if encoded == "" {
		return ""
	}
	b, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return ""
	}
	plain, err := unprotectToken(b)
	if err != nil {
		return ""
	}
	return string(plain)
}
func (a *Hub) apiURL() string { a.mu.Lock(); defer a.mu.Unlock(); return a.cfg.APIURL }
func (a *Hub) remote(ctx context.Context, method, path string, body interface{}, requireAuth bool, output interface{}) error {
	a.mu.Lock()
	root, encoded := a.cfg.APIURL, a.cfg.ProtectedToken
	a.mu.Unlock()
	if root == "" {
		return errors.New("Configure your Skelly Hub server URL in Settings first")
	}
	var requestBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		requestBody = strings.NewReader(string(b))
	}
	req, err := http.NewRequestWithContext(ctx, method, root+path, requestBody)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if requireAuth {
		token := decodeProtectedToken(encoded)
		if token == "" {
			return errors.New("Sign in to your Skelly account first")
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := a.metadataClient.Do(req)
	if err != nil {
		return fmt.Errorf("Could not reach license server: %w", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024+1))
	if err != nil {
		return err
	}
	if len(b) > 5*1024*1024 {
		return errors.New("Server response exceeded size limit")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Detail interface{} `json:"detail"`
		}
		_ = json.Unmarshal(b, &apiErr)
		if m, ok := apiErr.Detail.(string); ok {
			return fmt.Errorf("%s", m)
		}
		return fmt.Errorf("Server returned HTTP %d", resp.StatusCode)
	}
	if output == nil {
		return nil
	}
	if err := json.Unmarshal(b, output); err != nil {
		return fmt.Errorf("Bad server response: %w", err)
	}
	return nil
}

func jsonResponse(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func jsonError(w http.ResponseWriter, status int, msg string) {
	jsonResponse(w, status, map[string]string{"error": msg})
}
func readBody(r *http.Request, out interface{}) error {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		return errors.New("JSON request required")
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 4096))
	dec.DisallowUnknownFields()
	return dec.Decode(out)
}
func (a *Hub) requestGuard(host string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		if r.Host != host {
			jsonError(w, 403, "Invalid local host")
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" && origin != "http://"+host {
			jsonError(w, 403, "Cross-origin request blocked")
			return
		}
		if r.Method == http.MethodPost {
			if r.Header.Get("X-Skelly-Hub-Token") != a.sessionKey {
				jsonError(w, 403, "Invalid local request token")
				return
			}
		}
		a.route(w, r)
	}
}
func (a *Hub) route(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/shared/") { a.handleShared(w,r); return }
	if a.shared != nil && legacyBlocked(r.URL.Path) { jsonError(w,409,"Legacy account and install routes are disabled in shared mode"); return }
	switch {
	case r.URL.Path == "/api/recovery/report" && r.Method == "POST":
		a.handleRecoveryReport(w,r)
	case r.URL.Path == "/api/boot" && r.Method == "GET":
		jsonResponse(w, 200, map[string]interface{}{"csrf": a.sessionKey, "version": HubVersion, "release_trust": releaseTrustStatus(), "shared_enabled": a.shared != nil})
	case r.URL.Path == "/api/ping" && r.Method == "POST":
		a.mu.Lock()
		a.lastPing = time.Now()
		a.mu.Unlock()
		jsonResponse(w, 200, map[string]bool{"ok": true})
	case r.URL.Path == "/api/quit" && r.Method == "POST":
		a.mu.Lock()
		installing := a.hasActiveInstallLocked()
		a.mu.Unlock()
		if installing {
			jsonError(w, http.StatusConflict, "A plugin operation is in progress. Finish it before closing Skelly Hub.")
			return
		}
		jsonResponse(w, 200, map[string]bool{"closed": true})
		a.closeOnce.Do(func() { close(a.quit) })
	case r.URL.Path == "/api/state" && r.Method == "GET":
		a.mu.Lock()
		settings := map[string]interface{}{"api_url": a.cfg.APIURL, "email": a.cfg.Email, "connected": a.cfg.APIURL != "", "signed_in": a.cfg.ProtectedToken != "", "device": a.cfg.DeviceID[:8], "installed": a.cfg.Installed, "favorites": a.cfg.Favorites, "hub_version": HubVersion, "vst3_path": preferredVST3Dir(a.cfg.InstallLocation), "install_location": a.cfg.InstallLocation, "vst3_system_path": systemVST3Dir(), "vst3_user_path": userVST3Dir(), "low_power": a.cfg.LowPower, "ui_scale": a.cfg.UIScale, "welcome_seen": a.cfg.WelcomeSeen, "show_welcome": a.cfg.ShowWelcome, "update_notifications": a.cfg.UpdateNotifications, "startup_warning": a.startupWarning}
		a.mu.Unlock()
		if a.shared != nil { settings["api_url"] = a.shared.origin; settings["email"] = ""; settings["signed_in"] = false; settings["connected"] = false }
		jsonResponse(w, 200, settings)
	case r.URL.Path == "/api/favorites" && r.Method == "POST":
		a.handleFavorites(w, r)
	case r.URL.Path == "/api/quick4" && r.Method == "GET":
		a.handleQuick4Index(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/quick4/art/") && r.Method == "GET":
		a.handleQuick4Image(w, r)
	case r.URL.Path == "/api/diagnostics" && r.Method == "GET":
		a.handleDiagnostics(w, r)
	case r.URL.Path == "/api/catalog" && r.Method == "GET":
		a.handleCatalog(w, r)
	case r.URL.Path == "/api/activity" && r.Method == "GET":
		a.handleActivity(w, r)
	case r.URL.Path == "/api/open-vst3-folder" && r.Method == "POST":
		a.handleOpenVST3Folder(w, r)
	case r.URL.Path == "/api/preferences" && r.Method == "POST":
		a.handlePreferences(w, r)
	case r.URL.Path == "/api/settings" && r.Method == "POST":
		a.handleSettings(w, r)
	case r.URL.Path == "/api/auth/register" && r.Method == "POST":
		a.handleAuth(w, r, "register")
	case r.URL.Path == "/api/auth/login" && r.Method == "POST":
		a.handleAuth(w, r, "login")
	case r.URL.Path == "/api/auth/logout" && r.Method == "POST":
		a.handleLogout(w, r)
	case r.URL.Path == "/api/account" && r.Method == "GET":
		var info interface{}
		if err := a.remote(r.Context(), "GET", "/v1/me", nil, true, &info); err != nil {
			jsonError(w, 400, err.Error())
			return
		}
		jsonResponse(w, 200, info)
	case r.URL.Path == "/api/trial" && r.Method == "POST":
		a.handleProxy(w, r, "/v1/trials/start", true)
	case r.URL.Path == "/api/redeem" && r.Method == "POST":
		a.handleProxy(w, r, "/v1/keys/redeem", true)
	case r.URL.Path == "/api/checkout" && r.Method == "POST":
		a.handleCheckout(w, r)
	case r.URL.Path == "/api/activate" && r.Method == "POST":
		a.handleActivate(w, r)
	case r.URL.Path == "/api/deactivate" && r.Method == "POST":
		a.handleDeactivate(w, r)
	case r.URL.Path == "/api/install" && r.Method == "POST":
		a.handleInstall(w, r)
	case r.URL.Path == "/api/uninstall" && r.Method == "POST":
		a.handleUninstall(w, r)
	case r.URL.Path == "/api/jobs" && r.Method == "GET":
		id := r.URL.Query().Get("id")
		a.mu.Lock()
		job := a.jobs[id]
		var snapshot *Job
		if job != nil {
			clone := *job
			snapshot = &clone
		}
		a.mu.Unlock()
		if snapshot == nil {
			jsonError(w, 404, "Unknown job")
			return
		}
		jsonResponse(w, 200, snapshot)
	case r.URL.Path == "/" && r.Method == "GET":
		b, err := assetFS.ReadFile("ui/index.html")
		if err != nil {
			jsonError(w, 500, "UI missing")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(b)
	case strings.HasPrefix(r.URL.Path, "/ui/") && r.Method == "GET":
		assets, err := fs.Sub(assetFS, "ui")
		if err != nil {
			jsonError(w, 500, "UI missing")
			return
		}
		http.StripPrefix("/ui/", http.FileServer(http.FS(assets))).ServeHTTP(w, r)
	default:
		jsonError(w, 404, "Not found")
	}
}

// Health data is generated only when requested. Go heap is not the total Windows
// process RAM, and browser/Edge CPU is intentionally not estimated here.
func (a *Hub) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	installed := make([]Receipt, 0, len(a.cfg.Installed))
	for _, receipt := range a.cfg.Installed {
		installed = append(installed, receipt)
	}
	configured, signedIn := a.cfg.APIURL != "", a.cfg.ProtectedToken != ""
	busy := a.hasActiveInstallLocked()
	startedAt := a.startedAt
	a.mu.Unlock()
	sort.Slice(installed, func(i, j int) bool { return installed[i].Slug < installed[j].Slug })
	items := make([]map[string]string, 0, len(installed))
	missing := 0
	for _, receipt := range installed {
		status := "present"
		if managedRootForPath(receipt.Path) == "" {
			status = "invalid_receipt_path"
		} else if _, err := os.Lstat(receipt.Path); err != nil {
			status = "not_found"
		}
		if status != "present" {
			missing++
		}
		items = append(items, map[string]string{"slug": receipt.Slug, "version": receipt.Version, "status": status})
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	jsonResponse(w, 200, map[string]interface{}{
		"hub_version":       HubVersion,
		"release_trust":     releaseTrustStatus(),
		"platform":          runtime.GOOS + "/" + runtime.GOARCH,
		"server_configured": configured,
		"signed_in":         signedIn,
		"installed_count":   len(installed),
		"installed":         items,
		"missing_plugins":   missing,
		"operation_active":  busy,
		"uptime_seconds":    int(time.Since(startedAt).Seconds()),
		"go_heap_mb":        float64(mem.HeapAlloc) / (1024 * 1024),
		"go_goroutines":     runtime.NumGoroutine(),
		"memory_note":       "Go heap only; not total process/Edge RAM or CPU usage",
	})
}

func (a *Hub) handleFavorites(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Slug string `json:"slug"`
	}
	if err := readBody(r, &body); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	if !isSlug(body.Slug) {
		jsonError(w, 400, "Invalid product ID")
		return
	}
	a.mu.Lock()
	old := append([]string(nil), a.cfg.Favorites...)
	next := make([]string, 0, len(old)+1)
	found := false
	for _, slug := range old {
		if slug == body.Slug {
			found = true
		} else {
			next = append(next, slug)
		}
	}
	if !found {
		if len(next) >= 100 {
			a.mu.Unlock()
			jsonError(w, 400, "Too many saved items")
			return
		}
		next = append(next, body.Slug)
	}
	a.cfg.Favorites = next
	if err := a.saveLocked(); err != nil {
		a.cfg.Favorites = old
		a.mu.Unlock()
		jsonError(w, 500, "Could not save favorites")
		return
	}
	a.mu.Unlock()
	jsonResponse(w, 200, map[string]interface{}{"favorites": next, "saved": !found})
}

func (a *Hub) handleCatalog(w http.ResponseWriter, r *http.Request) {
	if a.shared != nil { b,err:=assetFS.ReadFile("ui/catalog.json"); if err!=nil{jsonError(w,500,"Fallback catalog missing");return};var offline Catalog;if json.Unmarshal(b,&offline)!=nil{jsonError(w,500,"Fallback catalog invalid");return};jsonResponse(w,200,map[string]interface{}{"source":"offline","reason":"Shared ownership is available in Licenses; legacy delivery disabled.","products":offline.Products});return }
	root := a.apiURL()
	a.mu.Lock()
	if r.URL.Query().Get("fresh") != "1" && root != "" && root == a.catalogServer && time.Since(a.catalogCachedAt) < 45*time.Second && len(a.catalogCache) > 0 {
		products := a.catalogCache
		a.mu.Unlock()
		jsonResponse(w, 200, map[string]interface{}{"source": "live", "products": products})
		return
	}
	a.mu.Unlock()
	var catalog Catalog
	err := a.remote(r.Context(), "GET", "/v1/catalog", nil, false, &catalog)
	if err == nil {
		a.mu.Lock()
		a.catalogCache = catalog.Products
		a.catalogCachedAt = time.Now()
		a.catalogServer = root
		a.mu.Unlock()
		jsonResponse(w, 200, map[string]interface{}{"source": "live", "products": catalog.Products, "updated_at": catalog.UpdatedAt})
		return
	}
	b, err2 := assetFS.ReadFile("ui/catalog.json")
	if err2 != nil {
		jsonError(w, 500, "Fallback catalog missing")
		return
	}
	var offline Catalog
	_ = json.Unmarshal(b, &offline)
	jsonResponse(w, 200, map[string]interface{}{"source": "offline", "reason": err.Error(), "products": offline.Products})
}

// Completed installation jobs are bounded to avoid memory growth on long-running hubs.
func (a *Hub) pruneJobsLocked() {
	type oldJob struct {
		id string
		at time.Time
	}
	finished := make([]oldJob, 0, len(a.jobs))
	for key, job := range a.jobs {
		if job.DoneAt.IsZero() {
			continue
		}
		if time.Since(job.DoneAt) > 30*time.Minute {
			delete(a.jobs, key)
			continue
		}
		finished = append(finished, oldJob{key, job.DoneAt})
	}
	if len(a.jobs) <= 50 {
		return
	}
	sort.Slice(finished, func(i, j int) bool { return finished[i].at.Before(finished[j].at) })
	for _, entry := range finished {
		if len(a.jobs) <= 50 {
			break
		}
		delete(a.jobs, entry.id)
	}
}
func (a *Hub) handleActivity(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	a.pruneJobsLocked()
	jobs := make([]Job, 0, len(a.jobs))
	for _, job := range a.jobs {
		jobs = append(jobs, *job)
	}
	a.mu.Unlock()
	// No installation path, license, or account details are included.
	jsonResponse(w, 200, map[string]interface{}{"jobs": jobs})
}

// Display preferences are optional fields so changing scale cannot accidentally
// reset low-power mode (or the reverse). Both changes are persisted atomically.
func (a *Hub) handlePreferences(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LowPower        *bool   `json:"low_power"`
		UIScale         *int    `json:"ui_scale"`
		WelcomeSeen     *bool   `json:"welcome_seen"`
		ShowWelcome     *bool   `json:"show_welcome"`
		UpdateNotifications *bool `json:"update_notifications"`
		InstallLocation *string `json:"install_location"`
	}
	if err := readBody(r, &body); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	if body.LowPower == nil && body.UIScale == nil && body.WelcomeSeen == nil && body.ShowWelcome == nil && body.InstallLocation == nil && body.UpdateNotifications == nil {
		jsonError(w, 400, "No display preference supplied")
		return
	}
	if body.UIScale != nil && *body.UIScale != 85 && *body.UIScale != 100 {
		jsonError(w, 400, "Display scale must be 85 or 100 percent")
		return
	}
	if body.InstallLocation != nil && *body.InstallLocation != "system" && *body.InstallLocation != "user" {
		jsonError(w, 400, "Install location must be system or user")
		return
	}
	a.mu.Lock()
	if body.InstallLocation != nil && a.hasActiveInstallLocked() {
		a.mu.Unlock()
		jsonError(w, 409, "Cannot change install location during a plugin operation")
		return
	}
	original := a.cfg
	if body.InstallLocation != nil {
		a.cfg.InstallLocation = *body.InstallLocation
	}
	if body.LowPower != nil {
		a.cfg.LowPower = *body.LowPower
	}
	if body.UIScale != nil {
		a.cfg.UIScale = *body.UIScale
	}
	if body.WelcomeSeen != nil {
		a.cfg.WelcomeSeen = *body.WelcomeSeen
	}
	if body.ShowWelcome != nil {
		a.cfg.ShowWelcome = *body.ShowWelcome
	}
	if body.UpdateNotifications != nil { a.cfg.UpdateNotifications = *body.UpdateNotifications }
	err := a.saveLocked()
	if err != nil {
		a.cfg = original
	}
	power, scale, seen, show, location, updates := a.cfg.LowPower, a.cfg.UIScale, a.cfg.WelcomeSeen, a.cfg.ShowWelcome, a.cfg.InstallLocation, a.cfg.UpdateNotifications
	a.mu.Unlock()
	if err != nil {
		jsonError(w, 500, "Could not save display preferences")
		return
	}
	jsonResponse(w, 200, map[string]interface{}{"low_power": power, "ui_scale": scale, "welcome_seen": seen, "show_welcome": show, "update_notifications": updates, "install_location": location, "vst3_path": preferredVST3Dir(location)})
}
func (a *Hub) handleOpenVST3Folder(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	choice := a.cfg.InstallLocation
	a.mu.Unlock()
	dir := preferredVST3Dir(choice)
	if err := os.MkdirAll(dir, 0755); err != nil {
		jsonError(w, 500, "Could not access the VST3 folder. System installations may require administrator permission.")
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		jsonError(w, 500, "Could not open the plugin folder")
		return
	}
	jsonResponse(w, 200, map[string]string{"message": "Opened VST3 folder"})
}

func (a *Hub) handleSettings(w http.ResponseWriter, r *http.Request) {
	if !a.authMu.TryLock() {
		jsonError(w, http.StatusConflict, "Another account or plugin operation is in progress.")
		return
	}
	defer a.authMu.Unlock()
	var body struct {
		APIURL string `json:"api_url"`
	}
	if err := readBody(r, &body); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	validated, err := core.ValidateAPIURL(body.APIURL)
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	a.mu.Lock()
	previous := a.cfg
	if validated != a.cfg.APIURL && a.hasActiveInstallLocked() {
		a.mu.Unlock()
		jsonError(w, http.StatusConflict, "Finish the plugin operation before changing servers.")
		return
	}
	if validated != a.cfg.APIURL {
		a.cfg.Email = ""
		a.cfg.ProtectedToken = ""
	}
	a.cfg.APIURL = validated
	a.catalogCache = nil
	a.catalogCachedAt = time.Time{}
	err = a.saveLocked()
	if err != nil {
		a.cfg = previous
	}
	a.mu.Unlock()
	if err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]string{"api_url": validated})
}
func (a *Hub) handleAuth(w http.ResponseWriter, r *http.Request, operation string) {
	if !a.authMu.TryLock() {
		jsonError(w, http.StatusConflict, "Another account or plugin operation is in progress.")
		return
	}
	defer a.authMu.Unlock()
	originalURL := a.apiURL()
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := readBody(r, &body); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	if body.Email == "" || body.Password == "" {
		jsonError(w, 400, "Email and password are required")
		return
	}
	var result struct {
		Token      string `json:"token"`
		Email      string `json:"email"`
		Registered bool   `json:"registered"`
		Next       string `json:"next"`
	}
	err := a.remote(r.Context(), "POST", "/v1/auth/"+operation, body, false, &result)
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	if operation == "login" {
		if result.Token == "" {
			jsonError(w, 502, "No session token received")
			return
		}
		enc, err := protectToken([]byte(result.Token))
		if err != nil {
			jsonError(w, 500, "Windows account encryption unavailable")
			return
		}
		a.mu.Lock()
		if a.cfg.APIURL != originalURL || a.hasActiveInstallLocked() {
			a.mu.Unlock()
			jsonError(w, http.StatusConflict, "Server or installation state changed; sign in again.")
			return
		}
		previous := a.cfg
		a.cfg.ProtectedToken = base64.StdEncoding.EncodeToString(enc)
		a.cfg.Email = result.Email
		err = a.saveLocked()
		if err != nil {
			a.cfg = previous
		}
		a.mu.Unlock()
		if err != nil {
			jsonError(w, 500, err.Error())
			return
		}
		jsonResponse(w, 200, map[string]interface{}{"signed_in": true, "email": result.Email})
	} else {
		jsonResponse(w, 200, map[string]interface{}{"registered": result.Registered, "next": result.Next})
	}
}
func (a *Hub) handleLogout(w http.ResponseWriter, r *http.Request) {
	if !a.authMu.TryLock() {
		jsonError(w, http.StatusConflict, "Another account or plugin operation is in progress.")
		return
	}
	defer a.authMu.Unlock()
	a.mu.Lock()
	busy := a.hasActiveInstallLocked()
	a.mu.Unlock()
	if busy {
		jsonError(w, http.StatusConflict, "Finish the plugin operation before signing out.")
		return
	}
	_ = a.remote(r.Context(), "POST", "/v1/auth/logout", nil, true, nil)
	a.mu.Lock()
	previous := a.cfg
	a.cfg.ProtectedToken = ""
	a.cfg.Email = ""
	err := a.saveLocked()
	if err != nil {
		a.cfg = previous
	}
	a.mu.Unlock()
	if err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]bool{"signed_out": true})
}
func (a *Hub) handleProxy(w http.ResponseWriter, r *http.Request, remotePath string, auth bool) {
	var payload map[string]string
	if err := readBody(r, &payload); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	var result interface{}
	if err := a.remote(r.Context(), "POST", remotePath, payload, auth, &result); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, result)
}
func (a *Hub) handleCheckout(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Slug string `json:"slug"`
	}
	if err := readBody(r, &body); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	if !isSlug(body.Slug) {
		jsonError(w, 400, "Invalid product ID")
		return
	}
	var result interface{}
	if err := a.remote(r.Context(), "POST", "/v1/checkout/"+body.Slug, nil, true, &result); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	jsonResponse(w, 200, result)
}
func (a *Hub) activate(ctx context.Context, slug string) (string, error) {
	a.mu.Lock()
	device := a.cfg.DeviceID
	a.mu.Unlock()
	var result struct {
		License   string `json:"license"`
		Plan      string `json:"plan"`
		ExpiresAt *int64 `json:"expires_at"`
	}
	err := a.remote(ctx, "POST", "/v1/licenses/activate", map[string]string{"slug": slug, "device_id": device}, true, &result)
	if err != nil {
		return "", err
	}
	if result.License == "" {
		return "", errors.New("server returned empty license")
	}
	return result.License, nil
}
func skellySettingsDir(fallback string) string {
	if root := os.Getenv("APPDATA"); root != "" {
		return filepath.Join(root, "Skelly")
	}
	return filepath.Join(fallback, "Skelly")
}
func (a *Hub) writeDeviceID() error {
	root := skellySettingsDir(a.root)
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "device_id"), []byte(a.cfg.DeviceID+"\n"), 0600)
}

func (a *Hub) writeLicense(slug, license string) error {
	if !isSlug(slug) {
		return errors.New("Invalid slug")
	}
	root := os.Getenv("APPDATA")
	if root == "" {
		root = a.root
	}
	root = filepath.Join(root, "Skelly", "Licenses")
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	dst := filepath.Join(root, slug+".license")
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, []byte(license+"\n"), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}
func (a *Hub) handleActivate(w http.ResponseWriter, r *http.Request) {
	if !a.authMu.TryLock() {
		jsonError(w, http.StatusConflict, "Another account or plugin operation is in progress.")
		return
	}
	defer a.authMu.Unlock()
	a.mu.Lock()
	busy := a.hasActiveInstallLocked()
	a.mu.Unlock()
	if busy {
		jsonError(w, http.StatusConflict, "Finish the plugin operation first.")
		return
	}
	var body struct {
		Slug string `json:"slug"`
	}
	if err := readBody(r, &body); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	if !isSlug(body.Slug) {
		jsonError(w, 400, "Invalid product ID")
		return
	}
	grant, err := a.activate(r.Context(), body.Slug)
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	if err := a.writeLicense(body.Slug, grant); err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]string{"message": "License activated for this device", "license_file": "%APPDATA%\\Skelly\\Licenses\\" + body.Slug + ".license"})
}
func (a *Hub) handleDeactivate(w http.ResponseWriter, r *http.Request) {
	if !a.authMu.TryLock() {
		jsonError(w, http.StatusConflict, "Another account or plugin operation is in progress.")
		return
	}
	defer a.authMu.Unlock()
	a.mu.Lock()
	busy := a.hasActiveInstallLocked()
	a.mu.Unlock()
	if busy {
		jsonError(w, http.StatusConflict, "Finish the plugin operation first.")
		return
	}
	var body struct {
		Slug string `json:"slug"`
	}
	if err := readBody(r, &body); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	if !isSlug(body.Slug) {
		jsonError(w, 400, "Invalid product ID")
		return
	}
	a.mu.Lock()
	device := a.cfg.DeviceID
	a.mu.Unlock()
	var reply interface{}
	if err := a.remote(r.Context(), "POST", "/v1/licenses/deactivate", map[string]string{"slug": body.Slug, "device_id": device}, true, &reply); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	licensePath := filepath.Join(skellySettingsDir(a.root), "Licenses", body.Slug+".license")
	if err := os.Remove(licensePath); err != nil && !os.IsNotExist(err) {
		jsonError(w, 500, "Device released, but license file could not be deleted: "+err.Error())
		return
	}
	jsonResponse(w, 200, reply)
}

func isSlug(s string) bool {
	if len(s) < 2 || len(s) > 60 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z') && !(c >= '0' && c <= '9') && c != '-' {
			return false
		}
	}
	return !strings.HasPrefix(s, "-") && !strings.HasSuffix(s, "-")
}
func (a *Hub) hasActiveInstallLocked() bool {
	if a.uninstalling {
		return true
	}
	for _, job := range a.jobs {
		if job.State == "queued" || job.State == "running" {
			return true
		}
	}
	return false
}

func (a *Hub) handleInstall(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Slug string `json:"slug"`
	}
	if err := readBody(r, &body); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	if !isSlug(body.Slug) {
		jsonError(w, 400, "Invalid product ID")
		return
	}
	a.mu.Lock()
	a.pruneJobsLocked()
	if a.hasActiveInstallLocked() {
		a.mu.Unlock()
		jsonError(w, 409, "An installation is already running. Finish it before starting another.")
		return
	}
	id := randomHex(10)
	a.jobs[id] = &Job{ID: id, Slug: body.Slug, State: "queued", Message: "Preparing download", CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	a.mu.Unlock()
	go a.runInstall(id, body.Slug)
	jsonResponse(w, 202, map[string]string{"job_id": id})
}
func (a *Hub) setJob(id, state string, progress int, message string, jobErr error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	j := a.jobs[id]
	if j == nil {
		return
	}
	j.State = state
	j.Percent = progress
	j.Message = message
	if jobErr != nil {
		j.Error = jobErr.Error()
	}
	if state == "completed" || state == "failed" {
		j.DoneAt = time.Now()
	}
}
func (a *Hub) runInstall(id, slug string) {
	a.setJob(id, "running", 4, "Checking release and license", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	if err := a.performInstall(ctx, id, slug); err != nil {
		a.setJob(id, "failed", 0, "Installation failed", err)
		return
	}
	a.setJob(id, "completed", 100, "Installed successfully. Restart or rescan your DAW to load the plugin.", nil)
}
func (a *Hub) performInstall(ctx context.Context, id, slug string) error {
	a.installMu.Lock()
	defer a.installMu.Unlock()
	a.authMu.Lock()
	defer a.authMu.Unlock()
	var catalog Catalog
	if err := a.remote(ctx, "GET", "/v1/catalog", nil, false, &catalog); err != nil {
		return err
	}
	var p *Product
	for _, item := range catalog.Products {
		if item.Slug == slug {
			v := item
			p = &v
			break
		}
	}
	if p == nil {
		return errors.New("Product not found on current server")
	}
	if p.Kind != "plugin" {
		return errors.New("Only VST3 plugins can be installed by this version of Skelly Hub")
	}
	if p.Release == nil {
		return errors.New("This plugin has no published release")
	}
	if p.Tier == "unconfigured" {
		return errors.New("Publisher has not configured its license tier")
	}
	if p.Release.Size <= 0 || p.Release.Size > core.MaxPackageSize || len(p.Release.SHA) != 64 {
		return errors.New("Invalid release metadata")
	}
	if err := verifyTrustedRelease(slug, *p.Release); err != nil {
		return err
	}
	var license string
	if p.Tier == "paid" {
		a.setJob(id, "running", 10, "Checking paid or trial license", nil)
		grant, err := a.activate(ctx, slug)
		if err != nil {
			return err
		}
		license = grant
	}
	// A valid license is saved only after package integrity verification and installation.
	url := a.apiURL() + "/v1/downloads/" + url.PathEscape(slug)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	if token := a.token(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download denied or unavailable (HTTP %d)", resp.StatusCode)
	}
	if resp.ContentLength > core.MaxPackageSize {
		return errors.New("package exceeds 2 GiB limit")
	}
	folder := filepath.Join(a.root, "Downloads")
	if err := os.MkdirAll(folder, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(folder, ".skelly-download-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	a.setJob(id, "running", 18, "Downloading verified plugin package", nil)
	var copied int64
	lastPct := -1
	buf := make([]byte, 128*1024)
	for {
		n, er := resp.Body.Read(buf)
		if n > 0 {
			copied += int64(n)
			if copied > core.MaxPackageSize {
				tmp.Close()
				return errors.New("package download too large")
			}
			if _, err := tmp.Write(buf[:n]); err != nil {
				tmp.Close()
				return err
			}
			if p.Release.Size > 0 {
				pct := 20 + int(60*copied/p.Release.Size)
				if pct > 80 {
					pct = 80
				}
				if pct != lastPct {
					a.setJob(id, "running", pct, "Downloading plugin package", nil)
					lastPct = pct
				}
			}
		}
		if er == io.EOF {
			break
		}
		if er != nil {
			tmp.Close()
			return er
		}
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if copied != p.Release.Size {
		return errors.New("download size did not match published release")
	}
	a.setJob(id, "running", 85, "Verifying SHA-256 and unpacking VST3", nil)
	pathRoot := preferredVST3Dir(a.installLocation())
	// Existing installs always update in place, even if the user changed the
	// preferred location. Moving installed VST3 bundles silently breaks DAW projects.
	a.mu.Lock()
	existingReceipt, hasReceipt := a.cfg.Installed[slug]
	a.mu.Unlock()
	if hasReceipt {
		previousRoot := managedRootForPath(existingReceipt.Path)
		if previousRoot == "" {
			return errors.New("Recorded install path is not in an approved VST3 folder")
		}
		pathRoot = previousRoot
	}
	// Inspect the archive tree here for collision checks. InstallVST3 checks the
	// verified archive before extraction and again before committing the bundle.
	zipReader, root, err := core.InspectZip(tmp.Name())
	if err != nil {
		return err
	}
	zipReader.Close()
	parts := strings.Split(root, "/")
	upcoming := filepath.Join(pathRoot, parts[len(parts)-1])
	a.mu.Lock()
	old, existing := a.cfg.Installed[slug]
	conflict := ""
	for other, receipt := range a.cfg.Installed {
		if other != slug && strings.EqualFold(filepath.Clean(receipt.Path), filepath.Clean(upcoming)) {
			conflict = other
			break
		}
	}
	a.mu.Unlock()
	if conflict != "" {
		return fmt.Errorf("bundle filename collision with %s; publisher must use a distinct VST3 bundle name", conflict)
	}
	if existing && !strings.EqualFold(filepath.Clean(old.Path), filepath.Clean(upcoming)) {
		return errors.New("Plugin bundle filename changed; uninstall old version before reinstalling")
	}
	if existing && !safeManagedPath(pathRoot, old.Path) {
		return errors.New("Recorded install path is unsafe")
	}
	if !existing {
		if _, err := os.Lstat(upcoming); err == nil {
			return errors.New("VST3 bundle already exists but is not managed by Skelly Hub; refusing to overwrite it")
		} else if !os.IsNotExist(err) {
			return err
		}
	}

	// Keep the former VST3 bundle until the settings receipt is durably saved.
	// If saving fails, the installer restores the previous plugin automatically.
	_, err = core.InstallVST3ForBundle(tmp.Name(), p.Release.SHA, pathRoot, filepath.Base(upcoming), func(target string) error {
		receipt := Receipt{Slug: slug, Version: p.Release.Version, Path: target, InstalledAt: time.Now().UTC().Format(time.RFC3339), SHA: p.Release.SHA}
		a.mu.Lock()
		oldReceipt, hadReceipt := a.cfg.Installed[slug]
		a.cfg.Installed[slug] = receipt
		saveErr := a.saveLocked()
		if saveErr != nil {
			if hadReceipt {
				a.cfg.Installed[slug] = oldReceipt
			} else {
				delete(a.cfg.Installed, slug)
			}
		}
		a.mu.Unlock()
		return saveErr
	})
	if err != nil {
		if runtime.GOOS == "windows" && strings.EqualFold(filepath.Clean(pathRoot), filepath.Clean(systemVST3Dir())) && errors.Is(err, os.ErrPermission) {
			return fmt.Errorf("System VST3 installation needs administrator permission. Close FL Studio and restart SkellyHub as Administrator, or choose the developer-only per-user directory in Settings: %w", err)
		}
		return err
	}
	// License files are written after the receipt is committed. Even if this
	// write fails, the plugin remains *tracked* so it can be repaired/removed.
	if license != "" {
		if err := a.writeLicense(slug, license); err != nil {
			return fmt.Errorf("plugin installed and tracked but license could not be saved: %w", err)
		}
	}
	a.mu.Lock()
	if j := a.jobs[id]; j != nil {
		j.Version = p.Release.Version
	}
	a.mu.Unlock()
	return nil
}
func (a *Hub) installLocation() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.InstallLocation
}

// The per-user folder is part of the VST3 specification, but FL Studio only
// documents automatic scanning of its system VST3 directories.
func userVST3Dir() string {
	if override := os.Getenv("SKELLY_HUB_TEST_VST_DIR"); override != "" {
		return override
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Common", "VST3")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".vst3")
}

// New installations default to the FL Studio system location on Windows.
// This requires write permission; we do not silently elevate or install in a
// different directory that FL Studio may not scan.
func systemVST3Dir() string {
	if override := os.Getenv("SKELLY_HUB_TEST_VST_DIR"); override != "" {
		return override
	}
	if runtime.GOOS != "windows" {
		return userVST3Dir()
	}
	programFiles := os.Getenv("ProgramFiles")
	if programFiles == "" {
		programFiles = `C:\Program Files`
	}
	return filepath.Join(programFiles, "Common Files", "VST3")
}
func preferredVST3Dir(choice string) string {
	if choice == "system" {
		return systemVST3Dir()
	}
	return userVST3Dir()
}
func managedRootForPath(target string) string {
	for _, root := range []string{systemVST3Dir(), userVST3Dir()} {
		if safeManagedPath(root, target) {
			return root
		}
	}
	return ""
}
func safeManagedPath(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && rel == filepath.Base(rel) && strings.HasSuffix(strings.ToLower(rel), ".vst3")
}
func (a *Hub) handleUninstall(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Slug string `json:"slug"`
	}
	if err := readBody(r, &body); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	if !isSlug(body.Slug) {
		jsonError(w, 400, "Invalid product ID")
		return
	}
	// Mark the operation before waiting for the filesystem lock, so shutdown
	// and new install requests cannot race an in-progress removal.
	a.mu.Lock()
	if a.hasActiveInstallLocked() {
		a.mu.Unlock()
		jsonError(w, 409, "Another plugin operation is in progress")
		return
	}
	a.uninstalling = true
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.uninstalling = false; a.mu.Unlock() }()
	a.installMu.Lock()
	defer a.installMu.Unlock()

	a.mu.Lock()
	record, ok := a.cfg.Installed[body.Slug]
	if !ok {
		a.mu.Unlock()
		jsonError(w, 404, "Not installed via Skelly Hub")
		return
	}
	for other, receipt := range a.cfg.Installed {
		if other != body.Slug && strings.EqualFold(filepath.Clean(receipt.Path), filepath.Clean(record.Path)) {
			a.mu.Unlock()
			jsonError(w, 409, "Install path is also recorded for another product; refusing removal")
			return
		}
	}
	a.mu.Unlock()
	// A failed receipt write keeps both the old file and its installed record.
	managedRoot := managedRootForPath(record.Path)
	if managedRoot == "" {
		jsonError(w, 400, "Recorded plugin location is not a managed VST3 folder")
		return
	}
	err := core.UninstallVST3WithCommit(managedRoot, record.Path, func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.cfg.Installed, body.Slug)
		if err := a.saveLocked(); err != nil {
			a.cfg.Installed[body.Slug] = record
			return err
		}
		return nil
	})
	if err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]string{"message": "Plugin removed. License file retained in case you reinstall."})
}
func findEdge() string {
	env := []string{os.Getenv("PROGRAMFILES(X86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")}
	for _, base := range env {
		if base == "" {
			continue
		}
		p := filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

const defaultWindowWidth = 1088 // 85% of 1280
const defaultWindowHeight = 723 // 85% of 850, rounded

func edgeAppArgs(url string) []string {
	return []string{"--app=" + url, "--window-size=" + strconv.Itoa(defaultWindowWidth) + "," + strconv.Itoa(defaultWindowHeight), "--no-first-run", "--no-default-browser-check"}
}
func launch(url string) error {
	if runtime.GOOS == "windows" {
		if edge := findEdge(); edge != "" {
			cmd := exec.Command(edge, edgeAppArgs(url)...)
			return cmd.Start()
		}
		// A real executable with a normal browser fallback when Edge isn't installed.
		return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
	}
	if runtime.GOOS == "darwin" {
		return exec.Command("open", url).Start()
	}
	return exec.Command("xdg-open", url).Start()
}
func main() {
	if len(os.Args)>1 && os.Args[1]=="--startup-health" {
        // Never fall through into customer-mode startup on malformed probe arguments.
        if len(os.Args)!=3 {log.Print("Expected exact package version for startup health");os.Exit(core.StartupVersionMismatchExit)}
        if err:=startupHealth(os.Args[2]);err!=nil{log.Print(err);if errors.Is(err,core.ErrStartupVersionMismatch){os.Exit(core.StartupVersionMismatchExit)};os.Exit(core.StartupHealthFailedExit)}
        return
    }
	headless := flag.Bool("headless", false, "Do not open a window; print localhost URL for testing")
	flag.Parse()
	unlock,err:=core.LockHubProfile(homeDir());if err!=nil{log.Fatal(err)};defer unlock()
	a, err := newHub()
	if err != nil {
		log.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	host := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	server := &http.Server{Handler: a.requestGuard(host), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 120 * time.Second}
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Printf("Local server stopped: %s", err)
			a.closeOnce.Do(func() { close(a.quit) })
		}
	}()
	appURL := "http://" + host + "/"
	if *headless {
		fmt.Println(appURL)
	} else {
		if err := launch(appURL); err != nil {
			log.Printf("Could not open window: %v; local URL %s", err, appURL)
		}
	}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-a.quit:
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = server.Shutdown(ctx)
			cancel()
			return
		case <-ticker.C:
			a.mu.Lock()
			idle := time.Since(a.lastPing)
			running := a.hasActiveInstallLocked()
			a.mu.Unlock()
			if idle > 5*time.Minute && !running {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				_ = server.Shutdown(ctx)
				cancel()
				return
			}
		}
	}
}
