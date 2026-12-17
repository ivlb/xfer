package service

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"xfer-sync/internal/config"
)

var (
	collision     = failure{code: "destination_ownership_conflict"}
	sourceMissing = failure{code: "source_missing"}
	policyInvalid = failure{code: "policy_invalid"}
)

type observation struct {
	digest     string
	generation int64
	matches    []observedMatch
}

type task struct {
	id, batch, generation, eventID int64
	attempt                        int
	source, destination            tagKey
	digest, revision               string
}

type outcome struct {
	state        string
	err          error
	next         int64
	readBack     bool
	clearPublish bool
	applied      bool
	settled      bool
}

var errSettle = errors.New("queue_settlement_failed")

func (s *Service) Run(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.ready.Store(ctx.Err() == nil)
	run := func(ctx context.Context, step func(context.Context) (bool, error)) {
		if s.work(ctx, step) {
			s.ready.Store(false)
			cancel()
		}
	}
	var wg sync.WaitGroup
	start := func(fn func(context.Context)) {
		wg.Go(func() { fn(ctx) })
	}
	start(func(ctx context.Context) { run(ctx, s.eventStep) })
	for range s.cfg.Workers.Sync {
		start(func(ctx context.Context) { run(ctx, s.taskStep) })
	}
	for range s.cfg.Workers.Notify {
		start(func(ctx context.Context) { run(ctx, s.notificationStep) })
	}
	if s.cfg.Reconcile.Enabled {
		start(s.reconcileLoop)
	}
	<-ctx.Done()
	s.ready.Store(false)
	wg.Wait()
}

func (s *Service) work(ctx context.Context, step func(context.Context) (bool, error)) bool {
	for ctx.Err() == nil {
		worked, err := step(ctx)
		if err != nil && ctx.Err() == nil {
			s.dbErrors.Inc()
			s.logger.Error("queue operation failed", "error_code", storage.code)
			if errors.Is(err, errSettle) {
				return true
			}
		}
		if worked && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(150 * time.Millisecond):
		}
	}
	return false
}

