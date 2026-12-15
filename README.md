# SkellyHub v0.12 — genuine Quick4 plugin artwork integration

**Confirmed in code:** New Windows installs default to `C:\Program Files\Common Files\VST3`, the FL Studio documented system VST3 folder. System installation may require administrator privileges. Settings permits switching to the VST3 per-user folder for development, with a clear caveat that FL Studio may not detect that alternative. Existing Hub-managed installations continue to update/uninstall from their recorded location, rather than being silently relocated.

**Package hardening:** Reject Windows reserved DOS filenames, trailing dots/spaces, and otherwise invalid Windows ZIP path segments before extraction. Existing SHA-256 validation, transactional rollback, bounded jobs, local diagnostics, neon-green radar UI, and compact sizing are retained.

**Still unverified:** Running SkellyHub on an actual Windows PC, UAC elevation, FL Studio scans and loading a real VST3, production account service, CPU/RAM measurements in Edge, signed installer.

---

# SKELLY HUB — plugin manager, Windows EXE, release hosting, and licensing

**Status: functional developer preview (v0.12.0), not a commercial release.**

A customer-facing Windows desktop hub and a separately hosted license/release server for Skelly VST3 plugins. This is built to let you eventually sell paid plugins, offer free plugins, issue 14-day trials (or another owner-configured length), distribute updates, and manage activated devices from one place.

The project starts with **23 named Skelly projects**, but intentionally publishes **zero fake plugin builds** and configures **zero guessed prices**. You decide which are free/paid and which verified ZIPs to publish. SkellyMotion and FLP tools appear in the catalog, but the initial auto-installer supports **VST3 bundles only**; executable app/tool installers are a later milestone.


## New in SkellyHub 0.10 — RC hardening and diagnostics

- **Transactional uninstall:** moves a managed plugin to a same-volume temporary backup, saves removal of the receipt, and restores the original plugin if that save fails. Rejects invalid/missing paths rather than silently deleting another directory. No new dependencies.
- **Operation safety:** an uninstall now blocks new installs, other uninstalls and the Hub's explicit shutdown action until finished.
- **On-demand health check:** Settings → Maintenance & privacy → **Run health check** shows uptime, Go heap, goroutine count, installed count, and whether a recorded plugin is missing. No background polling, CPU sampling, or personal account information is added.
- **Windows test kit:** `scripts/Measure-SkellyHub.ps1` profiles only the headless Go backend on a real Windows system, with a documented checklist for separate Edge/UI and FL Studio testing. The Linux environment cannot establish real Windows CPU usage.
- **Verification:** Go unit/race, rollback/error-injection tests, end-to-end account→trial→install→uninstall simulation, Chromium UI checks, and unsigned Windows x64 cross-compile. Actual Windows GUI and FL Studio tests remain open.
- **Preserved identity:** user's supplied skull/radar, compact 85% scale, black/neon green, white text, warm warnings, reduced motion, and approved welcome tagline.

## New in Skelly Hub 0.9 (release safety and interaction polish)

- **Safe installs if receipt saving fails:** managed updates now retain the previous VST3 bundle until local installation records are written. If the receipt commit fails, the prior bundle is restored; failed first-time installs leave no untracked plugin behind.
- **Safer archive validation:** ZIPs with case-insensitive duplicate file entries are rejected before extraction, avoiding ambiguous Windows filenames.
- **Prevent interrupted installations:** the Hub rejects its own explicit Close Hub action while an installation job is queued/running. The interface explains why and reopens installation progress. Closing the browser window does not cancel an ongoing install; the local service already remains active while jobs run.
- **Recovery from malformed settings:** unparseable settings files are backed up under the Hub data directory before defaults are regenerated. A persistent amber recovery notice directs the user to review the server connection and installed-plugin records. No plugin files are deleted by this recovery.
- **Smoother catalog refresh:** focus and caret position in Discover search survive a UI repaint; otherwise an asynchronous catalog refresh could interrupt typing.
- **Preserved established identity:** the supplied neon radar/skull assets, dark + neon green palette, white text, red/amber warning colors, 85% default compact layout and low-power/reduced-motion behavior remain unchanged.
- **Verification:** Go/race checks, 11 license-server tests, end-to-end account/trial/install/uninstall simulation, browser UI smoke including the recovery warning and focus preservation, and unsigned Windows x64 cross-build. A Windows/FL Studio test and real CPU benchmarking still need to happen before production release.

