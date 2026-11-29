package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"iter"
	"maps"
	"slices"

	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/r2"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

type objectStore interface {
	snapshotReader
	Create(ctx context.Context, key, checksum string, file io.Reader, size int64) error
}

type snapshotStore interface {
	Keys(ctx context.Context, prefix string) iter.Seq2[string, error]
	Stat(ctx context.Context, key string) (r2.ObjectVersion, error)
	Verify(ctx context.Context, key, checksum string) (r2.ObjectVersion, error)
}

type snapshotPublisher struct {
	workspace   *workspace
	publication objectStore
	discovery   objectStore
	logs        storage.Repository
	prefix      string
}

var errSnapshotUnusable = errors.New("snapshot attempt failed integrity verification")

type publicationResult struct {
	latestCapture     time.Time
	expirationErr     error
	discoveryComplete bool
}

func (s *snapshotPublisher) publishDue(ctx context.Context) (publicationResult, error) {
	if err := ctx.Err(); err != nil {
		return publicationResult{}, err
	}

	result, err := s.reconcile(ctx)
	if err != nil {
		return result, err
	}

	nextCapture := result.latestCapture.Add(backupInterval.Duration())
	if time.Now().UTC().Before(nextCapture) {
		return result, nil
	}

	staged, err := s.workspace.capture(ctx, time.Now().UTC())
	if err != nil {
		return result, err
	}
	if err := s.publishSnapshot(ctx, staged); err != nil {
		return result, err
	}
	result.latestCapture = staged.captured
	err = s.retireSnapshot(ctx, staged, &result)
	return result, err
}

func (s *snapshotPublisher) reconcile(ctx context.Context) (publicationResult, error) {
	pending, stagingErr := s.workspace.pending()
	if stagingErr == nil {
		stagingErr = s.workspace.reclaimWorking(ctx)
	}

	var resumed time.Time
	var excluded snapshot
	var retryErr error
	var result publicationResult
	if !pending.captured.IsZero() {
		err := s.publishSnapshot(ctx, pending)
		switch {
		case errors.Is(err, errSnapshotUnusable):
			excluded = pending
			stagingErr = errors.Join(stagingErr, s.workspace.remove(pending))
		case err != nil:
			retryErr = err
		default:
			resumed = pending.captured
			stagingErr = errors.Join(stagingErr, s.retireSnapshot(ctx, pending, &result))
		}
	}

	latest, err := s.discoverLatest(ctx, excluded)
	publicationErr := errors.Join(stagingErr, retryErr, err)
	result.latestCapture = latest
	if err != nil && resumed.After(latest) {
		result.latestCapture = resumed
	}
	result.discoveryComplete = retryErr == nil && err == nil
	return result, publicationErr
}

