package service

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"registry-sync/internal/config"
)

func TestRepositoryProtectionWithMixedPolicies(t *testing.T) {
	for _, scenario := range []string{
		"current owner", "unknown fallback response", "second target ID",
		"removed route and renamed target", "unknown intent after restart", "default-only repository",
	} {
		t.Run(scenario, func(t *testing.T) { checkMixedRepository(t, scenario) })
	}
}

func checkMixedRepository(t *testing.T, scenario string) {
	t.Helper()
	uncertain := scenario == "unknown fallback response"
	rename := scenario == "removed route and renamed target" || scenario == "unknown intent after restart"
	defaultOnly := scenario == "default-only repository"
	legacy, legacySource := ownershipRegistry(t, nil)
	modern, modernSource := ownershipRegistry(t, nil)
	subject, _ := legacy.image("subject", nil)
	fallbackTag := strings.Replace(subject, ":", "-", 1)
	var fallbackWrites atomic.Int32
	var legacyRunning atomic.Bool
	dst, target := ownershipRegistry(t, func(w http.ResponseWriter, req *http.Request) bool {
		if legacyRunning.Load() && req.Method == http.MethodPut && strings.HasSuffix(req.URL.Path, "/manifests/"+fallbackTag) {
			fallbackWrites.Add(1)
			if uncertain {
				w.WriteHeader(http.StatusBadGateway)
				return true
			}
		}
		return false
	})

	cfg := lwwConfig(t, legacySource, modernSource, target)
	legacyRoute := &cfg.Policies[0]
	legacyRoute.Repositories = []string{"public/user.xxx"}
	legacyRoute.Include = []string{"stable"}
	legacyRoute.Destinations = append([]config.Destination(nil), legacyRoute.Destinations...)
	legacyRoute.Destinations[0].CollisionPolicy = config.CollisionConflict
	modernRoute := &cfg.Policies[1]
	modernRoute.Repositories = []string{"public/user/xxx"}
	modernRoute.Include = []string{fallbackTag}
	if scenario == "second target ID" {
		// Exercise physical identity inside the service even if the config
		// loader's duplicate-endpoint validation is bypassed.
		alias := cfg.Targets[0]
		alias.ID = "alias"
		cfg.Targets = append(cfg.Targets, alias)
		modernRoute.Destinations[0].Target = alias.ID
	}
	if defaultOnly {
		legacyRoute.Destinations[0].Prefix = "legacy/"
	}
	s := openTest(t, cfg, nil)

	root, _ := legacy.image("referrer", nil)
	legacy.mu.Lock()
	rootBytes, subjectSize := legacy.manifests[root], len(legacy.manifests[subject])
	legacy.mu.Unlock()
	var index map[string]json.RawMessage
	if err := json.Unmarshal(rootBytes, &index); err != nil {
		t.Fatal(err)
	}
	descriptor, err := json.Marshal(fixtureDescriptor{MediaType: oci + "index.v1+json", Digest: subject, Size: subjectSize})
	if err != nil {
		t.Fatal(err)
	}
	index["subject"] = descriptor
	body, err := json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	referrer := digestOf(body)
	legacy.mu.Lock()
	legacy.manifests[referrer] = body
	legacy.mu.Unlock()
	legacy.tag("stable", referrer)
	owned, _ := modern.image("owned", nil)
	modern.tag(fallbackTag, owned)

	if !uncertain && scenario != "second target ID" && scenario != "unknown intent after restart" {
		acceptedOwnership(t, s, "second", "public/user/xxx", fallbackTag, "new", owned)
		runStep(t, s.eventStep)
		runStep(t, s.taskStep)
		assertOwner(t, s, "second", fallbackTag, "new")
		dst.mu.Lock()
		before := dst.tags[fallbackTag]
		dst.mu.Unlock()
		if before != owned {
			t.Fatalf("fixture did not publish current owner: got=%s want=%s", before, owned)
		}
	}
	if scenario == "unknown intent after restart" {
		// Persist an exact unresolved intent without a repository history row,
		// as an older service could leave when interrupted during publication.
		acceptedOwnership(t, s, "second", "public/user/xxx", fallbackTag, "new", owned)
		runStep(t, s.eventStep)
		if err := execute(t.Context(), s.db, `DELETE FROM protected_repositories;
			INSERT INTO publish_intents(endpoint,repository,tag,task_id,digest)
			VALUES(?,'ovlb/user.xxx',?,1,?)`, target.Host, fallbackTag, owned); err != nil {
			t.Fatal(err)
		}
	}
	if rename {
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		modernRoute.Enabled = false
		cfg.Targets[0].ID = "renamed"
		legacyRoute.Destinations[0].Target = "renamed"
		s = openTest(t, cfg, nil)
	}
	if scenario == "unknown intent after restart" {
		// The old revision's already queued task is canceled on restart.
		runStep(t, s.taskStep)
	}

	legacyRunning.Store(true)
	acceptedOwnership(t, s, "source", "public/user.xxx", "stable", "legacy", referrer)
	runStep(t, s.eventStep)
	runStep(t, s.taskStep)
	legacyRunning.Store(false)
	if defaultOnly {
		if fallbackWrites.Load() != 1 {
			t.Fatalf("default-only repository fallback PUTs=%d", fallbackWrites.Load())
		}
		return
	}
	if fallbackWrites.Load() != 0 {
		t.Fatalf("unmanaged fallback PUTs=%d", fallbackWrites.Load())
	}
	var state, code string
	if err := s.db.QueryRow(`SELECT t.state,t.error FROM target_tasks t JOIN batches b ON b.id=t.batch_id
		WHERE b.source='source'`).Scan(&state, &code); err != nil || state != "failed" || code != "unsupported_manifest_subject" {
		t.Fatalf("legacy task state=%s error=%s scan=%v", state, code, err)
	}
	if scenario == "unknown intent after restart" {
		key := tagKey{"renamed", "ovlb/user.xxx", fallbackTag}
		blocked, err := s.publishBlocked(t.Context(), s.db, key, false)
		if err != nil || !blocked {
			t.Fatalf("unknown physical tag after restart: blocked=%v err=%v", blocked, err)
		}
	} else if uncertain {
		duplicate, err := pushOwnership(t, s, "second", "public/user/xxx", fallbackTag, "new", owned)
		if duplicate || err != nil {
			t.Fatalf("independent LWW event should be accepted: duplicate=%v err=%v", duplicate, err)
		}
		assertOwner(t, s, "second", fallbackTag, "new")
	} else if scenario != "second target ID" {
		assertOwner(t, s, "second", fallbackTag, "new")
		dst.mu.Lock()
		got := dst.tags[fallbackTag]
		dst.mu.Unlock()
		if got != owned {
			t.Fatalf("legacy fallback changed current LWW digest: got=%s want=%s", got, owned)
		}
	}
}

