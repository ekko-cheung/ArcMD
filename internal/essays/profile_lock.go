package essays

import (
	"fmt"
	"os"
	"path/filepath"
)

func lockProfile(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	// The Rust version uses this file too. Keep its lock for the whole run.
	lock, err := os.OpenFile(filepath.Join(dir, "instance.lock"), os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err := tryProfileLock(lock); err != nil {
		_ = lock.Close()
		return nil, fmt.Errorf("could not lock the Essays profile; another version may still be running: %w", err)
	}
	return lock, nil
}
