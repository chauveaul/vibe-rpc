//go:build !darwin && !linux

package decide

import (
	"errors"
	"net"
)

// Without a kernel-verified peer UID the channel can't tell who is
// answering, so it stays off and the agent shows its own prompt.
const peerCredSupported = false

func peerUID(*net.UnixConn) (int, error) {
	return -1, errors.New("peer credentials aren't available on this platform")
}