## New in Skelly Hub 0.8 (living radar identity)

- **Original user reference assets:** the supplied circular neon-green radar image is displayed in the main Home hero; the center skull is extracted from that source for the navigation brand, welcome mark, and secondary Home banner.
- **Lightweight ambient motion:** slow ring rotation, subtle core pulse, and calm online indicators use CSS transforms/shadows only. No JavaScript animation loops, no added dependencies, and no fake audio-reactivity.
- **Motion controls:** all new motion pauses when the window is hidden and stops entirely when low-power mode or operating-system reduced-motion is enabled.
- **Still compact:** preserves 85% UI scaling, black backgrounds, white text, and distinct red/amber status colors.

## New in Skelly Hub 0.7 (black/neon-green final UI pass)

- Made near-black and neon green the **default** look across the sidebar, Home, Discover, settings, plugin cards, dialogs and first-run welcome. White headings/body text remain white; warm amber preview warnings, red errors/destructive actions, and category-specific app/tool accents are retained rather than recolored green.
- Refined card contrast, button hierarchy, hover/focus states and welcome lighting without adding graphics libraries, network fonts, or continuously animated effects. Kept the 15%-smaller default window density and both existing display toggles.
- Fixed the **regular sign-in dialog** (not just the welcome sign-in form) so the 12-character password rule is correctly applied only to **registration**. Existing accounts are not rejected by a client-side registration constraint.
- Kept keyboard Tab/Shift+Tab focus inside open dialogs, and disabled global search shortcuts while a dialog is active. Escape dismisses dialogs and restores focus to the initiating control.
- Expanded browser tests for default palette, preserving semantic red/amber tokens, login validation and dialog keyboard containment, alongside the catalog, install, first-run welcome and compact/mobile regressions.
- Development preview remains unsigned and cross-built: actual CPU consumption, Windows startup and FL Studio plugin scanning still require a Windows test. The design update does not change published product availability.

## New in Skelly Hub 0.6 (cleaner branding + interaction polish)

- Removed decorative **Windows · VST3** labels from the welcome footer, top bar, and Home workspace summary. The welcome footer now shows only **Preview catalog** (or the connected release status); the top bar instead shows **Preview library** or **Releases connected**. Real VST3 installation information remains in Settings and Help, because it is still needed to configure FL Studio.
- Refined welcome-card contrast, outline hierarchy, button/focus states and subtitle legibility. Retained the approved centered layout, skull, black/neon-green treatment and tagline **“Your plugin universe.”** No new image downloads or continuous animation loops.
- Fixed Discover favorite interactions to update the affected card in place rather than repaint the entire result grid. This preserves keyboard focus and reduces DOM/paint work. Saved-only filtering still updates the results correctly.
- The sign-in form no longer imposes the **new account** password-length constraint on existing users. Registration still requires at least 12 characters.
- Added browser checks to catch unwanted platform labels, ensure sign-in/registration constraints are correct, and verify keyboard focus stays on the favorite button. Retained 15%-smaller default UI, low-power mode, login/offline flow, license backend, and VST3 install pipeline.
- Release remains an **unsigned cross-built Windows x64 EXE**; real Windows performance and FL Studio scanning require user testing. This update does not publish plugin releases or live pricing.

## New in Skelly Hub 0.5 (hybrid startup / welcome screen)

