package webenv

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestWaitPortFree(t *testing.T) {
	ln, err := net.Listen("tcp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	go func() {
		time.Sleep(150 * time.Millisecond)
		ln.Close()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := waitPortFree(ctx, []int{port}); err != nil {
		t.Fatal(err)
	}
}

func TestWaitPortFreeTimeout(t *testing.T) {
	ln, err := net.Listen("tcp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if err := waitPortFree(ctx, []int{port}); !errors.Is(err, ErrPortBusy) {
		t.Fatalf("expected port-busy error, got %v", err)
	}
}
