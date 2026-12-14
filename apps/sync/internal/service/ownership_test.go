package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"registry-sync/internal/config"
	"registry-sync/internal/httpapi"
	"registry-sync/internal/model"
)

type requestHook func(http.ResponseWriter, *http.Request) bool

func ownershipRegistry(t *testing.T, hook requestHook) (*fixtureRegistry, config.Registry) {
	t.Helper()
	r := &fixtureRegistry{manifests: map[string][]byte{}, blobs: map[string][]byte{}, tags: map[string]string{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if hook != nil && hook(w, q) {
			return
		}
		if repo, rest, ok := strings.Cut(strings.TrimPrefix(q.URL.Path, "/v2/"), "/manifests/"); ok && repo != "demo" {
			q.URL.Path = "/v2/demo/manifests/" + rest
		}
		if repo, rest, ok := strings.Cut(strings.TrimPrefix(q.URL.Path, "/v2/"), "/blobs/"); ok && repo != "demo" {
			q.URL.Path = "/v2/demo/blobs/" + rest
		}
		r.serve(w, q)
	}))
	t.Cleanup(server.Close)
	return r, config.Registry{Host: strings.TrimPrefix(server.URL, "http://"), PlainHTTP: true}
}

func lwwConfig(t *testing.T, a, b, target config.Registry) *config.Config {
	t.Helper()
	cfg := testConfig(t, a, target)
	cfg.HTTP.MaxBodyBytes = 1 << 20
	b.ID = "second"
	cfg.Sources = append(cfg.Sources, config.Source{Registry: b, EventTypePrefix: "zotregistry"})
	for i := range cfg.Sources {
		cfg.Sources[i].Type = config.SourceZot
		cfg.Sources[i].EventSource = "https://source.fixture.invalid"
		cfg.Sources[i].WebhookTokenEnv = "TEST_OWNERSHIP_TOKEN"
	}
	cfg.Policies[0].Repositories = []string{"public/**"}
	cfg.Policies[0].Include = nil
	cfg.Policies[0].Destinations = []config.Destination{{
		Target: "target", StripPrefix: "public/", Prefix: "ovlb/", PathMode: config.PathDotFlatten, CollisionPolicy: config.CollisionLastWriteWins,
	}}
	policy := cfg.Policies[0]
	policy.ID, policy.Source = "other", b.ID
	cfg.Policies = append(cfg.Policies, policy)
	return cfg
}

func pushOwnership(t *testing.T, s *Service, source, repo, tag, id, dig string) (bool, error) {
	t.Helper()
	return s.Submit(t.Context(), model.Event{SourceID: source, Provider: config.SourceZot, Source: "https://source.fixture.invalid",
		Type: "zotregistry.image.updated", ID: id, Repository: repo, Reference: tag, Digest: dig, Hash: id})
}

func acceptedOwnership(t *testing.T, s *Service, source, repo, tag, id, dig string) {
	t.Helper()
	if repeat, err := pushOwnership(t, s, source, repo, tag, id, dig); err != nil || repeat {
		t.Fatalf("submit %s: repeat=%v err=%v", id, repeat, err)
	}
}

func waitOwnership(t *testing.T, ready <-chan struct{}) {
	t.Helper()
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not reach barrier")
	}
}

func assertOwner(t *testing.T, s *Service, source, tag, id string) {
	t.Helper()
	var owner, event string
	if err := s.db.QueryRow(`SELECT d.source,e.ce_id FROM destinations d JOIN events e ON e.id=d.owner_event_id
		WHERE d.repository='ovlb/user.xxx' AND d.tag=?`, tag).Scan(&owner, &event); err != nil || owner != source || event != id {
		t.Fatalf("owner=%s event=%s err=%v", owner, event, err)
	}
}

func assertPublished(t *testing.T, r *fixtureRegistry, digests ...string) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if strings.Join(r.published, ",") != strings.Join(digests, ",") {
		t.Fatalf("published=%v want=%v", r.published, digests)
	}
}

