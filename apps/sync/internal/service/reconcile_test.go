package service

import (
	"testing"
	"time"

	"xfer-sync/internal/config"
)

func TestReconcileDelayExponentialAndCapped(t *testing.T) {
	s := &Service{cfg: &config.Config{Reconcile: config.Reconcile{
		MaxFailures: 5,
		RetryBase:   5 * time.Minute,
		RetryMax:    time.Hour,
	}}}
	for _, test := range []struct {
		failures int
		want     time.Duration
	}{
		{failures: 1, want: 5 * time.Minute},
		{failures: 2, want: 10 * time.Minute},
		{failures: 3, want: 20 * time.Minute},
		{failures: 4, want: 40 * time.Minute},
		{failures: 5, want: time.Hour},
		{failures: 6, want: time.Hour},
	} {
		if got := s.reconcileDelay(test.failures); got != test.want {
			t.Fatalf("failures=%d: got %s, want %s", test.failures, got, test.want)
		}
	}
}

func TestReconcileDefaultsForProgrammaticConfig(t *testing.T) {
	s := &Service{cfg: &config.Config{Reconcile: config.Reconcile{}}}
	if got := s.reconcileMaxFailures(); got != 5 {
		t.Fatalf("max failures=%d, want 5", got)
	}
	if got := s.reconcileDelay(1); got != 5*time.Minute {
		t.Fatalf("base delay=%s, want 5m", got)
	}
}