func TestRepositoryProtectionMigratesSchema5Owner(t *testing.T) {
	_, legacy := ownershipRegistry(t, nil)
	_, target := ownershipRegistry(t, nil)
	cfg := testConfig(t, legacy, target)
	db, lock, err := openDB(t.Context(), cfg.Storage.Path, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close(); _ = lock.Close() })
	if err := execute(t.Context(), db, `CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY,checksum TEXT NOT NULL,applied_at INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for i, migration := range migrations[:5] {
		if err := execute(t.Context(), db, migration); err != nil {
			t.Fatal(err)
		}
		if err := execute(t.Context(), db, `INSERT INTO schema_migrations VALUES(?,?,0)`, i+1, checksum(migration)); err != nil {
			t.Fatal(err)
		}
	}
	if err := execute(t.Context(), db, `INSERT INTO destinations
		(target,repository,tag,source,source_repository,digest,generation,revision,owner_event_id)
		VALUES('old-id','demo','tagged','source','demo','content',1,'old-revision',1)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	s := openTest(t, cfg, nil)
	var endpoint string
	if err := s.db.QueryRow(`SELECT endpoint FROM protected_repositories WHERE repository='demo'`).Scan(&endpoint); err != nil || endpoint != "" {
		t.Fatalf("migration did not preserve protection for an unknown endpoint: endpoint=%q err=%v", endpoint, err)
	}
	strict, err := s.strictRepository(t.Context(), tagKey{"target", "demo", "different-tag"}, false)
	if err != nil || !strict {
		t.Fatalf("schema 5 owner lost protection after renaming: strict=%v err=%v", strict, err)
	}
	strict, err = s.strictRepository(t.Context(), tagKey{"target", "another-repo", "different-tag"}, false)
	if err != nil || strict {
		t.Fatalf("unrelated repository became protected: strict=%v err=%v", strict, err)
	}
}
