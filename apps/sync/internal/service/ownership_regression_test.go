package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"registry-sync/internal/config"
	"registry-sync/internal/model"
)

func TestOwnershipRejectsManifestSubjectBeforeWriting(t *testing.T) {
	for _, location := range []string{"root", "child", "already tagged", "legacy conflict"} {
		t.Run(location, func(t *testing.T) { assertSubjectRejected(t, location) })
	}
}

func assertSubjectRejected(t *testing.T, location string) {
	t.Helper()
	a, srcA := ownershipRegistry(t, nil)
	_, srcB := ownershipRegistry(t, nil)
	subject, _ := a.image("subject", nil)
	fallbackTag := strings.Replace(subject, ":", "-", 1)
	var writes, fallbackWrites atomic.Int32
	dst, target := ownershipRegistry(t, func(w http.ResponseWriter, q *http.Request) bool {
		if q.Method == http.MethodPut && strings.Contains(q.URL.Path, "/manifests/") {
			writes.Add(1)
			if strings.HasSuffix(q.URL.Path, "/manifests/"+fallbackTag) {
				fallbackWrites.Add(1)
				w.WriteHeader(http.StatusBadGateway)
				return true
			}
		}
		return false
	})
	cfg := lwwConfig(t, srcA, srcB, target)
	if location == "legacy conflict" {
		cfg.Policies[0].Destinations[0].CollisionPolicy = config.CollisionConflict
	}
	s := openTest(t, cfg, nil)

	root, _ := a.image("referrer", nil)
	a.mu.Lock()
	var index map[string]json.RawMessage
	if err := json.Unmarshal(a.manifests[root], &index); err != nil {
		a.mu.Unlock()
		t.Fatal(err)
	}
	subjectDescriptor, err := json.Marshal(fixtureDescriptor{
		MediaType: oci + "index.v1+json", Digest: subject, Size: len(a.manifests[subject]),
	})
	if err != nil {
		a.mu.Unlock()
		t.Fatal(err)
	}
	if location == "child" {
		var children []fixtureDescriptor
		if err := json.Unmarshal(index["manifests"], &children); err != nil {
			a.mu.Unlock()
			t.Fatal(err)
		}
		var child map[string]json.RawMessage
		if err := json.Unmarshal(a.manifests[children[0].Digest], &child); err != nil {
			a.mu.Unlock()
			t.Fatal(err)
		}
		child["subject"] = subjectDescriptor
		body, err := json.Marshal(child)
		if err != nil {
			a.mu.Unlock()
			t.Fatal(err)
		}
		children[0].Digest, children[0].Size = digestOf(body), len(body)
		a.manifests[children[0].Digest] = body
		index["manifests"], err = json.Marshal(children)
		if err != nil {
			a.mu.Unlock()
			t.Fatal(err)
		}
	} else {
		index["subject"] = subjectDescriptor
	}
	body, err := json.Marshal(index)
	if err != nil {
		a.mu.Unlock()
		t.Fatal(err)
	}
	referrer := digestOf(body)
	a.manifests[referrer] = body
	a.mu.Unlock()
	if location == "already tagged" {
		dst.mu.Lock()
		dst.tags["stable"] = referrer
		dst.manifests[referrer] = body
		dst.mu.Unlock()
	}

	a.tag("stable", referrer)
	acceptedOwnership(t, s, "source", "public/user.xxx", "stable", "referrer", referrer)
	runStep(t, s.eventStep)
	runStep(t, s.taskStep)
	if location == "legacy conflict" {
		if fallbackWrites.Load() == 0 {
			t.Fatal("legacy copy did not attempt the Registry fallback")
		}
		return
	}
	var intents int
	if err := s.db.QueryRow(`SELECT count(*) FROM publish_intents WHERE repository=? AND tag=?`, "ovlb/user.xxx", fallbackTag).Scan(&intents); err != nil {
		t.Fatal(err)
	}
	duplicate, err := pushOwnership(t, s, "second", "public/user/xxx", fallbackTag, "next", subject)
	var accepted int
	if err := s.db.QueryRow(`SELECT count(*) FROM events WHERE ce_id='next'`).Scan(&accepted); err != nil {
		t.Fatal(err)
	}
	if writes.Load() != 0 || intents != 0 || duplicate || err != nil || accepted != 1 {
		t.Fatalf("writes=%d intents=%d duplicate=%v submitErr=%v accepted=%d", writes.Load(), intents, duplicate, err, accepted)
	}
	batch, err := s.Batch(t.Context(), 1)
	if err != nil || len(batch.Tasks) != 1 || batch.Tasks[0].State != "failed" || batch.Tasks[0].Error != "unsupported_manifest_subject" {
		t.Fatalf("subject batch: %+v %v", batch, err)
	}
	t.Logf("manifest PUTs=%d, fallback intents=%d, independent events accepted=%d, task error=%s",
		writes.Load(), intents, accepted, batch.Tasks[0].Error)
}

