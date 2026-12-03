-- Keep independent memberships when multiple feeds or administrators name an IP.
-- Existing IDs are retained. Refresh feeds to recover memberships lost before
-- this migration. Downgrading requires restoring the pre-upgrade database.
CREATE TABLE fw_ips_sources (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 ip TEXT NOT NULL,
 list TEXT NOT NULL,
 source TEXT NOT NULL DEFAULT 'manual',
 remark TEXT NOT NULL DEFAULT '',
 expires_at INTEGER NOT NULL DEFAULT 0,
 created_at INTEGER NOT NULL,
 UNIQUE(ip, list, source)
);
INSERT INTO fw_ips_sources SELECT id,ip,list,source,remark,expires_at,created_at FROM fw_ips;
DROP TABLE fw_ips;
ALTER TABLE fw_ips_sources RENAME TO fw_ips;
CREATE INDEX fw_ips_expiry ON fw_ips(expires_at);
