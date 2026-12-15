package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"skellyhub/core"
	"strconv"
	"strings"
)

// Public trust configuration embedded at build time by an authorized release
// pipeline. No private key, no trust-on-first-use, no server-provided keys.
// Empty configuration preserves the legacy v0.12 development protocol only.
var releaseTrustKeyID string
var releaseTrustKeyHex string
var releaseProductMapJSON string

func verifyTrustedRelease(slug string, release Release) error {
	return verifyReleaseWithTrust(slug, release, releaseTrustKeyID, releaseTrustKeyHex, releaseProductMapJSON)
}

func verifyReleaseWithTrust(slug string, release Release, keyID, keyHex, mapping string) error {
	if keyID == "" && keyHex == "" && mapping == "" {
		if release.Manifest != "" {
			return errors.New("Signed release received without independently pinned release trust")
		}
		return nil // preserved legacy development path; never a production approval
	}
	k, err := strconv.ParseUint(keyID, 10, 32)
	if err != nil || k == 0 {
		return errors.New("Invalid embedded release trust key ID")
	}
	key, err := hex.DecodeString(keyHex)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return errors.New("Invalid embedded release trust key")
	}
	var products map[string]string
	if err = json.Unmarshal([]byte(mapping), &products); err != nil || len(products) == 0 {
		return errors.New("Invalid embedded product mapping")
	}
	expected, err := hex.DecodeString(products[slug])
	if err != nil || len(expected) != 16 {
		return errors.New("No independently pinned product identity")
	}
	if release.Manifest == "" {
		return errors.New("Unsigned release rejected by pinned trust policy")
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(release.Manifest)
	if err != nil {
		return errors.New("Invalid signed release encoding")
	}
	m, err := core.VerifyReleaseManifest(raw, map[uint32]ed25519.PublicKey{uint32(k): key})
	if err != nil {
		return err
	}
	if hex.EncodeToString(m.Product[:]) != hex.EncodeToString(expected) || m.Version != release.Version || m.Size != release.Size || !strings.EqualFold(hex.EncodeToString(m.Digest[:]), release.SHA) {
		return errors.New("Signed release does not match pinned product and catalog metadata")
	}
	return nil
}
