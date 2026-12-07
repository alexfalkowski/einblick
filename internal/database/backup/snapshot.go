package backup

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

const (
	captureLayout = "20060102T150405.000000000Z"
	zstdSuffix    = ".duckdb.zst"
)

// Snapshot identifies a compressed backup by its UTC capture time and SHA-256 checksum.
// Pending returns the zero value when there is no staged snapshot.
type Snapshot struct {
	captured time.Time
	checksum string
}

// CapturedAt returns the UTC time when capture began.
func (s Snapshot) CapturedAt() time.Time {
	return s.captured
}

// Checksum returns the lowercase SHA-256 digest of the staged file as uploaded.
func (s Snapshot) Checksum() string {
	return s.checksum
}

// Name returns the database filename used for staging and remote publication.
func (s Snapshot) Name() string {
	return strings.Concat(s.captured.Format(captureLayout), "-", s.checksum, zstdSuffix)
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

func parseSnapshot(name string) (Snapshot, bool) {
	if !strings.HasSuffix(name, zstdSuffix) {
		return Snapshot{}, false
	}
	timestamp, checksum, ok := strings.Cut(strings.TrimSuffix(name, zstdSuffix), "-")
	if !ok || len(checksum) != sha256.Size*2 || checksum != strings.ToLower(checksum) {
		return Snapshot{}, false
	}
	if _, err := hex.DecodeString(checksum); err != nil {
		return Snapshot{}, false
	}
	captured, err := time.Parse(captureLayout, timestamp)
	if err != nil {
		return Snapshot{}, false
	}

	parsed := Snapshot{captured: captured, checksum: checksum}
	return parsed, parsed.Name() == name
}

func snapshotChecksum(ctx context.Context, file io.Reader) (string, int64, error) {
	hash := sha256.New()

	size, err := io.Copy(hash, contextReader{ctx: ctx, reader: file})
	if err != nil {
		return strings.Empty, 0, err
	}

	return hex.EncodeToString(hash.Sum(nil)), size, nil
}
