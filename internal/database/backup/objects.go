package backup

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/alexfalkowski/einblick/v2/internal/storage/r2"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/strings"
)

const markerSuffix = ".sha256"

func listSnapshots(ctx context.Context, store *r2.Store, prefix string) (map[Snapshot]struct{}, map[Snapshot]struct{}, error) {
	files := make(map[Snapshot]struct{})
	markers := make(map[Snapshot]struct{})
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

func verifyPair(ctx context.Context, store *r2.Store, key, checksum string) (bool, error) {
	version, err := markedVersion(ctx, store, key, checksum)
	if err != nil || strings.IsEmpty(version.Checksum) {
		return false, err
	}

	err = confirmSnapshot(ctx, store, key, version)
	return err == nil, err
}

func markedVersion(ctx context.Context, store *r2.Store, key, checksum string) (r2.ObjectVersion, error) {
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

func recoverUnmarked(ctx context.Context, store *r2.Store, key, checksum string) (bool, error) {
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

func markVerified(ctx context.Context, store *r2.Store, key string, version r2.ObjectVersion) error {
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

func storedVersion(ctx context.Context, store *r2.Store, key, checksum string) (r2.ObjectVersion, error) {
	version, err := store.Stat(ctx, key)
	if errors.Is(err, r2.ErrObjectMetadata) {
		return r2.ObjectVersion{}, errors.Join(errSnapshotUnusable, err)
	}
	if !strings.IsEmpty(version.Checksum) && version.Checksum != checksum {
		return r2.ObjectVersion{}, errors.Prefix("snapshot object checksum differs from expected: "+key, errSnapshotUnusable)
	}
	return version, err
}

func confirmSnapshot(ctx context.Context, store *r2.Store, key string, version r2.ObjectVersion) error {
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

func verifyExisting(ctx context.Context, store *r2.Store, key, checksum string) (r2.ObjectVersion, error) {
	version, err := store.Verify(ctx, key, checksum)
	if errors.Is(err, r2.ErrObjectMetadata) || errors.Is(err, r2.ErrObjectChanged) {
		return r2.ObjectVersion{}, errors.Join(errSnapshotUnusable, err)
	}
	return version, err
}

func createVerified(ctx context.Context, store *r2.Store, key, checksum string, file io.Reader, size int64) (r2.ObjectVersion, error) {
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
