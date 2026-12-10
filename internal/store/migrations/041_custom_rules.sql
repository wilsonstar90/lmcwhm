-- Independent HTTP custom rules, including rule-only named IP lists.
CREATE TABLE custom_rules_state (
    id INTEGER PRIMARY KEY CHECK(id=1),
    document TEXT NOT NULL
);
CREATE TABLE custom_rules_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at INTEGER NOT NULL,
    before_json TEXT NOT NULL,
    after_json TEXT NOT NULL
);

-- A reviewed rule may not lose its selected page during a concurrent deletion.
CREATE TRIGGER custom_rules_page_dependency BEFORE DELETE ON error_pages
WHEN EXISTS (
 SELECT 1 FROM custom_rules_state, json_each(document, '$.rules')
 WHERE CAST(json_extract(json_each.value, '$.page_id') AS INTEGER)=OLD.id
)
BEGIN
 SELECT RAISE(ABORT, 'customrules.page_in_use');
END;

CREATE INDEX sec_events_custom_rule ON sec_events(rule,time) WHERE source='custom';
