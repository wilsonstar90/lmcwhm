package auth

import (
	"context"
	"github.com/wilsonstar90/lmcwhm/internal/store"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAccountIPIsolationAndSharedCeiling(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sv := New(st)
	ctx := context.Background()
	if err := sv.CreateUser(ctx, "alice", "password123", true); err != nil {
		t.Fatal(err)
	}
	if err := sv.CreateUser(ctx, "bob", "password123", false); err != nil {
		t.Fatal(err)
	}
	in := LoginInput{Username: "alice", Password: "wrong", IP: "192.0.2.1", Scope: "account_ip", MaxFails: 2, IPMaxFails: 4, LockWindow: time.Minute, SessionTTL: time.Hour}
	for range 2 {
		sv.Login(ctx, in)
	}
	if _, _, err := sv.Login(ctx, in); err != ErrLocked {
		t.Fatal("account ceiling", err)
	}
	in.Username = "bob"
	in.Password = "password123"
	if _, _, err := sv.Login(ctx, in); err != nil {
		t.Fatal("NAT neighbor locked", err)
	}
	in.Username = "other"
	in.Password = "wrong"
	for range 2 {
		sv.Login(ctx, in)
	}
	in.Username = "bob"
	in.Password = "password123"
	if _, _, err := sv.Login(ctx, in); err != ErrLocked {
		t.Fatal("IP total bypassed", err)
	}
}
func TestConcurrentLoginThreshold(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sv := New(st)
	in := LoginInput{Username: "missing", Password: "wrong", IP: "192.0.2.1", Scope: "account_ip", MaxFails: 2, IPMaxFails: 10, LockWindow: time.Minute, SessionTTL: time.Hour}
	var rejected, locked atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := sv.Login(context.Background(), in)
			if err == ErrLocked {
				locked.Add(1)
			} else if err == ErrBadCredentials {
				rejected.Add(1)
			} else {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if rejected.Load() != 2 || locked.Load() != 6 {
		t.Fatal("parallel threshold bypass", rejected.Load(), locked.Load())
	}
}
