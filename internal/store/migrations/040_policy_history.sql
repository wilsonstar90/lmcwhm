CREATE TABLE fw_decision_history (
 id INTEGER PRIMARY KEY AUTOINCREMENT, decision_id INTEGER NOT NULL DEFAULT 0,
 ip TEXT NOT NULL DEFAULT '', site TEXT NOT NULL DEFAULT '', event TEXT NOT NULL,
 detail TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL
);
CREATE INDEX fw_history_ip_time ON fw_decision_history(ip,created_at);
INSERT INTO fw_decision_history(decision_id,ip,site,event,detail,created_at)
 SELECT id,ip,site,'imported',reason,unixepoch() FROM fw_auto_decisions;
CREATE TRIGGER fw_decision_created AFTER INSERT ON fw_auto_decisions BEGIN
 INSERT INTO fw_decision_history(decision_id,ip,site,event,detail,created_at)
 VALUES(new.id,new.ip,new.site,'created',new.scope||' / '||new.mode||' / '||new.reason,unixepoch());
END;
CREATE TRIGGER fw_decision_updated AFTER UPDATE ON fw_auto_decisions BEGIN
 INSERT INTO fw_decision_history(decision_id,ip,site,event,detail,created_at)
 VALUES(new.id,new.ip,new.site,CASE WHEN new.released=1 AND old.released=0 THEN 'expired' ELSE 'updated' END,new.reason,unixepoch());
END;
CREATE TRIGGER fw_decision_removed AFTER DELETE ON fw_auto_decisions WHEN old.released=0 BEGIN
 INSERT INTO fw_decision_history(decision_id,ip,site,event,detail,created_at)
 VALUES(old.id,old.ip,old.site,'revoked',old.reason,unixepoch());
END;
CREATE TABLE protect_history (
 id INTEGER PRIMARY KEY AUTOINCREMENT, created_at INTEGER NOT NULL,
 before_json TEXT NOT NULL, after_json TEXT NOT NULL
);
ALTER TABLE sec_events ADD COLUMN request_id TEXT NOT NULL DEFAULT '';
ALTER TABLE sec_events ADD COLUMN category TEXT NOT NULL DEFAULT 'security';
CREATE INDEX sec_events_request ON sec_events(request_id) WHERE request_id<>'';
-- Reclassify only the observed successful, direct loopback health-check noise.
-- No WAF rule is disabled; other detections remain security events.
UPDATE sec_events SET category='infrastructure'
 WHERE source='waf' AND ip IN ('127.0.0.1','::1') AND host='127.0.0.1:8080'
 AND method='GET' AND uri='/healthz' AND status=200 AND action='detected'
 AND rule='920350' AND request_id='' AND json_valid(messages)
 AND json_array_length(CASE WHEN json_valid(messages) THEN messages ELSE '[]' END)>0
 AND NOT EXISTS (SELECT 1 FROM json_each(CASE WHEN json_valid(messages) THEN messages ELSE '[]' END) WHERE json_extract(CASE WHEN json_valid(value) THEN value ELSE '{}' END,'$.id') IS NOT '920350');
CREATE TRIGGER fw_manual_created AFTER INSERT ON fw_ips WHEN new.source='manual' BEGIN
 INSERT INTO fw_decision_history(ip,event,detail,created_at) VALUES(new.ip,'manual_added',new.list||' / '||new.remark,unixepoch());
END;
CREATE TRIGGER fw_manual_updated AFTER UPDATE ON fw_ips WHEN new.source='manual' BEGIN
 INSERT INTO fw_decision_history(ip,event,detail,created_at) VALUES(new.ip,'manual_added',new.list||' / '||new.remark,unixepoch());
END;
CREATE TRIGGER fw_manual_removed AFTER DELETE ON fw_ips WHEN old.source='manual' BEGIN
 INSERT INTO fw_decision_history(ip,event,detail,created_at) VALUES(old.ip,CASE WHEN old.expires_at>0 AND old.expires_at<=unixepoch() THEN 'expired' ELSE 'manual_removed' END,old.list||' / '||old.remark,unixepoch());
END;
