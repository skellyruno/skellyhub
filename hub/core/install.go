package core

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const MaxPackageSize int64 = 2 << 30
const MaxEntries = 5000

// VerifyPackageSHA refuses a package if a download differs from its published digest.
func VerifyPackageSHA(filePath, expected string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, io.LimitReader(f, MaxPackageSize+1)); err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() > MaxPackageSize {
		return errors.New("package too large")
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if len(expected) != 64 || !strings.EqualFold(actual, expected) {
		return fmt.Errorf("SHA-256 mismatch: expected %s, got %s", expected, actual)
	}
	return nil
}

// InspectZip checks traversal, symlinks, decompressed size and exactly one VST3 bundle.
// ZIP files may contain a wrapper directory but must not contain additional files outside the VST3 bundle.
func InspectZip(filePath string) (*zip.ReadCloser, string, error) {
	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, "", err
	}
	bad := func(e error) (*zip.ReadCloser, string, error) { zr.Close(); return nil, "", e }
	if len(zr.File) == 0 || len(zr.File) > MaxEntries {
		return bad(errors.New("invalid number of ZIP entries"))
	}
	var root string
	var total uint64
	var fileCount int
	var wrapperDirs []string
	// Windows filesystems are case-insensitive: duplicate archive names must not
	// overwrite each other or create ambiguous directory/file layouts.
	seen := make(map[string]struct{}, len(zr.File))
	for _, z := range zr.File {
		name := z.Name
		if strings.Contains(name, "\\") || strings.ContainsRune(name, '\x00') || strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
			return bad(fmt.Errorf("unsafe archive path %q", name))
		}
		pieces := strings.Split(strings.TrimSuffix(name, "/"), "/")
		if len(pieces) == 0 {
			return bad(errors.New("empty path"))
		}
		for _, part := range pieces {
			if invalidWindowsFilename(part) {
				return bad(fmt.Errorf("unsafe Windows ZIP entry %q", name))
			}
		}
		canonical := strings.ToLower(strings.TrimSuffix(name, "/"))
		if _, exists := seen[canonical]; exists {
			return bad(fmt.Errorf("duplicate archive path %q", name))
		}
		seen[canonical] = struct{}{}
		if z.Mode()&os.ModeSymlink != 0 {
			return bad(errors.New("symlink not allowed in VST3 ZIP"))
		}
		if z.Mode().IsRegular() == false && !z.FileInfo().IsDir() {
			return bad(errors.New("special file in VST3 ZIP"))
		}
		if z.UncompressedSize64 > uint64(MaxPackageSize) {
			return bad(errors.New("ZIP entry too large"))
		}
		total += z.UncompressedSize64
		if total > uint64(MaxPackageSize) {
			return bad(errors.New("ZIP decompression size exceeded"))
		}
		idx := -1
		for i, p := range pieces {
			if strings.HasSuffix(strings.ToLower(p), ".vst3") {
				idx = i
				break
			}
		}
		if idx < 0 {
			if !z.FileInfo().IsDir() {
				return bad(fmt.Errorf("archive contains non-plugin file: %q", name))
			}
			wrapperDirs = append(wrapperDirs, strings.TrimSuffix(name, "/"))
			continue
		}
		r := strings.Join(pieces[:idx+1], "/")
		if root == "" {
			root = r
		} else if root != r {
			return bad(errors.New("archive must contain exactly one VST3 bundle"))
		}
		if !z.FileInfo().IsDir() {
			fileCount++
		}
	}
	if fileCount == 0 {
		return bad(errors.New("VST3 bundle is empty"))
	}
	for _, dir := range wrapperDirs {
		if !strings.HasPrefix(root, dir+"/") {
			return bad(fmt.Errorf("unrelated folder in plugin ZIP: %s", dir))
		}
	}

	return zr, root, nil
}

// Reject names that Windows silently aliases (trailing dots/spaces, reserved DOS
// devices) or refuses to create. This prevents ZIPs that pass validation on
// Linux but fail or collide during a Windows installation.
func invalidWindowsFilename(part string) bool {
	if part == "" || part == "." || part == ".." || strings.TrimRight(part, " .") != part {
		return true
	}
	for _, r := range part {
		if r < 32 || strings.ContainsRune(`<>:"\|?*`, r) {
			return true
		}
	}
	stem := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	if len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '1' && stem[3] <= '9' {
		return true
	}
	return false
}

// InstallVST3 stages a verified archive beside the final location, then atomically
// replaces the old bundle, rolling back if the rename fails. Call only for trusted releases.
func InstallVST3(zipPath, expectedSHA, targetDir string) (string, error) {
	return InstallVST3WithCommit(zipPath, expectedSHA, targetDir, nil)
}

