package cfdns

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSyncCanonicalIPv6DoesNotMutate(t *testing.T) {
	writes := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writes++
		}
		w.Write([]byte(`{"success":true,"result":[{"id":"existing","mode":"whitelist","notes":"lmcwhm","configuration":{"target":"ip6","value":"2001:0db8:0000:0000:0000:0000:0000:0001"}}]}`))
	}))
	defer ts.Close()
	old := BaseURL
	BaseURL = ts.URL
	defer func() { BaseURL = old }()
	a, d, _, err := New("synthetic").SyncAccess(context.Background(), "test", nil, []string{"2001:db8::1"})
	if err != nil || writes != 0 || a != 0 || d != 0 {
		t.Fatalf("writes=%d +%d -%d err=%v", writes, a, d, err)
	}
}

func TestFailedCloudAdditionPreservesExistingRules(t *testing.T) {
	deleted := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			w.Write([]byte(`{"success":true,"result":[{"id":"old","mode":"block","notes":"lmcwhm","configuration":{"target":"ip","value":"192.0.2.1"}}]}`))
		case "POST":
			w.WriteHeader(500)
			w.Write([]byte(`{"success":false,"errors":[{"message":"synthetic failure"}]}`))
		case "DELETE":
			deleted = true
			w.Write([]byte(`{"success":true,"result":{}}`))
		}
	}))
	defer ts.Close()
	old := BaseURL
	BaseURL = ts.URL
	defer func() { BaseURL = old }()
	if _, _, _, err := New("synthetic").SyncBlocks(context.Background(), "z", []string{"192.0.2.2"}); err == nil {
		t.Fatal("ignored failure")
	}
	if deleted {
		t.Fatal("removed existing protection before successful addition")
	}
}
func TestCloudModeChangeUsesPatch(t *testing.T) {
	var methods []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		if r.Method == "GET" {
			w.Write([]byte(`{"success":true,"result":[{"id":"old","mode":"block","notes":"lmcwhm","configuration":{"target":"ip","value":"192.0.2.1"}}]}`))
		} else {
			w.Write([]byte(`{"success":true,"result":{}}`))
		}
	}))
	defer ts.Close()
	old := BaseURL
	BaseURL = ts.URL
	defer func() { BaseURL = old }()
	if _, _, _, err := New("synthetic").SyncAccess(context.Background(), "z", nil, []string{"192.0.2.1"}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(methods, ",") != "GET,PATCH" {
		t.Fatalf("unsafe mode update: %v", methods)
	}
}

func TestCloudRejectsUnrepresentablePrecedence(t *testing.T) {
	called := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.Write([]byte(`{"success":true,"result":[]}`))
	}))
	defer ts.Close()
	old := BaseURL
	BaseURL = ts.URL
	defer func() { BaseURL = old }()
	if _, _, _, err := New("synthetic").SyncAccess(context.Background(), "z", []string{"192.0.2.1"}, []string{"192.0.2.0/24"}); err == nil {
		t.Fatal("accepted incompatible precedence")
	}
	if called {
		t.Fatal("contacted provider before rejecting incompatible policy")
	}
}

func TestReadBackRejectsMissingAndMismatchedRules(t *testing.T) {
	body := `{"success":true,"result":[]}`
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("verification mutated provider")
		}
		w.Write([]byte(body))
	}))
	defer ts.Close()
	old := BaseURL
	BaseURL = ts.URL
	defer func() { BaseURL = old }()
	c := New("synthetic")
	if err := c.VerifyAccess(context.Background(), "z", []string{"192.0.2.1"}, nil); err == nil {
		t.Fatal("missing rule acknowledged")
	}
	body = `{"success":true,"result":[{"id":"x","notes":"lmcwhm","mode":"whitelist","configuration":{"target":"ip","value":"192.0.2.1"}}]}`
	if err := c.VerifyAccess(context.Background(), "z", []string{"192.0.2.1"}, nil); err == nil {
		t.Fatal("wrong action acknowledged")
	}
	if err := c.VerifyAccess(context.Background(), "z", nil, []string{"192.0.2.1"}); err != nil {
		t.Fatal(err)
	}
}
