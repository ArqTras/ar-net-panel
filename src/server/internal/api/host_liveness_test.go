package api

import (
	"errors"
	"syscall"
	"testing"
)

func TestIsReachableTCPError(t *testing.T) {
	if !isReachableTCPError(errors.New("dial tcp 192.168.2.10:445: connect: connection refused")) {
		t.Fatal("expected connection refused to count as reachable")
	}
	if !isReachableTCPError(syscall.ECONNREFUSED) {
		t.Fatal("expected ECONNREFUSED")
	}
	if isReachableTCPError(errors.New("i/o timeout")) {
		t.Fatal("timeout must not count as reachable")
	}
	if isReachableTCPError(errors.New("no route to host")) {
		t.Fatal("no route must not count as reachable")
	}
}