- **Your plugin universe:** a centered Skelly-branded welcome screen with a local blurred plugin-inspired backdrop, skull mark, and the tagline **“Your plugin universe.”** The background uses only static CSS artwork; it does not download external media or run a graphics animation loop.
- **Three real actions:** **Sign in** opens an inline account form using the existing authenticated server endpoints (or explains how to configure the server); **Continue offline** immediately opens the local catalog without requiring an account; **Settings** goes directly to the existing settings page, including server configuration.
- **First launch, not a login wall:** v0.5 shows the welcome once for new and upgrading local profiles. After entering the Hub, future launches go straight to Home by default. Settings → Performance & display → **Show welcome on startup** makes it appear every time, and **Preview welcome screen** opens it on demand. Preferences save in the existing local settings file; accounts and licenses are unaffected.
- **Responsive and accessible:** centered compact design fits the 1088×723 window and narrow layouts. Supports keyboard focus containment, Escape navigation, OS reduced-motion preferences, and the existing low-power mode. The main interface is inert while the welcome is open.
- **Faster offline entry:** seeds the bundled preview catalog immediately before optional remote catalog checks. Offline navigation isn't blocked by slow or unreachable release servers. The catalog, installation pipeline, automation IDs, and license backend remain unchanged.
- **Verified:** added Go persistence tests for first-launch/recurring welcome options, Chromium UI tests for offline continuation, server setup, login, layout and keyboard navigation. No real credentials are included and the EXE is unsigned.

## New in Skelly Hub 0.4 (15% compact UI + responsiveness)

- **15% smaller by default:** when launched through Microsoft Edge app mode, Hub requests a `1088 × 723` initial window (85% of the 1280 × 850 design reference); earlier builds left this unspecified. Windows/Edge may restore a previously saved window size, and browser fallback uses the browser's normal size.
- **85% interface density:** the desktop interface uses layout-aware CSS zoom, keeping pointer hitboxes and modal centering correct. For screens narrower than 821px, the responsive layout uses normal sizing to keep touch controls accessible.
- **Compact / full-size control:** Settings → Performance & display switches between 85% and 100% sizes. Both this choice and low-power mode persist in the existing local settings file; preferences can be changed independently and bad values are rejected.
- **Better dense layouts:** the new default-sized window displays four Home status cards and four spotlight items per row, plus three-column Discover product grids, while maintaining no horizontal scrolling.
- **Reduced search rendering:** the Discover search results rebuild after a brief 90ms debounce rather than on each keystroke; filtered search, favorites, keyboard shortcuts and UI interactions remain available.
- **Regression checks:** added Go tests for upgrade defaults, independently saved display settings and Windows launcher flags; expanded Chromium smoke tests to the 1088×723 layout, 85%/100% toggle, overflow and mobile navigation.
- **Build:** a portable unsigned Windows x64 `SkellyHub.exe` and source package are supplied. Actual runtime, window behavior and FL Studio scanning must still be validated on a Windows machine.

The v0.4 update keeps the existing server API and installer/license model. No fake releases, purchase prices, credentials or signed installers have been added.

## New in Skelly Hub 0.3 (performance + polish)

- **Refined Home:** a compact Workspace Status strip, cleaner surfaces, higher-contrast focus states, and a calmer hardware-inspired dark/neon-green finish. All navigation and release honesty are preserved.
- **Low-power display mode:** Settings → Performance & display turns off ambient animation and costly blur/transition effects, with the preference preserved between app launches. Animations also pause when the window is hidden, and OS reduced-motion preferences are respected.
- **Less background work:** local keepalive requests now occur once per minute rather than every 20 seconds; install-progress checks cannot overlap, back off after transient failures, and slow down when minimized; downloads update progress only on actual percentage changes; the installer no longer hashes the same ZIP twice.
- **Faster network failure recovery:** catalog/account/license requests use a 12-second timeout independent of large plugin downloads, while verified catalogs are cached for 45 seconds. Manual Refresh forces a fresh check; install authorization still fetches live release data.
- **New installation activity:** My plugins shows recent installation results for the current Hub session. Active installations are reconnected when the UI refreshes. Concurrent installations from multiple tabs are blocked server-side to prevent conflicts.
- **FL Studio path integration:** Settings displays the exact managed VST3 install folder and offers **Open plugin folder** and **Copy folder path** buttons. Add this folder to FL Studio → Options → Manage plugins if it is not already scanned.
- **Stability fixes:** reduced unnecessary Discover redraws when saving items, prevented duplicate form submissions, capped on-screen toasts, recovered invalid device-ID config safely, bounded completed-job history, and added Go tests for cache, preferences, and job safety.
- Built and verified a new **unsigned Windows x64** portable `SkellyHub.exe` with the version number `0.3.0`. The Windows GUI, FL Studio scanning and commercial deployment must still be checked on a real Windows machine.

