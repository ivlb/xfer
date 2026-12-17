package service

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type automaticReconcileKey struct{}

func automaticReconcile(ctx context.Context) context.Context {
	return context.WithValue(ctx, automaticReconcileKey{}, true)
}

func isAutomaticReconcile(ctx context.Context) bool {
	value, _ := ctx.Value(automaticReconcileKey{}).(bool)
	return value
}

func (s *Service) reconcileMaxFailures() int {
	if s.cfg.Reconcile.MaxFailures > 0 {
		return s.cfg.Reconcile.MaxFailures
	}
	return 5
}

func (s *Service) reconcileDelay(failures int) time.Duration {
	base, cap := s.cfg.Reconcile.RetryBase, s.cfg.Reconcile.RetryMax
	if base <= 0 {
		base = 5 * time.Minute
	}
	if cap <= 0 {
		cap = time.Hour
	}
	delay := base
	for step := 1; step < failures && delay < cap; step++ {
		if delay > cap/2 {
			return cap
		}
		delay *= 2
	}
	return min(delay, cap)
}

func (s *Service) reconcileLoop(ctx context.Context) {
	for ctx.Err() == nil {
		if err := s.Reconcile(ctx); err != nil && ctx.Err() == nil {
			s.logger.Warn("reconcile incomplete", "error_code", problem(err).code)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.cfg.Reconcile.Interval):
		}
	}
}

// Reconcile scans the configured sources; a failed page leaves the run incomplete.
func (s *Service) Reconcile(ctx context.Context) error {
	var result error
	for _, source := range s.cfg.Sources {
		if err := s.reconcileSource(ctx, source.ID); err != nil {
			result = err
		}
	}
	return result
}

