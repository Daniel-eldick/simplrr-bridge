package server

import (
	"errors"
	"net"
	"strconv"
	"testing"
)

// 2.0n (j): the Bridge listens on loopback only, never 0.0.0.0 or ":17777".
func TestListenAddr_IsLoopbackOnly(t *testing.T) {
	if got := ListenAddr(DefaultConfig()); got != "127.0.0.1:17777" {
		t.Fatalf("ListenAddr(default) = %q, want 127.0.0.1:17777", got)
	}
}

// Port already taken by another program → a plain error, never another port.
func TestListen_PortInUseFailsLoudly(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	port := busy.Addr().(*net.TCPAddr).Port

	ln, err := Listen(Config{Port: port})
	if err == nil {
		ln.Close()
		t.Fatal("Listen succeeded on a port already in use")
	}
	if !errors.Is(err, ErrPortInUse) {
		t.Fatalf("err = %v, want ErrPortInUse", err)
	}
	if want := "port " + strconv.Itoa(port) + " in use"; !contains(err.Error(), want) {
		t.Fatalf("message %q does not say %q", err.Error(), want)
	}
}

func TestAllowedHosts_MatchTheListenPort(t *testing.T) {
	got := AllowedHosts(DefaultConfig())
	want := []string{"127.0.0.1:17777", "localhost:17777"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("AllowedHosts = %v, want %v", got, want)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
