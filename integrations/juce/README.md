# Licensing inside your JUCE/VST3 plugins

This is a **reference integration**, not a compiled/installed patch to SkellyTune mini or any other existing plugin.

1. Publish and preserve the license server signing key. On your **server**, run `python -m server.cli public-key`. Copy **only the public key** to your plugin build settings. The private seed must never be embedded in a VST3 or the desktop hub.
2. Install OpenSSL's crypto library for your C++ build (for example via vcpkg) and link `OpenSSL::Crypto` along with `juce::juce_core`.
3. Include `SkellyLicenseVerifier.h` and call `skelly::licensing::verifyFile("skelly-deesser", PUBLIC_KEY_BASE64)` **outside your audio thread** when the plugin initializes or when the state changes. Cache the resulting authorization in an atomic flag; never open files, parse JSON or call crypto primitives in `processBlock`.
4. For a paid plugin with no valid license, give the user a non-disruptive demo/bypass behavior. Make sure free editions do not accidentally become license-gated.
5. Test valid paid, valid trial, expired trial, wrong product, wrong machine slot, modified signature and missing file in actual host DAWs.

The hub writes signed grant files to `%APPDATA%\Skelly\Licenses\<product-slug>.license` and a random device-slot identifier to `%APPDATA%\Skelly\device_id`. The signed payload includes `product_id`, `user_id`, `device_id`, `plan`, `issued_at`, `expires_at`, `nonce`, and `entitlement_id`.

**Protection limitations:** The device-slot identifier and grants can be copied. The demo verifier checks UTC from the local OS; a manipulated clock can affect trial enforcement. A perpetual paid grant has no expiry and therefore cannot be invalidated on a computer that remains offline. Production paid licensing needs a defined online refresh/offline grace policy, a hardened per-device binding design, abuse-resistant trials and tested plugin integrations before you claim strong license enforcement. Consider watermark/demo mechanisms that don't affect paid users' audio unexpectedly.

If the server signing key is lost, old license grants cannot be refreshed in a compatible way without planned key rotation. Back it up securely with an operator recovery procedure.