// InstallVST3WithCommit keeps the prior version in staging until external
// receipt/license bookkeeping succeeds. If commit fails, the bundle is rolled
// back, preventing unmanaged upgrades after a settings write error.
func InstallVST3WithCommit(zipPath, expectedSHA, targetDir string, commit func(path string) error) (string, error) {
	if err := VerifyPackageSHA(zipPath, expectedSHA); err != nil {
		return "", err
	}
	zr, root, err := InspectZip(zipPath)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(targetDir, ".skelly-staging-")
	if err != nil {
		return "", err
	}
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stage)
		}
	}()
	rootParts := strings.Split(root, "/")
	pluginName := rootParts[len(rootParts)-1]
	stagePlugin := filepath.Join(stage, pluginName)
	for _, z := range zr.File {
		if !strings.HasPrefix(z.Name, root) {
			continue
		} // verified parent wrapper folder
		rel := strings.TrimPrefix(z.Name, root)
		rel = strings.TrimPrefix(rel, "/")
		dest := filepath.Join(stagePlugin, filepath.FromSlash(rel))
		if !isWithin(stagePlugin, dest) {
			return "", errors.New("archive escape rejected")
		}
		if z.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0755); err != nil {
				return "", err
			}
			continue
		}
		if rel == "" { // .vst3 can be a single file rather than directory
			if err := os.MkdirAll(stage, 0755); err != nil {
				return "", err
			}
		} else {
			if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
				return "", err
			}
		}
		src, err := z.Open()
		if err != nil {
			return "", err
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			src.Close()
			return "", err
		}
		_, cpErr := io.Copy(out, io.LimitReader(src, MaxPackageSize+1))
		closeErr := out.Close()
		src.Close()
		if cpErr != nil {
			return "", cpErr
		}
		if closeErr != nil {
			return "", closeErr
		}
	}
	finalPath := filepath.Join(targetDir, pluginName)
	previous := filepath.Join(stage, "previous.vst3")
	if _, err := os.Lstat(finalPath); err == nil {
		if err := os.Rename(finalPath, previous); err != nil {
			return "", fmt.Errorf("cannot replace plugin (close the DAW first): %w", err)
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.Rename(stagePlugin, finalPath); err != nil {
		if _, statErr := os.Lstat(previous); statErr == nil {
			if restoreErr := os.Rename(previous, finalPath); restoreErr != nil {
				keepStage = true
				return "", fmt.Errorf("install failed: %v; CRITICAL: restore failed: %v; backup at %s", err, restoreErr, previous)
			}
		}
		return "", fmt.Errorf("installation failed, previous version restored: %w", err)
	}
	if commit != nil {
		if err := commit(finalPath); err != nil {
			// Staging is on the same volume as the destination so the moves
			// can restore an existing bundle without a partial copy.
			failedBundle := filepath.Join(stage, "failed.vst3")
			if moveErr := os.Rename(finalPath, failedBundle); moveErr != nil {
				keepStage = true
				return "", fmt.Errorf("recording install failed: %v; CRITICAL: cannot remove new bundle: %v; old backup (if present) at %s", err, moveErr, previous)
			}
			if _, statErr := os.Lstat(previous); statErr == nil {
				if restoreErr := os.Rename(previous, finalPath); restoreErr != nil {
					keepStage = true
					return "", fmt.Errorf("recording install failed: %v; CRITICAL: cannot restore previous bundle: %v; backup at %s", err, restoreErr, previous)
				}
			}
			return "", fmt.Errorf("install reverted because the installation record could not be saved: %w", err)
		}
	}
	return finalPath, nil
}

func isWithin(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

// SafeRemoveManaged only uninstalls one direct .vst3 child of the standard VST3 folder.
func SafeRemoveManaged(targetDir, installedPath string) error {
	if !validManagedPath(targetDir, installedPath) {
		return errors.New("uninstall blocked: managed plugin path is invalid")
	}
	return os.RemoveAll(installedPath)
}

// UninstallVST3WithCommit moves a managed bundle out of the scan directory
// before changing its receipt. If saving the receipt fails, the old bundle is
// renamed back. Staging lives on the same filesystem as the original bundle.
// The caller must serialize installs and uninstalls for the target folder.
func UninstallVST3WithCommit(targetDir, installedPath string, commit func() error) error {
	if !validManagedPath(targetDir, installedPath) {
		return errors.New("uninstall blocked: managed plugin path is invalid")
	}
	if _, err := os.Lstat(installedPath); err != nil {
		return fmt.Errorf("cannot uninstall a missing or inaccessible plugin; installation record retained: %w", err)
	}
	stage, err := os.MkdirTemp(targetDir, ".skelly-removing-")
	if err != nil {
		return err
	}
	backup := filepath.Join(stage, filepath.Base(installedPath))
	if err := os.Rename(installedPath, backup); err != nil {
		_ = os.Remove(stage)
		return fmt.Errorf("could not move plugin for removal (close your DAW first): %w", err)
	}
	if commit != nil {
		if err := commit(); err != nil {
			if restoreErr := os.Rename(backup, installedPath); restoreErr != nil {
				return fmt.Errorf("record update failed: %v; CRITICAL: plugin restore failed: %v; recovery copy at %s", err, restoreErr, backup)
			}
			_ = os.Remove(stage)
			return fmt.Errorf("uninstall canceled and previous plugin restored: %w", err)
		}
	}
	if err := os.RemoveAll(stage); err != nil {
		return fmt.Errorf("plugin uninstalled and record updated, but temporary backup cleanup failed at %s: %w", stage, err)
	}
	return nil
}

func validManagedPath(targetDir, installedPath string) bool {
	rel, err := filepath.Rel(targetDir, installedPath)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) &&
		filepath.Base(rel) == rel && strings.HasSuffix(strings.ToLower(rel), ".vst3")
}
