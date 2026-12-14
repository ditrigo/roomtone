ALTER TABLE settings ADD COLUMN wifi_quality TEXT CHECK (wifi_quality IN ('original', 'compatible', 'economy'));
ALTER TABLE settings ADD COLUMN mobile_quality TEXT CHECK (mobile_quality IN ('original', 'compatible', 'economy'));
ALTER TABLE settings ADD COLUMN download_quality TEXT NOT NULL DEFAULT 'original' CHECK (download_quality IN ('original', 'compatible', 'economy'));
