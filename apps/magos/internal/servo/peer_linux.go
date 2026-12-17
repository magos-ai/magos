package servo

import (
	"fmt"
	"syscall"
)

// peerUID gives the user of the process at the other end of the socket fd.
func peerUID(fd int) (int, error) {
	cred, err := syscall.GetsockoptUcred(fd, syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	if err != nil {
		return 0, fmt.Errorf("read SO_PEERCRED: %w", err)
	}
	return int(cred.Uid), nil
}