The version 0.3 preview is compatible with 0.2 settings and the existing hosted server protocol. It does not publish or invent releases, allow arbitrary folder installation, or add app/EXE installers. **No products in the offline preview are installable until real verified releases are published.**

## New in Skelly Hub 0.2

- **Home** now welcomes customers with quick destinations and highlighted Skelly projects rather than placing 23 unreleased products in front of them. The brand's neon-green skull orb is CSS/vector, with reduced-motion support.
- **Discover** has live search (`/` or `Ctrl+K`), category/availability/saved filters, and sort options. Each product has a detail dialog with a truthful release/licensing label. The **Save for later** heart persists per Windows user in Hub's settings file, including across restarts.
- **My plugins** distinguishes a live update check from an offline/unverified state. An installation continues to be monitored if you close its progress dialog; use the top-bar installation indicator to reopen progress.
- **Help Center** explains VST3 installation, trial starts, app-download limitations, and error recovery. **Copy diagnostics** exposes only version/platform/configured/account-state flags and installed slugs/versions, not tokens, passwords, email, local paths, or device IDs.
- Phone-sized layouts show all six navigation sections without hidden sideways navigation.

The seeded 23 products remain **previews**, not verified public downloads. This update does not bundle any finished VST3 binaries or create a live paid store. See `docs/PLUGIN_ONBOARDING.md` for the exact information needed when your finished products are ready.

## Download and run the Windows preview

- `SkellyHub.exe` in this folder is an **actual 64-bit Windows GUI executable** built with Go, embedded HTML/CSS/JS, and no Python requirement on the customer's computer. File size is roughly 6 MB.
- Double-click the EXE. If Microsoft Edge is installed, it requests a dedicated **1088 × 723 app-style window** without the usual address/tab chrome. On systems without Edge, it falls back to the default browser. Its loopback server listens on a random `127.0.0.1` port and requires a random local request token for state-changing calls.
- The app has Home, Discover, My plugins, Licenses, Help Center, and Settings. It starts in **offline preview**, because no payment/license server has been configured or deployed.
- The EXE is **unsigned**, so Windows SmartScreen may flag it. Do not market this as a signed/reputation-established production download.

To make a traditional install wizard with Start Menu shortcuts, push the source folder into its own GitHub repo and run `.github/workflows/build-windows.yml`. The workflow builds `dist/SkellyHub.exe` and attempts `dist/SkellyHubSetup.exe` via Inno Setup. **That setup installer was not built or tested in this Linux environment.**

## What works today

| Feature | Status |
|---|---|
| Customer catalog (23 project names), filter/search, saved items, product profiles | Implemented; offline seed + live API. Saved products persist locally. |
| VST3 plugin download and install | Implemented with SHA-256 check, ZIP path validation and staging |
| Updates and rollback for managed VST3 bundles | Implemented; close DAW during updates |
| Uninstall tracked VST3 bundles | Implemented, guarded against untracked/other product paths |
| Free plugin downloads | Server endpoint + Windows client implemented |
| Paid account sessions and entitlements | Server implemented; Windows DPAPI stores client session |
| Free trials (owner-set number of days) | Implemented server-side; starts only on user request |
| One-time paid licensing via Stripe Checkout | Checkout endpoint and verified webhook implemented; **no Stripe keys configured** |
| One-time redeemable license keys | Owner CLI + authenticated customer redemption implemented |
| Ed25519 signed license grants | Implemented server-side; JUCE verifier example included |
| Two activation slots per product/account | Server enforcement + local activation/deactivation implemented |
| Public web landing page for Hub downloads | Implemented; installer not published by default |
| License enforcement in your existing VST3s | **Not integrated — required before paid launch** |
| Production deployments, live payment tests, email verification | **Not completed** |
| App/tool EXE installation (SkellyMotion, FLP Modifier) | **Not supported yet** |
| Public code signing and clean Windows runtime test | **Not done locally; CI workflow provided** |

## Run the license server locally (owner/developer)

From the project root (Python 3.11+):

```bash
python -m pip install -r server/requirements.txt pytest
python -m server.cli init
python -m uvicorn server.main:app --host 127.0.0.1 --port 8765
```

