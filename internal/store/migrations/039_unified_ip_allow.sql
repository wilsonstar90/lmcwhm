-- Retain original scopes, remarks and expiries for upgrade review/recovery.
CREATE TABLE fw_exemptions_legacy AS SELECT * FROM fw_exemptions;
-- A manual IP whitelist is global. Preserve the longest lifetime of the
-- existing manual entry and all still-active scope exemptions.
INSERT INTO fw_ips(ip,list,source,remark,expires_at,created_at)
 SELECT ip,'allow','manual',MAX(remark),
 CASE WHEN MIN(expires_at)=0 THEN 0 ELSE MAX(expires_at) END,MIN(created_at)
 FROM fw_exemptions WHERE expires_at=0 OR expires_at>unixepoch() GROUP BY ip
 ON CONFLICT(ip,list,source) DO UPDATE SET
 expires_at=CASE WHEN fw_ips.expires_at=0 OR excluded.expires_at=0 THEN 0 ELSE MAX(fw_ips.expires_at,excluded.expires_at) END,
 remark=CASE WHEN fw_ips.remark='' THEN excluded.remark ELSE fw_ips.remark END;
DELETE FROM fw_exemptions;
