package core

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkzip(t *testing.T, entries map[string]string) (string, string) {
	t.Helper()
	target := filepath.Join(t.TempDir(), "plugin.zip")
	f, err := os.Create(target)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, data := range entries {
		fw, e := w.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = fw.Write([]byte(data)); e != nil {
			t.Fatal(e)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(raw)
	return target, hex.EncodeToString(hash[:])
}
func TestInstallUpdateAndUninstall(t *testing.T) {
	z, hash := mkzip(t, map[string]string{"out/MySynth.vst3/Contents/x86_64-win/MySynth.vst3": "alpha"})
	dir := t.TempDir()
	target, err := InstallVST3(z, hash, dir)
	if err != nil {
		t.Fatal(err)
	}
	buf, err := os.ReadFile(filepath.Join(target, "Contents", "x86_64-win", "MySynth.vst3"))
	if err != nil || string(buf) != "alpha" {
		t.Fatalf("bad install: %s %v", buf, err)
	}
	z2, h2 := mkzip(t, map[string]string{"MySynth.vst3/Contents/x86_64-win/MySynth.vst3": "beta"})
	target, err = InstallVST3(z2, h2, dir)
	if err != nil {
		t.Fatal(err)
	}
	buf, err = os.ReadFile(filepath.Join(target, "Contents", "x86_64-win", "MySynth.vst3"))
	if err != nil || string(buf) != "beta" {
		t.Fatalf("bad update: %s %v", buf, err)
	}
	if err := SafeRemoveManaged(dir, target); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("plugin not removed: %v", err)
	}
}
func TestRejectTraversalAndWrongSHA(t *testing.T) {
	z, hash := mkzip(t, map[string]string{"../evil.vst3": "malicious"})
	if _, err := InstallVST3(z, hash, t.TempDir()); err == nil {
		t.Fatal("accepted traversal")
	}
	z, hash = mkzip(t, map[string]string{"test.vst3": "a"})
	if _, err := InstallVST3(z, strings.Repeat("0", 64), t.TempDir()); err == nil {
		t.Fatal("accepted mismatched SHA")
	}
	if err := SafeRemoveManaged(t.TempDir(), "/tmp/someone-else.vst3"); err == nil {
		t.Fatal("uninstall escaped target")
	}
}
func TestRejectNonPlugin(t *testing.T) {
	z, h := mkzip(t, map[string]string{"hello.exe": "payload"})
	if _, err := InstallVST3(z, h, t.TempDir()); err == nil {
		t.Fatal("accepted executable")
	}
}

func TestAcceptParentFolderEntries(t *testing.T) {
	zipPath, digest := mkzip(t, map[string]string{"out/": "", "out/Example.vst3/": "", "out/Example.vst3/Contents/bin.vst3": "test"})
	dest, err := InstallVST3(zipPath, digest, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "Contents", "bin.vst3")); err != nil {
		t.Fatal(err)
	}
}

