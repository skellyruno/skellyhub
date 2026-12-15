# SkellyHub v0.11 — Windows release-candidate validation

> Developer preview. Do not distribute as a signed or production-ready installer until these checks pass on a real Windows computer.

## A. Startup and navigation

1. Close any previous SkellyHub process in Task Manager before running the new `SkellyHub.exe`.
2. Launch the EXE and confirm the 85%-scale app-style window opens, and the Home radar/skull load.
3. Open Home, Discover, My plugins, Licenses, Help Center, and Settings; confirm nothing flashes or jumps unexpectedly.
4. Try resizing from the default 1088×723 to a narrow window, using keyboard Tab / Shift+Tab / Escape, and opening the welcome screen.
5. Confirm welcome screen can be skipped offline and that startup preference persists after relaunch.
6. Settings → **Run health check** should report a healthy local session with an uptime and nonnegative Go heap value. This reports Go memory only and does not measure Edge/browser overhead.

## B. CPU and RAM — separate the two processes

- Run `powershell -ExecutionPolicy Bypass -File .\scripts\Measure-SkellyHub.ps1 -ExePath .\SkellyHub.exe` from the unpacked full package folder. It writes `SkellyHub_Windows_Backend_Profile.json` with a 15-second idle-backend CPU sample and working-set values. It does **not** measure the Edge window.
- Open Task Manager → Details while the normal graphical Hub runs. Record both **SkellyHub.exe** and the Edge window's process usage for 60 seconds on Home, Discover, and Settings.
- Compare with Settings → **Low-power display mode** enabled. Motion should stop and no ongoing resource spike should occur.
- Test a cold launch and a warm relaunch. Note startup delay, responsiveness, and memory after each.

## C. Plugin install and removal in FL Studio

1. Use only a verified, publisher-controlled test release. Do not manually convert a random ZIP into an installable release.
2. In Hub → Settings, choose **System VST3 · FL Studio compatible** (recommended). Windows system installations can require running Hub as Administrator. Do **not** rely on adding a custom VST3 path: FL Studio documents fixed VST3 scan locations.
3. If you have plugins installed from v0.10 or earlier in the per-user development directory, note that SkellyHub tracks those receipts at the **original** path for updates/uninstalls. Changing the preference only affects fresh installs; it does not relocate a plugin in an existing FL Studio project.
4. Open FL Studio → Options → Manage plugins → Find installed plugins, then attempt to load the installed VST3.
3. Close FL Studio before updating or uninstalling the test plugin; restart or rescan after a successful operation.
4. Update to a newer release and confirm the new version loads without crashing or creating a duplicate plugin entry.
5. Uninstall the test plugin through My plugins, then verify the managed bundle is removed and no unrelated plugins have changed.
6. Test a blocked update while FL Studio is holding the bundle open. Confirm Hub reports an error rather than silently removing the plugin.
7. Try **Close hub** while an installation is active; it must refuse to interrupt it.

## D. Distribution blockers

- Installer setup and Windows signing are still outstanding.
- Production license-server deployment, payment webhooks, download integrity, and real published releases must be verified independently.
- Real Windows/Edge behavior and FL Studio rescanning have not been tested in the Linux cross-build environment.
- If tests reveal any failed update/uninstall, send the error text and **Copy diagnostics** output (redact anything you do not want to share). This report intentionally omits account email, tokens, paths, and device IDs.

### Reference documentation for Windows VST3 paths
- FL Studio: https://www.image-line.com/fl-studio-learning-content/fl-studio-online-manual/html/basics_externalplugins.htm
- VST3 developer portal: https://steinbergmedia.github.io/vst3_dev_portal/pages/Technical%2BDocumentation/Locations%2BFormat/Plugin%2BLocations.html
