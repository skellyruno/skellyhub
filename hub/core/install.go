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
	_, err = verifyPackage(f, expected)
	return err
}

// The archive digest and ZIP reader must refer to the same opened file.
func verifyPackage(f *os.File, expected string) (int64, error) {
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > MaxPackageSize {
		return 0, errors.New("invalid package size or type")
	}
	h := sha256.New()
	n, err := io.Copy(h, io.NewSectionReader(f, 0, st.Size()))
	if err != nil {
		return 0, err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if n != st.Size() || len(expected) != 64 || !strings.EqualFold(actual, expected) {
		return 0, errors.New("package SHA-256 or size mismatch")
	}
	return n, nil
}

// InspectVerifiedOpened verifies the signed digest before using the same
// descriptor to determine the exact bundle name. No path is reopened.
func InspectVerifiedOpened(f *os.File, expectedSHA string)(string,error){
 if f==nil{return "",errors.New("Missing verified archive")}
 size,err:=verifyPackage(f,expectedSHA);if err!=nil{return "",err}
 zr,err:=zip.NewReader(f,size);if err!=nil{return "",err}
 return inspectEntries(zr)
}

// InspectZip checks traversal, symlinks, decompressed size and exactly one VST3 bundle.
// ZIP files may contain a wrapper directory but must not contain additional files outside the VST3 bundle.
func InspectZip(filePath string) (*zip.ReadCloser, string, error) {
	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, "", err
	}
	root, err := inspectEntries(&zr.Reader)
	if err != nil {
		zr.Close()
		return nil, "", err
	}
	return zr, root, nil
}

func inspectEntries(zr *zip.Reader) (string, error) {
	bad := func(e error) (string, error) { return "", e }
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

	return root, nil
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
	stem := strings.ToUpper(strings.TrimRight(strings.SplitN(part, ".", 2)[0], " "))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	if (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && len([]rune(stem)) == 4 && strings.ContainsRune("123456789¹²³", []rune(stem)[3]) {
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
	return InstallVST3ForBundle(zipPath, expectedSHA, targetDir, "", commit)
}

// expectedBundle binds the earlier collision/receipt check to the verified ZIP.
func InstallVST3ForBundle(zipPath, expectedSHA, targetDir, expectedBundle string, commit func(path string) error) (string, error) {
	f, err := os.Open(zipPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return InstallVST3Opened(f, expectedSHA, targetDir, expectedBundle, true, commit)
}

// InstallVST3Opened consumes the original verified download descriptor. The
// caller owns the handle. New installs refuse replacing an unmanaged bundle.
func InstallVST3Opened(f *os.File, expectedSHA, targetDir, expectedBundle string, replaceExisting bool, commit func(path string) error) (string,error) {
	return installOpened(f,expectedSHA,targetDir,expectedBundle,replaceExisting,nil,commit)
}

// Journaled lane is used by the signed installer, with the prior receipt SHA.
func InstallVST3OpenedJournaled(f *os.File, expectedSHA,targetDir,expectedBundle,priorSHA string, replaceExisting bool,commit func(string)error)(string,error){
 if commit==nil||replaceExisting!=(priorSHA!=""){return "",errors.New("Journaled install requires receipt identity")}
 j:=installIntent{expectedBundle,strings.ToLower(priorSHA),strings.ToLower(expectedSHA)}
 return installOpened(f,expectedSHA,targetDir,expectedBundle,replaceExisting,&j,commit)
}
func installOpened(f *os.File, expectedSHA,targetDir,expectedBundle string, replaceExisting bool,journal *installIntent,commit func(string)error)(string,error){
	if f==nil {return "", errors.New("Missing verified archive")}
	size, err := verifyPackage(f, expectedSHA)
	if err != nil {
		return "", err
	}
	zr, err := zip.NewReader(f, size)
	if err != nil {
		return "", err
	}
	root, err := inspectEntries(zr)
	if err != nil {
		return "", err
	}
	if expectedBundle != "" && filepath.Base(filepath.FromSlash(root)) != expectedBundle {
		return "", errors.New("verified bundle differs from checked install target")
	}
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return "", err
	}
	unlock,err:=lockDirectory(targetDir,".skelly-install.lock");if err!=nil{return "",err};defer unlock()
	if err=requireCleanInstallRoot(targetDir);err!=nil{return "",err}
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
	stagePlugin := filepath.Join(stage, "incoming", pluginName)
	for _, z := range zr.File {
		if z.Name != root && !strings.HasPrefix(z.Name, root+"/") {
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
			if err := os.MkdirAll(filepath.Dir(stagePlugin), 0755); err != nil {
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
		copied, cpErr := io.Copy(out, io.LimitReader(src, int64(z.UncompressedSize64)+1))
		if cpErr==nil&&journal!=nil{cpErr=out.Sync()}
		closeErr := out.Close()
		src.Close()
		if cpErr != nil {
			return "", cpErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if copied != int64(z.UncompressedSize64) {
			return "", errors.New("ZIP entry length mismatch")
		}
	}
	if _, err := verifyPackage(f, expectedSHA); err != nil {
		return "", err
	}
	finalPath := filepath.Join(targetDir, pluginName)
	previous := filepath.Join(stage, "backup", pluginName)
	if err := os.MkdirAll(filepath.Dir(previous), 0700); err != nil {
		return "", err
	}
	if journal!=nil {if err=recordInstallIntent(stage,*journal);err!=nil{return "",err}}
	if _, err := os.Lstat(finalPath); err == nil {
		if !replaceExisting {return "",errors.New("Existing unmanaged VST3 bundle refused")}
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
			failedBundle := filepath.Join(stage, "rejected", pluginName)
			if mkdirErr := os.MkdirAll(filepath.Dir(failedBundle), 0700); mkdirErr != nil {
				keepStage = true
				return "", fmt.Errorf("recording install failed: %v; recovery backup at %s: %w", err, previous, mkdirErr)
			}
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
	unlock,err:=lockDirectory(targetDir,".skelly-install.lock");if err!=nil{return err};defer unlock()
	if err=requireCleanInstallRoot(targetDir);err!=nil{return err}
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
