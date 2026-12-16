package core

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// All trust is local build configuration; never accept keys from a response.
// The client stages only: it has no executable launch or selection operation.
type ApplicationReleaseClient struct {
	origin     string
	client     *http.Client
	product    [16]byte
	publishers map[uint32]ed25519.PublicKey
	statusKey  ed25519.PublicKey
}

type appReleaseEnvelope struct {
	Schema   string `json:"schema"`
	Manifest []byte `json:"manifest"`
	Status   []byte `json:"status"`
}

func NewApplicationReleaseClient(origin string, product [16]byte, publishers map[uint32]ed25519.PublicKey, statusKey ed25519.PublicKey, client *http.Client) (*ApplicationReleaseClient, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || origin != "https://"+u.Host || strings.ToLower(u.Host) != u.Host || !nonzero(product[:]) || len(statusKey) != 32 || !nonzero(statusKey) || len(publishers) < 1 || len(publishers) > 32 {
		return nil, errors.New("invalid application release trust")
	}
	keys := make(map[uint32]ed25519.PublicKey, len(publishers))
	for id, key := range publishers {
		if id == 0 || len(key) != 32 || !nonzero(key) || bytes.Equal(key, statusKey) {
			return nil, errors.New("invalid application publisher trust")
		}
		for _, prior := range keys {
			if bytes.Equal(prior, key) {
				return nil, errors.New("duplicate application publisher key")
			}
		}
		keys[id] = bytes.Clone(key)
	}
	if client == nil {
		client = &http.Client{Timeout: 90 * time.Second}
	}
	c := *client
	c.Jar = nil
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if c.Timeout <= 0 || c.Timeout > 120*time.Second {
		c.Timeout = 90 * time.Second
	}
	return &ApplicationReleaseClient{origin: origin, client: &c, product: product, publishers: keys, statusKey: bytes.Clone(statusKey)}, nil
}

func (c *ApplicationReleaseClient) manifest(raw []byte) (ReleaseManifest, error) {
	m, err := VerifyReleaseManifestForPlatform(raw, c.publishers, WindowsX64Hub)
	if err != nil || m.Product != c.product {
		return ReleaseManifest{}, errors.New("invalid application manifest")
	}
	parts := strings.Split(m.Version, ".")
	if len(parts) != 3 {
		return ReleaseManifest{}, errors.New("invalid application version")
	}
	for _, p := range parts {
		if len(p) == 0 || len(p) > 10 || (len(p) > 1 && p[0] == '0') {
			return ReleaseManifest{}, errors.New("invalid application version")
		}
		for _, ch := range p {
			if ch < '0' || ch > '9' {
				return ReleaseManifest{}, errors.New("invalid application version")
			}
		}
		if _, e := strconv.ParseUint(p, 10, 32); e != nil {
			return ReleaseManifest{}, errors.New("invalid application version")
		}
	}
	return m, nil
}

// Verify a fresh SKAPP1 receipt bound to the entire signed Hub manifest.
// Signature and status do not permit downgrade or bypass the health probe.
func (c *ApplicationReleaseClient) verifyStatus(raw, receipt []byte, now time.Time) error {
	if _, e := c.manifest(raw); e != nil {
		return e
	}
	if len(receipt) != 129 || string(receipt[:8]) != "SKAPP1\x00\x00" || !bytes.Equal(receipt[8:24], c.product[:]) || receipt[64] != 1 || !ed25519.Verify(c.statusKey, receipt[:65], receipt[65:]) {
		return errors.New("application not authorized")
	}
	digest := sha256.Sum256(raw)
	issued := binary.BigEndian.Uint64(receipt[56:64])
	current := now.Unix()
	if !bytes.Equal(receipt[24:56], digest[:]) || current < 0 || issued > uint64(current) || uint64(current)-issued > 120 {
		return errors.New("application authorization expired or mismatched")
	}
	return nil
}

func (c *ApplicationReleaseClient) request(ctx context.Context, path string, raw []byte, mimeType string) (*http.Response, error) {
	method := "GET"
	var body io.Reader
	if raw != nil {
		method = "POST"
		data, e := json.Marshal(map[string][]byte{"manifest": raw})
		if e != nil {
			return nil, e
		}
		body = bytes.NewReader(data)
	}
	req, e := http.NewRequestWithContext(ctx, method, c.origin+"/hub/v1/application/"+path, body)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Accept", mimeType)
	if raw != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, e := c.client.Do(req)
	if e != nil {
		return nil, errors.New("application release service unreachable")
	}
	typ, _, e := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if e != nil || typ != mimeType || res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, errors.New("application release service rejected request")
	}
	return res, nil
}

func (c *ApplicationReleaseClient) envelope(ctx context.Context, path string, raw []byte) (appReleaseEnvelope, error) {
	var result appReleaseEnvelope
	res, e := c.request(ctx, path, raw, "application/json")
	if e != nil {
		return result, e
	}
	defer res.Body.Close()
	data, e := io.ReadAll(io.LimitReader(res.Body, 4097))
	if e != nil || len(data) > 4096 {
		return result, errors.New("invalid application response size")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if e = decoder.Decode(&result); e != nil || result.Schema != "skell-app-release-v1" || decoder.Decode(new(any)) != io.EOF {
		return appReleaseEnvelope{}, errors.New("invalid application response")
	}
	return result, nil
}

// Latest returns a verified signed manifest, or nil when none is published.
func (c *ApplicationReleaseClient) Latest(ctx context.Context) ([]byte, error) {
	result, e := c.envelope(ctx, "latest", nil)
	if e != nil {
		return nil, e
	}
	if result.Manifest == nil && result.Status == nil {
		return nil, nil
	}
	if e = c.verifyStatus(result.Manifest, result.Status, time.Now()); e != nil {
		return nil, e
	}
	return result.Manifest, nil
}

// Recheck against the actual current authority before selecting a staged app.
func (c *ApplicationReleaseClient) Authorize(ctx context.Context, raw []byte) error {
	if _, e := c.manifest(raw); e != nil {
		return e
	}
	result, e := c.envelope(ctx, "status", raw)
	if e != nil {
		return e
	}
	if !bytes.Equal(raw, result.Manifest) {
		return errors.New("application authorization response mismatch")
	}
	return c.verifyStatus(raw, result.Status, time.Now())
}

// DownloadVerified returns a private temporary file only after size, digest,
// manifest and current authorization have passed. Caller closes and removes it.
func (c *ApplicationReleaseClient) DownloadVerified(ctx context.Context, raw []byte) (*os.File, error) {
	m, e := c.manifest(raw)
	if e != nil {
		return nil, e
	}
	if e = c.Authorize(ctx, raw); e != nil {
		return nil, e
	}
	res, e := c.request(ctx, "download", raw, "application/octet-stream")
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	f, e := os.CreateTemp("", "skell-app-*.zip")
	if e != nil {
		return nil, e
	}
	keep := false
	defer func() {
		if !keep {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(res.Body, m.Size+1))
	if e != nil || n != m.Size || !bytes.Equal(h.Sum(nil), m.Digest[:]) {
		return nil, errors.New("application package integrity mismatch")
	}
	if e = f.Sync(); e != nil {
		return nil, e
	}
	if e = c.Authorize(ctx, raw); e != nil {
		return nil, e
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return nil, e
	}
	keep = true
	return f, nil
}
