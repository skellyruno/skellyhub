package core

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
)

const ReleaseHeaderSize = 71
const MaxSignedPackageSize = 512 * 1024 * 1024
const WindowsX64VST3 = 1
const WindowsX64Application = 2
const WindowsX64Hub = 3

type ReleaseManifest struct {
	KeyID    uint32
	Product  [16]byte
	Digest   [32]byte
	Size     int64
	Platform byte
	Version  string
	ObjectID string
}

func nonzero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return true
		}
	}
	return false
}
func releaseIdentifier(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, x := range b {
		if !(x >= 'a' && x <= 'z' || x >= 'A' && x <= 'Z' || x >= '0' && x <= '9' || x == '.' || x == '-' || x == '_') {
			return false
		}
	}
	return true
}

// VerifyReleaseManifest follows SkellCore SKREL1, with separately pinned
// publisher keys. Do not source trusted keys from the release server.
func VerifyReleaseManifest(raw []byte, keys map[uint32]ed25519.PublicKey) (ReleaseManifest, error) {
 return VerifyReleaseManifestForPlatform(raw,keys,WindowsX64VST3)
}

// The expected package kind is supplied by trusted local product policy,
// not read from the untrusted manifest. Existing plugin paths remain VST3-only.
func VerifyReleaseManifestForPlatform(raw []byte, keys map[uint32]ed25519.PublicKey,expected byte) (ReleaseManifest,error) {
	var m ReleaseManifest
	bad := errors.New("invalid or untrusted release manifest")
	if len(raw) < ReleaseHeaderSize+2+64 || len(raw) > ReleaseHeaderSize+64+128+64 || string(raw[:8]) != "SKREL1\x00\x00" {
		return m, bad
	}
	k := binary.BigEndian.Uint32(raw[8:12])
	n := binary.BigEndian.Uint64(raw[60:68])
	platform, vl, ol := raw[68], int(raw[69]), int(raw[70])
	if k == 0 || n == 0 || n > MaxSignedPackageSize || (expected!=WindowsX64VST3&&expected!=WindowsX64Application&&expected!=WindowsX64Hub) || platform != expected || vl < 1 || vl > 64 || ol < 1 || ol > 128 || len(raw) != ReleaseHeaderSize+vl+ol+64 {
		return m, bad
	}
	v, o := raw[ReleaseHeaderSize:ReleaseHeaderSize+vl], raw[ReleaseHeaderSize+vl:len(raw)-64]
	key := keys[k]
	if !nonzero(raw[12:28]) || !nonzero(raw[28:60]) || !releaseIdentifier(v) || !releaseIdentifier(o) || len(key) != ed25519.PublicKeySize || !nonzero(key) || !ed25519.Verify(key, raw[:len(raw)-64], raw[len(raw)-64:]) {
		return m, bad
	}
	m.KeyID = k
	copy(m.Product[:], raw[12:28])
	copy(m.Digest[:], raw[28:60])
	m.Size = int64(n)
	m.Platform = platform
	m.Version = string(v)
	m.ObjectID = string(o)
	return m, nil
}

func (m ReleaseManifest) VerifyReader(r io.Reader) error {
	if m.Size <= 0 || m.Size > MaxSignedPackageSize || !nonzero(m.Digest[:]) {
		return errors.New("invalid release size or digest")
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(r, m.Size+1))
	if err != nil {
		return err
	}
	var digest [32]byte
	copy(digest[:], h.Sum(nil))
	if n != m.Size || digest != m.Digest {
		return errors.New("release package integrity mismatch")
	}
	return nil
}
