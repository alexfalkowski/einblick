package backup

import (
	"maps"

	"github.com/alexfalkowski/einblick/v2/internal/storage/r2"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

var errSnapshotUnusable = errors.New("snapshot attempt failed integrity verification")

// NewPublisher composes publication tracing and diagnostics for one worker run.
// Nil snapshots disable publication. A nil logger disables diagnostics.
func NewPublisher(snapshots *SnapshotPublisher, log *logger.Logger, tracer Tracer) *Publisher {
	if snapshots == nil {
		return nil
	}
	return &Publisher{snapshots: snapshots, logger: log, tracer: tracer}
}

// Publisher reports the worker's snapshot verification outcomes and latest known recovery point.
type Publisher struct {
	// snapshots owns the workspace and publication state.
	snapshots *SnapshotPublisher

	logger *logger.Logger

	// tracer starts a root span for each publication pass.
	tracer Tracer
}

// Close releases the staging directory after the final PublishDue call.
// Worker.Stop waits for this cleanup when the worker owns publication.
func (p *Publisher) Close() error {
	return p.snapshots.workspace.Close()
}

// NewSnapshotPublisher connects the staging workspace to its R2 stores and shared retention.
// A nil stores value from NewStores disables snapshot publication.
func NewSnapshotPublisher(workspace *Workspace, stores *Stores, retention *Retention) *SnapshotPublisher {
	if stores == nil {
		return nil
	}
	return &SnapshotPublisher{workspace: workspace, stores: stores, retention: retention}
}

// SnapshotPublisher publishes staged DuckDB copies and expires covered rows after verification.
type SnapshotPublisher struct {
	workspace *Workspace
	stores    *Stores
	retention *Retention
	// lastVerified is the last known recovery point, including a verified staged copy ahead of the clock.
	lastVerified time.Time
	// deferredAfter is the staged snapshot that left a fresh capture due.
	deferredAfter Snapshot
}

// PublishDue reconciles staged and remote snapshots. A pass that verifies a staged
// copy leaves any fresh capture for a later call. On success it returns the latest
// capture time eligible for the daily schedule, or zero if none qualifies. On failure
// it returns the last known verified capture time. Call it serially and close the
// workspace after the last call.
func (s *SnapshotPublisher) PublishDue(ctx context.Context) (time.Time, error) {
	return s.publishDue(ctx, s.expireCoveredRows)
}

func (s *SnapshotPublisher) publishDue(ctx context.Context, expire func(context.Context, Snapshot) error) (time.Time, error) {
	if err := ctx.Err(); err != nil {
		return s.lastVerified, err
	}

	eligible, resumed, err := s.reconcile(ctx, expire)
	if err != nil {
		return s.lastVerified, err
	}

	nextCapture := eligible.Add(backupInterval.Duration())
	if time.Now().UTC().Before(nextCapture) {
		s.deferredAfter = Snapshot{}
		return eligible, nil
	}
	if !resumed.captured.IsZero() {
		s.deferredAfter = resumed
		return eligible, nil
	}

	staged, err := s.workspace.Capture(ctx)
	if err != nil {
		return s.lastVerified, err
	}

	if err := s.publishSnapshot(ctx, staged); err != nil {
		return s.lastVerified, err
	}

	s.lastVerified = staged.captured
	s.deferredAfter = Snapshot{}
	return s.lastVerified, s.retireSnapshot(ctx, staged, expire)
}

// reconcile records the verified recovery point and returns the capture time for
// daily scheduling along with any staged snapshot verified in this pass.
func (s *SnapshotPublisher) reconcile(ctx context.Context, expire func(context.Context, Snapshot) error) (time.Time, Snapshot, error) {
	pending, stagingErr := s.workspace.Pending()
	if stagingErr == nil {
		stagingErr = s.workspace.reclaimWorking(ctx)
	}

	var resumed Snapshot
	var excluded Snapshot
	var retryErr error
	if !pending.captured.IsZero() {
		err := s.publishSnapshot(ctx, pending)
		switch {
		case errors.Is(err, errSnapshotUnusable):
			excluded = pending
			stagingErr = errors.Join(stagingErr, s.workspace.Remove(pending))
		case err != nil:
			retryErr = err
		default:
			resumed = pending
			stagingErr = errors.Join(stagingErr, s.retireSnapshot(ctx, pending, expire))
		}
	}

	latest, discoveryErr := s.discoverLatest(ctx, excluded)
	var verifiedAt time.Time
	if resumed.captured.After(latest.captured) {
		verifiedAt = resumed.captured
	} else {
		verifiedAt = latest.captured
	}

	remoteErr := errors.Join(retryErr, discoveryErr)
	// Incomplete discovery can only advance the known recovery point.
	if remoteErr == nil || verifiedAt.After(s.lastVerified) {
		s.lastVerified = verifiedAt
	}

	// Only a different snapshot can satisfy the fresh capture deferred by a staged copy.
	var eligible time.Time
	if latest != s.deferredAfter {
		eligible = latest.captured
	}
	return eligible, resumed, errors.Join(stagingErr, remoteErr)
}

func (s *SnapshotPublisher) retireSnapshot(ctx context.Context, captured Snapshot, expire func(context.Context, Snapshot) error) error {
	work := s.workspace
	if err := work.checkDirectory("."); err != nil {
		return err
	}

	// The verified remote snapshot remains usable if local expiration is skipped.
	_ = expire(ctx, captured)
	if err := ctx.Err(); err != nil {
		return err
	}

	return work.Remove(captured)
}

func (s *SnapshotPublisher) expireCoveredRows(ctx context.Context, captured Snapshot) error {
	work := s.workspace
	checksum, err := work.seal(ctx, captured.Name())
	if err != nil {
		return err
	}
	if checksum != captured.checksum {
		return errors.New("staged snapshot checksum mismatch")
	}

	attempt, err := work.newAttempt()
	if err != nil {
		return err
	}
	defer func() {
		_ = work.root.RemoveAll(workingDir)
	}()

	path := work.fs.Join(attempt, "snapshot.duckdb")
	if err := work.transform(ctx, captured.Name(), path, work.compressors.Get(captured.compressor).Decompress); err != nil {
		return errors.Prefix("decompress snapshot", err)
	}

	if err := work.checkDirectory(attempt); err != nil {
		return err
	}

	s.retention.Expire(ctx, work.fs.Join(work.path, path))
	return nil
}

func (s *SnapshotPublisher) discoverLatest(ctx context.Context, excluded Snapshot) (Snapshot, error) {
	now := time.Now().UTC()
	files, markers, listingErr := listSnapshots(ctx, s.stores.discovery, s.stores.prefix)

	maps.DeleteFunc(files, func(candidate Snapshot, _ struct{}) bool {
		return candidate == excluded || candidate.captured.After(now)
	})

	return s.verifyLatest(ctx, files, markers, listingErr)
}

func (s *SnapshotPublisher) verifyLatest(ctx context.Context, files, markers map[Snapshot]struct{}, listingErr error) (Snapshot, error) {
	captures := slices.SortedFunc(maps.Keys(files), func(a, b Snapshot) int {
		return b.captured.Compare(a.captured)
	})

	failures := []error{listingErr}
	for _, candidate := range captures {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}

		_, marked := markers[candidate]
		if !marked && listingErr != nil {
			continue
		}

		key := s.stores.prefix + candidate.Name()

		var verified bool
		var err error
		if marked {
			verified, err = verifyPair(ctx, s.stores.discovery, key, candidate.checksum)
		} else {
			verified, err = recoverUnmarked(ctx, s.stores.discovery, key, candidate.checksum)
		}

		if errors.Is(err, errSnapshotUnusable) {
			continue
		}
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if verified {
			return candidate, errors.Join(failures...)
		}
	}
	return Snapshot{}, errors.Join(failures...)
}

