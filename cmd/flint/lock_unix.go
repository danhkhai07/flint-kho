//go:build unix

package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// occupy makes sure that only one program works on a database: a server, a restore, or sample data being loaded. The
// system lets go of the lock when the program ends, however it ends.
func occupy(path string) (release func(), err error) {
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("có chương trình đang dùng %s, dừng máy chủ trước", path)
		}
		return nil, err
	}
	return func() { f.Close() }, nil
}
