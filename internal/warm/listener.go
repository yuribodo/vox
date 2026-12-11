package warm

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The supervisor picks a free port, but whisper-server binds it only after
// loading its model. Until then another local user could bind the port and
// collect the secret token from the health poll, so the poll waits until
// every listener on the port is a socket of the whisper-server process. This
// closes only that path: the token is also on whisper-server's command line,
// which other local users can read unless /proc is mounted with hidepid=2
// (see the --request-path comment in warm.go).

type listener struct {
	uid   int
	inode uint64
}

// ownedListener reports whether port is listening and every listener on it,
// at any address, is a socket of pid owned by the current user. A listener of
// any other process is an error. It needs Linux /proc and fails elsewhere.
func ownedListener(port, pid int) (bool, error) {
	var listeners []listener
	for _, table := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		file, err := os.Open(table)
		if errors.Is(err, os.ErrNotExist) && table == "/proc/net/tcp6" {
			continue // IPv6 is disabled
		}
		if err != nil {
			return false, err
		}
		found, err := listenersOn(file, port)
		file.Close()
		if err != nil {
			return false, fmt.Errorf("%s: %w", table, err)
		}
		listeners = append(listeners, found...)
	}
	if len(listeners) == 0 {
		return false, nil
	}
	inodes, err := socketInodes(pid)
	if err != nil {
		return false, err
	}
	return checkListeners(listeners, inodes, os.Getuid(), port)
}

func checkListeners(listeners []listener, inodes map[uint64]bool, uid, port int) (bool, error) {
	for _, l := range listeners {
		if l.uid != uid || !inodes[l.inode] {
			return false, fmt.Errorf("port %d is held by another process (uid %d)", port, l.uid)
		}
	}
	return len(listeners) > 0, nil
}

// listenersOn returns the sockets in state LISTEN (0A) on port from a
// /proc/net/tcp or /proc/net/tcp6 table.
func listenersOn(r io.Reader, port int) ([]listener, error) {
	var listeners []listener
	scanner := bufio.NewScanner(r)
	for first := true; scanner.Scan(); first = false {
		fields := strings.Fields(scanner.Text())
		if first || len(fields) == 0 {
			continue // header
		}
		if len(fields) < 10 {
			return nil, errors.New("short socket table line")
		}
		_, localPort, found := strings.Cut(fields[1], ":")
		parsedPort, err := strconv.ParseUint(localPort, 16, 16)
		if !found || err != nil {
			return nil, fmt.Errorf("bad local address %q", fields[1])
		}
		if int(parsedPort) != port || fields[3] != "0A" {
			continue
		}
		uid, err := strconv.Atoi(fields[7])
		if err != nil {
			return nil, fmt.Errorf("bad uid %q", fields[7])
		}
		inode, err := strconv.ParseUint(fields[9], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("bad inode %q", fields[9])
		}
		listeners = append(listeners, listener{uid: uid, inode: inode})
	}
	return listeners, scanner.Err()
}

// socketInodes returns the inodes of the sockets pid has open.
func socketInodes(pid int) (map[uint64]bool, error) {
	dir := filepath.Join("/proc", strconv.Itoa(pid), "fd")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	inodes := map[uint64]bool{}
	for _, entry := range entries {
		target, err := os.Readlink(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue // closed meanwhile
		}
		if value, ok := strings.CutPrefix(target, "socket:["); ok {
			if inode, err := strconv.ParseUint(strings.TrimSuffix(value, "]"), 10, 64); err == nil {
				inodes[inode] = true
			}
		}
	}
	return inodes, nil
}
