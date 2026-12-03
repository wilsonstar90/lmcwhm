-- Historical status codes do not prove a WAF intervention. Preserve history,
-- but only new classified events are eligible for automatic bans.
ALTER TABLE sec_events ADD COLUMN ban_eligible INTEGER NOT NULL DEFAULT 0;
