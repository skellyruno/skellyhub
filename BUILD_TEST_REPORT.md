# SkellyHub v0.12 — verification report 🩻

Environment: isolated Linux development container, Go toolchain, Chromium/Playwright; 2026-11-15.

- `go test -race ./...` (hub): PASS, including Quick4 PNG, manifest, dirty source, path traversal and provenance tests.
- `CHROMIUM_PATH=/usr/bin/chromium python tests/ui_smoke.py`: PASS for Home, Discover, Settings, responsive layouts, welcome, preference saves and Quick4-verified-image UI branch. Image payload in one positive-path UI test was a **test-only fixture**, not a plugin screenshot.
- `PYTHONPATH=. pytest -q server/tests/test_api.py`: 11 PASS.
- `python tests/integration_smoke.py`: PASS, simulated account → trial → paid download → SHA install → free download → uninstall.
- Windows cross-build `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-H windowsgui -s -w"`: PASS, PE32+ GUI x86-64 binary.
- Linux headless embedded-server smoke: PASS for `/api/boot`, `/api/quick4` (0 captures), `/ui/app.js`, `/ui/skelly-radar.png`.
- Real native plugin UI capture with Quick4: **BLOCKED in container** because the persistent Quick4 workspace, native source trees, JUCE dependencies and local compiled plugin renderers are not mounted. No screenshot is represented as a real plugin Quick4 capture in this package.
- Windows desktop app, CPU/FL Studio/plugin rescanning: **NOT TESTED** here.

Safety: No existing icons, presets, DAW states, VST3 install destination or license data were modified. No remote image URLs or UI mockups were installed.
