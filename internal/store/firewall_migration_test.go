package store

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"testing"
)

func TestFirewallUpgradePreservesRowsAndQuarantinesLegacyEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	names, err := fs.Glob(migrationFS, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	for _, name := range names {
		var version int
		fmt.Sscanf(filepath.Base(name), "%d_", &version)
		if version > 34 {
			break
		}
		body, _ := migrationFS.ReadFile(name)
		if _, err := db.Exec(string(body)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for _, q := range []string{
		`CREATE TABLE schema_version(version INTEGER NOT NULL)`, `INSERT INTO schema_version VALUES(34)`,
		`INSERT INTO settings(key,value) VALUES('firewall','{"enabled":true}')`,
		`INSERT INTO fw_ips(id,ip,list,source,remark,expires_at,created_at) VALUES(41,'192.0.2.1','block','feed:a','original',123456,100)`,
		`INSERT INTO fw_ips(ip,list,source,remark,expires_at,created_at) VALUES('198.51.100.1','allow','manual','legacy allow',0,100)`,
		`INSERT INTO sec_events(time,ip,source,action,rule,message) VALUES(100,'192.0.2.1','waf','blocked','942100','legacy')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var id, expiry int
	var remark string
	if err := st.DB.QueryRow(`SELECT id,remark,expires_at FROM fw_ips WHERE source='feed:a'`).Scan(&id, &remark, &expiry); err != nil || id != 41 || remark != "original" || expiry != 123456 {
		t.Fatalf("migration changed row: %d %s %d %v", id, remark, expiry, err)
	}
	var exemptions int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM fw_exemptions WHERE ip='198.51.100.1'`).Scan(&exemptions); err != nil || exemptions != 3 {
		t.Fatal("legacy allow scopes lost", exemptions, err)
	}
	var eligible int
	if err := st.DB.QueryRow(`SELECT ban_eligible FROM sec_events`).Scan(&eligible); err != nil || eligible != 0 {
		t.Fatalf("legacy evidence trusted: %d %v", eligible, err)
	}
	if _, err := st.DB.Exec(`INSERT INTO fw_ips(ip,list,source,created_at) VALUES('192.0.2.1','block','feed:b',101)`); err != nil {
		t.Fatal(err)
	}
	if err := st.migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestDisabledFirewallMigrationDoesNotCreateNewWebBypasses(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE TABLE settings(key TEXT,value TEXT)`,
		`CREATE TABLE fw_ips(ip TEXT,list TEXT,source TEXT,remark TEXT,expires_at INTEGER,created_at INTEGER)`,
		`CREATE TABLE sec_events(site TEXT,ip TEXT,time INTEGER,ban_eligible INTEGER)`,
		`INSERT INTO settings VALUES('firewall','{"enabled":false}')`,
		`INSERT INTO fw_ips VALUES('192.0.2.1','allow','manual','legacy',0,0)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	b, err := migrationFS.ReadFile("migrations/037_firewall_policy.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(b)); err != nil {
		t.Fatal(err)
	}
	var n int
	var scope string
	if err := db.QueryRow(`SELECT COUNT(*),scope FROM fw_exemptions`).Scan(&n, &scope); err != nil || n != 1 || scope != "autoban" {
		t.Fatal("upgrade weakened WAF", n, scope, err)
	}
}
