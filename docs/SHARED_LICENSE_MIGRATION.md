# v0.12.1 development candidate — integration handoff

## Provenance
Original archive SHA-256: dcb62cbc69909dbeabc670c68ff646c002e4232a128f780b4c7be3fa1ac4ce8a.
Recovered 51 source files, including the original embedded radar/skull and installer icon. Original EXE, screenshot previews, and its binary checksum list stay in the supplied archive; generated caches and test/customer data are not tracked. Recovered baseline tagged `v0.12.0-recovered`. No claims of earlier Git history.

## Changes
- Preserve original UI, catalog, preferences, receipts, and install/uninstall workflow. No artwork changes.
- Account/server changes and manual license operations serialize against installation; contended requests return 409 instead of waiting for the download. Read API origin and protected token atomically; reject all HTTP redirects. Roll back failed account-settings writes in memory; cap responses.
- Verify and extract from the same opened package, check expected bundle name against collision precheck, verify again before replacement, bound extracted entry lengths, reject DOS filename aliases, use separate staging subfolders for incoming, backup and rejected bundles.
- SKREL1 verifier uses independently pinned Ed25519 release public key and immutable slug/UUID map, verifies manifest signature, version, platform, length and digest before installation. Configure all three build-time variables `main.releaseTrustKeyID`, `main.releaseTrustKeyHex`, `main.releaseProductMapJSON` using reviewed nonsecret release metadata. No keys embedded by default. When trust is configured unsigned releases are rejected. Current legacy development mode is unchanged for compatibility and local QA; this is not production licensing. Manifest encoding is standard base64 in `release.signed_manifest`.

## Verification (local Linux)
`go test -race -count=1 ./...` passed all 34 named tests across both packages. `go vet ./...` passed. `python -m pytest -q server/tests` passed 11 tests. `python tests/integration_smoke.py` passed actual Go client and legacy API synthetic account/trial/download/install/uninstall. `node --check hub/ui/app.js` passed. `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags '-s -w -H=windowsgui'` passed. No physical Windows, TPM, actual plugin, DAW, signed provider, or new browser visual qualification. Source UI unchanged. Original prior approved captures are preserved in input archive, not new screenshots.

## Integration gates
SkellCore draft PR #56 is the shared authority candidate. Its tested desktop pairing, catalog, referral, Founder, signed delivery and legacy read-only review still require authenticated production HTTP routes. The Go installer verifies the new manifest when configured but still uses the legacy /v1 transport and old JSON activation path; do NOT deploy it for production yet. Connect desktop passkey consent, device-bound binary activation and DPAPI/CNG integration; preserve old .license files and do not auto-grant trial/refunded/revoked entitlements. Actual provider and signing vault, downgrade prevention, artifact qualification, private object storage, independent audit and Windows host tests pending. Never run both commerce authorities in production. The original server stays for recovery and QA. No customer data, actual payments, production keys or publication performed.

Candidate PR CI now exercises the original Windows build workflow, browser tests, race tests and vet; PR builds cannot embed the configured public API URL. Only explicit workflow dispatch may use that public URL. CI builds remain unsigned QA artifacts, not releases.

Original imported baseline Windows CI exposed implicit platform text decoding in the Chromium test; candidate explicitly reads UTF-8 and publishes actual browser capture artifacts. Installer version matches the v0.12.1 development candidate.

Browser inspection found stale static 0.9 labels. Welcome/footer now use the runtime version, Settings displays actual pinned/legacy/invalid trust policy, and diagnostics exposes the policy state without key material. Original styling and layout preserved. Local browser suite uses a mocked API with the actual embedded UI; no live account or DAW claim.

Actual Go + Chromium runtime capture is now a Windows CI gate. Local direct Chromium navigation returned ERR_BLOCKED_BY_ADMINISTRATOR; the local mock-API browser suite, real Go HTTP/install integration and Windows cross-build passed independently. Do not label hosted runtime test passed until CI verifies it.
