package server

import (
	"bytes"
	"context"
	"github.com/wilsonstar90/lmcwhm/internal/protect"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProtectionPreviewDoesNotMutateOrAcceptUnknownSites(t *testing.T) {
	e := networkEnv(t)
	e.srv.Protect = protect.New(e.srv.Store, nil, e.srv.Firewall)
	if _, err := e.srv.Store.DB.Exec(`INSERT INTO sites(domain,type,root,created_at,updated_at) VALUES('a.test','static','/unused',0,0)`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body string
		code int
	}{
		{`{"items":{"a.test":{"on":true,"observe":true,"cc":20}}}`, 200},
		{`{"items":{"unknown.test":{"on":true}}}`, 400},
		{`{"items":{"a.test":{"cc":-1}}}`, 400},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/protect/sites/preview", bytes.NewBufferString(tc.body))
		e.srv.handlePreviewProtectSites(w, r)
		if w.Code != tc.code {
			t.Fatal(w.Code, w.Body.String())
		}
		if tc.code == 200 && !strings.Contains(w.Body.String(), `"applied":false`) {
			t.Fatal(w.Body.String())
		}
	}
	saved, err := e.srv.Protect.Sites(context.Background())
	if err != nil || len(saved) != 0 {
		t.Fatal("preview mutated policy", saved, err)
	}
	var n int
	e.srv.Store.DB.QueryRow(`SELECT COUNT(*) FROM settings WHERE key='protect_rollback'`).Scan(&n)
	if n != 0 {
		t.Fatal("preview consumed rollback")
	}
}
