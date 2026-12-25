package backup

import (
	"maps"

	"github.com/alexfalkowski/einblick/v2/internal/storage/r2"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/io"
	"github.com/alexfalkowski/go-service/v4/slices"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
)

func (s *snapshotPublisher) discoverLatest(ctx context.Context, excluded Snapshot, now time.Time) (Snapshot, bool, error) {
	files, markers, listingErr := listSnapshots(ctx, s.stores.discovery, s.stores.prefix)

	known := s.lastVerified
	_, listed := files[known]
	_, marked := markers[known]
	maps.DeleteFunc(files, func(candidate Snapshot, _ struct{}) bool {
		return candidate == excluded || candidate.captured.After(now)
	})

	// A failed diagnostic read can open the discovery circuit breaker. Check the schedule first.
	latest, unavailable, err := s.verifyLatest(ctx, files, markers, listingErr)
	switch {
	case known.captured.IsZero():
		return latest, false, err
	case known == excluded:
		unavailable = true
	case !listed || !marked:
		unavailable = listingErr == nil
	case known.captured.After(now):
		unavailable = s.knownPairUnavailable(ctx)
	}
	return latest, unavailable, err
}

func (s *snapshotPublisher) knownPairUnavailable(ctx context.Context) bool {
	known := s.lastVerified
	verified, err := verifyPair(ctx, s.stores.discovery, s.stores.prefix+known.Name(), known.checksum)
	if err != nil {
		return errors.Is(err, errSnapshotUnusable)
	}
	return !verified
}

func (s *snapshotPublisher) verifyLatest(ctx context.Context, files, markers map[Snapshot]struct{}, listErr error) (Snapshot, bool, error) {
	captures := slices.SortedFunc(maps.Keys(files), func(a, b Snapshot) int {
		return b.captured.Compare(a.captured)
	})

	var knownUnavailable bool
	failures := []error{listErr}
	for _, candidate := range captures {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}

		_, marked := markers[candidate]
		if !marked && listErr != nil {
			continue
		}

		key := s.stores.prefix + candidate.Name()

		var (
			verified bool
			err      error
		)
		if marked {
			verified, err = verifyPair(ctx, s.stores.discovery, key, candidate.checksum)
		} else {
			verified, err = recoverUnmarked(ctx, s.stores.discovery, key, candidate.checksum)
		}

		if err != nil && !errors.Is(err, errSnapshotUnusable) {
			failures = append(failures, err)
			continue
		}
		if verified {
			return candidate, knownUnavailable, errors.Join(failures...)
		}

		if candidate == s.lastVerified {
			knownUnavailable = true
		}
	}
	return Snapshot{}, knownUnavailable, errors.Join(failures...)
}

func (s *snapshotPublisher) publishSnapshot(ctx context.Context, snapshot Snapshot) error {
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

func (s *snapshotPublisher) publishUnmarked(ctx context.Context, key string, snapshot Snapshot) error {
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

func (s *snapshotPublisher) uploadSnapshot(ctx context.Context, key string, snapshot Snapshot) (_ r2.ObjectVersion, err error) {
	file, size, err := s.workspace.openStagedSnapshot(ctx, snapshot)
	if err != nil {
		return r2.ObjectVersion{}, err
	}
	defer func() {
		err = errors.Join(err, file.Close())
	}()

	return createVerified(ctx, s.stores.publication, key, snapshot.checksum, file, size)
}
