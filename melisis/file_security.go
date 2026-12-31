// file_security.go provides safe access to administrator-created runtime files.
// It rejects links and non-regular files before opening them for the application.
package main

import (
	"fmt"
	"os"
	"syscall"
)

func openExistingRegularFile(path string, flags int) (*os.File, error) {
	// Open first with no-follow and descriptor flags; regular-file validation is
	// performed on the opened descriptor to avoid a path-only TOCTOU assumption.
	fd, err := syscall.Open(path, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open %q: %w", path, err)
	}

	file := os.NewFile(uintptr(fd), path)
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("stat %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		file.Close()
		return nil, fmt.Errorf("%q is not a regular file", path)
	}
	return file, nil
}
