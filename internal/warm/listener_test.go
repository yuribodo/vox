package warm

import (
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
)

const procTCP = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 111 1 0000000000000000 100 0 0 10 0
   1: 0100007F:1F90 0100007F:D431 01 00000000:00000000 00:00000000 00000000  1000        0 222 1 0000000000000000 20 4 30 10 -1
   2: 00000000:1F91 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 333 1 0000000000000000 100 0 0 10 0
`

const procTCP6 = `  sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000000000000000000000000000:1F90 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1001        0 444 1 0000000000000000 100 0 0 10 0
`

func TestListenersOnParsesProcTables(t *testing.T) {
	got, err := listenersOn(strings.NewReader(procTCP), 0x1F90)
	if err != nil || len(got) != 1 || got[0] != (listener{uid: 1000, inode: 111}) {
		t.Fatalf("tcp listeners = %+v, err = %v", got, err)
	}
	got, err = listenersOn(strings.NewReader(procTCP6), 0x1F90)
	if err != nil || len(got) != 1 || got[0] != (listener{uid: 1001, inode: 444}) {
		t.Fatalf("tcp6 listeners = %+v, err = %v", got, err)
	}
	if _, err := listenersOn(strings.NewReader("header\n 0: junk\n"), 1); err == nil {
		t.Fatal("a malformed table must be an error")
	}
	child := map[uint64]bool{111: true}
	if ok, err := checkListeners([]listener{{1000, 111}}, child, 1000, 8080); !ok || err != nil {
		t.Fatalf("the child's own listener: ok=%v err=%v", ok, err)
	}
	if ok, err := checkListeners(nil, child, 1000, 8080); ok || err != nil {
		t.Fatalf("no listener yet: ok=%v err=%v", ok, err)
	}
	// A dual-stack listener of another user, or a socket of another process
	// of the same user, must never receive the token.
	for _, listeners := range [][]listener{{{1000, 111}, {1001, 444}}, {{1000, 999}}, {{1001, 111}}} {
		if ok, err := checkListeners(listeners, child, 1000, 8080); ok || err == nil {
			t.Errorf("%+v accepted", listeners)
		}
	}
}

func TestOwnedListenerRejectsPortBoundByAnotherProcess(t *testing.T) {
	if _, err := os.Stat("/proc/net/tcp"); err != nil {
		t.Skip("needs Linux /proc")
	}
	bound, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer bound.Close()
	port := bound.Addr().(*net.TCPAddr).Port
	// The listener belongs to this test process, not to the "server" child.
	server := exec.Command("sleep", "30")
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Process.Kill(); _ = server.Wait() }()
	if ok, err := ownedListener(port, server.Process.Pid); ok || err == nil || !strings.Contains(err.Error(), "another process") {
		t.Fatalf("pre-bound port: ok=%v err=%v", ok, err)
	}
	if ok, err := ownedListener(port, os.Getpid()); !ok || err != nil {
		t.Fatalf("own listener: ok=%v err=%v", ok, err)
	}
	free, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := ownedListener(free, server.Process.Pid); ok || err != nil {
		t.Fatalf("unbound port: ok=%v err=%v", ok, err)
	}
}
