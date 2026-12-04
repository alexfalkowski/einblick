package storage

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/encoding/json"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
)

// metricCursor binds the last row's key to the original filters and operation.
type metricCursor struct {
	// after is the last instrument or series key, empty on the initial request.
	after string

	// fingerprint identifies the query without its cursor or page size.
	fingerprint [sha256.Size]byte
}

func newMetricCursor(filters any, token string) (metricCursor, error) {
	content, err := json.Marshal(filters)
	if err != nil {
		return metricCursor{}, err
	}

	cursor := metricCursor{fingerprint: sha256.Sum256(content)}
	if strings.IsEmpty(token) {
		return cursor, nil
	}

	// A token contains the checksum of the filters and position followed by the last row's key.
	const cursorSize = 2 * sha256.Size
	if len(token) != base64.RawURLEncoding.EncodedLen(cursorSize) {
		return metricCursor{}, query.ErrInvalidQuery
	}

	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != cursorSize {
		return metricCursor{}, query.ErrInvalidQuery
	}

	key := decoded[sha256.Size:]
	if !slices.Equal(decoded[:sha256.Size], cursor.checksum(key)) {
		return metricCursor{}, query.ErrInvalidQuery
	}

	cursor.after = hex.EncodeToString(key)
	return cursor, nil
}

func (c metricCursor) token(lastKey string) (string, error) {
	key, err := hex.DecodeString(lastKey)
	if err != nil {
		return strings.Empty, err
	}

	return base64.RawURLEncoding.EncodeToString(append(c.checksum(key), key...)), nil
}

func (c metricCursor) checksum(key []byte) []byte {
	hash := sha256.New()
	hash.Write(c.fingerprint[:])
	hash.Write(key)
	return hash.Sum(nil)
}

func (r *repository) pageSize(size int) int {
	if size == 0 {
		return r.config.MaxResults
	}
	return min(size, r.config.MaxResults)
}
