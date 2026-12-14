package service

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"registry-sync/internal/config"
)

var publishUnknown = failure{code: "publish_result_unknown"}

// Physical keys survive a configured target ID change.
func (s *Service) physicalKey(key tagKey) tagKey {
	if target := s.targets[key.registry]; target != nil {
		key.registry = target.host
	}
	return key
}

func (s *Service) lockDestinations(ctx context.Context, matches []config.Match, tag string) (func(), error) {
	var releases []func()
	unlock := func() {
		for _, release := range slices.Backward(releases) {
			release()
		}
	}
	// Matches returns unique keys sorted by target ID and repository.
	for _, m := range matches {
		if m.LastWriteWins {
			release, err := s.targetKeys.lock(ctx, s.physicalKey(tagKey{m.Target, m.Repository, tag}))
			if err != nil {
				unlock()
				return nil, err
			}
			releases = append(releases, release)
		}
	}
	return unlock, nil
}

type rowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Registry-side Referrers fallback can write a different tag from the task.
// Protection therefore covers the repository, independently of task ownership.
func (s *Service) strictRepository(ctx context.Context, key tagKey, lww bool) (bool, error) {
	if lww {
		return true, nil
	}
	physical := s.physicalKey(key)
	for id, target := range s.targets {
		if target.host == physical.registry && config.MayMapLastWriteWinsRepository(s.cfg, id, key.repository) {
			return true, nil
		}
	}
	var protected bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM protected_repositories
		WHERE repository=?2 AND endpoint IN (?1,'')) OR EXISTS(SELECT 1 FROM publish_intents
		WHERE endpoint=?1 AND repository=?2)`, physical.registry, physical.repository).Scan(&protected)
	return protected, err
}

func (s *Service) publishBlocked(ctx context.Context, db rowQuerier, key tagKey, lww bool) (bool, error) {
	physical := s.physicalKey(key)
	var blocked bool
	// Legacy records lack an endpoint. Until resolved, a matching repo/tag may
	// belong to any renamed target. New conflict-mode intents record the endpoint.
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM publish_intents WHERE endpoint=?1 AND repository=?2 AND tag=?3)
		OR (?4 AND EXISTS(SELECT 1 FROM destinations WHERE repository=?2 AND tag=?3 AND publish_digest<>''
			AND (publish_endpoint='' OR publish_endpoint=?1)))`,
		physical.registry, physical.repository, physical.tag, lww).Scan(&blocked)
	return blocked, err
}

func (s *Service) reserveDestinations(ctx context.Context, tx *sql.Tx, key tagKey, matches []config.Match, eventID int64) error {
	for _, m := range matches {
		dest := tagKey{m.Target, m.Repository, key.tag}
		blocked, err := s.publishBlocked(ctx, tx, dest, m.LastWriteWins)
		if err != nil {
			return err
		}
		if blocked {
			return publishUnknown
		}
		var owner, repo string
		err = tx.QueryRowContext(ctx, `SELECT source,source_repository FROM destinations WHERE target=? AND repository=? AND tag=?`,
			dest.registry, dest.repository, dest.tag).Scan(&owner, &repo)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil && (owner != key.registry || repo != key.repository) {
			incumbent, err := config.Matches(s.cfg, owner, repo, key.tag)
			if err != nil || slices.ContainsFunc(incumbent, func(old config.Match) bool {
				return old.Target == m.Target && old.Repository == m.Repository && old.LastWriteWins != m.LastWriteWins
			}) {
				return collision
			}
		}
		if !m.LastWriteWins {
			continue
		}
		if err := execute(ctx, tx, `INSERT OR IGNORE INTO protected_repositories(repository,endpoint) VALUES(?,?)`,
			m.Repository, s.physicalKey(dest).registry); err != nil {
			return err
		}
		if err := execute(ctx, tx, `INSERT INTO destinations
			(target,repository,tag,source,source_repository,digest,generation,revision,owner_event_id)
			VALUES(?,?,?,?,?,'',0,?,?)
			ON CONFLICT(target,repository,tag) DO UPDATE SET source=excluded.source,source_repository=excluded.source_repository,
			digest='',generation=0,revision=excluded.revision,owner_event_id=excluded.owner_event_id,cooldown_until=0,conflict_revision=''
			WHERE destinations.owner_event_id<excluded.owner_event_id`,
			dest.registry, dest.repository, dest.tag, key.registry, key.repository, s.revision, eventID); err != nil {
			return err
		}
	}
	return nil
}

type observedMatch struct {
	config.Match
	eventID int64
}

// Capture ownership before the registry read. The write transaction verifies
// the same owner again so even a same-source acceptance fences that observation.
func (s *Service) observedMatches(ctx context.Context, key tagKey, matches []config.Match, eventID int64) ([]observedMatch, error) {
	var result []observedMatch
	for _, m := range matches {
		match := observedMatch{Match: m}
		if m.LastWriteWins {
			err := s.db.QueryRowContext(ctx, `SELECT owner_event_id FROM destinations
				WHERE target=? AND repository=? AND tag=? AND source=? AND source_repository=? AND revision=? AND owner_event_id>0`,
				m.Target, m.Repository, key.tag, key.registry, key.repository, s.revision).Scan(&match.eventID)
			if errors.Is(err, sql.ErrNoRows) || (err == nil && eventID != 0 && match.eventID != eventID) {
				continue
			}
			if err != nil {
				return nil, err
			}
		}
		result = append(result, match)
	}
	return result, nil
}

func lockDeadline(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 20*time.Second)
}

// The same predicate guards publication, post-copy settlement and repair.
const currentDestination = `target=? AND repository=? AND tag=? AND source=? AND source_repository=?
	AND generation=? AND revision=? AND digest=? AND owner_event_id=?`

func (t task) ownerArgs() []any {
	return []any{t.destination.registry, t.destination.repository, t.destination.tag,
		t.source.registry, t.source.repository, t.generation, t.revision, t.digest, t.eventID}
}

func currentTask(ctx context.Context, db rowQuerier, t task) (bool, error) {
	var current bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM destinations WHERE `+currentDestination+`
		AND conflict_revision<>revision) AND EXISTS(SELECT 1 FROM source_tags WHERE source=? AND repository=? AND tag=? AND generation=? AND digest=?)`,
		append(t.ownerArgs(), t.source.registry, t.source.repository, t.source.tag, t.generation, t.digest)...).Scan(&current)
	return current, err
}