func TestOwnershipLateCopyAndABA(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var once, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	a, srcA := ownershipRegistry(t, func(_ http.ResponseWriter, q *http.Request) bool {
		if q.Method == http.MethodGet && strings.Contains(q.URL.Path, "/manifests/sha256:") {
			once.Do(func() { close(entered); <-release })
		}
		return false
	})
	b, srcB := ownershipRegistry(t, nil)
	dst, target := ownershipRegistry(t, nil)
	cfg := lwwConfig(t, srcA, srcB, target)
	s := openTest(t, cfg, nil)
	digA, _ := a.image("a", nil)
	digB, _ := b.image("b", nil)
	a.tag("stable", digA)
	b.tag("stable", digB)
	const first, second = "public/user.xxx", "public/user/xxx"
	acceptedOwnership(t, s, "source", first, "stable", "z-last-text", digA)
	runStep(t, s.eventStep)
	done := make(chan error, 1)
	go func() { _, err := s.taskStep(t.Context()); done <- err }()
	waitOwnership(t, entered)
	acceptedOwnership(t, s, "second", second, "stable", "a-first-text", digB)
	if repeat, err := pushOwnership(t, s, "source", first, "stable", "z-last-text", digA); err != nil || !repeat {
		t.Fatalf("replay %v %v", repeat, err)
	}
	runStep(t, s.eventStep)
	runStep(t, s.taskStep)
	unblock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	assertOwner(t, s, "second", "stable", "a-first-text")
	assertPublished(t, dst, digB)
	if old, err := s.Batch(t.Context(), 1); err != nil || old.State != "superseded" || old.Tasks[0].Repository != "ovlb/user.xxx" {
		t.Fatalf("old batch: %+v %v", old, err)
	}
	acceptedOwnership(t, s, "source", first, "stable", "return-a", digA)
	runStep(t, s.eventStep)
	runStep(t, s.taskStep)
	assertOwner(t, s, "source", "stable", "return-a")
	assertPublished(t, dst, digB, digA)
	var round, generation int
	if err := s.db.QueryRow(`SELECT round,generation FROM batches WHERE id=3`).Scan(&round, &generation); err != nil || round != 1 || generation != 1 {
		t.Fatalf("new round=%d generation=%d err=%v", round, generation, err)
	}
	// Both sources are still visible. Repeated observations can repair only A.
	for _, key := range []tagKey{{"second", second, "stable"}, {"source", first, "stable"}, {"second", second, "stable"}} {
		if err := s.queueObservation(t.Context(), key, true); err != nil {
			t.Fatal(err)
		}
	}
	assertOwner(t, s, "source", "stable", "return-a")
	n, err := s.notification(t.Context(), 2, "release")
	if err != nil || n != nil {
		t.Fatalf("outdated notice: %+v %v", n, err)
	}
	if n, err := s.notification(t.Context(), 3, "release"); err != nil || n == nil ||
		!strings.HasSuffix(n.Targets[0].Image, "/ovlb/user.xxx:stable") || n.Digest != digA {
		t.Fatalf("current notice: %+v %v", n, err)
	}
	dst.tag("stable", digB)
	for _, key := range []tagKey{{"second", second, "stable"}, {"source", first, "stable"}, {"second", second, "stable"}} {
		if err := s.queueObservation(t.Context(), key, true); err != nil {
			t.Fatal(err)
		}
	}
	runStep(t, s.taskStep)
	assertPublished(t, dst, digB, digA, digA)
	assertOwner(t, s, "source", "stable", "return-a")
}

