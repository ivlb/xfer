ALTER TABLE destinations ADD COLUMN owner_event_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE destinations ADD COLUMN publish_endpoint TEXT NOT NULL DEFAULT '';
ALTER TABLE target_tasks ADD COLUMN owner_event_id INTEGER NOT NULL DEFAULT 0;

CREATE TABLE publish_intents (
    endpoint TEXT NOT NULL, repository TEXT NOT NULL, tag TEXT NOT NULL,
    task_id INTEGER NOT NULL REFERENCES target_tasks(id), digest TEXT NOT NULL,
    PRIMARY KEY(endpoint, repository, tag)
);