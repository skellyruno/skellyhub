# Adding a finished product to Skelly Hub

Skelly Hub can list products **before** release, but it must not suggest that a plugin has shipped until a real package is published.

## What to prepare for each plugin

1. A tested Windows x64 **VST3 directory bundle** (`YourPlugin.vst3`), compressed in a ZIP with the `.vst3` directory at its root. Do not add executables or unrelated files to the ZIP.
2. The plugin's stable product slug, display name, short description, target version, Windows DAW/host test results, and expected install behavior.
3. Choose **free** or **paid**. For paid: an actual Stripe one-time Price ID and a real display price (do not create placeholder prices); decide if a trial is allowed and the trial length in days.
4. For paid plugins: integrate and test the `integrations/juce/` Ed25519 grant verifier in the VST3. The Hub's license UI alone does **not** protect an unmodified plugin.
5. Provide a truthful release test matrix: VST3 binary inspection, clean Windows machine test, FL Studio open/close and project reload, latency/automation/presets, Windows Defender/SmartScreen, CPU/stability, rollback/update, and trial expiry/revocation.
6. Only then add the verified ZIP to the server and publish through `python -m server.cli release-add <slug> <version> <zip>`, with the matching license tier set via `product-set`.

Existing items in `hub/ui/catalog.json` remain preview entries when no signed-off release is available. The catalog can grow without repackaging the Hub; once connected to the publisher's live API, the app retrieves product metadata and release state from the server.

## Suggested launch sequence

- **Internal:** Test VST3 archives with the standalone install engine and Windows DAW host.
- **Preview:** Publish an internal/test catalog to a private server, without taking real payments.
- **Beta:** Test account recovery, activation, refunds, license expiry, and customer support flows.
- **Public:** Require sign-off on code signing, installer creation, plugin license integration, privacy/refund terms, and real support contact.

SkellyMotion and FLP Modifier are **desktop apps/tools**. This Hub version displays them but does not download/install their EXE packages. Do not label them installable through Hub until app delivery and update security are implemented and tested separately.