In the Windows app, open **Settings** and enter `http://127.0.0.1:8765` (development only; the server and app must be running on the **same** computer for localhost to work). Remote servers require HTTPS. From there you can register, sign in, and see the live catalog, but installs remain disabled until you publish actual releases and choose license tiers.

The local server creates a persistent SQLite DB, release storage, and a **private Ed25519 seed** under `./instance`. Never distribute that directory, its database, the private signing seed, or live Stripe credentials with your customer EXE. Back up the server data/key off-machine.

## Make a free plugin available

First, build and host-test your plugin. Place one complete `.vst3` bundle in a ZIP. From the server machine, with the **same** `SKELLY_DATA_DIR` used by the running API:

```bash
python -m server.cli product-set skelly-eq --tier free
python -m server.cli release-add skelly-eq 1.0.0 /your/path/SkellyEQ-v1.0.0.zip
```

Skelly Hub now displays Install for that verified release. The free download does not require a customer account.

## Sell a plugin with a trial

Create the correct one-time Price in your Stripe account; do not invent a price. Set the product's tier, optional trial length and price shown on the storefront:

```bash
python -m server.cli product-set skelly-deesser --tier paid --trial-days 14 --stripe-price-id price_FROM_STRIPE --display-price '$29.00'
python -m server.cli release-add skelly-deesser 1.0.0 /your/path/SkellyDeEsser-v1.0.0.zip
```

Then configure `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`, and `SKELLY_CHECKOUT_BASE` on the license server. Register Stripe's event endpoint as `https://YOUR_DOMAIN/v1/stripe/webhook`. At minimum subscribe to `checkout.session.completed`, `checkout.session.async_payment_succeeded`, `charge.refunded`, and `charge.dispute.created`. The server checks the Stripe signature, exact configured Price ID, payment status, replayed events and refund status before granting or revoking entitlements.

Trial starts require a registered/signed-in user but no payment method. **Trials are not anti-abuse hardened:** email verification and more rigorous device/trial abuse controls are pre-launch work.

## Redeem keys sold elsewhere

```bash
python -m server.cli key-mint skelly-deesser --count 10
```

Each one-time key prints **once**. Deliver it to the customer securely. They sign in to Hub → Licenses → Redeem. The DB stores only a hash of each key. Treat minted codes like saleable inventory.

## Host the storefront and plugin files on your VPS

The included `Dockerfile`, `docker-compose.yml`, `.env.example`, and `Caddyfile` are a deployment *starting point* for a single VPS with persistent storage. Docker and TLS deployment have not been run here.

1. Point the DNS A/AAAA record for your chosen subdomain (e.g. `hub.skellyr.uno`) to the VPS.
2. Copy `.env.example` to `.env`, set the domain and real Stripe keys **on the VPS only**. Never commit `.env`.
3. Run `docker compose up -d --build`. Caddy can obtain HTTPS certificates when DNS/firewall are correct.
4. Back up the named `hub_data` volume and signing key. To publish, execute `docker compose exec hub-api python -m server.cli ...` from the service, or run the CLI with the *same* data volume.
5. From a verified release workflow, upload your signed **SkellyHubSetup.exe** to the VPS and publish the public installer:
   ```bash
   python -m server.cli hub-publish 1.0.0 /path/to/SkellyHubSetup.exe --setup
   ```
6. Check `https://YOUR_DOMAIN/` for the public storefront and `/download-hub` for the installer. Configure that HTTPS URL in Hub → Settings, or set a default URL when building your distribution.

There are **no real release packages, prices, Stripe credentials, live domains or published customer installer** included in this source distribution. A publicly exposed password service needs a security review, account verification/reset, payment reconciliation, monitoring, rate-limited infrastructure, customer support, privacy/terms/refund pages, and backup/restore testing before launch.

## Plugin license verification is NOT optional for paid sales

Your current Skelly plugins do not automatically know about Hub. The Hub writes signed grants to `%APPDATA%\Skelly\Licenses\<slug>.license` and a device-slot ID to `%APPDATA%\Skelly\device_id`. **Each paid VST3 needs license verification integrated into its own JUCE engine**, outside the audio thread. A C++ OpenSSL/Ed25519 reference is under `integrations/juce/`; the public key comes from:

```bash
python -m server.cli public-key
```

