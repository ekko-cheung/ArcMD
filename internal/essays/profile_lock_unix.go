//go:build unix

package essays

import (
	"os"

	"golang.org/x/sys/unix"
)

func tryProfileLock(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}
