//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func lockSeedFile(f *os.File) error {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
		return errSeedStoreBusy
	}
	return err
}

func unlockSeedFile(f *os.File) error { return unix.Flock(int(f.Fd()), unix.LOCK_UN) }

func renameSeedFile(from, to string, replace bool) error {
	if !replace {
		if _, err := os.Stat(to); err == nil {
			return os.ErrExist
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.Rename(from, to); err != nil {
		return err
	}
	return syncSeedDirectory(filepath.Dir(to))
}

func syncSeedDirectory(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}
