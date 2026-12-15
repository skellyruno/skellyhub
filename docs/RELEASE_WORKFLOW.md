# End-to-end release workflow

1. **Approve a plugin build** in your repository: CI succeeds for the exact SHA being shipped, smoke test it in FL Studio and at least one additional DAW, test clean installation/uninstallation, and confirm licensing within the plugin works. CI alone does not imply production readiness.
2. Choose `free` or `paid` for that product. For paid plugins, define its one-time Stripe product/Price ID and any free trial length. **Do not guess prices** or publish releases before this decision.
3. Make a ZIP containing **one complete `.vst3` folder or `.vst3` file**, with no README at the ZIP root, executable installers, or unrelated files. The root can be a simple wrapper directory if individual entries are still contained in the VST3 bundle.
4. On the trusted publisher/server machine, from the project root run:

   ```bash
   python -m server.cli product-set skelly-deesser --tier paid --trial-days 14 --stripe-price-id price_REPLACE_ME --display-price '$29.00'
   python -m server.cli release-add skelly-deesser 1.0.0 ./dist/SkellyDeEsser.zip
   # Free example (when a free plugin is intentionally designated):
   python -m server.cli product-set skelly-eq --tier free
   python -m server.cli release-add skelly-eq 1.0.0 ./dist/SkellyEQ.zip
   ```

5. Restart/rescan the hub (it fetches live catalog metadata); install the paid/free/trial cases on clean Windows accounts; verify the plugin's own license enforcement and expiration.
6. Build and code-sign the Hub EXE and the Inno Setup package; smoke test them on Windows 10 and Windows 11. Upload the installer to your VPS with `python -m server.cli hub-publish 1.0.0 /path/to/SkellyHubSetup.exe --setup` and confirm `/download-hub` works.
7. Publish the website URL `https://hub.skellyr.uno`, distribute the installer from there, and make release links available from your main skellyr.uno site.
8. When updating a plugin, use a **new immutable version** and keep previous versions available for rollback; `release-add` refuses to silently overwrite a version. The application currently installs the latest published release and retains no in-app version picker.

## Actual VST3 location on Windows

For no-UAC per-user installation, Skelly Hub uses `%LOCALAPPDATA%\Programs\Common\VST3`. This is a standard VST3 user path, but hosts may differ in scanning support. The all-users convention is `C:\Program Files\Common Files\VST3` and requires elevation; not implemented yet. Users may need to rescan or restart their DAWs.

## Paid licenses and trials

- A free product's download endpoint works without registration.
- Paid and trial downloads require an authenticated account with server-side entitlement checks.
- A 14-day trial begins at server time when the user clicks **Start trial**, not first DAW launch. Trials cannot be restarted on the same account.
- A Stripe Checkout redirect grants **nothing** by itself. Only verified `checkout.session.completed` / `checkout.session.async_payment_succeeded` webhooks for the configured Stripe Price grant a purchase entitlement. Webhook IDs are idempotent and refunds/disputes revoke server entitlements.
- Licenses are signed with Ed25519. **The actual VST3 must verify** signatures and expiry; the hub alone cannot force a patched or older plugin to stop processing.
- Two device slots are allowed per account/product (random identifiers, not reliable hardware fingerprints). A device slot may be released in the Licenses screen; no remote device inventory management UI is included yet.

## Pre-launch blockers

Not implemented/verified: verified email ownership, password reset, account deletion and user export, production-grade login rate limiting, anti-trial-abuse controls, privacy/refund terms, automated billing reconciliation, hardened publisher release signing, multi-tenant operations, live payment testing, automated clean-Windows installer smoke tests, code signing, plugin-specific license enforcement in real builds, and ongoing license refresh/revocation rules. Do not ship a paid product as strongly protected until those are addressed.
