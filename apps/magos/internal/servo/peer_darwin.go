package servo

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// peerUID gives the user of the process at the other end of the socket fd.
// The standard library of darwin has no LOCAL_PEERCRED.
func peerUID(fd int) (int, error) {
	cred, err := unix.GetsockoptXucred(fd, unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return 0, fmt.Errorf("read LOCAL_PEERCRED: %w", err)
	}
	return int(cred.Uid), nil
}
