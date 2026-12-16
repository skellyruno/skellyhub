package core

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

type pythonAppFixture struct {
	Product   []byte `json:"product"`
	Publisher []byte `json:"publisher"`
	StatusKey []byte `json:"status_key"`
	Manifest  []byte `json:"manifest"`
	Status    []byte `json:"status"`
	Package   []byte `json:"package"`
}

func loadAppFixture(t *testing.T) pythonAppFixture {
	t.Helper()
	path := os.Getenv("SKELL_APP_RELEASE_FIXTURE")
	if path == "" {
		t.Skip("Python application release fixture not configured")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var fixture pythonAppFixture
	if e = json.Unmarshal(raw, &fixture); e != nil {
		t.Fatal(e)
	}
	return fixture
}

func TestPythonApplicationReleaseInterop(t *testing.T) {
	f := loadAppFixture(t)
	var product [16]byte
	copy(product[:], f.Product)
	var mode atomic.Int32
	var authCalls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.URL.RawQuery != "" {
			t.Error("unexpected credentials")
			w.WriteHeader(400)
			return
		}
		switch r.URL.Path {
		case "/hub/v1/application/latest", "/hub/v1/application/status":
			if r.URL.Path != "/hub/v1/application/latest" {
				var body map[string][]byte
				if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 1 || !bytes.Equal(body["manifest"], f.Manifest) {
					w.WriteHeader(400)
					return
				}
				authCalls.Add(1)
			} else if r.Method != "GET" {
				w.WriteHeader(400)
				return
			}
			if mode.Load() == 3 {
				http.Redirect(w, r, "/unexpected", 302)
				return
			}
			if mode.Load() == 4 {
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"schema":"skell-app-release-v1","manifest":null,"status":null}`))
				return
			}
			receipt := bytes.Clone(f.Status)
			if mode.Load() == 2 {
				receipt[64] = 0
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(appReleaseEnvelope{"skell-app-release-v1", f.Manifest, receipt})
		case "/hub/v1/application/download":
			var body map[string][]byte
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil || !bytes.Equal(body["manifest"], f.Manifest) {
				w.WriteHeader(400)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			if mode.Load() == 1 {
				w.Write([]byte("corrupted"))
			} else {
				w.Write(f.Package)
			}
			if mode.Load() == 5 {
				mode.Store(2)
			}
		default:
			t.Error("unexpected request")
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	client, e := NewApplicationReleaseClient(srv.URL, product, map[uint32]ed25519.PublicKey{7: f.Publisher}, f.StatusKey, srv.Client())
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	raw, e := client.Latest(ctx)
	if e != nil || !bytes.Equal(raw, f.Manifest) {
		t.Fatal("latest", e)
	}
	file, e := client.DownloadVerified(ctx, raw)
	if e != nil {
		t.Fatal(e)
	}
	defer os.Remove(file.Name())
	defer file.Close()
	data, e := os.ReadFile(file.Name())
	if e != nil || !bytes.Equal(data, f.Package) {
		t.Fatal("package mismatch", e)
	}
	if authCalls.Load() != 2 {
		t.Fatal("missing authorization recheck")
	}
	for _, m := range []int32{1, 2, 3, 5} {
		mode.Store(m)
		if file, e = client.DownloadVerified(ctx, raw); e == nil {
			file.Close()
			os.Remove(file.Name())
			t.Fatalf("mode %d accepted", m)
		}
	}
	mode.Store(4)
	if raw, e = client.Latest(ctx); e != nil || raw != nil {
		t.Fatal("empty catalog rejected", e)
	}
	// The signed timestamp comes from the actual Python service, not Go.
	stamp := int64(binary.BigEndian.Uint64(f.Status[56:64]))
	if e = client.verifyStatus(f.Manifest, f.Status, time.Unix(stamp+121, 0)); e == nil {
		t.Fatal("expired authorization accepted")
	}
	if e = client.verifyStatus(f.Manifest, f.Status, time.Unix(stamp-1, 0)); e == nil {
		t.Fatal("future authorization accepted")
	}
	changed := bytes.Clone(f.Manifest)
	changed[len(changed)-1] ^= 1
	if e = client.verifyStatus(changed, f.Status, time.Unix(stamp, 0)); e == nil {
		t.Fatal("tampered manifest accepted")
	}
	if _, e = VerifyReleaseManifest(f.Manifest, map[uint32]ed25519.PublicKey{7: f.Publisher}); e == nil {
		t.Fatal("application accepted by VST3 lane")
	}
}

func TestApplicationReleaseTrustConfiguration(t *testing.T) {
	var p [16]byte
	p[0] = 1
	_, key, _ := ed25519.GenerateKey(nil)
	_, status, _ := ed25519.GenerateKey(nil)
	keys := map[uint32]ed25519.PublicKey{7: key.Public().(ed25519.PublicKey)}
	for _, origin := range []string{"http://example.test", "https://example.test/", "https://example.test?q=1", "https://user@example.test"} {
		if _, e := NewApplicationReleaseClient(origin, p, keys, status.Public().(ed25519.PublicKey), nil); e == nil {
			t.Fatal("invalid origin accepted")
		}
	}
	if _, e := NewApplicationReleaseClient("https://example.test", p, keys, key.Public().(ed25519.PublicKey), nil); e == nil {
		t.Fatal("shared status and publisher key accepted")
	}
}
