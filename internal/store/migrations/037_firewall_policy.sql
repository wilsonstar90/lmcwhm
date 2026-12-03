-- Separate HTTP/autoban exemptions from network port allows. Preserve the
-- meaning of existing manual allows once, without expanding later port rules.
CREATE TABLE fw_exemptions (
 id INTEGER PRIMARY KEY AUTOINCREMENT, ip TEXT NOT NULL, scope TEXT NOT NULL,
 remark TEXT NOT NULL DEFAULT '', expires_at INTEGER NOT NULL DEFAULT 0,
 created_at INTEGER NOT NULL, UNIQUE(ip,scope)
);
INSERT INTO fw_exemptions(ip,scope,remark,expires_at,created_at)
 SELECT ip,sc.scope,remark,expires_at,created_at FROM fw_ips
 CROSS JOIN (SELECT 'autoban' AS scope UNION ALL SELECT 'web' UNION ALL SELECT 'waf') sc
 WHERE list='allow' AND source='manual'
 AND (sc.scope='autoban' OR COALESCE((SELECT CASE WHEN json_valid(value) THEN json_extract(value,'$.enabled') ELSE 0 END FROM settings WHERE key='firewall'),0)=1);
CREATE TABLE fw_auto_decisions (
 id INTEGER PRIMARY KEY AUTOINCREMENT, ip TEXT NOT NULL, site TEXT NOT NULL DEFAULT '',
 scope TEXT NOT NULL, mode TEXT NOT NULL, source TEXT NOT NULL, reason TEXT NOT NULL,
 created_at INTEGER NOT NULL, expires_at INTEGER NOT NULL, released INTEGER NOT NULL DEFAULT 0,
 UNIQUE(ip,site,scope,mode)
);
CREATE INDEX fw_auto_decisions_expiry ON fw_auto_decisions(expires_at);
CREATE INDEX sec_events_site_ban ON sec_events(site,ip,time) WHERE ban_eligible=1;
