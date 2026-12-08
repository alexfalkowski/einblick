package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/time"
)

var errSnapshotUnusable = errors.New("snapshot attempt failed integrity verification")

// Publisher reconciles staged and remote snapshots for one backup destination.
// Call its operations serially or let a Worker manage its lifecycle.
type Publisher interface {
	// PublishDue reconciles existing snapshots and captures a fresh one when due.
	// If it verifies a staged copy, it leaves any fresh capture for a later call.
	PublishDue(ctx context.Context) (PublicationOutcome, error)

	// Close releases the staging directory handle after the final PublishDue call.
	Close() error
}

// PublicationOutcome reports the result of one publication pass, including on failure.
type PublicationOutcome struct {
	// ExpirationErr reports a failure preparing the verified staged copy for local expiration.
	// Publication can succeed when expiration is skipped.
	ExpirationErr error

	// NextCaptureAt is the due time for the next fresh capture after a successful pass.
	// A zero time means a fresh capture is due.
	NextCaptureAt time.Time

	// LastVerifiedAt is the latest known recovery point, or zero if none is known.
	LastVerifiedAt time.Time
}

// NewPublisher connects the staging workspace to its R2 stores and shared
// retention and adds publication telemetry. A nil stores value disables
// publication. Use the tracer from NewTracer. A nil logger disables publication logs.
func NewPublisher(workspace *Workspace, stores *Stores, retention *Retention, log *logger.Logger, tracer Tracer) Publisher {
	if stores == nil {
		return nil
	}

	publisher := &snapshotPublisher{workspace: workspace, stores: stores, retention: retention}
	return &telemetryPublisher{Publisher: publisher, logger: log, tracer: tracer}
}

type snapshotPublisher struct {
	workspace *Workspace
	stores    *Stores
	retention *Retention
	// lastVerified is the last known recovery point, including a verified staged copy ahead of the clock.
	lastVerified time.Time
	// deferredAfter is the staged snapshot that left a fresh capture due.
	deferredAfter Snapshot
}

func (s *snapshotPublisher) PublishDue(ctx context.Context) (PublicationOutcome, error) {
	if err := ctx.Err(); err != nil {
		return PublicationOutcome{LastVerifiedAt: s.lastVerified}, err
	}

	outcome, resumed, err := s.reconcile(ctx)
	if err != nil {
		return outcome, err
	}

	if time.Now().UTC().Before(outcome.NextCaptureAt) {
		s.deferredAfter = Snapshot{}
		return outcome, nil
	}
	if !resumed.captured.IsZero() {
		s.deferredAfter = resumed
		return outcome, nil
	}

	staged, err := s.workspace.Capture(ctx)
	if err != nil {
		return outcome, err
	}

	if err := s.publishSnapshot(ctx, staged); err != nil {
		return outcome, err
	}

	s.lastVerified = staged.captured
	s.deferredAfter = Snapshot{}
	outcome.LastVerifiedAt = staged.captured
	outcome.NextCaptureAt = nextCaptureAt(staged.captured)
	outcome.ExpirationErr, err = s.workspace.retireSnapshot(ctx, staged, s.retention)
	return outcome, err
}

func (s *snapshotPublisher) Close() error {
	return s.workspace.Close()
}

// reconcile records the verified recovery point and identifies any staged snapshot
// verified in this pass so a fresh capture can be deferred.
func (s *snapshotPublisher) reconcile(ctx context.Context) (PublicationOutcome, Snapshot, error) {
	pending, stagingErr := s.workspace.Pending()
	if stagingErr == nil {
		stagingErr = s.workspace.reclaimWorking(ctx)
	}

	var (
		outcome  PublicationOutcome
		resumed  Snapshot
		excluded Snapshot
		retryErr error
	)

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
			var retireErr error
			outcome.ExpirationErr, retireErr = s.workspace.retireSnapshot(ctx, pending, s.retention)
			stagingErr = errors.Join(stagingErr, retireErr)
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
	outcome.LastVerifiedAt = s.lastVerified

	// Only a different snapshot can satisfy the fresh capture deferred by a staged copy.
	if latest != s.deferredAfter {
		outcome.NextCaptureAt = nextCaptureAt(latest.captured)
	}
	return outcome, resumed, errors.Join(stagingErr, remoteErr)
}

func nextCaptureAt(captured time.Time) time.Time {
	if captured.IsZero() {
		return time.Time{}
	}
	return captured.Add(backupInterval.Duration())
}
