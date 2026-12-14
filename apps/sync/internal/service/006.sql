CREATE TABLE protected_repositories (
    repository TEXT NOT NULL, endpoint TEXT NOT NULL,
    PRIMARY KEY(repository, endpoint)
);

-- Schema 5 owners do not contain a reliable endpoint. An empty endpoint
-- protects this repository name on all endpoints, including renamed targets.
INSERT INTO protected_repositories(repository,endpoint)
SELECT DISTINCT repository,'' FROM destinations WHERE owner_event_id>0;

INSERT OR IGNORE INTO protected_repositories(repository,endpoint)
SELECT DISTINCT repository,endpoint FROM publish_intents;