func (s *SnapshotPublisher) publishSnapshot(ctx context.Context, snapshot Snapshot) error {
	key := s.stores.prefix + snapshot.Name()
	version, err := storedVersion(ctx, s.stores.publication, key, snapshot.checksum)
	if err != nil {
		return err
	}

	marker, err := verifyExisting(ctx, s.stores.publication, key+markerSuffix, markerChecksum(markerBody(version)))
	if err != nil {
		return err
	}
	if strings.IsEmpty(marker.Checksum) {
		return s.publishUnmarked(ctx, key, snapshot)
	}

	if strings.IsEmpty(version.Checksum) {
		return errSnapshotUnusable
	}

	if err := confirmSnapshot(ctx, s.stores.publication, key, version); err != nil {
		return err
	}

	// Recheck the marked version's bytes before the staged copy authorizes expiration.
	return s.stores.publication.Download(ctx, key, version, io.Discard)
}

func (s *SnapshotPublisher) publishUnmarked(ctx context.Context, key string, snapshot Snapshot) error {
	version, err := verifyExisting(ctx, s.stores.publication, key, snapshot.checksum)
	if err != nil {
		return err
	}

	if strings.IsEmpty(version.Checksum) {
		version, err = s.uploadSnapshot(ctx, key, snapshot)
		if err != nil {
			return err
		}
	}

	return markVerified(ctx, s.stores.publication, key, version)
}

func (s *SnapshotPublisher) uploadSnapshot(ctx context.Context, key string, snapshot Snapshot) (_ r2.ObjectVersion, err error) {
	if err := s.workspace.checkDirectory("."); err != nil {
		return r2.ObjectVersion{}, err
	}

	file, err := s.workspace.root.Open(snapshot.Name())
	if err != nil {
		return r2.ObjectVersion{}, err
	}
	defer func() {
		err = errors.Join(err, file.Close())
	}()

	checksum, size, err := snapshotChecksum(ctx, file)
	if err != nil {
		return r2.ObjectVersion{}, err
	}
	if checksum != snapshot.checksum {
		return r2.ObjectVersion{}, errSnapshotUnusable
	}
	if _, err := file.Seek(0, 0); err != nil {
		return r2.ObjectVersion{}, err
	}

	if err := s.workspace.checkDirectory("."); err != nil {
		return r2.ObjectVersion{}, err
	}

	return createVerified(ctx, s.stores.publication, key, checksum, file, size)
}