func (s *snapshotPublisher) retireSnapshot(ctx context.Context, captured snapshot, result *publicationResult) error {
	work := s.workspace
	if err := work.checkDirectory("."); err != nil {
		return err
	}

	// An intact remote upload can be verified even if its staged file was damaged.
	checksum, err := work.seal(ctx, captured.name())
	if err != nil {
		result.expirationErr = errors.Join(result.expirationErr, err)
	} else if checksum == captured.checksum {
		_, _ = s.logs.Expire(ctx, work.fs.Join(work.path, captured.name()))
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return work.remove(captured)
}

func (s *snapshotPublisher) discoverLatest(ctx context.Context, excluded snapshot) (time.Time, error) {
	now := time.Now().UTC()
	files, markers, listingErr := listSnapshots(ctx, s.discovery, s.prefix)
	maps.DeleteFunc(files, func(candidate snapshot, _ struct{}) bool {
		return candidate == excluded || candidate.captured.After(now)
	})
	return s.verifyLatest(ctx, files, markers, listingErr)
}

func listSnapshots(ctx context.Context, store snapshotStore, prefix string) (map[snapshot]struct{}, map[snapshot]struct{}, error) {
	files := make(map[snapshot]struct{})
	markers := make(map[snapshot]struct{})
	for key, err := range store.Keys(ctx, prefix) {
		if err != nil {
			return files, markers, err
		}

		name := strings.TrimPrefix(key, prefix)
		file := strings.TrimSuffix(name, markerSuffix)
		candidate, ok := parseSnapshot(file)
		if !ok {
			continue
		}

		if file == name {
			files[candidate] = struct{}{}
		} else {
			markers[candidate] = struct{}{}
		}
	}

	return files, markers, ctx.Err()
}

func (s *snapshotPublisher) verifyLatest(ctx context.Context, files, markers map[snapshot]struct{}, listingErr error) (time.Time, error) {
	captures := slices.SortedFunc(maps.Keys(files), func(a, b snapshot) int {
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

		key := s.prefix + candidate.name()

		var verified bool
		var err error
		if marked {
			verified, err = verifyPair(ctx, s.discovery, key, candidate.checksum)
		} else {
			verified, err = recoverUnmarked(ctx, s.discovery, key, candidate.checksum)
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

func verifyPair(ctx context.Context, store snapshotStore, key, checksum string) (bool, error) {
	version, err := markedVersion(ctx, store, key, checksum)
	if err != nil || strings.IsEmpty(version.Checksum) {
		return false, err
	}

	err = confirmSnapshot(ctx, store, key, version)
	return err == nil, err
}

func markedVersion(ctx context.Context, store snapshotStore, key, checksum string) (r2.ObjectVersion, error) {
	version, err := storedVersion(ctx, store, key, checksum)
	if err != nil || strings.IsEmpty(version.Checksum) {
		return r2.ObjectVersion{}, err
	}

	marker, err := verifyExisting(ctx, store, key+markerSuffix, markerChecksum(markerBody(version)))
	if err != nil || strings.IsEmpty(marker.Checksum) {
		return r2.ObjectVersion{}, err
	}

	return version, nil
}

func recoverUnmarked(ctx context.Context, store objectStore, key, checksum string) (bool, error) {
	version, err := verifyExisting(ctx, store, key, checksum)
	if errors.Is(err, r2.ErrChecksumMismatch) {
		return false, errors.Join(errSnapshotUnusable, err)
	}
	if err != nil || strings.IsEmpty(version.Checksum) {
		return false, err
	}

	err = markVerified(ctx, store, key, version)
	return err == nil, err
}

func (s *snapshotPublisher) publishSnapshot(ctx context.Context, snapshot snapshot) error {
	key := s.prefix + snapshot.name()
	version, err := storedVersion(ctx, s.publication, key, snapshot.checksum)
	if err != nil {
		return err
	}

	marker, err := verifyExisting(ctx, s.publication, key+markerSuffix, markerChecksum(markerBody(version)))
	if err != nil {
		return err
	}
	if strings.IsEmpty(marker.Checksum) {
		return s.publishUnmarked(ctx, key, snapshot)
	}

	if strings.IsEmpty(version.Checksum) {
		return errSnapshotUnusable
	}
	if err := confirmSnapshot(ctx, s.publication, key, version); err != nil {
		return err
	}

	// Recheck the marked version's bytes before the staged copy authorizes expiration.
	return s.publication.Download(ctx, key, version, io.Discard)
}

func (s *snapshotPublisher) publishUnmarked(ctx context.Context, key string, snapshot snapshot) error {
	version, err := verifyExisting(ctx, s.publication, key, snapshot.checksum)
	if err != nil {
		return err
	}
	if strings.IsEmpty(version.Checksum) {
		version, err = s.uploadSnapshot(ctx, key, snapshot)
		if err != nil {
			return err
		}
	}

	return markVerified(ctx, s.publication, key, version)
}

func (s *snapshotPublisher) uploadSnapshot(ctx context.Context, key string, snapshot snapshot) (_ r2.ObjectVersion, err error) {
	if err := s.workspace.checkDirectory("."); err != nil {
		return r2.ObjectVersion{}, err
	}

	file, err := s.workspace.root.Open(snapshot.name())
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
	return createVerified(ctx, s.publication, key, checksum, file, size)
}

func markVerified(ctx context.Context, store objectStore, key string, version r2.ObjectVersion) error {
	marker := key + markerSuffix
	body := markerBody(version)
	digest := markerChecksum(body)

	existing, err := verifyExisting(ctx, store, marker, digest)
	if err != nil {
		return err
	}
	if strings.IsEmpty(existing.Checksum) {
		if _, err := createVerified(ctx, store, marker, digest, strings.NewReader(body), int64(len(body))); err != nil {
			return err
		}
	}

	return confirmSnapshot(ctx, store, key, version)
}

func storedVersion(ctx context.Context, store snapshotStore, key, checksum string) (r2.ObjectVersion, error) {
	version, err := store.Stat(ctx, key)
	if errors.Is(err, r2.ErrObjectMetadata) {
		return r2.ObjectVersion{}, errors.Join(errSnapshotUnusable, err)
	}
	if !strings.IsEmpty(version.Checksum) && version.Checksum != checksum {
		return r2.ObjectVersion{}, errors.Prefix("snapshot object checksum differs from expected: "+key, errSnapshotUnusable)
	}
	return version, err
}

func confirmSnapshot(ctx context.Context, store snapshotStore, key string, version r2.ObjectVersion) error {
	stored, err := storedVersion(ctx, store, key, version.Checksum)
	if err != nil {
		return err
	}
	if stored != version {
		return errors.Prefix("snapshot database disappeared or changed: "+key, errSnapshotUnusable)
	}
	return nil
}

func markerBody(version r2.ObjectVersion) string {
	return strings.Concat(version.Checksum, "\n", version.ETag)
}

func markerChecksum(body string) string {
	hash := sha256.Sum256([]byte(body))
	return hex.EncodeToString(hash[:])
}

func verifyExisting(ctx context.Context, store snapshotStore, key, checksum string) (r2.ObjectVersion, error) {
	version, err := store.Verify(ctx, key, checksum)
	if errors.Is(err, r2.ErrObjectMetadata) || errors.Is(err, r2.ErrObjectChanged) {
		return r2.ObjectVersion{}, errors.Join(errSnapshotUnusable, err)
	}
	return version, err
}

func createVerified(ctx context.Context, store objectStore, key, checksum string, file io.Reader, size int64) (r2.ObjectVersion, error) {
	putErr := store.Create(ctx, key, checksum, file, size)
	version, err := verifyExisting(ctx, store, key, checksum)
	if err != nil {
		return r2.ObjectVersion{}, errors.Join(putErr, err)
	}
	if strings.IsEmpty(version.Checksum) {
		return r2.ObjectVersion{}, errors.Join(putErr, errors.New("snapshot upload was not verified: "+key))
	}
	return version, nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}