func TestReceiptCommitFailureRestoresPreviousVersion(t *testing.T) {
	oldZip, oldSHA := mkzip(t, map[string]string{"SkellSynth.vst3/Contents/bin.vst3": "original"})
	dir := t.TempDir()
	path, err := InstallVST3(oldZip, oldSHA, dir)
	if err != nil {
		t.Fatal(err)
	}
	newZip, newSHA := mkzip(t, map[string]string{"SkellSynth.vst3/Contents/bin.vst3": "replacement"})
	if _, err := InstallVST3WithCommit(newZip, newSHA, dir, func(string) error { return os.ErrPermission }); err == nil {
		t.Fatal("commit error should cancel installation")
	}
	bytes, err := os.ReadFile(filepath.Join(path, "Contents", "bin.vst3"))
	if err != nil || string(bytes) != "original" {
		t.Fatalf("previous install was not restored: %q / %v", bytes, err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, ".skelly-staging-*"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("temporary install files remained: %v / %v", matches, err)
	}
}

func TestReceiptCommitFailureRemovesFreshInstall(t *testing.T) {
	zipPath, sha := mkzip(t, map[string]string{"Fresh.vst3/Contents/bin.vst3": "new"})
	dir := t.TempDir()
	if _, err := InstallVST3WithCommit(zipPath, sha, dir, func(string) error { return os.ErrPermission }); err == nil {
		t.Fatal("commit error should reject fresh install")
	}
	if _, err := os.Stat(filepath.Join(dir, "Fresh.vst3")); !os.IsNotExist(err) {
		t.Fatalf("unrecorded plugin left installed: %v", err)
	}
}

func TestDuplicateCaseInsensitiveEntriesRejected(t *testing.T) {
	zipPath, sha := mkzip(t, map[string]string{
		"Synth.vst3/Contents/Engine.dll": "one",
		"Synth.vst3/Contents/engine.dll": "two",
	})
	if _, err := InstallVST3(zipPath, sha, t.TempDir()); err == nil {
		t.Fatal("case-insensitive duplicate files should be rejected")
	}
}

func TestTransactionalUninstallRollback(t *testing.T) {
	zipPath, digest := mkzip(t, map[string]string{"Rollback.vst3/Contents/engine.dll": "still here"})
	dir := t.TempDir()
	path, err := InstallVST3(zipPath, digest, dir)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	err = UninstallVST3WithCommit(dir, path, func() error { called = true; return os.ErrPermission })
	if err == nil || !called {
		t.Fatalf("should reject failed receipt commit: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(path, "Contents", "engine.dll"))
	if err != nil || string(data) != "still here" {
		t.Fatalf("plugin was not restored: %q, %v", data, err)
	}
	stages, err := filepath.Glob(filepath.Join(dir, ".skelly-removing-*"))
	if err != nil || len(stages) != 0 {
		t.Fatalf("staging not removed: %v, %v", stages, err)
	}
}

func TestTransactionalUninstallSuccess(t *testing.T) {
	zipPath, digest := mkzip(t, map[string]string{"Gone.vst3/Contents/engine.dll": "remove"})
	dir := t.TempDir()
	path, err := InstallVST3(zipPath, digest, dir)
	if err != nil {
		t.Fatal(err)
	}
	commits := 0
	if err := UninstallVST3WithCommit(dir, path, func() error { commits++; return nil }); err != nil {
		t.Fatal(err)
	}
	if commits != 1 {
		t.Fatalf("expected one commit, got %d", commits)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("plugin still exists: %v", err)
	}
	stages, err := filepath.Glob(filepath.Join(dir, ".skelly-removing-*"))
	if err != nil || len(stages) != 0 {
		t.Fatalf("staging not removed: %v, %v", stages, err)
	}
}

func TestTransactionalUninstallRejectsOutsideAndMissing(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "Protected.vst3")
	if err := os.Mkdir(outside, 0755); err != nil {
		t.Fatal(err)
	}
	if err := UninstallVST3WithCommit(dir, outside, func() error { t.Fatal("commit should never run"); return nil }); err == nil {
		t.Fatal("outside removal was permitted")
	}
	if err := UninstallVST3WithCommit(dir, filepath.Join(dir, "Missing.vst3"), nil); err == nil {
		t.Fatal("missing plugin was accepted")
	}
}

func TestRejectWindowsReservedAndAliasedZIPPaths(t *testing.T) {
	for _, name := range []string{
		"Synth.vst3/Contents/CON.txt", "Synth.vst3/Contents/COM1.dll",
		"Synth.vst3/Contents/LPT9", "Synth.vst3/Contents/engine.dll ",
		"Synth.vst3/Contents/engine.", "Synth.vst3/Contents/engine?.dll",
		"Synth.vst3/Contents/engine*bad.dll", "Synth.vst3/Contents/test\t.dll",
	} {
		t.Run(name, func(t *testing.T) {
			z, hash := mkzip(t, map[string]string{"Synth.vst3/Contents/good.vst3": "good", name: "bad"})
			if _, err := InstallVST3(z, hash, t.TempDir()); err == nil {
				t.Fatalf("accepted unsafe archive entry %q", name)
			}
		})
	}
}

func TestVerifiedBundleNameMustMatchCollisionCheck(t *testing.T) {
	z, h := mkzip(t, map[string]string{"Real.vst3": "fixture"})
	target := t.TempDir()
	if _, err := InstallVST3ForBundle(z, h, target, "Other.vst3", nil); err == nil {
		t.Fatal("accepted different checked bundle")
	}
	entries, err := os.ReadDir(target)
	if err != nil || len(entries) != 0 {
		t.Fatalf("modified destination: %v %v", entries, err)
	}
	if _, err := InstallVST3ForBundle(z, h, target, "Real.vst3", nil); err != nil {
		t.Fatal(err)
	}
}
func TestRejectDOSDeviceAliases(t *testing.T) {
	for _, name := range []string{"COM¹.txt", "LPT².vst3", "CON .txt", "AUX .txt"} {
		z, h := mkzip(t, map[string]string{"Plugin.vst3/Contents/" + name: "fixture"})
		if _, err := InstallVST3(z, h, t.TempDir()); err == nil {
			t.Fatalf("accepted device alias %s", name)
		}
	}
}

func TestBackupNamesDoNotCollideWithPluginNames(t *testing.T) {
	for _, name := range []string{"previous.vst3", "failed.vst3"} {
		dir := t.TempDir()
		z, h := mkzip(t, map[string]string{name: "old"})
		dest, err := InstallVST3(z, h, dir)
		if err != nil {
			t.Fatal(err)
		}
		z, h = mkzip(t, map[string]string{name: "new"})
		if _, err = InstallVST3WithCommit(z, h, dir, func(string) error { return os.ErrPermission }); err == nil {
			t.Fatal("expected rollback")
		}
		b, err := os.ReadFile(dest)
		if err != nil || string(b) != "old" {
			t.Fatalf("failed to preserve old bundle %s: %q %v", name, b, err)
		}
		if _, err = InstallVST3(z, h, dir); err != nil {
			t.Fatal(err)
		}
		b, err = os.ReadFile(dest)
		if err != nil || string(b) != "new" {
			t.Fatalf("failed update %s: %q %v", name, b, err)
		}
	}
}