Only ship the public key in plugins. A signed perpetual paid grant **cannot be revoked immediately while the machine is offline**, and a random device ID can be copied. For strong commercial enforcement, add tested refresh/grace rules and tighter machine binding. Trial expiration depends on UTC reported by the client OS in the sample verifier; further clock-rollback protection is needed for anti-abuse.

## Tests performed in this build

- `python -m pytest -q server/tests`: **11 passing** (account, free/paid/trial permissions, two devices, key redemption, signature verification, payment/refund/webhook replay, website and setup publish endpoint, ZIP validation).
- `cd hub && go test ./...`: **passing** (ZIP install/update/uninstall, hash mismatch, path traversal, malicious file rejection, URL validation, favorites persistence, display-scale persistence, first-launch welcome preferences and diagnostic privacy).
- `python tests/integration_smoke.py`: **passing** end-to-end with synthetic test ZIPs (server → registration/login → trial → paid ZIP → license → install, free ZIP → uninstall).
- `node --check hub/ui/app.js`: **passing**. Chromium UI rendering with mocked local API: **23 cards; home, saved items, search, filters, details and help tested; 85% compact window, full-size toggle, first-run welcome, sign-in/continue/settings navigation, no JavaScript errors or mobile overflow**.
- `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w -H=windowsgui'`: produced a genuine Windows PE32+ x64 GUI executable.
- **Not tested:** running EXE in Windows/Edge, Inno Setup installer compile, real FL Studio host scans, Stripe live or test-mode Checkout calls, live Caddy/VPS deploy, actual plugin-internal C++ license verifier, antivirus/code signing.

## Folder map

- `SkellyHub.exe`: ready-to-download unsigned portable Windows x64 preview.
- `hub/`: Go native executable, embedded customer UI, local account/storage and VST3 install engine.
- `server/`: FastAPI license backend, public catalog/storefront, private plugin release files and owner CLI.
- `installer/`: Inno Setup script and original Skelly icon.
- `.github/workflows/build-windows.yml`: Windows tests and unsigned EXE/setup build artifacts.
- `Dockerfile`, `docker-compose.yml`, `Caddyfile`: server deployment starter.
- `integrations/juce/`: plugin-side license verification example and integration guidance.
- `docs/RELEASE_WORKFLOW.md`: publishing process and launch caveats.
- `tests/integration_smoke.py`: disposable fixture-based integration exercise.
- `screenshot_welcome.png`, `screenshot_welcome_mobile.png`: actual v0.6 welcome screen renders. `screenshot_desktop.png`, `screenshot_mobile.png`: UI render checks (mocked offline catalog; not screenshots from Windows).

---

**Build-state honesty:** A valid portable `.exe` and functional local tests are not equivalent to a paid-ready, code-signed, deployed plugin business. The project is intentionally conservative about unverified binaries and licensing claims.

### Preconfigure the customer installer with your public domain

After the API is actually deployed, set the GitHub repository Actions variable `SKELLY_PUBLIC_API_URL` to your HTTPS API root (for example `https://hub.skellyr.uno`) before triggering the Windows workflow. It embeds the server address at build time so buyers do not need to paste a URL into Settings. **The bundled preview EXE deliberately has no hard-coded live domain.**


## v0.12: Native Quick4 plugin previews

This version adds a **local-only verified Quick4 artwork bridge** that shows the actual plugin editor where captures exist. See `docs/QUICK4_HUB_ARTWORK.md`. It checks provenance before serving PNGs, lazy-loads images in product cards, exposes source SHAs in details, and adds a **Rescan Quick4 screenshots** control in Settings. The app does not run build tools in the background. Missing/unverified captures retain original icons. Supported initial mappings: Master, Mini, Flang, Silence, DeEsser, Preset and Fan. Added Preset, Flang and Spacer to the preview catalog without claiming any release. All other v0.11 install rules and safety protections remain in place.

## Shared licensing migration — v0.12.1 development candidate
The recovered legacy API is retained for compatibility and synthetic tests only, not as a second production authority. See [migration and verification handoff](docs/SHARED_LICENSE_MIGRATION.md). The installer supports independently pinned SKREL1 publisher manifests; native passkey pairing and new activation transport remain outstanding. Do not deploy this candidate as a production customer service.
