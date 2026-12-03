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
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM fw_exemptions WHERE ip='198.51.100.1'`).Scan(&exemptions); err != nil || exemptions != 0 {
		t.Fatal("legacy scopes not unified", exemptions, err)
	}
	var preserved int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM fw_ips WHERE ip='198.51.100.1' AND list='allow' AND source='manual' AND remark='legacy allow' AND expires_at=0`).Scan(&preserved); err != nil || preserved != 1 {
		t.Fatal("lost manual allow", err)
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

func TestUnifiedAllowMigrationExpiryAndArchive(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "unified.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE TABLE fw_ips(id INTEGER PRIMARY KEY,ip TEXT,list TEXT,source TEXT,remark TEXT,expires_at INTEGER,created_at INTEGER,UNIQUE(ip,list,source))`,
		`CREATE TABLE fw_exemptions(id INTEGER PRIMARY KEY,ip TEXT,scope TEXT,remark TEXT,expires_at INTEGER,created_at INTEGER)`,
		`INSERT INTO fw_ips(ip,list,source,remark,expires_at,created_at) VALUES('192.0.2.1','allow','manual','existing',unixepoch()+100,1),('192.0.2.1','block','feed:test','independent',0,1)`,
		`INSERT INTO fw_exemptions VALUES(1,'192.0.2.1','web','web',unixepoch()+200,2),(2,'192.0.2.1','waf','permanent',0,3),(3,'192.0.2.2','autoban','expired',1,1),(4,'192.0.2.3','web','short',unixepoch()+100,4),(5,'192.0.2.3','waf','long',unixepoch()+500,5)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	body, err := migrationFS.ReadFile("migrations/039_unified_ip_allow.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(string(body)); err != nil {
		t.Fatal(err)
	}
	var expiry int64
	var remark string
	if err = db.QueryRow(`SELECT expires_at,remark FROM fw_ips WHERE ip='192.0.2.1' AND list='allow'`).Scan(&expiry, &remark); err != nil || expiry != 0 || remark != "existing" {
		t.Fatal(expiry, remark, err)
	}
	var n int
	for _, tc := range []struct {
		query string
		want  int
	}{
		{`SELECT COUNT(*) FROM fw_exemptions_legacy`, 5}, {`SELECT COUNT(*) FROM fw_exemptions`, 0},
		{`SELECT COUNT(*) FROM fw_ips WHERE ip='192.0.2.2'`, 0}, {`SELECT COUNT(*) FROM fw_ips WHERE source='feed:test'`, 1},
		{`SELECT COUNT(*) FROM fw_ips WHERE ip='192.0.2.3' AND expires_at > unixepoch()+400`, 1},
	} {
		if err = db.QueryRow(tc.query).Scan(&n); err != nil || n != tc.want {
			t.Fatal(tc.query, n, err)
		}
	}
}
