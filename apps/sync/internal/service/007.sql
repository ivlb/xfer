ALTER TABLE destinations ADD COLUMN reconcile_failures INTEGER NOT NULL DEFAULT 0;
ALTER TABLE destinations ADD COLUMN reconcile_next_at INTEGER NOT NULL DEFAULT 0;
