ALTER TABLE sessions ADD COLUMN browser_login INTEGER NOT NULL DEFAULT 0 CHECK (browser_login IN (0, 1));
