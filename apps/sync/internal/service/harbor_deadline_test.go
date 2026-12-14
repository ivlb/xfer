package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"registry-sync/internal/config"
	"registry-sync/internal/httpapi"
)

func TestHarborBatchSharesAcceptanceDeadline(t *testing.T) {
	_, srcA := ownershipRegistry(t, nil)
	_, srcB := ownershipRegistry(t, nil)
	_, target := ownershipRegistry(t, nil)
	cfg := lwwConfig(t, srcA, srcB, target)
	cfg.Sources[0].Type = config.SourceHarbor
	t.Setenv("TEST_OWNERSHIP_TOKEN", "test-fixture")
	s := openTest(t, cfg, nil)
	releases := map[string]func(){}
	defer func() {
		for _, release := range releases {
			release()
		}
	}()
	for _, tag := range []string{"blocked", "after"} {
		key := s.physicalKey(tagKey{"target", "ovlb/user.xxx", tag})
		unlock, err := s.targetKeys.lock(t.Context(), key)
		if err != nil {
			t.Fatal(err)
		}
		releases[tag] = unlock
	}

	server := httptest.NewUnstartedServer(httpapi.New(cfg, s, nil))
	// Same response-write limit as registry-sync serve.
	server.Config.WriteTimeout = 30 * time.Second
	server.Start()
	defer server.Close()

	digest := "sha256:" + strings.Repeat("1", 64)
	body := fmt.Sprintf(`{"type":"PUSH_ARTIFACT","occur_at":1,"event_data":{"repository":{"name":"user.xxx","namespace":"public","repo_full_name":"public/user.xxx"},"resources":[{"tag":"free","digest":%q},{"tag":"blocked","digest":%q},{"tag":"after","digest":%q}]}}`, digest, digest, digest)
	post := func(ctx context.Context) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/v1/events/harbor/source", strings.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer test-fixture")
		client := server.Client()
		client.Timeout = 45 * time.Second
		return client.Do(req)
	}
	started := time.Now()
	resp, err := post(t.Context())
	elapsed := time.Since(started)
	var events int
	if dbErr := s.db.QueryRow(`SELECT count(*) FROM events`).Scan(&events); dbErr != nil {
		t.Fatal(dbErr)
	}
	if err != nil {
		t.Fatalf("expected reply 503 within the 30s write deadline: elapsed=%s accepted=%d requestErr=%v", elapsed, events, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusServiceUnavailable || elapsed >= 30*time.Second || events != 1 || !strings.Contains(string(raw), "storage_unavailable") {
		t.Fatalf("status=%d body=%s elapsed=%s accepted=%d readErr=%v", resp.StatusCode, raw, elapsed, events, err)
	}
	t.Logf("client received %d after %s with %d resource committed", resp.StatusCode, elapsed, events)
	var ref string
	if err := s.db.QueryRow(`SELECT reference FROM events`).Scan(&ref); err != nil || ref != "free" {
		t.Fatalf("unexpected durably accepted resource: %q %v", ref, err)
	}
	// The original resource IDs must be reused so the successful prefix is deduplicated.
	for _, tag := range []string{"blocked", "after"} {
		releases[tag]()
		delete(releases, tag)
	}
	resp, err = post(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	raw, err = io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusAccepted {
		t.Fatalf("partial retry: %d %s %v", resp.StatusCode, raw, err)
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM events`).Scan(&events); err != nil || events != 3 {
		t.Fatalf("partial retry duplicated committed resource: count=%d err=%v", events, err)
	}
}
