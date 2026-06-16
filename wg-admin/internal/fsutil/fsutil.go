package fsutil

import (
	"fmt"
	"os"
	"path/filepath"
)

// EnsureDir verifies that path is writable, then creates it (and parents) if missing.
func EnsureDir(path string, perm os.FileMode) error {
	if err := CheckDirWritable(path); err != nil {
		return err
	}
	if err := os.MkdirAll(path, perm); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", path, err)
	}
	return nil
}

// CheckDirWritable verifies that path exists and is writable, or can be created under a writable parent.
func CheckDirWritable(path string) error {
	info, err := os.Stat(path)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s exists but is not a directory", path)
		}
		return probeWrite(path)
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("failed to access %s: %w", path, err)
	}

	parent := filepath.Dir(path)
	if parent == path {
		return fmt.Errorf("cannot create %s", path)
	}
	return CheckDirWritable(parent)
}

// CheckParentDirWritable verifies that the parent directory of path is writable.
func CheckParentDirWritable(path string) error {
	return CheckDirWritable(filepath.Dir(path))
}

func probeWrite(dir string) error {
	probe := filepath.Join(dir, ".wg-admin-write-probe")
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		if os.IsPermission(err) {
			return permissionError(dir)
		}
		return fmt.Errorf("cannot write to %s: %w", dir, err)
	}
	_ = f.Close()
	_ = os.Remove(probe)
	return nil
}

func permissionError(path string) error {
	return fmt.Errorf("insufficient permissions for %s: run as root (sudo) or choose a writable path", path)
}