func TestOwnershipPublishOrdersAcceptance(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var once, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	a, srcA := ownershipRegistry(t, nil)
	b, srcB := ownershipRegistry(t, nil)
	dst, target := ownershipRegistry(t, func(_ http.ResponseWriter, q *http.Request) bool {
		if q.Method == http.MethodPut && strings.HasSuffix(q.URL.Path, "/manifests/stable") {
			once.Do(func() { close(entered); <-release })
		}
		return false
	})
	s := openTest(t, lwwConfig(t, srcA, srcB, target), nil)
	digA, _ := a.image("a", nil)
	digB, _ := b.image("b", nil)
	a.tag("stable", digA)
	b.tag("stable", digB)
	acceptedOwnership(t, s, "source", "public/user.xxx", "stable", "old", digA)
	runStep(t, s.eventStep)
	taskDone := make(chan error, 1)
	go func() { _, err := s.taskStep(t.Context()); taskDone <- err }()
	waitOwnership(t, entered)
	// Another key can commit while the original publication is in flight.
	acceptedOwnership(t, s, "second", "public/user/xxx", "other", "independent", digB)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Submit(ctx, model.Event{SourceID: "second", Type: "zotregistry.image.updated", ID: "timed-out",
		Repository: "public/user/xxx", Reference: "stable", Digest: digB, Hash: "timed-out"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("acceptance during blocked publication: %v", err)
	}
	newEvent := make(chan error, 1)
	go func() {
		_, err := pushOwnership(t, s, "second", "public/user/xxx", "stable", "new", digB)
		newEvent <- err
	}()
	assertOwner(t, s, "source", "stable", "old")
	unblock()
	if err := <-taskDone; err != nil {
		t.Fatal(err)
	}
	if err := <-newEvent; err != nil {
		t.Fatal(err)
	}
	assertOwner(t, s, "second", "stable", "new")
	if old, err := s.Batch(t.Context(), 1); err != nil || old.State != "succeeded" {
		t.Fatalf("earlier publication not settled: %+v %v", old, err)
	}
	runStep(t, s.eventStep)
	runStep(t, s.eventStep)
	runStep(t, s.taskStep)
	assertPublished(t, dst, digA, digB)
}

func TestOwnershipUnknownHTTPAndRestart(t *testing.T) {
	a, srcA := ownershipRegistry(t, nil)
	b, srcB := ownershipRegistry(t, nil)
	late := make(chan string, 1)
	dst, target := ownershipRegistry(t, func(w http.ResponseWriter, q *http.Request) bool {
		if q.Method != http.MethodPut || !strings.HasSuffix(q.URL.Path, "/manifests/stable") {
			return false
		}
		body, err := io.ReadAll(q.Body)
		if err != nil {
			t.Error(err)
		}
		late <- digestOf(body)
		w.WriteHeader(http.StatusGatewayTimeout)
		return true
	})
	cfg := lwwConfig(t, srcA, srcB, target)
	s := openTest(t, cfg, nil)
	digA, _ := a.image("a", nil)
	digB, _ := b.image("b", nil)
	a.tag("stable", digA)
	b.tag("stable", digB)
	acceptedOwnership(t, s, "source", "public/user.xxx", "stable", "old", digA)
	runStep(t, s.eventStep)
	runStep(t, s.taskStep)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	cfg.Targets[0].ID = "renamed"
	for i := range cfg.Policies {
		cfg.Policies[i].Destinations = append([]config.Destination(nil), cfg.Policies[i].Destinations...)
		cfg.Policies[i].Destinations[0].Target = "renamed"
	}
	cfg.Sources[1].WebhookTokenEnv = "TEST_OWNERSHIP_SECOND"
	t.Setenv("TEST_OWNERSHIP_TOKEN", "a-test-fixture")
	t.Setenv("TEST_OWNERSHIP_SECOND", "b-test-fixture")
	s = openTest(t, cfg, nil)
	handler := httpapi.New(cfg, s, nil)
	for _, attempt := range []struct {
		id, tag string
		code    int
	}{{"new", "stable", 503}, {"independent", "other", 202}, {"new", "stable", 503}} {
		body, _ := json.Marshal(map[string]any{"specversion": "1.0", "id": attempt.id,
			"source": "https://source.fixture.invalid", "type": "zotregistry.image.updated",
			"time": time.Now().Add(-time.Hour).Format(time.RFC3339),
			"data": map[string]string{"name": "public/user/xxx", "reference": attempt.tag, "digest": digB, "mediaType": oci + "index.v1+json"}})
		req := httptest.NewRequest(http.MethodPost, "/v1/events/zot/second", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/cloudevents+json")
		req.Header.Set("Authorization", "Bearer b-test-fixture")
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		if resp.Code != attempt.code || (attempt.code == 503 && !strings.Contains(resp.Body.String(), "storage_unavailable")) {
			t.Fatalf("%s: %d %s", attempt.id, resp.Code, resp.Body.String())
		}
		if attempt.id == "independent" {
			// Simulate the first request finally reaching durable Registry state.
			select {
			case dig := <-late:
				dst.tag("stable", dig)
			default:
				t.Fatal("missing original mutable request")
			}
		}
	}
	assertOwner(t, s, "source", "stable", "old")
	var intents, events int
	if err := s.db.QueryRow(`SELECT (SELECT count(*) FROM publish_intents),(SELECT count(*) FROM events)`).Scan(&intents, &events); err != nil || intents != 1 || events != 2 {
		t.Fatalf("intents=%d events=%d err=%v", intents, events, err)
	}
	if _, err := s.RetryBatch(t.Context(), 1); !errors.Is(err, model.ErrPolicyChanged) {
		t.Fatalf("old batch after route revision: %v", err)
	}
	if err := s.queueObservation(t.Context(), tagKey{"second", "public/user/xxx", "stable"}, true); err != nil {
		t.Fatal(err)
	}
	assertPublished(t, dst)
}

func TestOwnershipDefinitePutAndStorageRollback(t *testing.T) {
	for _, status := range []int{http.StatusCreated, http.StatusForbidden} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			a, srcA := ownershipRegistry(t, nil)
			_, srcB := ownershipRegistry(t, nil)
			var replied atomic.Bool
			_, target := ownershipRegistry(t, func(w http.ResponseWriter, q *http.Request) bool {
				if q.Method == http.MethodPut && strings.HasSuffix(q.URL.Path, "/manifests/stable") {
					replied.Store(true)
					w.WriteHeader(status)
					return true
				}
				if replied.Load() && status == http.StatusCreated && q.Method == http.MethodHead && strings.HasSuffix(q.URL.Path, "/manifests/stable") {
					w.WriteHeader(http.StatusBadGateway)
					return true
				}
				return false
			})
			s := openTest(t, lwwConfig(t, srcA, srcB, target), nil)
			dig, _ := a.image("a", nil)
			a.tag("stable", dig)
			acceptedOwnership(t, s, "source", "public/user.xxx", "stable", "old", dig)
			runStep(t, s.eventStep)
			runStep(t, s.taskStep)
			var count int
			if err := s.db.QueryRow(`SELECT count(*) FROM publish_intents`).Scan(&count); err != nil || count != 0 {
				t.Fatalf("settled intent count=%d err=%v", count, err)
			}
			if err := execute(t.Context(), s.db, `CREATE TRIGGER deny_ownership BEFORE UPDATE OF owner_event_id ON destinations
				BEGIN SELECT RAISE(ABORT,'fixture'); END`); err != nil {
				t.Fatal(err)
			}
			if _, err := pushOwnership(t, s, "second", "public/user/xxx", "stable", "new", dig); err == nil {
				t.Fatal("accepted despite transaction failure")
			}
			assertOwner(t, s, "source", "stable", "old")
			if err := s.db.QueryRow(`SELECT count(*) FROM events WHERE ce_id='new'`).Scan(&count); err != nil || count != 0 {
				t.Fatalf("inbox not rolled back: %d %v", count, err)
			}
			if err := execute(t.Context(), s.db, `DROP TRIGGER deny_ownership`); err != nil {
				t.Fatal(err)
			}
			acceptedOwnership(t, s, "second", "public/user/xxx", "stable", "new", dig)
			if err := execute(t.Context(), s.db, `UPDATE target_tasks SET next_at=0`); err != nil {
				t.Fatal(err)
			}
			if status == http.StatusCreated {
				runStep(t, s.taskStep)
				old, err := s.Batch(t.Context(), 1)
				if err != nil || old.State != "superseded" {
					t.Fatalf("late retry: %+v %v", old, err)
				}
			}
		})
	}
}