func (s *Service) reconcileSource(ctx context.Context, id string) error {
	var run int64
	started := now()
	if err := s.db.QueryRowContext(ctx, `INSERT INTO reconcile_runs(source,state,started_at) VALUES(?,'running',?) RETURNING id`, id, started).Scan(&run); err != nil {
		return storage
	}
	count := 0
	var scanErr error
	reg := s.sources[id]
	err := reg.list(ctx, "", func(repo string) error {
		if err := reg.list(ctx, repo, func(tag string) error {
			count++
			job, cancel := context.WithTimeout(automaticReconcile(ctx), s.cfg.Workers.TaskTimeout)
			err := s.queueObservation(job, tagKey{id, repo, tag}, true)
			cancel()
			if err != nil && !errors.Is(err, sourceMissing) {
				scanErr = err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(10 * time.Millisecond):
				return nil
			}
		}); err != nil {
			scanErr = err
		}
		return ctx.Err()
	})
	if err == nil {
		err = scanErr
	}
	if err == nil {
		err = s.checkVanishedTags(ctx, id, started)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	state, code := "succeeded", ""
	if err != nil {
		state, code = "failed", problem(err).code
	}
	if updateErr := execute(ctx, s.db, `UPDATE reconcile_runs SET state=?,finished_at=?,count=?,error=? WHERE id=?`, state, now(), count, code, run); updateErr != nil {
		return storage
	}
	return err
}

// Tags removed from the source catalog still need an authoritative read before marking them missing.
func (s *Service) checkVanishedTags(ctx context.Context, id string, started int64) error {
	var last tagKey
	for {
		var keys []tagKey
		if err := query(ctx, s.db, `SELECT repository,tag FROM source_tags WHERE source=? AND observed_at<? AND digest<>''
            AND (repository,tag)>(?,?) ORDER BY repository,tag LIMIT 100`, []any{id, started, last.repository, last.tag}, func(rows *sql.Rows) error {
			key := tagKey{registry: id}
			if err := rows.Scan(&key.repository, &key.tag); err != nil {
				return err
			}
			keys = append(keys, key)
			return nil
		}); err != nil {
			return storage
		}
		if len(keys) == 0 {
			return nil
		}
		for _, key := range keys {
			job, cancel := context.WithTimeout(automaticReconcile(ctx), s.cfg.Workers.TaskTimeout)
			err := s.queueObservation(job, key, false)
			cancel()
			if err != nil && !errors.Is(err, sourceMissing) {
				return err
			}
			last = key
		}
	}
}

func (s *Service) probe(ctx context.Context, key tagKey, obs observation) error {
	if len(obs.matches) == 0 {
		return nil
	}
	var round int
	var state string
	args := []any{key.registry, key.repository, key.tag, obs.generation, s.revision}
	if err := s.db.QueryRowContext(ctx, `SELECT round,state FROM batches WHERE source=? AND repository=? AND tag=? AND generation=? AND revision=? ORDER BY round DESC LIMIT 1`, args...).Scan(&round, &state); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return storage
	}
	if state == "pending" || state == "running" {
		return nil
	}
	var repair []observedMatch
	var probeErr error
	for _, m := range obs.matches {
		var cooldown, until int64
		var reconcileFailures int
		var reconcileNext int64
		t := task{source: key, destination: tagKey{m.Target, m.Repository, key.tag},
			generation: obs.generation, revision: s.revision, digest: obs.digest, eventID: m.eventID}
		err := s.db.QueryRowContext(ctx, `SELECT cooldown_until,unknown_until,reconcile_failures,reconcile_next_at FROM destinations WHERE `+currentDestination+` AND conflict_revision<>revision`,
			t.ownerArgs()...).Scan(&cooldown, &until, &reconcileFailures, &reconcileNext)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return storage
		}
		blocked, err := s.publishBlocked(ctx, s.db, t.destination, m.LastWriteWins)
		if err != nil {
			return storage
		}
		if blocked {
			continue
		}
		if max(cooldown, until) > now() || (isAutomaticReconcile(ctx) &&
			(max(reconcileNext, until) > now() || reconcileFailures >= s.reconcileMaxFailures())) {
			continue
		}
		dst := s.targets[m.Target]
		if dst == nil {
			continue
		}
		tr, err := dst.reference(m.Repository, key.tag)
		if err != nil {
			return err
		}
		dig, err := dst.head(ctx, tr)
		if err == nil && dig == obs.digest {
			strict, policyErr := s.strictRepository(ctx, t.destination, m.LastWriteWins)
			if policyErr != nil {
				return storage
			}
			err = dst.verify(ctx, tr.SetDigest(dig), strict)
		}
		if errors.Is(err, missing) || errors.Is(err, mismatch) || (err == nil && dig != obs.digest) {
			repair = append(repair, m)
		} else if err != nil {
			probeErr = err
			f := problem(err)
			if !f.retry {
				if err := execute(ctx, s.db, `UPDATE destinations SET cooldown_until=? WHERE `+currentDestination,
					append([]any{time.Now().Add(time.Hour).UnixMilli()}, t.ownerArgs()...)...); err != nil {
					return storage
				}
			}
		} else {
			var failed bool
			if err := s.db.QueryRowContext(ctx, `SELECT COALESCE((SELECT t.state='failed' FROM target_tasks t JOIN batches b ON b.id=t.batch_id
                WHERE b.source=? AND b.repository=? AND b.tag=? AND b.generation=? AND b.revision=? AND t.target=? AND t.repository=? AND t.owner_event_id=?
                ORDER BY b.round DESC LIMIT 1),0)`, key.registry, key.repository, key.tag, obs.generation, s.revision, m.Target, m.Repository, m.eventID).Scan(&failed); err != nil {
				return storage
			}
			if failed {
				repair = append(repair, m)
			}
		}
	}
	if len(repair) == 0 {
		return probeErr
	}
	if err := transaction(ctx, s.db, func(tx *sql.Tx) error {
		currentMatches := repair[:0]
		for _, m := range repair {
			t := task{source: key, destination: tagKey{m.Target, m.Repository, key.tag},
				generation: obs.generation, revision: s.revision, digest: obs.digest, eventID: m.eventID}
			current, err := currentTask(ctx, tx, t)
			if err != nil {
				return err
			}
			blocked, err := s.publishBlocked(ctx, tx, t.destination, m.LastWriteWins)
			if err != nil {
				return err
			}
			if current && !blocked {
				currentMatches = append(currentMatches, m)
			}
		}
		if len(currentMatches) == 0 {
			return nil
		}
		var batch int64
		err := tx.QueryRowContext(ctx, `INSERT INTO batches(source,repository,tag,generation,revision,digest,round,created_at)
			SELECT ?,?,?,?,?,?,?,?
			WHERE EXISTS(SELECT 1 FROM source_tags WHERE source=? AND repository=? AND tag=? AND generation=? AND digest=?)
			AND NOT EXISTS(SELECT 1 FROM batches WHERE source=? AND repository=? AND tag=? AND generation=? AND revision=? AND (round>? OR state IN ('pending','running')))
			ON CONFLICT(source,repository,tag,generation,revision,round) DO NOTHING RETURNING id`,
			key.registry, key.repository, key.tag, obs.generation, s.revision, obs.digest, round+1, now(),
			key.registry, key.repository, key.tag, obs.generation, obs.digest, key.registry, key.repository, key.tag, obs.generation, s.revision, round).Scan(&batch)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return insertTasks(ctx, tx, batch, currentMatches)
	}); err != nil {
		return storage
	}
	return probeErr
}
