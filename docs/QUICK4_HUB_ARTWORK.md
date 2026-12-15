# SkellyHub — real plugin UI artwork via SkellCore Quick4 🩻

SkellyHub displays **only genuine Quick4 native-editor screenshots**. The
compiled source, source SHA, four real scenes, manifest and local build report
are produced by SkellCore's local renderer. Mockups and unrelated pictures are
never substituted. All artwork is optional, local and read-only.

## How to capture on Windows

SkellCore branch: `feat/quick4-persistent-local-workspace-20261114` until merged.

In Visual Studio Developer PowerShell, after cloning that branch of SkellCore:

```powershell
cd "$HOME\Skelly\skellcore-vst-template"
.\quick4.ps1 -Plugin skell-master-vst -Workspace "$HOME\Skelly\Quick4" -Jobs 1
.\quick4.ps1 -Plugin skelltune-mini -Workspace "$HOME\Skelly\Quick4" -Jobs 1
.\quick4.ps1 -Plugin skell-flang-vst -Workspace "$HOME\Skelly\Quick4" -Jobs 1
```

Use `-Ref <branch> -Update` to explicitly fetch an updated revision; otherwise
Quick4 uses the local checkout and records its exact SHA. To reuse the source
without internet, add `-Offline`. Wired projects awaiting native validation:
`skell-preset-vst`, `skell-silence-vst`, `skell-deesser-vst`, `skell-fan-vst`.
Use the bundled `scripts/Capture-Quick4-For-Hub.ps1` for a batch of supported
projects; it never alters Hub source or overwrites a plugin's UI.

Open the SkellyHub Windows EXE and click **Settings → Real plugin artwork →
Rescan Quick4 screenshots**. It scans:

```
%USERPROFILE%\Skelly\Quick4\captures\<repo>\
```

Override with `SKELL_QUICK4_HOME` before launching Hub if your persistent
workspace is elsewhere. It reads PNGs directly from disk, lazily, when the
relevant card becomes visible; the EXE does not run Quick4 or compile a plugin.

## Verification gates

A capture is accepted only when:

- `local-build-report.json` records a successful **Quick4** run and exactly
  four captures from a **clean**, locally rebuilt native editor.
- `source_commit` contains the full 40-character Git SHA, which is shown in
  the card alongside the screenshot; the UI never calls it *latest*.
- The manifest contains exactly four distinct scene PNGs with plausible sizes.
- Every PNG exists, stays within the capture folder, decodes as PNG, and its
  pixel dimensions match the manifest.

Absent, invalid or unverified captures leave the original Skelly icon intact.
A newer source revision requires a new Quick4 capture. We do **not** download
images from the web, render mockups or use GitHub Actions screenshot jobs.

**Important**: These are UI visual references, not proof of a working Windows
VST3, DSP, FL Studio compatibility, CPU or latency. Keep those tests separate.