func TestOwnershipRevisionRequiresTaggedEvent(t *testing.T) {
	a, srcA := ownershipRegistry(t, nil)
	_, srcB := ownershipRegistry(t, nil)
	dst, target := ownershipRegistry(t, nil)
	cfg := lwwConfig(t, srcA, srcB, target)
	s := openTest(t, cfg, nil)
	dig, _ := a.image("a", nil)
	a.tag("stable", dig)
	key := tagKey{"source", "public/user.xxx", "stable"}
	acceptedOwnership(t, s, key.registry, key.repository, key.tag, "original", dig)
	runStep(t, s.eventStep)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	cfg.Policies[0].Notify = nil
	s = openTest(t, cfg, nil)
	if err := s.queueObservation(t.Context(), key, true); err != nil {
		t.Fatal(err)
	}
	runStep(t, s.taskStep)
	assertPublished(t, dst)
	acceptedOwnership(t, s, key.registry, key.repository, key.tag, "fresh-revision", dig)
	runStep(t, s.eventStep)
	runStep(t, s.taskStep)
	assertOwner(t, s, key.registry, key.tag, "fresh-revision")
	assertPublished(t, dst, dig)
}

func TestOwnershipRetryBatchPreservesChildAndFencesFailures(t *testing.T) {
	a, srcA := ownershipRegistry(t, nil)
	b, srcB := ownershipRegistry(t, nil)
	dst, target := ownershipRegistry(t, nil)
	s := openTest(t, lwwConfig(t, srcA, srcB, target), nil)
	digA, _ := a.image("a", nil)
	digB, _ := b.image("b", nil)
	a.tag("stable", digA)
	b.tag("stable", digB)
	dst.mu.Lock()
	dst.deny = true
	dst.mu.Unlock()
	acceptedOwnership(t, s, "source", "public/user.xxx", "stable", "a", digA)
	runStep(t, s.eventStep)
	runStep(t, s.taskStep)
	if err := execute(t.Context(), s.db, `UPDATE batches SET finished_at=0 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	child, err := s.RetryBatch(t.Context(), 1)
	if err != nil || !child.Created || child.Batch.RetryOf == nil || *child.Batch.RetryOf != 1 {
		t.Fatalf("retry child: %+v %v", child, err)
	}
	acceptedOwnership(t, s, "second", "public/user/xxx", "stable", "b", digB)
	replay, err := s.RetryBatch(t.Context(), 1)
	if err != nil || replay.Created || replay.Batch.ID != child.Batch.ID {
		t.Fatalf("replay child: %+v %v", replay, err)
	}
	dst.mu.Lock()
	dst.deny = false
	dst.mu.Unlock()
	runStep(t, s.taskStep)
	runStep(t, s.eventStep)
	runStep(t, s.taskStep)
	stale, err := s.Batch(t.Context(), child.Batch.ID)
	if err != nil || stale.State != "superseded" {
		t.Fatalf("stale retry: %+v %v", stale, err)
	}
	assertPublished(t, dst, digB)
}

func TestOwnershipMigratesLegacyUncertainIntent(t *testing.T) {
	_, srcA := ownershipRegistry(t, nil)
	_, srcB := ownershipRegistry(t, nil)
	_, target := ownershipRegistry(t, nil)
	cfg := lwwConfig(t, srcA, srcB, target)
	db, lock, err := openDB(t.Context(), cfg.Storage.Path, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := execute(t.Context(), db, `CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY,checksum TEXT NOT NULL,applied_at INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for i, migration := range migrations[:4] {
		if err := execute(t.Context(), db, migration); err != nil {
			t.Fatal(err)
		}
		if err := execute(t.Context(), db, `INSERT INTO schema_migrations VALUES(?,?,0)`, i+1, checksum(migration)); err != nil {
			t.Fatal(err)
		}
	}
	if err := execute(t.Context(), db, `INSERT INTO destinations
		(target,repository,tag,source,source_repository,digest,generation,revision,publish_digest,unknown_until)
		VALUES('old-target','ovlb/user.xxx','stable','source','public/user.xxx','prior',1,'prior','pending',1)`); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(db.Close(), lock.Close()); err != nil {
		t.Fatal(err)
	}
	s := openTest(t, cfg, nil)
	var version, fence int
	var intent, endpoint string
	if err := s.db.QueryRow(`SELECT (SELECT max(version) FROM schema_migrations),owner_event_id,publish_digest,publish_endpoint FROM destinations`).
		Scan(&version, &fence, &intent, &endpoint); err != nil || version != len(migrations) || fence != 0 || intent != "pending" || endpoint != "" {
		t.Fatalf("migrated intent: version=%d fence=%d intent=%s endpoint=%s err=%v", version, fence, intent, endpoint, err)
	}
	if _, err := pushOwnership(t, s, "second", "public/user/xxx", "stable", "blocked", "fixture"); !errors.Is(err, publishUnknown) {
		t.Fatalf("accepted despite unresolved legacy intent: %v", err)
	}
	acceptedOwnership(t, s, "second", "public/user/xxx", "other", "accepted", "fixture")
}

func TestOwnershipRecoversCommittedPublishIntentAfterCrash(t *testing.T) {
	a, srcA := ownershipRegistry(t, nil)
	_, srcB := ownershipRegistry(t, nil)
	dst, target := ownershipRegistry(t, nil)
	cfg := lwwConfig(t, srcA, srcB, target)
	s := openTest(t, cfg, nil)
	dig, _ := a.image("a", nil)
	a.tag("stable", dig)
	acceptedOwnership(t, s, "source", "public/user.xxx", "stable", "a", dig)
	runStep(t, s.eventStep)
	if err := execute(t.Context(), s.db, `UPDATE target_tasks SET state='copying',attempts=1 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	task := task{id: 1, batch: 1, eventID: 1, attempt: 1, generation: 1,
		source: tagKey{"source", "public/user.xxx", "stable"}, destination: tagKey{"target", "ovlb/user.xxx", "stable"},
		digest: dig, revision: s.revision}
	if err := s.startPublish(t.Context(), task); err != nil {
		t.Fatal(err)
	}
	// No settlement runs, as when a process exits after the intent commit.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = openTest(t, cfg, nil)
	runStep(t, s.taskStep)
	stopped, err := s.Batch(t.Context(), 1)
	if err != nil || stopped.Tasks[0].Error != publishUnknown.code {
		t.Fatalf("publish recovery: %+v %v", stopped, err)
	}
	if _, err := s.RetryBatch(t.Context(), 1); !errors.Is(err, model.ErrBatchNotRetryable) {
		t.Fatalf("retry bypassed intent: %v", err)
	}
	if _, err := pushOwnership(t, s, "second", "public/user/xxx", "stable", "b", dig); !errors.Is(err, publishUnknown) {
		t.Fatalf("acceptance bypassed intent: %v", err)
	}
	assertPublished(t, dst)
}

func TestOwnershipTransportCancellationKeepsIntent(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	a, srcA := ownershipRegistry(t, nil)
	_, srcB := ownershipRegistry(t, nil)
	_, target := ownershipRegistry(t, func(_ http.ResponseWriter, q *http.Request) bool {
		if q.Method == http.MethodPut && strings.HasSuffix(q.URL.Path, "/manifests/stable") {
			if _, err := io.Copy(io.Discard, q.Body); err != nil {
				t.Error(err)
			}
			close(entered)
			<-release
			return true
		}
		return false
	})
	s := openTest(t, lwwConfig(t, srcA, srcB, target), nil)
	dig, _ := a.image("a", nil)
	a.tag("stable", dig)
	acceptedOwnership(t, s, "source", "public/user.xxx", "stable", "a", dig)
	runStep(t, s.eventStep)
	if err := execute(t.Context(), s.db, `UPDATE target_tasks SET state='copying',attempts=1 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	task := task{id: 1, batch: 1, eventID: 1, attempt: 1, generation: 1,
		source: tagKey{"source", "public/user.xxx", "stable"}, destination: tagKey{"target", "ovlb/user.xxx", "stable"},
		digest: dig, revision: s.revision}
	job, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan outcome, 1)
	go func() { done <- s.runTask(t.Context(), job, task) }()
	waitOwnership(t, entered)
	cancel()
	result := <-done
	if !result.settled || !errors.Is(result.err, publishUnknown) {
		t.Fatalf("transport cancellation: %+v", result)
	}
	if _, err := pushOwnership(t, s, "second", "public/user/xxx", "stable", "b", dig); !errors.Is(err, publishUnknown) {
		t.Fatalf("accepted after transport cancellation: %v", err)
	}
}
