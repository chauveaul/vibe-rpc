package ecosystem

import (
	"bufio"
	"bytes"
	"strings"
)

// makiwm has no request that lists its clients, so whether VibeNotch follows
// its event stream is read off the sockets instead: lsof shows each of
// makiwm's accepted connections under the socket's path with the
// connection's own address, and the other end, in VibeNotch, as
// "->address". A VibeNotch peer that is one of makiwm's connections means
// the stream is open (VibeNotch keeps exactly one connection open: the
// event stream; its actions are one-shot requests).

// StreamConnected reports whether any VibeNotch socket is connected to one
// of the connections behind the makiwm socket at sockPath, given `lsof -F
// pcdn` output.
func StreamConnected(lsof []byte, sockPath string) bool {
	type entry struct{ cmd, dev, name string }
	var entries []entry
	var cmd string
	cur := -1 // index of the file entry being read
	sc := bufio.NewScanner(bytes.NewReader(lsof))
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		val := line[1:]
		switch line[0] {
		case 'p':
			cmd, cur = "", -1
		case 'c':
			cmd = val
		case 'f':
			entries = append(entries, entry{cmd: cmd})
			cur = len(entries) - 1
		case 'd':
			if cur >= 0 {
				entries[cur].dev = val
			}
		case 'n':
			if cur >= 0 {
				entries[cur].name = val
			}
		}
	}
	server := map[string]bool{}
	for _, e := range entries {
		if e.name == sockPath && e.dev != "" {
			server[e.dev] = true
		}
	}
	for _, e := range entries {
		if e.cmd != "VibeNotch" {
			continue
		}
		if peer, ok := strings.CutPrefix(e.name, "->"); ok && server[peer] {
			return true
		}
	}
	return false
}