func TestRetryBatchWithSupersededSibling(t *testing.T) {
	for _, takeover := range []bool{false, true} {
		name := "current failure only"
		if takeover {
			name = "takeover during source check"
		}
		t.Run(name, func(t *testing.T) { retryWithSupersededSibling(t, takeover) })
	}
}

func retryWithSupersededSibling(t *testing.T, takeover bool) {
	t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	var unblock sync.Once
	defer unblock.Do(func() { close(release) })
	var pause atomic.Bool
	a, srcA := ownershipRegistry(t, func(_ http.ResponseWriter, q *http.Request) bool {
		if q.Method == http.MethodHead && strings.HasSuffix(q.URL.Path, "/manifests/stable") && pause.CompareAndSwap(true, false) {
			close(entered)
			<-release
		}
		return false
	})
	b, srcB := ownershipRegistry(t, nil)
	sharedRegistry, shared := ownershipRegistry(t, nil)
	var reject atomic.Bool
	reject.Store(true)
	private, privateTarget := ownershipRegistry(t, func(w http.ResponseWriter, q *http.Request) bool {
		if reject.Load() && q.Method == http.MethodPut && strings.HasSuffix(q.URL.Path, "/manifests/stable") {
			w.WriteHeader(http.StatusForbidden)
			return true
		}
		return false
	})
	cfg := lwwConfig(t, srcA, srcB, shared)
	cfg.Reconcile.Enabled = false
	privateTarget.ID = "private"
	cfg.Targets = append(cfg.Targets, config.Target{Registry: privateTarget})
	route := cfg.Policies[0].Destinations[0]
	route.Target = privateTarget.ID
	cfg.Policies[0].Destinations = append([]config.Destination{route}, cfg.Policies[0].Destinations...)
	s := openTest(t, cfg, nil)

	digA, _ := a.image("a", nil)
	digB, _ := b.image("b", nil)
	a.tag("stable", digA)
	b.tag("stable", digB)
	acceptedOwnership(t, s, "source", "public/user.xxx", "stable", "a", digA)
	runStep(t, s.eventStep)
	acceptedOwnership(t, s, "second", "public/user/xxx", "stable", "b", digB)
	runStep(t, s.eventStep)
	runStep(t, s.taskStep)
	runStep(t, s.taskStep)
	runStep(t, s.taskStep)
	parent, err := s.Batch(t.Context(), 1)
	if err != nil || parent.State != "superseded" || len(parent.Tasks) != 2 || parent.Tasks[0].State != "failed" || parent.Tasks[1].State != "superseded" {
		t.Fatalf("fixture batch: %+v, err=%v", parent, err)
	}
	if err := execute(t.Context(), s.db, `UPDATE batches SET finished_at=0 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	parent, err = s.Batch(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	reject.Store(false)
	if takeover {
		// A new event from the same source advances the private task's fence
		// between the two planRetry calls, without blocking on the source HEAD.
		pause.Store(true)
		done := make(chan error, 1)
		go func(ctx context.Context) { _, err := s.RetryBatch(ctx, 1); done <- err }(t.Context())
		waitOwnership(t, entered)
		acceptedOwnership(t, s, "source", "public/user.xxx", "stable", "a-later", digA)
		unblock.Do(func() { close(release) })
		if err := <-done; !errors.Is(err, model.ErrBatchNotRetryable) {
			t.Fatalf("retry after ownership changed: %v", err)
		}
		after, err := s.Batch(t.Context(), 1)
		if err != nil || !reflect.DeepEqual(after, parent) {
			t.Fatalf("rejected retry changed history: %+v %v", after, err)
		}
		return
	}
	retry, err := s.RetryBatch(t.Context(), 1)
	if err != nil || !retry.Created || len(retry.Batch.Tasks) != 1 || retry.Batch.Tasks[0].Target != "private" {
		t.Fatalf("current private target cannot be retried: parent=%+v retry=%+v err=%v", parent, retry, err)
	}
	runStep(t, s.taskStep)
	assertPublished(t, private, digA)
	assertPublished(t, sharedRegistry, digB)
	replay, err := s.RetryBatch(t.Context(), 1)
	if err != nil || replay.Created || replay.Batch.ID != retry.Batch.ID || replay.Batch.State != "succeeded" {
		t.Fatalf("retry replay: %+v %v", replay, err)
	}
	after, err := s.Batch(t.Context(), 1)
	if err != nil || after.State != parent.State || !reflect.DeepEqual(after.Tasks, parent.Tasks) ||
		after.RetryBatchID == nil || *after.RetryBatchID != retry.Batch.ID {
		t.Fatalf("parent history: %+v %v", after, err)
	}
}

func TestOwnershipCopyCannotRedirectToTag(t *testing.T) {
	for _, operation := range []string{"/manifests/sha256:", "/blobs/uploads/"} {
		t.Run(operation, func(t *testing.T) { assertCopyRedirectRejected(t, operation) })
	}
}

func assertCopyRedirectRejected(t *testing.T, operation string) {
	t.Helper()
	a, srcA := ownershipRegistry(t, nil)
	_, srcB := ownershipRegistry(t, nil)
	var redirectedWrites atomic.Int32
	_, target := ownershipRegistry(t, func(w http.ResponseWriter, q *http.Request) bool {
		if operation == "/blobs/uploads/" && q.Method == http.MethodPost && strings.Contains(q.URL.Path, operation) {
			w.Header().Set("Location", "/v2/ovlb/user.xxx/manifests/unrelated")
			w.WriteHeader(http.StatusAccepted)
			return true
		}
		if q.Method != http.MethodPut {
			return false
		}
		if strings.Contains(q.URL.Path, operation) {
			w.Header().Set("Location", "/v2/ovlb/user.xxx/manifests/unrelated")
			w.WriteHeader(http.StatusTemporaryRedirect)
			return true
		}
		if strings.HasSuffix(q.URL.Path, "/manifests/unrelated") {
			redirectedWrites.Add(1)
			w.WriteHeader(http.StatusBadGateway)
			return true
		}
		return false
	})
	s := openTest(t, lwwConfig(t, srcA, srcB, target), nil)
	dig, _ := a.image("a", nil)
	a.tag("stable", dig)
	acceptedOwnership(t, s, "source", "public/user.xxx", "stable", "a", dig)
	runStep(t, s.eventStep)
	runStep(t, s.taskStep)
	batch, err := s.Batch(t.Context(), 1)
	if err != nil || batch.State != "failed" || batch.Tasks[0].Error != "unsupported_manifest_publication" || redirectedWrites.Load() != 0 {
		t.Fatalf("digest PUT redirect: writes=%d batch=%+v err=%v", redirectedWrites.Load(), batch, err)
	}
}