func (s *Service) eventStep(ctx context.Context) (bool, error) {
	var id int64
	var attempt int
	var key tagKey
	var reference, provider string
	err := s.db.QueryRowContext(ctx, `UPDATE events SET state='processing',attempts=attempts+1 WHERE id=(
		SELECT id FROM events WHERE state IN ('pending','retry_wait') AND next_at<=? ORDER BY next_at,id LIMIT 1)
		RETURNING id,source,provider,repository,reference,attempts`, now()).Scan(&id, &key.registry, &provider, &key.repository, &reference, &attempt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	job, cancel := context.WithTimeout(ctx, s.cfg.Workers.TaskTimeout)
	defer cancel()
	var op error
	state, code, next := "processed", "", int64(0)
	if r := s.sources[key.registry]; r == nil {
		op = policyInvalid
	} else if strings.Contains(reference, ":") {
		if s.cfg.Reconcile.Enabled {
			op = r.list(job, key.repository, func(tag string) error { key.tag = tag; return s.queueObservation(job, key, false) })
		} else {
			state = "ignored"
		}
	} else {
		key.tag = reference
		op = s.queueTaggedObservation(job, key, false, id)
	}
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	if op != nil {
		f := problem(op)
		code = f.code
		switch {
		case errors.Is(op, missing), errors.Is(op, sourceMissing):
			state, code = "ignored", sourceMissing.code
		case f.retry && attempt < s.cfg.Workers.MaxAttempts:
			state, next = "retry_wait", s.retry(attempt, f.after)
		default:
			state = "failed"
		}
	}
	err = settle(ctx, func() error {
		return execute(ctx, s.db, `UPDATE events SET state=?,next_at=?,error=? WHERE id=?`, state, next, code, id)
	})
	if err == nil {
		level := slog.LevelInfo
		if op != nil {
			level = slog.LevelWarn
		}
		if state == "failed" {
			level = slog.LevelError
		}
		attrs := []any{"event_id", id, "source", key.registry, "provider", provider, "repository", key.repository, "reference", reference, "state", state, "attempt", attempt}
		if code != "" {
			attrs = append(attrs, "error_code", code)
		}
		if next != 0 {
			attrs = append(attrs, "next_retry_at", time.UnixMilli(next).UTC())
		}
		if state == "ignored" && op == nil {
			attrs = append(attrs, "reason", "digest_reference_requires_reconcile")
		}
		s.logger.Log(ctx, level, "event_processed", attrs...)
	}
	return true, err
}

func (s *Service) queueObservation(ctx context.Context, key tagKey, probe bool) error {
	return s.queueTaggedObservation(ctx, key, probe, 0)
}

func (s *Service) queueTaggedObservation(ctx context.Context, key tagKey, probe bool, eventID int64) error {
	unlock, err := s.sourceKeys.lock(ctx, key)
	if err != nil {
		return err
	}
	obs, err := s.observeEvent(ctx, key, eventID)
	unlock()
	if err != nil && !errors.Is(err, collision) {
		return err
	}
	if !probe && err == nil && len(obs.matches) == 0 && obs.digest == "" {
		s.logger.Info("sync_ignored", "source", key.registry, "repository", key.repository, "tag", key.tag, "reason", "no_matching_policy")
	}
	if probe {
		if probeErr := s.probe(ctx, key, obs); probeErr != nil {
			return probeErr
		}
	}
	return err
}

// observe is called with the source Tag lock held through the observation and commit.
func (s *Service) observe(ctx context.Context, key tagKey) (observation, error) {
	return s.observeEvent(ctx, key, 0)
}

func (s *Service) observeEvent(ctx context.Context, key tagKey, eventID int64) (observation, error) {
	var obs observation
	src := s.sources[key.registry]
	if src == nil {
		return obs, policyInvalid
	}
	matches, err := config.Matches(s.cfg, key.registry, key.repository, key.tag)
	if err != nil {
		return obs, policyInvalid
	}
	obs.matches, err = s.observedMatches(ctx, key, matches, eventID)
	if err != nil {
		return obs, storage
	}
	if len(obs.matches) == 0 {
		return obs, nil
	}
	rf, err := src.reference(key.repository, key.tag)
	if err != nil {
		return obs, err
	}
	obs.digest, err = src.head(ctx, rf)
	if err != nil && !errors.Is(err, missing) {
		return obs, err
	}
	return s.recordObservation(ctx, key, obs.digest, obs.matches, errors.Is(err, missing))
}

// The caller holds the source lock and supplies the digest from its authoritative HEAD.
func (s *Service) recordObservation(ctx context.Context, key tagKey, digest string, matches []observedMatch, gone bool) (observation, error) {
	obs := observation{digest: digest, matches: matches}
	var conflicted, queued []observedMatch
	err := transaction(ctx, s.db, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `INSERT INTO source_tags VALUES(?,?,?,?,1,?) ON CONFLICT(source,repository,tag) DO UPDATE SET
			generation=generation+(source_tags.digest<>excluded.digest), digest=excluded.digest, observed_at=excluded.observed_at RETURNING generation`,
			key.registry, key.repository, key.tag, obs.digest, now()).Scan(&obs.generation); err != nil {
			return err
		}
		obs.matches = nil
		for _, m := range matches {
			if m.LastWriteWins {
				result, err := tx.ExecContext(ctx, `UPDATE destinations
					SET digest=?,generation=?,cooldown_until=CASE WHEN digest<>? THEN 0 ELSE cooldown_until END
					WHERE target=? AND repository=? AND tag=? AND source=? AND source_repository=? AND revision=? AND owner_event_id=?
					AND conflict_revision<>revision`, digest, obs.generation, digest, m.Target, m.Repository,
					key.tag, key.registry, key.repository, s.revision, m.eventID)
				if err != nil {
					return err
				}
				n, err := result.RowsAffected()
				if err != nil {
					return err
				}
				if n != 0 && !gone {
					obs.matches = append(obs.matches, m)
				}
				continue
			}
			if gone {
				continue
			}
			blocked, err := s.publishBlocked(ctx, tx, tagKey{m.Target, m.Repository, key.tag}, false)
			if err != nil {
				return err
			}
			if blocked {
				continue
			}
			var owner, repo, blockedRevision string
			err = tx.QueryRowContext(ctx, `SELECT source,source_repository,conflict_revision FROM destinations WHERE target=? AND repository=? AND tag=?`, m.Target, m.Repository, key.tag).Scan(&owner, &repo, &blockedRevision)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if blockedRevision == s.revision {
				conflicted = append(conflicted, m)
				continue
			}
			if err == nil && (owner != key.registry || repo != key.repository) {
				old, err := config.Matches(s.cfg, owner, repo, key.tag)
				if err != nil || hasConfigMatch(old, m.Target, m.Repository) {
					conflicted = append(conflicted, m)
					if err := execute(ctx, tx, `UPDATE destinations SET conflict_revision=? WHERE target=? AND repository=? AND tag=?`, s.revision, m.Target, m.Repository, key.tag); err != nil {
						return err
					}
					continue
				}
			}
			obs.matches = append(obs.matches, m)
			if err := execute(ctx, tx, `INSERT INTO destinations(target,repository,tag,source,source_repository,digest,generation,revision) VALUES(?,?,?,?,?,?,?,?)
				ON CONFLICT(target,repository,tag) DO UPDATE SET source=excluded.source,source_repository=excluded.source_repository,
				digest=excluded.digest,generation=excluded.generation,revision=excluded.revision,owner_event_id=0`, m.Target, m.Repository, key.tag,
				key.registry, key.repository, obs.digest, obs.generation, s.revision); err != nil {
				return err
			}
		}
		if gone || (len(obs.matches) == 0 && len(conflicted) == 0) {
			return nil
		}
		var round int
		args := []any{key.registry, key.repository, key.tag, obs.generation, s.revision}
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(max(round)+1,0) FROM batches
			WHERE source=? AND repository=? AND tag=? AND generation=? AND revision=?`, args...).Scan(&round); err != nil {
			return err
		}
		for _, m := range obs.matches {
			if !m.LastWriteWins {
				if round == 0 {
					queued = append(queued, m)
				}
				continue
			}
			var exists bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM target_tasks t JOIN batches b ON b.id=t.batch_id
				WHERE b.source=? AND b.repository=? AND b.tag=? AND b.generation=? AND b.revision=?
				AND t.target=? AND t.repository=? AND t.owner_event_id=?)`,
				append(args, m.Target, m.Repository, m.eventID)...).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				queued = append(queued, m)
			}
		}
		if len(queued) == 0 && (round != 0 || len(conflicted) == 0) {
			return nil
		}
		var id int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO batches(source,repository,tag,digest,generation,revision,round,created_at)
			VALUES(?,?,?,?,?,?,?,?) RETURNING id`, key.registry, key.repository, key.tag, digest, obs.generation, s.revision, round, now()).Scan(&id); err != nil {
			return err
		}
		if err := insertTasks(ctx, tx, id, queued); err != nil {
			return err
		}
		if round != 0 {
			return nil
		}
		if len(conflicted) == 0 {
			return nil
		}
		if err := insertTasks(ctx, tx, id, conflicted); err != nil {
			return err
		}
		for _, m := range conflicted {
			if err := execute(ctx, tx, `UPDATE target_tasks SET state='failed',error=? WHERE batch_id=? AND target=? AND repository=?`, collision.code, id, m.Target, m.Repository); err != nil {
				return err
			}
		}
		return s.finishBatch(ctx, tx, id)
	})
	if err != nil {
		return obs, storage
	}
	if len(conflicted) != 0 {
		return obs, collision
	}
	if gone {
		return obs, sourceMissing
	}
	return obs, nil
}

func hasConfigMatch(matches []config.Match, target, repo string) bool {
	for _, m := range matches {
		if m.Target == target && m.Repository == repo {
			return true
		}
	}
	return false
}

func containsMatch(matches []observedMatch, t task) bool {
	for _, m := range matches {
		if m.Target == t.destination.registry && m.Repository == t.destination.repository && m.eventID == t.eventID {
			return true
		}
	}
	return false
}

func insertTasks(ctx context.Context, tx *sql.Tx, batch int64, matches []observedMatch) error {
	for _, m := range matches {
		var id int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO target_tasks(batch_id,target,repository,owner_event_id)
			VALUES(?,?,?,?) RETURNING id`, batch, m.Target, m.Repository, m.eventID).Scan(&id); err != nil {
			return err
		}
		for _, channel := range m.Channels {
			if err := execute(ctx, tx, `INSERT INTO task_channels VALUES(?,?)`, id, channel); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) taskStep(ctx context.Context) (bool, error) {
	var t task
	err := transaction(ctx, s.db, func(tx *sql.Tx) error {
		instant := now()
		if err := tx.QueryRowContext(ctx, `UPDATE target_tasks SET state='copying',attempts=attempts+1,
			first_started_at=CASE WHEN started_at IS NULL THEN ? ELSE first_started_at END,started_at=?,deadline_at=? WHERE id=(
			SELECT id FROM target_tasks WHERE state IN ('pending','retry_wait') AND next_at<=? ORDER BY next_at,id LIMIT 1)
			RETURNING id,batch_id,target,repository,attempts,owner_event_id`, instant, instant, instant+s.cfg.Workers.TaskTimeout.Milliseconds(), instant).
			Scan(&t.id, &t.batch, &t.destination.registry, &t.destination.repository, &t.attempt, &t.eventID); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT source,repository,tag,digest,generation,revision FROM batches WHERE id=?`, t.batch).
			Scan(&t.source.registry, &t.source.repository, &t.source.tag, &t.digest, &t.generation, &t.revision); err != nil {
			return err
		}
		t.destination.tag = t.source.tag
		return execute(ctx, tx, `UPDATE batches SET state='running' WHERE id=?`, t.batch)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	job, cancel := context.WithTimeout(ctx, s.cfg.Workers.TaskTimeout)
	defer cancel()
	started := time.Now()
	s.logger.Info("sync_task_started", "task_id", t.id, "batch_id", t.batch, "source", t.source.registry,
		"repository", t.source.repository, "tag", t.source.tag, "digest", t.digest,
		"target", t.destination.registry, "target_repository", t.destination.repository, "attempt", t.attempt)
	out := s.runTask(ctx, job, t)
	if s.targets[t.destination.registry] != nil && out.next == 0 {
		s.syncDuration.WithLabelValues(t.destination.registry).Observe(time.Since(started).Seconds())
	}
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	if errors.Is(out.err, errSettle) {
		return true, out.err
	}
	if out.settled {
		return true, nil
	}
	return true, settle(ctx, func() error { return s.finishTask(ctx, t, out) })
}

func (s *Service) runTask(ctx, job context.Context, t task) (out outcome) {
	src, dst := s.sources[t.source.registry], s.targets[t.destination.registry]
	if src == nil || dst == nil || t.revision != s.revision {
		return outcome{state: "canceled", err: policyInvalid}
	}
	if t.eventID != 0 {
		current, err := currentTask(job, s.db, t)
		if err != nil {
			return outcome{err: storage}
		}
		if !current {
			return outcome{state: "superseded"}
		}
	}
	blocked, err := s.publishBlocked(job, s.db, t.destination, t.eventID != 0)
	if err != nil {
		return outcome{err: storage}
	}
	if blocked {
		return outcome{err: publishUnknown}
	}
	var generation, until int64
	var intent, conflictRevision string
	if err := s.db.QueryRowContext(job, `SELECT generation FROM source_tags WHERE source=? AND repository=? AND tag=?`,
		t.source.registry, t.source.repository, t.source.tag).Scan(&generation); err != nil {
		return outcome{err: storage}
	}
	if generation != t.generation {
		return outcome{state: "superseded"}
	}
	if err := s.db.QueryRowContext(job, `SELECT unknown_until,publish_digest,conflict_revision FROM destinations WHERE target=? AND repository=? AND tag=?`,
		t.destination.registry, t.destination.repository, t.destination.tag).Scan(&until, &intent, &conflictRevision); err != nil {
		return outcome{err: storage}
	}
	if conflictRevision == s.revision {
		return outcome{err: collision}
	}
	if until > now() {
		return outcome{next: until}
	}
	// Revalidate every attempt before copying, including persisted retries after a provider switch.
	unlockCheck, err := s.sourceKeys.lock(job, t.source)
	if err != nil {
		return outcome{err: err}
	}
	checked, err := s.observe(job, t.source)
	unlockCheck()
	if errors.Is(err, sourceMissing) {
		return outcome{state: "superseded", err: err}
	}
	if err != nil && !errors.Is(err, collision) {
		return outcome{err: err}
	}
	if checked.generation != t.generation || checked.digest != t.digest {
		return outcome{state: "superseded"}
	}
	if !containsMatch(checked.matches, t) {
		if t.eventID != 0 {
			return outcome{state: "superseded"}
		}
		if errors.Is(err, collision) {
			return outcome{err: collision}
		}
		return outcome{state: "canceled", err: policyInvalid}
	}
	strict, err := s.strictRepository(job, t.destination, t.eventID != 0)
	if err != nil {
		return outcome{err: storage}
	}
	sr, err := src.reference(t.source.repository, t.source.tag)
	if err != nil {
		return outcome{err: err}
	}
	tr, err := dst.reference(t.destination.repository, t.destination.tag)
	if err != nil {
		return outcome{err: err}
	}
	current, err := dst.head(job, tr)
	if err != nil && !errors.Is(err, missing) {
		return outcome{err: err}
	}
	if t.attempt > s.cfg.Workers.MaxAttempts && intent == t.digest && current != t.digest {
		return outcome{err: failure{code: "publish_result_unknown", retry: true}}
	}
	if current == t.digest {
		err = dst.verify(job, tr.SetDigest(t.digest), strict)
		if err != nil && !errors.Is(err, missing) && !errors.Is(err, mismatch) {
			return outcome{err: err}
		}
	}
	if current != t.digest || err != nil {
		if err := copyImage(job, src, sr.SetDigest(t.digest), dst, tr.SetDigest(t.digest), strict); err != nil {
			if errors.Is(err, missing) {
				err = failure{code: "image_content_missing", retry: true}
			}
			return outcome{err: err}
		}
	}
	m, err := dst.get(job, tr.SetDigest(t.digest))
	if err != nil {
		return outcome{err: err}
	}
	unlock, err := s.targetKeys.lock(job, s.physicalKey(t.destination))
	if err != nil {
		return outcome{err: err}
	}
	defer unlock()
	unlockSource, err := s.sourceKeys.lock(job, t.source)
	if err != nil {
		return outcome{err: err}
	}
	defer unlockSource()
	if t.eventID != 0 {
		defer func() {
			settleCtx := ctx
			if ctx.Err() != nil {
				if !out.clearPublish {
					return
				}
				// A known result can still be recorded during graceful shutdown.
				var cancel context.CancelFunc
				settleCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
				defer cancel()
			}
			if err := settle(settleCtx, func() error { return s.finishTask(settleCtx, t, out) }); err != nil {
				out.err = err
				return
			}
			out.settled = true
		}()
	}
	obs, err := s.observe(job, t.source)
	if errors.Is(err, sourceMissing) {
		return outcome{state: "superseded", err: err}
	}
	if err != nil && !errors.Is(err, collision) {
		return outcome{err: err}
	}
	if obs.generation != t.generation || obs.digest != t.digest {
		return outcome{state: "superseded"}
	}
	if !containsMatch(obs.matches, t) {
		if t.eventID != 0 {
			return outcome{state: "superseded"}
		}
		if errors.Is(err, collision) {
			return outcome{err: collision}
		}
		return outcome{state: "canceled", err: policyInvalid}
	}
	if err := s.db.QueryRowContext(job, `SELECT unknown_until FROM destinations WHERE `+currentDestination,
		t.ownerArgs()...).Scan(&until); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return outcome{state: "superseded"}
		}
		return outcome{err: storage}
	}
	if until > now() {
		return outcome{next: until}
	}
	blocked, err = s.publishBlocked(job, s.db, t.destination, t.eventID != 0)
	if err != nil {
		return outcome{err: storage}
	}
	if blocked {
		return outcome{err: publishUnknown}
	}
	current, err = dst.head(job, tr)
	if err != nil && !errors.Is(err, missing) {
		return outcome{err: err}
	}
	if current == t.digest {
		// The digest graph was verified before taking the target lock.
		if t.eventID != 0 {
			return outcome{state: "skipped", applied: true}
		}
		if err := settle(ctx, func() error { return s.clearIntent(ctx, t, true) }); err != nil {
			return outcome{err: err}
		}
		return outcome{state: "skipped"}
	}
	if t.attempt > s.cfg.Workers.MaxAttempts {
		return outcome{err: failure{code: "publish_result_unknown", retry: true}}
	}
	if err := s.startPublish(job, t); err != nil {
		return outcome{err: err}
	}
	receipt, err := dst.put(job, tr, m, strict)
	if t.eventID != 0 {
		if receipt.uncertain {
			return outcome{err: publishUnknown}
		}
		if err != nil {
			return outcome{err: err, clearPublish: true}
		}
		current, err = dst.head(job, tr)
		if err != nil || current != t.digest {
			return outcome{err: failure{code: "publish_verification_failed", retry: true}, clearPublish: true, readBack: true}
		}
		return outcome{state: "succeeded", clearPublish: true, applied: true}
	}
	if err != nil {
		if receipt.legacyUnknown || ctx.Err() != nil {
			f := problem(err)
			f.retry = true
			return outcome{err: f, readBack: true}
		}
		if err := settle(ctx, func() error { return s.clearIntent(ctx, t, false) }); err != nil {
			return outcome{err: err}
		}
		return outcome{err: err}
	}
	current, err = dst.head(job, tr)
	if err != nil || current != t.digest {
		return outcome{err: failure{code: "publish_verification_failed", retry: true}, readBack: true}
	}
	if err := settle(ctx, func() error { return s.clearIntent(ctx, t, true) }); err != nil {
		return outcome{err: err}
	}
	return outcome{state: "succeeded"}
}

func (s *Service) startPublish(ctx context.Context, t task) error {
	return transaction(ctx, s.db, func(tx *sql.Tx) error {
		current, err := currentTask(ctx, tx, t)
		if err != nil {
			return storage
		}
		if !current {
			return collision
		}
		blocked, err := s.publishBlocked(ctx, tx, t.destination, t.eventID != 0)
		if err != nil {
			return storage
		}
		if blocked {
			return publishUnknown
		}
		result, err := tx.ExecContext(ctx, `UPDATE target_tasks SET state='publishing'
			WHERE id=? AND state='copying' AND attempts=? AND owner_event_id=?`, t.id, t.attempt, t.eventID)
		if err != nil {
			return storage
		}
		n, err := result.RowsAffected()
		if err != nil || n != 1 {
			return storage
		}
		physical := s.physicalKey(t.destination)
		if t.eventID != 0 {
			if err := execute(ctx, tx, `INSERT INTO publish_intents(endpoint,repository,tag,task_id,digest) VALUES(?,?,?,?,?)`,
				physical.registry, physical.repository, physical.tag, t.id, t.digest); err != nil {
				return storage
			}
			return nil
		}
		deadline, _ := ctx.Deadline()
		cooldown := max(time.Second, min(30*time.Second, s.cfg.Workers.RetryMax))
		if err := execute(ctx, tx, `UPDATE destinations SET publish_digest=?,unknown_until=?,publish_endpoint=? WHERE `+currentDestination,
			append([]any{t.digest, deadline.Add(cooldown).UnixMilli(), physical.registry}, t.ownerArgs()...)...); err != nil {
			return storage
		}
		return nil
	})
}

func (s *Service) clearIntent(ctx context.Context, t task, applied bool) error {
	if applied {
		return execute(ctx, s.db, `UPDATE destinations SET publish_digest='',unknown_until=0,publish_endpoint='',cooldown_until=0,
			applied_digest=?,applied_generation=? WHERE `+currentDestination, append([]any{t.digest, t.generation}, t.ownerArgs()...)...)
	}
	return execute(ctx, s.db, `UPDATE destinations SET publish_digest='',unknown_until=0,publish_endpoint='' WHERE `+currentDestination, t.ownerArgs()...)
}

func (s *Service) finishTask(ctx context.Context, t task, out outcome) error {
	code := ""
	err := transaction(ctx, s.db, func(tx *sql.Tx) error {
		if t.eventID != 0 {
			current, err := currentTask(ctx, tx, t)
			if err != nil {
				return err
			}
			if !current {
				out = outcome{state: "superseded"}
			}
			if out.clearPublish {
				physical := s.physicalKey(t.destination)
				if err := execute(ctx, tx, `DELETE FROM publish_intents WHERE endpoint=? AND repository=? AND tag=? AND task_id=? AND digest=?`,
					physical.registry, physical.repository, physical.tag, t.id, t.digest); err != nil {
					return err
				}
			}
			if out.applied {
				if err := execute(ctx, tx, `UPDATE destinations SET cooldown_until=0,applied_digest=?,applied_generation=? WHERE `+currentDestination,
					append([]any{t.digest, t.generation}, t.ownerArgs()...)...); err != nil {
					return err
				}
			}
		}
		if out.applied || (t.eventID == 0 && out.state == "succeeded") {
			if err := execute(ctx, tx, `UPDATE destinations SET reconcile_failures=0,reconcile_next_at=0 WHERE `+currentDestination, t.ownerArgs()...); err != nil {
				return err
			}
		}
		if out.next != 0 {
			out.state = "retry_wait"
			return execute(ctx, tx, `UPDATE target_tasks SET state='retry_wait',attempts=attempts-1,next_at=? WHERE id=?`, out.next, t.id)
		}
		var f failure
		if out.err != nil {
			f = problem(out.err)
			code = f.code
			if out.state == "" && f.retry && (t.attempt < s.cfg.Workers.MaxAttempts || (out.readBack && t.attempt == s.cfg.Workers.MaxAttempts)) {
				out.state, out.next = "retry_wait", s.retry(t.attempt, f.after)
				return execute(ctx, tx, `UPDATE target_tasks SET state='retry_wait',next_at=?,error=? WHERE id=?`, out.next, code, t.id)
			}
		}
		if out.state == "" {
			out.state = "failed"
		}
		if err := execute(ctx, tx, `UPDATE target_tasks SET state=?,error=?,finished_at=? WHERE id=?`, out.state, code, now(), t.id); err != nil {
			return err
		}
		if out.state == "failed" {
			delay := max(time.Hour, s.cfg.Workers.RetryMax)
			if f.retry {
				delay = s.cfg.Workers.RetryMax
			}
			cooldown := time.Now().Add(delay).UnixMilli()
			if err := execute(ctx, tx, `UPDATE destinations SET cooldown_until=? WHERE `+currentDestination,
				append([]any{cooldown}, t.ownerArgs()...)...); err != nil {
				return err
			}
			if t.eventID == 0 {
				var failures int
				if err := tx.QueryRowContext(ctx, `SELECT reconcile_failures FROM destinations WHERE `+currentDestination, t.ownerArgs()...).Scan(&failures); err != nil {
					return err
				}
				failures++
				if err := execute(ctx, tx, `UPDATE destinations SET reconcile_failures=?,reconcile_next_at=? WHERE `+currentDestination,
					append([]any{failures, now() + s.reconcileDelay(failures).Milliseconds()}, t.ownerArgs()...)...); err != nil {
					return err
				}
			}
		}
		return s.finishBatch(ctx, tx, t.batch)
	})
	if err == nil {
		level := slog.LevelInfo
		if out.state == "failed" {
			level = slog.LevelError
		} else if out.state == "retry_wait" {
			level = slog.LevelWarn
		}
		attrs := []any{"task_id", t.id, "batch_id", t.batch, "source", t.source.registry,
			"repository", t.source.repository, "tag", t.source.tag, "digest", t.digest,
			"target", t.destination.registry, "target_repository", t.destination.repository, "attempt", t.attempt, "state", out.state}
		if code != "" {
			attrs = append(attrs, "error_code", code)
		}
		if out.next != 0 {
			attrs = append(attrs, "next_retry_at", time.UnixMilli(out.next).UTC())
		}
		s.logger.Log(ctx, level, "sync_task_finished", attrs...)
	}
	return err
}
