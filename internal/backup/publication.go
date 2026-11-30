package backup

import (
	"maps"
	"slices"

	"github.com/alexfalkowski/einblick/v2/internal/r2"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

var errSnapshotUnusable = errors.New("snapshot attempt failed integrity verification")

// NewPublisher adds publication diagnostics for one worker run. Nil snapshots disable
// publication. A nil logger disables diagnostics while keeping publication enabled.
func NewPublisher(snapshots *SnapshotPublisher, log *logger.Logger) *Publisher {
	if snapshots == nil {
		return nil
	}
	return &Publisher{snapshots: snapshots, logger: log}
}

// Publisher reports the worker's snapshot verification outcomes and latest known recovery point.
type Publisher struct {
	snapshots    *SnapshotPublisher
	logger       *logger.Logger
	lastVerified time.Time
}

// Close releases the staging directory after the final PublishDue call.
// Worker.Stop waits for this cleanup when the worker owns publication.
func (p *Publisher) Close() error {
	return p.snapshots.workspace.Close()
}

// PublicationResult describes the recovery point known after a publication attempt.
// It can include a verified capture even when PublishDue returns an error.
type PublicationResult struct {
	// LatestCapture is the newest verified capture found, or zero when none was verified.
	LatestCapture time.Time
	// ExpirationErr reports a staged-file error that prevented local row expiration.
	ExpirationErr error
	// DiscoveryComplete reports whether the pending retry and remote discovery both succeeded.
	DiscoveryComplete bool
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
}

// PublishDue retries pending work, verifies remote snapshots and publishes a new copy
// when due. Call it serially for a workspace and close the workspace after the last call.
func (s *SnapshotPublisher) PublishDue(ctx context.Context) (PublicationResult, error) {
	if err := ctx.Err(); err != nil {
		return PublicationResult{}, err
	}

	result, err := s.reconcile(ctx)
	if err != nil {
		return result, err
	}

	nextCapture := result.LatestCapture.Add(backupInterval.Duration())
	if time.Now().UTC().Before(nextCapture) {
		return result, nil
	}

	staged, err := s.workspace.Capture(ctx)
	if err != nil {
		return result, err
	}

	if err := s.publishSnapshot(ctx, staged); err != nil {
		return result, err
	}

	result.LatestCapture = staged.captured

	err = s.retireSnapshot(ctx, staged, &result)
	return result, err
}

func (s *SnapshotPublisher) reconcile(ctx context.Context) (PublicationResult, error) {
	pending, stagingErr := s.workspace.Pending()
	if stagingErr == nil {
		stagingErr = s.workspace.reclaimWorking(ctx)
	}

	var resumed time.Time
	var excluded Snapshot
	var retryErr error
	var result PublicationResult
	if !pending.captured.IsZero() {
		err := s.publishSnapshot(ctx, pending)
		switch {
		case errors.Is(err, errSnapshotUnusable):
			excluded = pending
			stagingErr = errors.Join(stagingErr, s.workspace.Remove(pending))
		case err != nil:
			retryErr = err
		default:
			resumed = pending.captured
			stagingErr = errors.Join(stagingErr, s.retireSnapshot(ctx, pending, &result))
		}
	}

	latest, err := s.discoverLatest(ctx, excluded)
	publicationErr := errors.Join(stagingErr, retryErr, err)
	result.LatestCapture = latest

	if err != nil && resumed.After(latest) {
		result.LatestCapture = resumed
	}

	result.DiscoveryComplete = retryErr == nil && err == nil
	return result, publicationErr
}

func (s *SnapshotPublisher) retireSnapshot(ctx context.Context, captured Snapshot, result *PublicationResult) error {
	work := s.workspace
	if err := work.checkDirectory("."); err != nil {
		return err
	}

	// An intact remote upload can be verified even if its staged file was damaged.
	checksum, err := work.seal(ctx, captured.Name())
	switch {
	case err != nil:
		result.ExpirationErr = errors.Join(result.ExpirationErr, err)
	case checksum != captured.checksum:
		result.ExpirationErr = errors.Join(result.ExpirationErr, errors.New("staged snapshot checksum mismatch"))
	default:
		s.retention.Expire(ctx, work.fs.Join(work.path, captured.Name()))
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	return work.Remove(captured)
}

func (s *SnapshotPublisher) discoverLatest(ctx context.Context, excluded Snapshot) (time.Time, error) {
	now := time.Now().UTC()
	files, markers, listingErr := listSnapshots(ctx, s.stores.discovery, s.stores.prefix)
	maps.DeleteFunc(files, func(candidate Snapshot, _ struct{}) bool {
		return candidate == excluded || candidate.captured.After(now)
	})
	return s.verifyLatest(ctx, files, markers, listingErr)
}

func (s *SnapshotPublisher) verifyLatest(ctx context.Context, files, markers map[Snapshot]struct{}, listingErr error) (time.Time, error) {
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
			return candidate.captured, errors.Join(failures...)
		}
	}
	return time.Time{}, errors.Join(failures...)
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
