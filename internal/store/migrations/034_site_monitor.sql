-- Website monitoring: response times, fake crawlers and per-key error counts.
ALTER TABLE site_stats_hourly ADD COLUMN duration_us INTEGER NOT NULL DEFAULT 0;
ALTER TABLE site_stats_hourly ADD COLUMN max_duration_us INTEGER NOT NULL DEFAULT 0;
ALTER TABLE site_stats_hourly ADD COLUMN fake_spider INTEGER NOT NULL DEFAULT 0;
ALTER TABLE site_stats_keys ADD COLUMN duration_us INTEGER NOT NULL DEFAULT 0;
ALTER TABLE site_stats_keys ADD COLUMN errors INTEGER NOT NULL DEFAULT 0;
