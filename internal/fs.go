package internal

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/rs/zerolog/log"
)

// newDirMode is the mode library and trash dirs are created with. Like most tools, barnacle asks for everything and
// leaves the decision to the umask (0022 gives 0755, 0002 gives 0775 for group-writable libraries) or, if the parent
// dir has one, to its default ACL. A fixed 0755 would cap the ACL mask at r-x and lock every group out of writing.
const newDirMode os.FileMode = 0o777

// moveFile moves a file to either a directory or a specific file path
// Returns: finalDestination, directoryCreated (path if created, empty if not), error.
func moveFile(src, dest string) (string, string, error) {
	finalDest, createdDir, err := resolveDestination(src, dest)
	if err != nil {
		return "", "", err
	}

	// Perform the move
	if err = renameFile(src, finalDest); err != nil {
		return "", createdDir, fmt.Errorf("failed to move file: %w", err)
	}

	return finalDest, createdDir, nil
}

// resolveDestination determines the final path of src when moved to dest, which is either a directory or a specific
// file path. Missing directories are created.
// Returns: finalDestination, directoryCreated (path if created, empty if not), error.
func resolveDestination(src, dest string) (string, string, error) {
	// Check if destination exists
	info, err := os.Stat(dest)
	if err == nil {
		if info.IsDir() {
			// It's a directory - append source filename
			return filepath.Join(dest, filepath.Base(src)), "", nil
		}
		// It's a file - this will overwrite it
		return dest, "", nil
	}

	if !os.IsNotExist(err) {
		return "", "", fmt.Errorf("failed to stat destination: %w", err)
	}

	// Destination doesn't exist - could be a new file path or directory to create
	// Check if it looks like a directory (ends with separator or has no extension)
	if dest[len(dest)-1] == os.PathSeparator || filepath.Ext(dest) == "" {
		// Treat as directory - create it and append filename
		if mkdirErr := os.MkdirAll(dest, newDirMode); mkdirErr != nil {
			return "", "", fmt.Errorf("failed to create destination directory: %w", mkdirErr)
		}
		return filepath.Join(dest, filepath.Base(src)), dest, nil
	}

	// Treat as new file path - ensure parent directory exists
	parentDir := filepath.Dir(dest)
	if mkdirErr := os.MkdirAll(parentDir, newDirMode); mkdirErr != nil {
		return "", "", fmt.Errorf("failed to create parent directory: %w", mkdirErr)
	}
	return dest, parentDir, nil
}

// renameFile moves src to dst. If both are located on different filesystems, the file is copied and the source is
// deleted afterward.
func renameFile(src, dst string) error {
	err := os.Rename(src, dst)
	if err == nil || !errors.Is(err, syscall.EXDEV) {
		return err
	}

	log.Debug().Str("src", src).Str("dst", dst).Msg("Source and destination are on different filesystems, copying file")
	return copyAndRemove(src, dst)
}

// copyAndRemove copies src to dst, preserving permissions and modification time, and removes src afterward. The copy
// is written to a temporary file in the destination directory first, so dst never contains a partial file.
func copyAndRemove(src, dst string) (err error) {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !srcInfo.Mode().IsRegular() {
		return fmt.Errorf("can not copy %s: not a regular file", src)
	}

	in, err := os.Open(src) //nolint:gosec // G304: src is a file from the user's configured loot dir
	if err != nil {
		return err
	}
	defer func() {
		_ = in.Close()
	}()

	tmp, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".barnacle-*")
	if err != nil {
		return fmt.Errorf("failed to create temporary file: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()

	if _, err = io.Copy(tmp, in); err != nil {
		return fmt.Errorf("failed to copy %s: %w", src, err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("failed to sync %s: %w", tmp.Name(), err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("failed to close %s: %w", tmp.Name(), err)
	}
	if err = os.Chmod(tmp.Name(), srcInfo.Mode().Perm()); err != nil {
		return fmt.Errorf("failed to set permissions on %s: %w", tmp.Name(), err)
	}
	if err = os.Chtimes(tmp.Name(), srcInfo.ModTime(), srcInfo.ModTime()); err != nil {
		return fmt.Errorf("failed to set modification time on %s: %w", tmp.Name(), err)
	}
	if err = os.Rename(tmp.Name(), dst); err != nil {
		return fmt.Errorf("failed to move %s to %s: %w", tmp.Name(), dst, err)
	}

	// dst is complete at this point, a failure to remove src must not delete the copy
	if removeErr := os.Remove(src); removeErr != nil {
		return fmt.Errorf("copied %s to %s but failed to remove source: %w", src, dst, removeErr)
	}

	return nil
}

// Relocate moves src to the file path dst. Unlike moveFile it never overwrites an existing file and dst is always
// treated as a file path. Missing parent directories are created.
// Returns the parent directory of dst if it had to be created, otherwise an empty string.
func Relocate(src, dst string) (string, error) {
	if _, err := os.Lstat(dst); err == nil {
		return "", fmt.Errorf("destination %s already exists", dst)
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("failed to stat destination: %w", err)
	}

	var createdDir string
	parentDir := filepath.Dir(dst)
	if _, err := os.Stat(parentDir); os.IsNotExist(err) {
		createdDir = parentDir
	}
	if err := os.MkdirAll(parentDir, newDirMode); err != nil {
		return "", fmt.Errorf("failed to create parent directory: %w", err)
	}

	if err := renameFile(src, dst); err != nil {
		return createdDir, fmt.Errorf("failed to move file: %w", err)
	}
	return createdDir, nil
}
