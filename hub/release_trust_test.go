package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestPinnedReleasePolicy(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("fixture")
	digest := sha256.Sum256(data)
	raw := make([]byte, 71)
	copy(raw, "SKREL1\x00\x00")
	binary.BigEndian.PutUint32(raw[8:12], 8)
	raw[12] = 1
	copy(raw[28:60], digest[:])
	binary.BigEndian.PutUint64(raw[60:68], uint64(len(data)))
	raw[68] = 1
	raw[69] = 1
	raw[70] = 1
	raw = append(raw, '1', 'o')
	raw = append(raw, ed25519.Sign(priv, raw)...)
	release := Release{Version: "1", SHA: hex.EncodeToString(digest[:]), Size: int64(len(data)), Manifest: base64.StdEncoding.EncodeToString(raw)}
	key := hex.EncodeToString(pub)
	mapping := `{"test":"01000000000000000000000000000000"}`
	if err = verifyReleaseWithTrust("test", release, "8", key, mapping); err != nil {
		t.Fatal(err)
	}
	if err = verifyReleaseWithTrust("test", release, "", "", ""); err == nil {
		t.Fatal("accepted signed release with no pinned keys")
	}
	if err = verifyReleaseWithTrust("wrong", release, "8", key, mapping); err == nil {
		t.Fatal("accepted wrong slug")
	}
	for i := range raw {
		bad := append([]byte(nil), raw...)
		bad[i] ^= 1
		r := release
		r.Manifest = base64.StdEncoding.EncodeToString(bad)
		if verifyReleaseWithTrust("test", r, "8", key, mapping) == nil {
			t.Fatalf("accepted mutation %d", i)
		}
	}
	unsigned := release
	unsigned.Manifest = ""
	if verifyReleaseWithTrust("test", unsigned, "8", key, mapping) == nil {
		t.Fatal("accepted unsigned release")
	}
	if verifyReleaseWithTrust("test", unsigned, "", "", "") != nil {
		t.Fatal("legacy QA compatibility broken")
	}
	wrong := release
	wrong.Size++
	if verifyReleaseWithTrust("test", wrong, "8", key, mapping) == nil {
		t.Fatal("accepted wrong size")
	}
	wrong = release
	wrong.Version = "2"
	if verifyReleaseWithTrust("test", wrong, "8", key, mapping) == nil {
		t.Fatal("accepted wrong version")
	}
}
