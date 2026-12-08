package backup

import (
	"maps"

	"github.com/alexfalkowski/einblick/v2/internal/storage/r2"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

func (s *snapshotPublisher) discoverLatest(ctx context.Context, excluded Snapshot) (Snapshot, error) {
	now := time.Now().UTC()
	files, markers, listingErr := listSnapshots(ctx, s.stores.discovery, s.stores.prefix)

	maps.DeleteFunc(files, func(candidate Snapshot, _ struct{}) bool {
		return candidate == excluded || candidate.captured.After(now)
	})

	return s.verifyLatest(ctx, files, markers, listingErr)
}

func (s *snapshotPublisher) verifyLatest(ctx context.Context, files, markers map[Snapshot]struct{}, listingErr error) (Snapshot, error) {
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
